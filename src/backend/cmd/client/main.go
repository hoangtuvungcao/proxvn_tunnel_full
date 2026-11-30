package main

import (
	"bufio"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"

	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/term"

	"proxvn/backend/internal/tunnel"
)

const (
	defaultServerAddr  = "tunnel.proxvn.io.vn:8882"
	defaultSiteDomain  = "proxvn.io.vn"
	defaultLocalHost   = "localhost"
	defaultLocalPort   = 80
	heartbeatInterval  = 5 * time.Second // Faster detection
	backendIdleTimeout = 5 * time.Second
	backendIdleRetries = 3
	udpControlInterval = 2 * time.Second
	udpControlTimeout  = 6 * time.Second
)

const debugUDP = false

const (
	udpMsgHandshake byte = 1
	udpMsgData      byte = 2
	udpMsgClose     byte = 3
	udpMsgPing      byte = 4
	udpMsgPong      byte = 5
)

type client struct {
	serverAddr         string
	localAddr          string
	key                string
	clientID           string
	remotePort         int
	publicHost         string
	protocol           string
	subdomain          string // Subdomain assigned by server for HTTP mode
	baseDomain         string // Base domain assigned by server for HTTP mode
	certFingerprint    string // Optional: Server certificate fingerprint for pinning
	insecureSkipVerify bool   // Skip TLS certificate verification
	uiEnabled          bool
	generation         int64
	state              *tunnel.StateMachine
	ctrlQueue          *tunnel.ControlMessageQueue
	rttMu              sync.Mutex
	rtt                time.Duration

	// Control connection
	control        net.Conn
	enc            *jsonWriter
	dec            *jsonReader
	closeOnce      sync.Once
	done           chan struct{}
	trafficQuit    chan struct{}
	statusCh       chan trafficStats
	bytesUp        uint64
	bytesDown      uint64
	pingCh         chan time.Duration
	pingSent       int64
	pingMs         int64
	exitFlag       uint32
	activeSessions int64
	totalSessions  uint64

	udpMu       sync.Mutex
	udpSessions map[string]*udpClientSession
	udpConn     *net.UDPConn
	udpReady    bool

	udpCtrlMu        sync.Mutex
	udpPingTicker    *time.Ticker
	udpPingStop      chan struct{}
	udpLastPing      time.Time
	udpLastPong      time.Time
	udpControlWarned bool
	udpCtrlStatus    string

	dataMu           sync.Mutex
	lastServerData   time.Time
	lastBackendData  time.Time
	totalUDPSessions uint64
	udpSecret        []byte // Key for UDP encryption

	token   string // account API key
	account string // username returned by server

	tlsCacheOnce sync.Once
	tlsCache     tls.ClientSessionCache
	lastError    string
	restored     bool // key restored from a previous run
}

type trafficStats struct {
	upRate    string
	downRate  string
	totalUp   string
	totalDown string
}

type udpClientSession struct {
	id         string
	conn       *net.UDPConn
	remoteAddr string
	closeOnce  sync.Once
	closed     chan struct{}
	timer      *time.Timer
	idleCount  int
}

func (s *udpClientSession) Close() {
	s.closeOnce.Do(func() {
		close(s.closed)
		if s.timer != nil {
			s.timer.Stop()
		}
		if s.conn != nil {
			s.conn.Close()
		}
	})
}

type jsonWriter struct {
	enc  *json.Encoder
	mu   sync.Mutex
	conn net.Conn // optional: enables write deadlines
}

type jsonReader struct {
	dec *json.Decoder
	mu  sync.Mutex
}

// Encode writes one control message. A write deadline guarantees that a
// stalled peer (full TCP window, dead link) can never block other senders
// forever — essential for long-running processes.
func (w *jsonWriter) Encode(msg tunnel.Message) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.conn != nil {
		_ = w.conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
		defer func() { _ = w.conn.SetWriteDeadline(time.Time{}) }()
	}
	return w.enc.Encode(msg)
}

func (r *jsonReader) Decode(msg *tunnel.Message) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.dec.Decode(msg)
}

func main() {
	// Custom usage message with examples
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, T(`ProxVN %[1]s — expose local services to the Internet

Usage:
  proxvn                            Interactive setup (great for first-time users)
  proxvn http <port>                Web/API   → https://<id>.%[2]s
  proxvn tcp  <port>                SSH, RDP, databases → host:port
  proxvn udp  <port>                Game servers (Minecraft, Palworld...)
  proxvn share <folder>             Share a folder via browser / WebDAV
  proxvn login <api-key>            Link tunnels to your account (reserved names)
  proxvn logout                     Remove the saved API key
  proxvn lang <en|vi>               Change the CLI language
  proxvn mcp                        Run the MCP server for AI agents
  proxvn version                    Show version

Examples:
  proxvn http 3000
  proxvn http 3000 --subdomain myshop
  proxvn tcp 22
  proxvn share ./docs --permissions r

Advanced options:
`, `ProxVN %[1]s — đưa dịch vụ trên máy bạn ra Internet

Cách dùng:
  proxvn                            Hỏi từng bước (dành cho người mới)
  proxvn http <port>                Web/API  → https://<id>.%[2]s
  proxvn tcp  <port>                SSH, RDP, database → host:port
  proxvn udp  <port>                Game server (Minecraft, Palworld...)
  proxvn share <thư-mục>            Chia sẻ thư mục qua trình duyệt / WebDAV
  proxvn login <api-key>            Đăng nhập tài khoản (giữ tên miền cố định)
  proxvn logout                     Đăng xuất
  proxvn lang <en|vi>               Đổi ngôn ngữ CLI
  proxvn mcp                        Chạy MCP server cho AI agent
  proxvn version                    Xem phiên bản

Ví dụ:
  proxvn http 3000
  proxvn http 3000 --subdomain myshop
  proxvn tcp 22
  proxvn share ./tai-lieu --permissions r

Tùy chọn nâng cao:
`), tunnel.Version, defaultSiteDomain)
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, T(`
Config file: ~/.proxvn/config.json (or proxvn.json next to the binary).
Docs: https://%s/docs/
`, `
Cấu hình lưu tại ~/.proxvn/config.json (hoặc proxvn.json cạnh file chạy).
Tài liệu: https://%s/vi/docs/
`), defaultSiteDomain)
	}

	// Friendly front-ends: subcommands, interactive wizard, MCP server.
	args := os.Args[1:]
	uiLang = detectLang(args, loadClientConfigQuiet().Lang)
	if len(args) > 0 {
		switch strings.ToLower(args[0]) {
		case "mcp":
			runMCPServer(args[1:])
			return
		case "login":
			runLogin(args[1:])
			return
		case "logout":
			runLogout()
			return
		case "lang":
			runSetLang(args[1:])
			return
		case "version", "--version", "-v":
			fmt.Printf("proxvn %s\n", tunnel.Version)
			return
		}
	}
	if len(args) == 0 && term.IsTerminal(int(os.Stdin.Fd())) && !hasConfigFile(preParseConfigFlag(args)) {
		args = runWizard()
	}
	args = expandSubcommand(args)
	os.Args = append([]string{os.Args[0]}, args...)

	cfgFile := loadClientConfig(preParseConfigFlag(os.Args[1:]))

	_ = flag.String("lang", uiLang, "UI language: en | vi")
	_ = flag.String("config", "", T("Path to a JSON config file", "Đường dẫn file cấu hình JSON"))
	serverAddr := flag.String("server", cfgFile.Server, T("Tunnel server address (host:port)", "Địa chỉ tunnel server (host:port)"))
	hostFlag := flag.String("host", cfgFile.Host, T("Local host to forward to", "Host nội bộ cần chuyển tiếp"))
	portFlag := flag.Int("port", cfgFile.Port, T("Local port (or pass it as the last argument)", "Port nội bộ (hoặc truyền ở cuối lệnh)"))
	id := flag.String("id", "", T("Display name for this tunnel", "Tên hiển thị của tunnel"))
	tokenFlag := flag.String("token", firstNonEmpty(os.Getenv("PROXVN_TOKEN"), cfgFile.Token), T("Account API key (usually set via: proxvn login)", "API key tài khoản (thường dùng: proxvn login)"))
	subdomainFlag := flag.String("subdomain", cfgFile.Subdomain, T("Preferred HTTP subdomain (e.g. myapp)", "Tên miền con mong muốn cho HTTP (vd: myapp)"))
	proto := flag.String("proto", cfgFile.Proto, T("Protocol: http, tcp or udp", "Giao thức: http, tcp hoặc udp"))
	UI := flag.Bool("ui", cfgFile.UI, T("Interactive terminal UI (--ui=false for logs only)", "Giao diện terminal (--ui=false để chỉ in log)"))
	certPin := flag.String("cert-pin", cfgFile.CertPin, T("Pin the server certificate (SHA-256 hex)", "Ghim chứng chỉ server (SHA-256 hex)"))
	insecure := flag.Bool("insecure", cfgFile.Insecure, T("Skip TLS verification (testing only)", "Bỏ qua xác thực TLS (chỉ để test)"))

	// File sharing flags
	fileFlag := flag.String("file", "", "Đường dẫn file/folder cần chia sẻ (vd: /home/user/docs, C:\\\\Users\\\\Admin\\\\Documents)")
	userFlag := flag.String("user", "proxvn", "Username để truy cập file share (mặc định: proxvn)")
	passFlag := flag.String("pass", "", T("Password for folder sharing (empty = random)", "Mật khẩu chia sẻ thư mục (trống = tự tạo)"))
	permsFlag := flag.String("permissions", "rw", "Quyền hạn: r (chỉ đọc), rw (đọc-ghi), rwx (đầy đủ)")

	flag.Parse()

	// Allow flags to appear AFTER positional args too (Go's flag package stops
	// at the first non-flag). e.g. `proxvn --proto http 3000 --ui=false` and
	// `proxvn 3000 --proto http` both work. Collect all positionals while
	// re-parsing flags found between them.
	var positionals []string
	rest := flag.Args()
	for len(rest) > 0 {
		positionals = append(positionals, rest[0])
		if err := flag.CommandLine.Parse(rest[1:]); err != nil {
			break
		}
		rest = flag.Args()
	}

	log.SetOutput(os.Stderr)
	log.SetFlags(log.LstdFlags)

	// Check if file sharing mode
	if *fileFlag != "" {
		if *passFlag == "" {
			*passFlag = randomPassword()
			fmt.Printf(T("Generated password: %s\n", "Mật khẩu được tạo tự động: %s\n"), *passFlag)
		}
		// Trim spaces to prevent auth errors
		username := strings.TrimSpace(*userFlag)
		password := strings.TrimSpace(*passFlag)
		perms := strings.TrimSpace(*permsFlag)

		opts := &client{
			serverAddr:         *serverAddr,
			insecureSkipVerify: *insecure,
			certFingerprint:    strings.ToLower(strings.TrimSpace(*certPin)),
			token:              strings.TrimSpace(*tokenFlag),
			subdomain:          strings.ToLower(strings.TrimSpace(*subdomainFlag)),
		}
		if err := runFileShareMode(*fileFlag, username, password, perms, opts); err != nil {
			log.Fatalf("file sharing error: %v", err)
		}
		return
	}

	clientID := strings.TrimSpace(*id)
	if clientID == "" {
		host, _ := os.Hostname()
		clientID = fmt.Sprintf("client-%s", host)
	}

	localHost := strings.TrimSpace(*hostFlag)
	if localHost == "" {
		localHost = defaultLocalHost
	}
	localPort := *portFlag

	args = normalizedArgs(positionals)
	switch len(args) {
	case 0:
		// use flag defaults
	case 1:
		if p, err := strconv.Atoi(args[0]); err == nil && p > 0 && p <= 65535 {
			localPort = p
		} else {
			log.Fatalf(T("invalid port: %q", "port không hợp lệ: %q"), args[0])
		}
	default:
		if strings.TrimSpace(args[0]) != "" {
			localHost = args[0]
		}
		if p, err := strconv.Atoi(args[1]); err == nil && p > 0 && p <= 65535 {
			localPort = p
		} else {
			log.Fatalf(T("invalid port: %q", "port không hợp lệ: %q"), args[1])
		}
	}

	if localPort <= 0 || localPort > 65535 {
		log.Fatalf(T("invalid port: %d", "port không hợp lệ: %d"), localPort)
	}

	protocol := strings.ToLower(strings.TrimSpace(*proto))
	if protocol != "udp" && protocol != "http" {
		protocol = "tcp"
	}

	cl := &client{
		serverAddr:         *serverAddr,
		localAddr:          net.JoinHostPort(localHost, strconv.Itoa(localPort)),
		clientID:           clientID,
		protocol:           protocol,
		certFingerprint:    strings.ToLower(strings.TrimSpace(*certPin)),
		insecureSkipVerify: *insecure,
		subdomain:          strings.ToLower(strings.TrimSpace(*subdomainFlag)),
		token:              strings.TrimSpace(*tokenFlag),
		uiEnabled:          *UI && term.IsTerminal(int(os.Stdout.Fd())),
		state:              tunnel.NewStateMachine(),
		ctrlQueue:          tunnel.NewControlMessageQueue(),
	}

	cl.restoreSession()
	if err := cl.run(); err != nil {
		log.Fatalf("[client] error: %v", err)
	}
}

func (c *client) run() error {
	backoff := 2 * time.Second
	maxBackoff := 30 * time.Second

	for {
		if atomic.LoadUint32(&c.exitFlag) == 1 {
			return nil
		}
		_ = c.state.TransitionTo(tunnel.StateConnecting)
		if err := c.connectControl(); err != nil {
			log.Printf("[client] control connection failed: %v", err)
			if errors.Is(err, errCertChanged) || strings.Contains(err.Error(), "certificate changed") || strings.Contains(err.Error(), "chứng chỉ server đã thay đổi") {
				return err // never retry against an impostor
			}

			// Calculate backoff with jitter
			jitter := time.Duration(time.Now().UnixNano() % int64(500*time.Millisecond))
			sleepTime := backoff + jitter
			log.Printf("[client] retrying in %v", sleepTime)

			_ = c.state.TransitionTo(tunnel.StateReconnecting)
			time.Sleep(sleepTime)

			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
			continue
		}

		// Reset backoff on success
		backoff = 2 * time.Second

		if err := c.receiveLoop(); err != nil {
			log.Printf("[client] control channel error: %v", err)
		}
		c.closeControl()
		if atomic.LoadUint32(&c.exitFlag) == 1 {
			return nil
		}

		_ = c.state.TransitionTo(tunnel.StateReconnecting)
		jitter := time.Duration(time.Now().UnixNano() % int64(500*time.Millisecond))
		time.Sleep(backoff + jitter)
	}
}

func (c *client) connectControl() error {
	// Connect with TLS (certificate verification skipped by default)
	tlsConfig := c.buildTLSConfig()
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 20 * time.Second}, "tcp", c.serverAddr, tlsConfig)
	if err != nil {
		return err
	}

	c.closeOnce = sync.Once{}
	c.done = make(chan struct{})
	c.trafficQuit = make(chan struct{})
	c.statusCh = make(chan trafficStats, 1)
	c.pingCh = make(chan time.Duration, 1)
	c.control = conn
	c.enc = &jsonWriter{enc: tunnel.NewEncoder(conn), conn: conn}
	c.dec = &jsonReader{dec: tunnel.NewDecoder(bufio.NewReader(conn))}
	c.stopUDPPing()
	c.setUDPCtrlStatus("offline")
	atomic.StoreUint64(&c.bytesUp, 0)
	atomic.StoreUint64(&c.bytesDown, 0)
	atomic.StoreInt64(&c.pingSent, 0)
	atomic.StoreInt64(&c.pingMs, -1)
	select {
	case c.pingCh <- time.Duration(-1):
	default:
	}
	success := false
	defer func() {
		if !success {
			if c.control != nil {
				c.control.Close()
				c.control = nil
			}
			if c.trafficQuit != nil {
				close(c.trafficQuit)
				c.trafficQuit = nil
			}
			c.enc = nil
			c.dec = nil
			c.udpMu.Lock()
			if c.udpConn != nil {
				c.udpConn.Close()
				c.udpConn = nil
			}
			c.udpMu.Unlock()
			c.stopUDPPing()
		}
	}()

	c.generation++
	_ = c.state.TransitionTo(tunnel.StateConnecting)
	_ = c.state.TransitionTo(tunnel.StateTLSHandshake)
	_ = c.state.TransitionTo(tunnel.StateAuthenticating)
	_ = c.state.TransitionTo(tunnel.StateRegistering)

	register := tunnel.Message{
		Type:       "register",
		Key:        c.key,
		ClientID:   c.clientID,
		Target:     c.localAddr,
		Protocol:   c.protocol,
		Generation: c.generation,
		Subdomain:  c.subdomain,
		Version:    tunnel.Version,
		Token:      c.token,
	}

	// If reconnecting and we had a port before, request the same port
	if c.remotePort > 0 {
		register.RequestedPort = c.remotePort
	}

	if err := c.enc.Encode(register); err != nil {
		return err
	}

	resp := tunnel.Message{}
	if err := c.dec.Decode(&resp); err != nil {
		return err
	}
	if resp.Type != "registered" {
		_ = c.state.TransitionTo(tunnel.StateClosed)
		if resp.Error != "" {
			c.lastError = resp.Error
			return fmt.Errorf(T("server rejected the tunnel: %s", "server từ chối: %s"), resp.Error)
		}
		return fmt.Errorf("đăng ký thất bại: %+v", resp)
	}
	c.lastError = ""
	c.account = resp.Account
	defer c.saveSession()
	_ = c.state.TransitionTo(tunnel.StateActive)
	go c.replayQueuedMessages()
	if strings.TrimSpace(resp.Key) != "" {
		c.key = strings.TrimSpace(resp.Key)
	}
	c.remotePort = resp.RemotePort
	if strings.TrimSpace(resp.Protocol) != "" {
		c.protocol = strings.ToLower(strings.TrimSpace(resp.Protocol))
	}

	// For HTTP mode, server assigns a subdomain
	if c.protocol == "http" && resp.Subdomain != "" {
		if c.subdomain != "" && c.subdomain != resp.Subdomain && c.generation <= 1 && !c.restored {
			log.Printf(T("[client] Warning: subdomain %q is unavailable (taken, reserved or shorter than 3 chars) — using %q", "[client] Cảnh báo: tên miền con %q không khả dụng (đã có người dùng, bị giữ hoặc < 3 ký tự) — dùng %q"), c.subdomain, resp.Subdomain)
		}
		c.subdomain = resp.Subdomain
	}

	// Handle UDP Encryption Key
	if resp.UDPSecret != "" {
		secret, err := base64.StdEncoding.DecodeString(resp.UDPSecret)
		if err == nil && len(secret) == 32 {
			c.udpSecret = secret
		}
	}
	// Also store base domain if provided
	if resp.BaseDomain != "" {
		c.baseDomain = resp.BaseDomain
	}

	hostPart := c.serverAddr
	if host, _, err := net.SplitHostPort(c.serverAddr); err == nil {
		hostPart = host
	}
	c.publicHost = net.JoinHostPort(hostPart, strconv.Itoa(c.remotePort))
	c.setUDPCtrlStatus("n/a")

	if !c.uiEnabled {
		acct := ""
		if c.account != "" {
			acct = T(" (account: ", " (tài khoản: ") + c.account + ")"
		}
		log.Printf(T("[client] %s tunnel online%s: %s -> %s", "[client] Tunnel %s đang hoạt động%s: %s -> %s"), strings.ToUpper(c.protocol), acct, c.publicURL(), c.localAddr)
	}

	if c.protocol == "udp" {
		c.setUDPCtrlStatus("offline")
		if err := c.setupUDPChannel(); err != nil {
			log.Printf("[client] UDP control setup failed: %v", err)
		} else if debugUDP {
			log.Printf("[client] UDP control waiting for handshake with %s", c.serverAddr)
		}
	}
	go c.heartbeatLoop()
	go c.trafficLoop()
	go c.displayLoop()
	success = true
	return nil
}

func (c *client) receiveLoop() error {
	for {
		msg := tunnel.Message{}
		if err := c.dec.Decode(&msg); err != nil {
			if isEOF(err) {
				return io.EOF
			}
			return err
		}

		switch msg.Type {
		case "proxy":
			go c.handleProxy(msg.ID)
		case "udp_open":
			c.handleUDPOpen(msg)
		case "udp_close":
			c.handleUDPClose(msg.ID)
		case "ping":
			_ = c.enc.Encode(tunnel.Message{Type: "pong"})
		case "pong":
			c.recordPingReply()
		case "http_request":
			// Handle HTTP request
			go c.handleHTTPRequest(msg)
		case "error":
			log.Printf("[client] server error: %s", msg.Error)
		default:
			log.Printf("[client] unsupported message: %+v", msg)
		}
	}
}

func (c *client) heartbeatLoop() {
	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			start := time.Now()
			if c.enc == nil {
				return
			}
			if err := c.enc.Encode(tunnel.Message{Type: "ping"}); err != nil {
				return
			}
			atomic.StoreInt64(&c.pingSent, start.UnixNano())

			c.rttMu.Lock()
			currentRTT := c.rtt
			c.rttMu.Unlock()

			pongTimeout := 3 * currentRTT
			if pongTimeout < 3*time.Second {
				pongTimeout = 3 * time.Second
			}
			if pongTimeout > 10*time.Second {
				pongTimeout = 10 * time.Second
			}

			// Spawn check routine
			go func(sentTime int64, timeout time.Duration) {
				time.Sleep(timeout)
				sent := atomic.LoadInt64(&c.pingSent)
				if sent == sentTime && sent > 0 {
					log.Printf("[client] ping timeout after %v (RTT=%v), reconnecting", timeout, currentRTT)
					c.closeControl()
				}
			}(start.UnixNano(), pongTimeout)
		case <-c.done:
			return
		}
	}
}

func (c *client) trafficLoop() {
	const interval = 1 * time.Second
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	var lastUp, lastDown uint64
	firstStats := trafficStats{
		upRate:    formatRate(0, interval),
		downRate:  formatRate(0, interval),
		totalUp:   formatBytes(0),
		totalDown: formatBytes(0),
	}
	select {
	case c.statusCh <- firstStats:
	default:
	}
	for {
		select {
		case <-ticker.C:
			up := atomic.LoadUint64(&c.bytesUp)
			down := atomic.LoadUint64(&c.bytesDown)
			upDelta := up - lastUp
			downDelta := down - lastDown
			lastUp = up
			lastDown = down
			stats := trafficStats{
				upRate:    formatRate(upDelta, interval),
				downRate:  formatRate(downDelta, interval),
				totalUp:   formatBytes(up),
				totalDown: formatBytes(down),
			}
			select {
			case c.statusCh <- stats:
			default:
				select {
				case <-c.statusCh:
				default:
				}
				c.statusCh <- stats
			}
		case <-c.trafficQuit:
			return
		case <-c.done:
			return
		}
	}
}

func (c *client) displayLoop() {
	if !c.uiEnabled {
		return
	}

	if c.uiEnabled {
		fmt.Print("\033[2J\033[H\033[?25l")
		defer fmt.Print("\033[?25h\033[2J\033[H")
	}

	traffic := trafficStats{
		upRate:    formatRate(0, time.Second),
		downRate:  formatRate(0, time.Second),
		totalUp:   formatBytes(0),
		totalDown: formatBytes(0),
	}
	ping := time.Duration(-1)
	hasTraffic := false

	render := func() {
		if !hasTraffic {
			return
		}
		c.renderFrame(traffic, ping)
	}

	// One ticker for the whole loop (creating one per iteration leaked
	// timers for the lifetime of the process).
	redrawTicker := time.NewTicker(1 * time.Second)
	defer redrawTicker.Stop()
	for {

		select {
		case <-redrawTicker.C:
			render()
		case stats, ok := <-c.statusCh:
			if !ok {
				return
			}
			traffic = stats
			hasTraffic = true
			render()
		case duration, ok := <-c.pingCh:
			if !ok {
				ping = time.Duration(-1)
				continue
			}
			ping = duration
			render()
		case <-c.done:
			return
		case <-c.trafficQuit:
			return
		}
	}
}

func (c *client) handleProxy(id string) {
	if c.protocol == "udp" {
		log.Printf("[client] ignoring TCP proxy request in UDP mode")
		return
	}
	if strings.TrimSpace(id) == "" {
		return
	}

	localConn, err := net.DialTimeout("tcp", c.localAddr, 10*time.Second)
	if err != nil {
		log.Printf("[client] cannot reach local service %s: %v", c.localAddr, err)
		c.reportProxyError(id, err)
		return
	}

	atomic.AddInt64(&c.activeSessions, 1)
	atomic.AddUint64(&c.totalSessions, 1)

	// Connect to server with TLS
	tlsConfig := c.buildTLSConfig()
	srvConn, err := tls.DialWithDialer(&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}, "tcp", c.serverAddr, tlsConfig)
	if err != nil {
		log.Printf("[client] cannot open data stream to server: %v", err)
		localConn.Close()
		c.reportProxyError(id, err)
		return
	}

	enc := tunnel.NewEncoder(srvConn)
	if err := enc.Encode(tunnel.Message{
		Type:     "proxy",
		Key:      c.key,
		ClientID: c.clientID,
		ID:       id,
	}); err != nil {
		log.Printf("[client] proxy handshake failed: %v", err)
		localConn.Close()
		srvConn.Close()
		return
	}

	go func() {
		defer atomic.AddInt64(&c.activeSessions, -1)
		proxyCopyCount(srvConn, localConn, &c.bytesUp)
	}()
	go proxyCopyCount(localConn, srvConn, &c.bytesDown)
}

func (c *client) handleUDPOpen(msg tunnel.Message) {
	if debugUDP {
		log.Printf("[client] handleUDPOpen called id=%s proto=%q", msg.ID, msg.Protocol)
	}
	if c.protocol != "udp" {
		return
	}
	if strings.TrimSpace(msg.ID) == "" {
		return
	}
	if msg.Protocol != "" && strings.ToLower(msg.Protocol) != "udp" {
		return
	}
	backend, err := c.resolveBackendUDP()
	if err != nil {
		log.Printf("[client] cannot resolve local UDP service: %v", err)
		c.sendUDPClose(msg.ID)
		return
	}
	conn, err := net.DialUDP("udp", nil, backend)
	if err != nil {
		log.Printf("[client] cannot reach local UDP service %s: %v", backend, err)
		c.sendUDPClose(msg.ID)
		return
	}
	sess := &udpClientSession{
		id:         msg.ID,
		conn:       conn,
		remoteAddr: strings.TrimSpace(msg.RemoteAddr),
		closed:     make(chan struct{}),
	}
	c.udpMu.Lock()
	if c.udpSessions == nil {
		c.udpSessions = make(map[string]*udpClientSession)
	}
	if old, ok := c.udpSessions[msg.ID]; ok {
		delete(c.udpSessions, msg.ID)
		old.Close()
	}
	c.udpSessions[msg.ID] = sess
	atomic.AddUint64(&c.totalUDPSessions, 1)
	c.udpMu.Unlock()
	go c.readFromUDPLocal(sess)
}

func (c *client) handleUDPClose(id string) {
	if strings.TrimSpace(id) == "" {
		return
	}
	c.removeUDPSession(id, false)
}

func (c *client) setupUDPChannel() error {
	addr, err := net.ResolveUDPAddr("udp", c.serverAddr)
	if err != nil {
		return err
	}
	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		return err
	}
	_ = conn.SetReadBuffer(4 * 1024 * 1024)
	_ = conn.SetWriteBuffer(4 * 1024 * 1024)
	c.udpMu.Lock()
	if c.udpConn != nil {
		c.udpConn.Close()
	}
	c.udpConn = conn
	c.udpReady = false
	c.udpMu.Unlock()
	c.stopUDPPing()
	c.setUDPCtrlStatus("handshake")
	go c.readUDPControl(conn)
	for i := 0; i < 3; i++ {
		if err := c.sendUDPHandshake(); err != nil {
			log.Printf("[client] UDP handshake burst #%d failed: %v", i+1, err)
		} else if debugUDP {
			log.Printf("[client] UDP handshake burst #%d to %s", i+1, addr)
		}
		if i < 2 {
			time.Sleep(50 * time.Millisecond)
		}
	}
	go c.udpHandshakeRetry()
	return nil
}

func (c *client) readUDPControl(conn *net.UDPConn) {
	defer c.stopUDPPing()
	buf := make([]byte, 65535)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			if !errors.Is(err, net.ErrClosed) {
				log.Printf("[client] UDP control read error: %v", err)
			}
			return
		}
		if n == 0 {
			continue
		}
		packet := make([]byte, n)
		copy(packet, buf[:n])
		c.handleUDPControlPacket(packet)
	}
}

func (c *client) handleUDPControlPacket(packet []byte) {
	if len(packet) < 3 {
		return
	}
	msgType := packet[0]
	key, idx, ok := decodeUDPField(packet, 1)
	if !ok || key == "" || key != c.key {
		return
	}
	switch msgType {
	case udpMsgData:
		id, next, ok := decodeUDPField(packet, idx)
		if !ok || id == "" {
			return
		}
		payload := make([]byte, len(packet)-next)
		copy(payload, packet[next:])
		c.handleUDPDataPacket(id, payload)
	case udpMsgClose:
		id, _, ok := decodeUDPField(packet, idx)
		if !ok || id == "" {
			return
		}
		c.handleUDPClose(id)
	case udpMsgHandshake:
		c.udpMu.Lock()
		if !c.udpReady && debugUDP {
			log.Printf("[client] UDP control handshake OK with %s", c.serverAddr)
		}
		c.udpReady = true
		c.udpMu.Unlock()
		c.startUDPPing()
	case udpMsgPong:
		_, next, ok := decodeUDPField(packet, idx)
		if !ok {
			return
		}
		payload := make([]byte, len(packet)-next)
		copy(payload, packet[next:])
		c.handleUDPPong(payload)
	case udpMsgPing:
		_, next, ok := decodeUDPField(packet, idx)
		if !ok {
			return
		}
		payload := make([]byte, len(packet)-next)
		copy(payload, packet[next:])
		c.sendUDPPong(payload)
	default:
	}
}

func (c *client) handleUDPDataPacket(id string, payload []byte) {
	if debugUDP {
		log.Printf("[client] handleUDPDataPacket id=%s len=%d", id, len(payload))
	}
	if len(payload) == 0 {
		return
	}

	// Decrypt if secret is available
	if c.udpSecret != nil {
		decrypted, err := tunnel.DecryptUDP(c.udpSecret, payload)
		if err != nil {
			if debugUDP {
				log.Printf("[client] UDP decrypt failed: %v", err)
			}
			return
		}
		payload = decrypted
	}

	sess := c.getUDPSession(id)
	if sess == nil {
		return
	}
	c.markServerData()
	if _, err := sess.conn.Write(payload); err != nil {
		log.Printf("[client] UDP write to local service failed: %v", err)
		c.removeUDPSession(id, true)
		return
	}
	c.startBackendWait(id)
	if debugUDP {
		log.Printf("[client] received %d UDP bytes for session %s", len(payload), id)
	}
	atomic.AddUint64(&c.bytesDown, uint64(len(payload)))
}

func (c *client) readFromUDPLocal(sess *udpClientSession) {
	buf := make([]byte, 65535)
	for {
		n, err := sess.conn.Read(buf)
		if err != nil {
			if !errors.Is(err, net.ErrClosed) {
				log.Printf("[client] UDP local read error: %v", err)
			}
			break
		}
		if n == 0 {
			continue
		}
		payload := make([]byte, n)
		copy(payload, buf[:n])
		c.cancelBackendWait(sess.id)
		c.markBackendData()
		c.sendUDPData(sess.id, payload)
	}
	c.removeUDPSession(sess.id, true)
}

func (c *client) resolveBackendUDP() (*net.UDPAddr, error) {
	return net.ResolveUDPAddr("udp", c.localAddr)
}

func (c *client) getUDPSession(id string) *udpClientSession {
	c.udpMu.Lock()
	defer c.udpMu.Unlock()
	if c.udpSessions == nil {
		return nil
	}
	return c.udpSessions[id]
}

func (c *client) handleBackendTimeout(id string) {
	sess := c.getUDPSession(id)
	remote := ""
	if sess != nil {
		remote = sess.remoteAddr
	}
	if sess != nil {
		sess.idleCount++
		if sess.idleCount < backendIdleRetries {
			if debugUDP {
				log.Printf("[client] local service for session %s (remote %s) not responding (%d/%d)", id, remote, sess.idleCount, backendIdleRetries)
			}
			// restart timer
			c.startBackendWait(id)
			return
		}
	}
	log.Printf("[client] local service not responding for session %s (remote %s), closing", id, remote)
	if c.enc != nil {
		_ = c.sendControlMessage(tunnel.Message{Type: "udp_idle", ID: id, Protocol: "udp"})
	}
	c.removeUDPSession(id, true)
}

func (c *client) removeUDPSession(id string, notify bool) {
	c.udpMu.Lock()
	sess := c.udpSessions[id]
	if sess != nil {
		delete(c.udpSessions, id)
	}
	c.udpMu.Unlock()
	if sess == nil {
		return
	}
	sess.Close()
	if notify {
		c.sendUDPClose(id)
	}
}

func (c *client) startBackendWait(id string) {
	c.udpMu.Lock()
	defer c.udpMu.Unlock()
	if sess, ok := c.udpSessions[id]; ok {
		if sess.timer != nil {
			sess.timer.Stop()
		}
		sess.idleCount = 0
		sess.timer = time.AfterFunc(backendIdleTimeout, func() {
			c.handleBackendTimeout(id)
		})
	}
}

func (c *client) cancelBackendWait(id string) {
	c.udpMu.Lock()
	defer c.udpMu.Unlock()
	if sess, ok := c.udpSessions[id]; ok && sess.timer != nil {
		sess.timer.Stop()
		sess.timer = nil
		sess.idleCount = 0
	}
}

func (c *client) markServerData() {
	c.dataMu.Lock()
	c.lastServerData = time.Now()
	c.dataMu.Unlock()
}

func (c *client) markBackendData() {
	c.dataMu.Lock()
	c.lastBackendData = time.Now()
	c.dataMu.Unlock()
}

func (c *client) getLastServerData() time.Time {
	c.dataMu.Lock()
	defer c.dataMu.Unlock()
	return c.lastServerData
}

func (c *client) getLastBackendData() time.Time {
	c.dataMu.Lock()
	defer c.dataMu.Unlock()
	return c.lastBackendData
}

func (c *client) closeAllUDPSessions() {
	c.udpMu.Lock()
	sessions := make([]*udpClientSession, 0, len(c.udpSessions))
	for _, sess := range c.udpSessions {
		if sess.timer != nil {
			sess.timer.Stop()
			sess.timer = nil
		}
		sessions = append(sessions, sess)
	}
	c.udpSessions = make(map[string]*udpClientSession)
	c.udpMu.Unlock()
	for _, sess := range sessions {
		sess.Close()
	}
}

func (c *client) sendUDPData(id string, payload []byte) {
	if len(payload) == 0 {
		return
	}

	// Encrypt if secret is available
	if c.udpSecret != nil {
		encrypted, err := tunnel.EncryptUDP(c.udpSecret, payload)
		if err != nil {
			log.Printf("[client] UDP encrypt failed: %v", err)
			return
		}
		payload = encrypted
	}

	if err := c.writeUDP(udpMsgData, id, payload); err != nil {
		log.Printf("[client] udp_data send failed: %v", err)
		return
	}
	atomic.AddUint64(&c.bytesUp, uint64(len(payload)))
}

func (c *client) sendUDPClose(id string) {
	if err := c.writeUDP(udpMsgClose, id, nil); err != nil {
		log.Printf("[client] udp_close send failed: %v", err)
	}
	if c.enc != nil {
		_ = c.sendControlMessage(tunnel.Message{Type: "udp_close", ID: id, Protocol: "udp"})
	}
}

func (c *client) sendUDPHandshake() error {
	return c.writeUDP(udpMsgHandshake, "", nil)
}

func (c *client) sendUDPPing(payload []byte) error {
	return c.writeUDP(udpMsgPing, "", payload)
}

func (c *client) sendUDPPong(payload []byte) {
	if err := c.writeUDP(udpMsgPong, "", payload); err != nil && debugUDP {
		log.Printf("[client] udp_pong send failed: %v", err)
	}
}

func (c *client) udpHandshakeRetry() {
	const (
		retryInterval    = 500 * time.Millisecond
		handshakeTimeout = 10 * time.Second
		maxRetries       = 20
	)

	ticker := time.NewTicker(retryInterval)
	defer ticker.Stop()
	timeout := time.NewTimer(handshakeTimeout)
	defer timeout.Stop()

	attempts := 0
	for {
		c.udpMu.Lock()
		ready := c.udpReady
		connPresent := c.udpConn != nil
		c.udpMu.Unlock()
		if ready || !connPresent {
			if attempts > 0 && ready {
				log.Printf("[client] UDP handshake OK after %d attempts (%d ms)", attempts+1, attempts*int(retryInterval/time.Millisecond))
			}
			return
		}
		select {
		case <-ticker.C:
			attempts++
			if attempts > maxRetries {
				log.Printf("[client] UDP handshake failed after %d attempts", maxRetries)
				c.udpMu.Lock()
				if c.udpConn != nil {
					c.udpConn.Close()
					c.udpConn = nil
				}
				c.udpMu.Unlock()
				c.setUDPCtrlStatus("offline")
				return
			}
			if err := c.sendUDPHandshake(); err != nil {
				if debugUDP {
					log.Printf("[client] handshake retry #%d failed: %v", attempts, err)
				}
			} else if debugUDP {
				log.Printf("[client] retry handshake #%d/%d", attempts, maxRetries)
			}
		case <-timeout.C:
			log.Printf("[client] UDP handshake timeout sau %v", handshakeTimeout)
			c.udpMu.Lock()
			if c.udpConn != nil {
				c.udpConn.Close()
				c.udpConn = nil
			}
			c.udpMu.Unlock()
			c.setUDPCtrlStatus("offline")
			return
		case <-c.done:
			return
		}
	}
}

func (c *client) writeUDP(msgType byte, id string, payload []byte) error {
	c.udpMu.Lock()
	conn := c.udpConn
	key := c.key
	ready := c.udpReady
	c.udpMu.Unlock()
	if conn == nil {
		return errors.New("udp chưa sẵn sàng")
	}
	if !ready && msgType != udpMsgHandshake && msgType != udpMsgPing {
		if debugUDP {
			log.Printf("[client] warning: sending UDP before handshake completed (msg=%d)", msgType)
		}
	}
	buf := buildUDPMessage(msgType, key, id, payload)
	_, err := conn.Write(buf)
	if debugUDP && err == nil && msgType != udpMsgHandshake && !ready {
		log.Printf("[client] warning: sending UDP before handshake was confirmed")
	}
	return err
}

func (c *client) startUDPPing() {
	c.udpCtrlMu.Lock()
	if c.udpPingTicker != nil {
		c.udpCtrlMu.Unlock()
		return
	}
	ticker := time.NewTicker(udpControlInterval)
	stopCh := make(chan struct{})
	c.udpPingTicker = ticker
	c.udpPingStop = stopCh
	c.udpLastPong = time.Now()
	c.udpControlWarned = false
	c.udpCtrlMu.Unlock()
	c.setUDPCtrlStatus("pinging")
	go c.udpPingLoop(ticker, stopCh)
}

func (c *client) stopUDPPing() {
	c.udpCtrlMu.Lock()
	if c.udpPingTicker != nil {
		c.udpPingTicker.Stop()
		c.udpPingTicker = nil
	}
	if c.udpPingStop != nil {
		close(c.udpPingStop)
		c.udpPingStop = nil
	}
	c.udpControlWarned = false
	c.udpCtrlMu.Unlock()
}

func (c *client) udpPingLoop(ticker *time.Ticker, stopCh chan struct{}) {
	for {
		select {
		case <-ticker.C:
			ts := time.Now()
			payload := make([]byte, 8)
			binary.BigEndian.PutUint64(payload, uint64(ts.UnixNano()))
			c.udpCtrlMu.Lock()
			c.udpLastPing = ts
			c.udpCtrlMu.Unlock()
			if err := c.sendUDPPing(payload); err != nil && debugUDP {
				log.Printf("[client] udp_ping send failed: %v", err)
			}
			c.checkUDPPingTimeout()
		case <-stopCh:
			return
		case <-c.done:
			return
		}
	}
}

func (c *client) checkUDPPingTimeout() {
	c.udpCtrlMu.Lock()
	last := c.udpLastPong
	warned := c.udpControlWarned
	if time.Since(last) > udpControlTimeout {
		if !warned {
			c.udpControlWarned = true
			c.udpCtrlMu.Unlock()
			c.setUDPCtrlStatus("timeout")
			log.Printf("[client] UDP control timeout (>%v)", udpControlTimeout)
			return
		}
		c.udpCtrlMu.Unlock()
		return
	}
	if warned {
		c.udpControlWarned = false
	}
	c.udpCtrlMu.Unlock()
}

func (c *client) handleUDPPong(payload []byte) {
	if len(payload) < 8 {
		if debugUDP {
			log.Printf("[client] udp_pong payload too short")
		}
		return
	}
	// #nosec G115
	sent := int64(binary.BigEndian.Uint64(payload))
	now := time.Now()
	rtt := time.Duration(now.UnixNano()-sent) * time.Nanosecond
	c.udpCtrlMu.Lock()
	c.udpLastPong = now
	c.udpControlWarned = false
	c.udpCtrlMu.Unlock()
	c.setUDPCtrlStatus(fmt.Sprintf("ok (%d ms)", rtt.Milliseconds()))
	if debugUDP {
		log.Printf("[client] udp_pong received, rtt %d ms", rtt.Milliseconds())
	}
}

func (c *client) setUDPCtrlStatus(status string) {
	c.udpCtrlMu.Lock()
	c.udpCtrlStatus = status
	c.udpCtrlMu.Unlock()
}

func (c *client) getUDPCtrlStatus() string {
	if strings.ToLower(c.protocol) != "udp" {
		return "n/a"
	}
	c.udpCtrlMu.Lock()
	status := c.udpCtrlStatus
	c.udpCtrlMu.Unlock()
	if status == "" {
		return "unknown"
	}
	return status
}

func (c *client) getSessionStats() (active int, total uint64) {
	activeTCP := atomic.LoadInt64(&c.activeSessions)
	totalTCP := atomic.LoadUint64(&c.totalSessions)

	c.udpMu.Lock()
	activeUDP := int64(len(c.udpSessions))
	c.udpMu.Unlock()
	totalUDP := atomic.LoadUint64(&c.totalUDPSessions)

	return int(activeTCP + activeUDP), totalTCP + totalUDP
}

func decodeUDPField(packet []byte, offset int) (string, int, bool) {
	if offset+2 > len(packet) {
		return "", offset, false
	}
	l := int(binary.BigEndian.Uint16(packet[offset : offset+2]))
	offset += 2
	if l < 0 || offset+l > len(packet) {
		return "", offset, false
	}
	return string(packet[offset : offset+l]), offset + l, true
}

func buildUDPMessage(msgType byte, key, id string, payload []byte) []byte {
	keyLen := len(key)
	idLen := len(id)
	total := 1 + 2 + keyLen
	if msgType != udpMsgHandshake {
		total += 2 + idLen
	}
	total += len(payload)
	buf := make([]byte, total)
	buf[0] = msgType
	// #nosec G115
	binary.BigEndian.PutUint16(buf[1:], uint16(keyLen))
	copy(buf[3:], key)
	offset := 3 + keyLen
	if msgType != udpMsgHandshake {
		// #nosec G115
		binary.BigEndian.PutUint16(buf[offset:], uint16(idLen))
		offset += 2
		copy(buf[offset:], id)
		offset += idLen
	}
	copy(buf[offset:], payload)
	return buf
}

func (c *client) reportProxyError(id string, err error) {
	if c.enc == nil {
		return
	}
	_ = c.sendControlMessage(tunnel.Message{
		Type:  "proxy_error",
		ID:    id,
		Error: err.Error(),
	})
}

func (c *client) closeControl() {
	c.closeOnce.Do(func() {
		close(c.done)
	})
	c.closeAllUDPSessions()
	c.stopUDPPing()
	c.setUDPCtrlStatus("offline")
	c.udpMu.Lock()
	if c.udpConn != nil {
		c.udpConn.Close()
		c.udpConn = nil
	}
	c.udpReady = false
	c.udpMu.Unlock()
	if c.control != nil {
		c.control.Close()
	}
	c.control = nil
	c.enc = nil
	c.dec = nil
	if c.trafficQuit != nil {
		close(c.trafficQuit)
		c.trafficQuit = nil
	}
	if c.statusCh != nil {
		close(c.statusCh)
		c.statusCh = nil
	}
	if c.pingCh != nil {
		close(c.pingCh)
		c.pingCh = nil
	}
}

func normalizedArgs(input []string) []string {
	filtered := make([]string, 0, len(input))
	for _, arg := range input {
		if arg == "" {
			continue
		}
		if arg == os.Args[0] || strings.HasSuffix(arg, "/"+filepath.Base(os.Args[0])) {
			continue
		}
		if strings.Contains(arg, "/") {
			// likely a path accidentally forwarded via shell wrapper
			continue
		}
		filtered = append(filtered, arg)
	}
	return filtered
}

func formatRate(delta uint64, interval time.Duration) string {
	if interval <= 0 {
		return formatBytes(delta)
	}
	perSecond := float64(delta) / interval.Seconds()
	return formatBytesFloat(perSecond)
}

func formatSince(t time.Time) string {
	if t.IsZero() {
		return "N/A"
	}
	d := time.Since(t)
	if d < time.Millisecond {
		return "just now"
	}
	if d < time.Second {
		return fmt.Sprintf("%d ms ago", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1f s ago", d.Seconds())
	}
	if d < time.Hour {
		return fmt.Sprintf("%.1f m ago", d.Minutes())
	}
	return fmt.Sprintf("%.1f h ago", d.Hours())
}

func formatBytes(n uint64) string {
	return formatBytesFloat(float64(n))
}

func formatBytesFloat(value float64) string {
	units := []string{"B", "KB", "MB", "GB", "TB", "PB"}
	if value < 0 {
		value = 0
	}
	unit := 0
	for unit < len(units)-1 && value >= 1024 {
		value /= 1024
		unit++
	}
	switch {
	case value >= 100:
		return fmt.Sprintf("%.0f %s", value, units[unit])
	case value >= 10:
		return fmt.Sprintf("%.1f %s", value, units[unit])
	default:
		return fmt.Sprintf("%.2f %s", value, units[unit])
	}
}

type byteCounter struct {
	counter *uint64
}

func (b *byteCounter) Write(p []byte) (int, error) {
	if len(p) > 0 && b.counter != nil {
		atomic.AddUint64(b.counter, uint64(len(p)))
	}
	return len(p), nil
}

func proxyCopyCount(dst, src net.Conn, counter *uint64) {
	defer dst.Close()
	defer src.Close()
	reader := io.TeeReader(src, &byteCounter{counter: counter})
	_, _ = io.Copy(dst, reader)
}

func (c *client) recordPingReply() {
	sent := atomic.SwapInt64(&c.pingSent, 0)
	if sent <= 0 {
		return
	}
	ms := time.Since(time.Unix(0, sent))
	c.rttMu.Lock()
	c.rtt = ms
	c.rttMu.Unlock()
	atomic.StoreInt64(&c.pingMs, ms.Milliseconds())
	if c.pingCh == nil {
		return
	}
	select {
	case c.pingCh <- ms:
	default:
		select {
		case <-c.pingCh:
		default:
		}
		select {
		case c.pingCh <- ms:
		default:
		}
	}
}

func nonEmpty(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func formatPingDisplay(d time.Duration) (string, string) {
	if d < 0 {
		return "N/A", "[----]"
	}
	ms := d.Milliseconds()
	var bars string
	switch {
	case ms <= 50:
		bars = "[||||]"
	case ms <= 120:
		bars = "[||| ]"
	case ms <= 250:
		bars = "[||  ]"
	case ms <= 500:
		bars = "[|   ]"
	default:
		bars = "[    ]"
	}
	return fmt.Sprintf("%d ms", ms), bars
}

func (c *client) renderFrame(stats trafficStats, ping time.Duration) {
	if !c.uiEnabled {
		return
	}
	activeSessions, totalSessions := c.getSessionStats()
	const (
		reset = "\033[0m"
		bold  = "\033[1m"
		dim   = "\033[2m"
		green = "\033[32m"
		yel   = "\033[33m"
		cyan  = "\033[36m"
		bcyan = "\033[96m"
	)
	status, statusColor := T("ONLINE", "ĐANG CHẠY"), green
	public := c.publicURL()
	if public == "" || c.state.Get() != tunnel.StateActive {
		status, statusColor, public = T("CONNECTING", "ĐANG KẾT NỐI"), yel, "…"
	}
	pingText, _ := formatPingDisplay(ping)
	account := c.account
	if account == "" {
		account = T("guest (run: proxvn login <api-key>)", "khách (chạy: proxvn login <api-key>)")
	}

	w, _ := terminalSize()
	width := 64
	if w > 20 && w-2 < width {
		width = w - 2
	}
	line := strings.Repeat("─", width)
	row := func(label, value, color string) string {
		pad := 12 - len([]rune(label))
		if pad < 1 {
			pad = 1
		}
		return fmt.Sprintf("  %s%s%s%s %s%s%s", dim, label, strings.Repeat(" ", pad), reset, color, value, reset)
	}

	lines := []string{
		"",
		fmt.Sprintf("  %sProxVN Tunnel%s %sv%s%s    %s%s●%s %s%s", bold, reset, dim, tunnel.Version, reset, statusColor, bold, reset, statusColor+status, reset),
		"  " + dim + line + reset,
		row("Public", public, bcyan+bold),
		row(T("Forwarding", "Chuyển tới"), c.localAddr, ""),
		row(T("Protocol", "Giao thức"), strings.ToUpper(nonEmpty(c.protocol, "tcp")), ""),
		row(T("Account", "Tài khoản"), account, ""),
		"  " + dim + line + reset,
		row(T("Bandwidth", "Băng thông"), fmt.Sprintf("↑ %s/s   ↓ %s/s", stats.upRate, stats.downRate), cyan),
		row(T("Total", "Tổng"), fmt.Sprintf("↑ %s   ↓ %s", stats.totalUp, stats.totalDown), ""),
		row(T("Connections", "Kết nối"), fmt.Sprintf(T("%d open · %d total", "%d đang mở · %d tổng"), activeSessions, totalSessions), ""),
		row(T("Latency", "Độ trễ"), pingText, ""),
		"  " + dim + line + reset,
		"  " + dim + T("Ctrl+C to stop · Docs: https://", "Ctrl+C để dừng · Tài liệu: https://") + defaultSiteDomain + "/docs/" + reset,
	}
	if c.lastError != "" {
		lines = append(lines, "  "+yel+T("Last error: ", "Lỗi gần nhất: ")+c.lastError+reset)
	}

	var b strings.Builder
	b.WriteString("\033[H")
	for _, l := range lines {
		b.WriteString(l)
		b.WriteString("\033[K\n")
	}
	b.WriteString("\033[J")
	fmt.Print(b.String())
}

func terminalSize() (int, int) {
	if term.IsTerminal(int(os.Stdout.Fd())) {
		if width, height, err := term.GetSize(int(os.Stdout.Fd())); err == nil {
			return width, height
		}
	}
	return 80, 24
}

func isEOF(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) || strings.Contains(err.Error(), "use of closed network connection")
}

func (c *client) sendControlMessage(msg tunnel.Message) error {
	if c.state.Get() != tunnel.StateActive {
		c.ctrlQueue.Push(msg)
		log.Printf("[client] control plane offline, message queued: %s", msg.Type)
		return nil
	}
	if c.enc == nil {
		c.ctrlQueue.Push(msg)
		return fmt.Errorf("control plane encoder not initialized")
	}
	if err := c.enc.Encode(msg); err != nil {
		c.ctrlQueue.Push(msg)
		return err
	}
	return nil
}

func (c *client) replayQueuedMessages() {
	messages := c.ctrlQueue.PopAll()
	if len(messages) == 0 {
		return
	}
	log.Printf("[client] Replaying %d queued control messages...", len(messages))
	for _, msg := range messages {
		if err := c.sendControlMessage(msg); err != nil {
			log.Printf("[client] Failed to replay message %s: %v", msg.Type, err)
			break
		}
	}
}
