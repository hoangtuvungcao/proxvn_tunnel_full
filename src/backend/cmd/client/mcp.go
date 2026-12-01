package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"proxvn/backend/internal/tunnel"
)

// runMCPServer implements a Model Context Protocol server over stdio so AI
// coding agents (Claude Code, Cursor, Codex, ...) can open and manage
// tunnels themselves, e.g. to receive a webhook on a local dev server.
//
// Configure in an MCP client:
//
//	{"mcpServers": {"proxvn": {"command": "proxvn", "args": ["mcp"]}}}
func runMCPServer(args []string) {
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	cfg := loadClientConfig("")
	server := fs.String("server", cfg.Server, "tunnel server host:port")
	discoveryURL := fs.String("discovery-url", firstNonEmpty(os.Getenv("PROXVN_DISCOVERY_URL"), cfg.DiscoveryURL), "stable HTTPS connection discovery URL")
	certPin := fs.String("cert-pin", cfg.CertPin, "server certificate SHA256 pin")
	fs.StringVar(certPin, "pin", cfg.CertPin, "alias for --cert-pin")
	_ = fs.Parse(args)
	manualServer := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "server" {
			manualServer = true
		}
	})

	// stdout carries the protocol; everything else goes to stderr.
	log.SetOutput(os.Stderr)
	log.SetPrefix("[proxvn-mcp] ")

	m := &mcpServer{server: *server, discoveryURL: strings.TrimSpace(*discoveryURL), disableDefaultDiscovery: manualServer, certPin: strings.ToLower(strings.TrimSpace(*certPin)), tunnels: map[string]*mcpTunnel{}}
	m.serve(os.Stdin, os.Stdout)
}

type mcpTunnel struct {
	ID        string    `json:"id"`
	Protocol  string    `json:"protocol"`
	Local     string    `json:"local"`
	Public    string    `json:"public"`
	StartedAt time.Time `json:"started_at"`
	cl        *client
}

type mcpServer struct {
	server                  string
	discoveryURL            string
	disableDefaultDiscovery bool
	certPin                 string
	mu                      sync.Mutex
	tunnels                 map[string]*mcpTunnel
	seq                     int
	outMu                   sync.Mutex
	out                     *json.Encoder
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (m *mcpServer) serve(in io.Reader, out io.Writer) {
	m.out = json.NewEncoder(out)
	r := bufio.NewReaderSize(in, 1<<20)
	var wg sync.WaitGroup
	for {
		line, err := r.ReadBytes('\n')
		if len(strings.TrimSpace(string(line))) > 0 {
			var req rpcRequest
			if jerr := json.Unmarshal(line, &req); jerr != nil {
				m.reply(nil, nil, &rpcError{-32700, "parse error"})
			} else {
				wg.Add(1)
				go func() { defer wg.Done(); m.handle(req) }()
			}
		}
		if err != nil {
			wg.Wait()
			m.stopAll()
			return
		}
	}
}

func (m *mcpServer) reply(id json.RawMessage, result any, e *rpcError) {
	if id == nil && e == nil {
		return // notification
	}
	msg := map[string]any{"jsonrpc": "2.0", "id": id}
	if e != nil {
		msg["error"] = e
	} else {
		msg["result"] = result
	}
	m.outMu.Lock()
	_ = m.out.Encode(msg)
	m.outMu.Unlock()
}

var supportedMCPVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

func (m *mcpServer) handle(req rpcRequest) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		ver := supportedMCPVersions[0]
		for _, v := range supportedMCPVersions {
			if v == p.ProtocolVersion {
				ver = v
			}
		}
		m.reply(req.ID, map[string]any{
			"protocolVersion": ver,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "proxvn", "version": tunnel.Version},
			"instructions":    "ProxVN exposes local ports to the Internet. Use start_tunnel to get a public HTTPS URL for a local web server (e.g. to receive webhooks), list_tunnels to see active ones and stop_tunnel when done.",
		}, nil)
	case "notifications/initialized", "notifications/cancelled":
		// no response
	case "ping":
		m.reply(req.ID, map[string]any{}, nil)
	case "tools/list":
		m.reply(req.ID, map[string]any{"tools": mcpTools()}, nil)
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			m.reply(req.ID, nil, &rpcError{-32602, "invalid params"})
			return
		}
		text, isErr := m.callTool(p.Name, p.Arguments)
		m.reply(req.ID, map[string]any{
			"content": []map[string]any{{"type": "text", "text": text}},
			"isError": isErr,
		}, nil)
	default:
		if req.ID != nil {
			m.reply(req.ID, nil, &rpcError{-32601, "method not found: " + req.Method})
		}
	}
}

func mcpTools() []map[string]any {
	obj := func(props map[string]any, required ...string) map[string]any {
		s := map[string]any{"type": "object", "properties": props}
		if len(required) > 0 {
			s["required"] = required
		}
		return s
	}
	return []map[string]any{
		{
			"name":        "start_tunnel",
			"description": "Expose a local port to the Internet. protocol=http returns a public HTTPS URL (https://<sub>." + defaultSiteDomain + "); tcp/udp return host:port.",
			"inputSchema": obj(map[string]any{
				"port":      map[string]any{"type": "integer", "description": "Local port, e.g. 3000"},
				"protocol":  map[string]any{"type": "string", "enum": []string{"http", "tcp", "udp"}, "default": "http"},
				"host":      map[string]any{"type": "string", "description": "Local host (default localhost)"},
				"subdomain": map[string]any{"type": "string", "description": "Preferred subdomain for http tunnels"},
			}, "port"),
		},
		{"name": "list_tunnels", "description": "List tunnels started by this MCP server.", "inputSchema": obj(map[string]any{})},
		{
			"name": "stop_tunnel", "description": "Stop a tunnel by id (from start_tunnel/list_tunnels).",
			"inputSchema": obj(map[string]any{"id": map[string]any{"type": "string"}}, "id"),
		},
		{
			"name": "check_local_port", "description": "Check whether something is listening on a local TCP port before tunnelling it.",
			"inputSchema": obj(map[string]any{"port": map[string]any{"type": "integer"}, "host": map[string]any{"type": "string"}}, "port"),
		},
		{"name": "server_status", "description": "Show the ProxVN server status (online, active tunnels).", "inputSchema": obj(map[string]any{})},
	}
}

func (m *mcpServer) callTool(name string, raw json.RawMessage) (string, bool) {
	var a struct {
		Port      int    `json:"port"`
		Protocol  string `json:"protocol"`
		Host      string `json:"host"`
		Subdomain string `json:"subdomain"`
		ID        string `json:"id"`
	}
	_ = json.Unmarshal(raw, &a)
	switch name {
	case "start_tunnel":
		return m.start(a.Protocol, a.Host, a.Port, a.Subdomain)
	case "list_tunnels":
		m.mu.Lock()
		list := make([]*mcpTunnel, 0, len(m.tunnels))
		for _, t := range m.tunnels {
			list = append(list, t)
		}
		m.mu.Unlock()
		sort.Slice(list, func(i, j int) bool { return list[i].StartedAt.Before(list[j].StartedAt) })
		if len(list) == 0 {
			return "No active tunnels.", false
		}
		b, _ := json.MarshalIndent(list, "", "  ")
		return string(b), false
	case "stop_tunnel":
		m.mu.Lock()
		t := m.tunnels[a.ID]
		delete(m.tunnels, a.ID)
		m.mu.Unlock()
		if t == nil {
			return "tunnel not found: " + a.ID, true
		}
		stopClient(t.cl)
		return "stopped " + a.ID, false
	case "check_local_port":
		host := a.Host
		if host == "" {
			host = "localhost"
		}
		addr := net.JoinHostPort(host, strconv.Itoa(a.Port))
		c, err := net.DialTimeout("tcp", addr, 2*time.Second)
		if err != nil {
			return fmt.Sprintf("Nothing is listening on %s (%v). Start your app first.", addr, err), false
		}
		c.Close()
		return fmt.Sprintf("%s is accepting connections.", addr), false
	case "server_status":
		return m.serverStatus()
	}
	return "unknown tool: " + name, true
}

func (m *mcpServer) start(proto, host string, port int, sub string) (string, bool) {
	if port <= 0 || port > 65535 {
		return "port must be 1-65535", true
	}
	proto = strings.ToLower(strings.TrimSpace(proto))
	if proto == "" {
		proto = "http"
	}
	if proto != "http" && proto != "tcp" && proto != "udp" {
		return "protocol must be http, tcp or udp", true
	}
	if host == "" {
		host = defaultLocalHost
	}
	hostname, _ := os.Hostname()
	m.mu.Lock()
	m.seq++
	id := fmt.Sprintf("t%d", m.seq)
	m.mu.Unlock()

	cl := &client{
		serverAddr:              m.server,
		discoveryURL:            m.discoveryURL,
		disableDefaultDiscovery: m.disableDefaultDiscovery,
		localAddr:               net.JoinHostPort(host, strconv.Itoa(port)),
		clientID:                fmt.Sprintf("mcp-%s-%s", hostname, id),
		protocol:                proto,
		subdomain:               strings.ToLower(strings.TrimSpace(sub)),
		certFingerprint:         m.certPin,
		state:                   tunnel.NewStateMachine(),
		ctrlQueue:               tunnel.NewControlMessageQueue(),
	}
	go func() {
		if err := cl.run(); err != nil {
			log.Printf("tunnel %s ended: %v", id, err)
		}
	}()

	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
		if cl.lastError != "" {
			stopClient(cl)
			return "server rejected tunnel: " + cl.lastError, true
		}
		if cl.state.Get() != tunnel.StateActive {
			continue
		}
		public := cl.publicURL()
		if public == "" {
			continue
		}
		t := &mcpTunnel{ID: id, Protocol: proto, Local: cl.localAddr, Public: public, StartedAt: time.Now(), cl: cl}
		m.mu.Lock()
		m.tunnels[id] = t
		m.mu.Unlock()
		return fmt.Sprintf("Tunnel %s is live.\nPublic: %s\nForwarding to: %s\nStop it with stop_tunnel {\"id\":\"%s\"}.", id, public, cl.localAddr, id), false
	}
	stopClient(cl)
	return "timed out connecting to " + m.server, true
}

func (m *mcpServer) serverStatus() (string, bool) {
	host, _, err := net.SplitHostPort(m.server)
	if err != nil {
		host = m.server
	}
	site := strings.TrimPrefix(host, "tunnel.")
	hc := &http.Client{Timeout: 6 * time.Second}
	resp, err := hc.Get("https://" + site + "/api/public/stats")
	if err != nil {
		return fmt.Sprintf("cannot reach %s: %v", site, err), true
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return string(b), resp.StatusCode != http.StatusOK
}

func (m *mcpServer) stopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, t := range m.tunnels {
		stopClient(t.cl)
		delete(m.tunnels, id)
	}
}

// publicURL returns the address visitors use, or "" before registration.
func (c *client) publicURL() string {
	if c.protocol == "http" {
		if c.subdomain == "" {
			return ""
		}
		d := c.baseDomain
		if d == "" {
			d = defaultSiteDomain
		}
		return fmt.Sprintf("https://%s.%s", c.subdomain, d)
	}
	if c.remotePort <= 0 {
		return ""
	}
	return c.publicHost
}

func stopClient(c *client) {
	atomic.StoreUint32(&c.exitFlag, 1)
	c.closeControl()
}
