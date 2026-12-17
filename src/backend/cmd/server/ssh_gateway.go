package main

// SSH gateway: zero-install tunnels with the stock OpenSSH client, in the
// style of Pinggy.
//
//	ssh -p 443 -R0:localhost:3000 host                      # anonymous HTTP
//	ssh -p 443 -R0:localhost:22   tcp@host                  # anonymous TCP
//	ssh -p 443 -R0:localhost:8443 tls+pvn_KEY@host          # end-to-end TLS (account)
//	ssh -p 443 -R myapp:80:localhost:3000 pvn_KEY@host      # account, own subdomain
//	ssh -p 443 -R0:localhost:3000 login@host                # prompts for the API key
//	ssh ... host "b:user:pass" "w:1.2.3.0/24" co x:xff qr   # options (see ParseTunnelOptions)
//	ssh -L4300:localhost:4300 -R0:localhost:3000 host       # + web request inspector
//
// Sessions join s.clients like native ones, so the console, kick/block,
// statistics and per-IP/per-user limits all apply unchanged. Anonymous
// sessions additionally run under sshAnonPolicy (see ssh_abuse.go).

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"proxvn/backend/internal/database"
	httpproxy "proxvn/backend/internal/http"
	"proxvn/backend/internal/models"
	"proxvn/backend/internal/tunnel"

	"golang.org/x/crypto/ssh"
)

const (
	sshHandshakeTimeout = 15 * time.Second
	sshKeepaliveEvery   = 20 * time.Second
	sshForwardWait      = 10 * time.Second
	sshFailureGrace     = time.Second
	sshOptionsWait      = 3 * time.Second // -N sends no command: defaults after this
	sshAccountStreams   = 256
	sshAnonStreams      = 64
	sshInspectorPort    = 4300
)

type sshGateway struct {
	s           *server
	config      *ssh.ServerConfig
	listener    net.Listener // dedicated port; nil when only on the HTTPS port
	fingerprint string
}

// tcpipForwardRequest is the RFC 4254 §7.1 "tcpip-forward" payload.
type tcpipForwardRequest struct {
	Addr string
	Port uint32
}

// forwardedTCPPayload is the RFC 4254 §7.2 "forwarded-tcpip" channel payload.
type forwardedTCPPayload struct {
	Addr       string
	Port       uint32
	OriginAddr string
	OriginPort uint32
}

// directTCPPayload is the RFC 4254 §7.2 "direct-tcpip" channel payload (-L).
type directTCPPayload struct {
	Host       string
	Port       uint32
	OriginAddr string
	OriginPort uint32
}

// sshUserOptions is parsed from the SSH username, e.g. "tcp+qr+pvn_xxx".
type sshUserOptions struct {
	apiKey string
	mode   string // "http" (default), "tcp" or "tls"
	login  bool   // ask for the API key as a password
	qr     bool
}

func parseSSHUser(user string) sshUserOptions {
	opts := sshUserOptions{mode: "http"}
	if len(user) > 256 {
		return opts
	}
	for _, part := range strings.FieldsFunc(user, func(r rune) bool { return r == '+' || r == ',' }) {
		switch lower := strings.ToLower(part); {
		case strings.HasPrefix(part, "pvn_"):
			opts.apiKey = part
		case lower == "tcp":
			opts.mode = "tcp"
		case lower == "tls":
			opts.mode = "tls"
		case lower == "http" || lower == "https":
			opts.mode = "http"
		case lower == "qr":
			opts.qr = true
		case lower == "login" || lower == "key" || lower == "auth":
			opts.login = true
		}
		// Anything else (typically the local OS user name when no user@ is
		// given) is ignored and means "anonymous HTTP".
	}
	return opts
}

func sshEnabled(s *server) bool {
	return s.cfg != nil && (s.cfg.SSH.Port > 0 || s.cfg.SSH.OnHTTPSPort)
}

// prepareSSHGateway loads the host key before the website is served, so the
// docs can show its fingerprint and HTTPS hand-offs find a ready gateway.
func (s *server) prepareSSHGateway() {
	if !sshEnabled(s) {
		return
	}
	g, err := newSSHGateway(s)
	if err != nil {
		log.Printf("[ssh] gateway disabled: %v", err)
		return
	}
	s.lifecycleMu.Lock()
	s.sshGateway = g
	s.lifecycleMu.Unlock()
}

// startSSHGateway listens on SSH_GATEWAY_PORT. With SSH_ON_HTTPS the HTTPS
// listener hands SSH connections over as well.
func (s *server) startSSHGateway() {
	s.lifecycleMu.Lock()
	g := s.sshGateway
	s.lifecycleMu.Unlock()
	if g == nil {
		return
	}
	var err error
	var ln net.Listener
	if s.cfg.SSH.Port > 0 {
		if ln, err = net.Listen("tcp", fmt.Sprintf(":%d", s.cfg.SSH.Port)); err != nil {
			log.Printf("[ssh] cannot listen on %d: %v", s.cfg.SSH.Port, err)
			ln = nil
		}
	}
	s.lifecycleMu.Lock()
	if s.shutdown.Load() {
		s.lifecycleMu.Unlock()
		if ln != nil {
			_ = ln.Close()
		}
		return
	}
	g.listener = ln
	s.lifecycleMu.Unlock()
	var where []string
	if ln != nil {
		where = append(where, strconv.Itoa(s.cfg.SSH.Port))
	}
	if s.cfg.SSH.OnHTTPSPort {
		where = append(where, strconv.Itoa(s.cfg.Server.HTTPPort)+" (shared with HTTPS)")
	}
	if len(where) == 0 {
		log.Printf("[ssh] gateway has no listener (port busy and SSH_ON_HTTPS off)")
		return
	}
	anon := "anonymous OFF"
	if s.cfg.SSH.Anonymous {
		anon = fmt.Sprintf("anonymous ON (ttl %s, %d/IP, %d KB/s, %d MB, warning=%v, tcp=%v)",
			s.cfg.SSH.AnonTTL, s.cfg.SSH.AnonMaxPerIP, s.cfg.SSH.AnonBandwidthKBps, s.cfg.SSH.AnonQuotaMB, s.cfg.SSH.AnonWarning, s.cfg.SSH.AnonymousTCP)
	}
	log.Printf("[ssh] gateway on %s, host key %s, %s", strings.Join(where, " + "), g.fingerprint, anon)
	if ln != nil {
		go g.serve()
	}
}

// handoffSSH receives SSH connections detected on the HTTPS port.
func (s *server) handoffSSH(conn net.Conn) {
	s.lifecycleMu.Lock()
	g := s.sshGateway
	s.lifecycleMu.Unlock()
	if g == nil || s.shutdown.Load() {
		_ = conn.Close()
		return
	}
	g.accept(conn)
}

func newSSHGateway(s *server) (*sshGateway, error) {
	signer, err := loadOrCreateSSHHostKey(filepath.Join(s.cfg.Server.DataDir, "ssh_host_ed25519_key"))
	if err != nil {
		return nil, err
	}
	g := &sshGateway{s: s, fingerprint: ssh.FingerprintSHA256(signer.PublicKey())}
	g.config = &ssh.ServerConfig{
		ServerVersion: "SSH-2.0-ProxVN",
		MaxAuthTries:  3,
		NoClientAuth:  true,
		NoClientAuthCallback: func(meta ssh.ConnMetadata) (*ssh.Permissions, error) {
			return g.authenticate(meta, "", false)
		},
		PasswordCallback: func(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			return g.authenticate(meta, strings.TrimSpace(string(password)), true)
		},
	}
	g.config.AddHostKey(signer)
	return g, nil
}

func loadOrCreateSSHHostKey(path string) (ssh.Signer, error) {
	if data, err := os.ReadFile(path); err == nil { // #nosec G304 -- fixed host-key filename under the operator-configured data directory; no SSH or HTTP input participates.
		return ssh.ParsePrivateKey(data)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	block, err := ssh.MarshalPrivateKey(priv, "proxvn-ssh-gateway")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		return nil, err
	}
	log.Printf("[ssh] generated host key %s", path)
	return ssh.NewSignerFromKey(priv)
}

func remoteIPOf(addr net.Addr) string {
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return addr.String()
	}
	return host
}

// authenticate runs for "none" and "password" auth. Returning an error on
// "none" makes OpenSSH fall back to a password prompt, which is how
// "login@host" asks for the API key without exposing it in shell history.
func (g *sshGateway) authenticate(meta ssh.ConnMetadata, password string, viaPassword bool) (*ssh.Permissions, error) {
	s := g.s
	ip := remoteIPOf(meta.RemoteAddr())
	if _, _, blocked := s.isBlocked(ip); blocked {
		return nil, errors.New("blocked")
	}
	opts := parseSSHUser(meta.User())
	key := opts.apiKey
	if viaPassword && password != "" {
		key = password
	}
	perms := &ssh.Permissions{Extensions: map[string]string{"mode": opts.mode}}
	if opts.qr {
		perms.Extensions["qr"] = "1"
	}
	if key == "" {
		if opts.login || viaPassword {
			return nil, errors.New("API key required")
		}
		if !s.cfg.SSH.Anonymous {
			// Falls through to a password prompt for the API key.
			return nil, errors.New("anonymous SSH tunnels are disabled")
		}
		return perms, nil
	}
	if s.db == nil {
		return nil, errors.New("accounts are not enabled on this server")
	}
	// Cheap shape check before touching the database.
	if !strings.HasPrefix(key, "pvn_") || len(key) > 64 {
		g.authFailed(ip)
		return nil, errors.New("invalid API key")
	}
	u, err := s.db.GetUserByAPIKey(key)
	if err != nil {
		g.authFailed(ip)
		return nil, errors.New("invalid API key")
	}
	if serviceSettings().RequireEmailVerification && !u.EmailVerified && u.Role != models.UserRoleAdmin {
		return nil, errors.New("email is not verified")
	}
	perms.Extensions["uid"] = database.NormID(u.ID.String())
	perms.Extensions["user"] = u.Username
	return perms, nil
}

func (g *sshGateway) serve() {
	s := g.s
	var backoff time.Duration
	for {
		conn, err := g.listener.Accept()
		if err != nil {
			if s.shutdown.Load() || errors.Is(err, net.ErrClosed) {
				return
			}
			if backoff == 0 {
				backoff = 5 * time.Millisecond
			} else if backoff *= 2; backoff > time.Second {
				backoff = time.Second
			}
			s.logOnce(fmt.Sprintf("[ssh] accept error: %v", err), "ssh_accept", 10*time.Second)
			time.Sleep(backoff)
			continue
		}
		backoff = 0
		g.accept(conn)
	}
}

// accept applies the same pre-handshake admission as the native tunnel port
// (blocklist, per-IP pending handshakes and rate, global handshake rate,
// global connection semaphore) and serves the connection in a goroutine.
func (g *sshGateway) accept(conn net.Conn) {
	s := g.s
	finish, allowed := s.admitControlConnection(remoteIPOf(conn.RemoteAddr()))
	if !allowed {
		_ = conn.Close()
		return
	}
	select {
	case s.connSemaphore <- struct{}{}:
		go func() {
			defer func() { <-s.connSemaphore }()
			defer func() {
				if r := recover(); r != nil {
					log.Printf("[ssh] panic in connection handler: %v\n%s", r, debug.Stack())
					_ = conn.Close()
				}
			}()
			g.handle(conn, finish)
		}()
	default:
		finish()
		_ = conn.Close()
	}
}

// sshPortFlag is the "-p N " part of the commands shown to users: the HTTPS
// port when SSH is shared with it (passes strict firewalls), else the
// dedicated port.
func (s *server) sshPortFlag() string {
	port := 443
	if s.cfg != nil {
		switch {
		case s.cfg.SSH.OnHTTPSPort && s.cfg.Server.HTTPPort > 0:
			port = s.cfg.Server.HTTPPort
		case s.cfg.SSH.Port > 0:
			port = s.cfg.SSH.Port
		}
	}
	if port == 22 {
		return ""
	}
	return "-p " + strconv.Itoa(port) + " "
}

func (s *server) sshFingerprint() string {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.sshGateway == nil {
		return ""
	}
	return s.sshGateway.fingerprint
}

// sshPublicInfo is what an account holder needs to connect with plain ssh.
func (s *server) sshPublicInfo() map[string]any {
	fp := s.sshFingerprint()
	if fp == "" {
		return map[string]any{"enabled": false}
	}
	return map[string]any{"enabled": true, "host": s.tunnelHost(), "port_flag": strings.TrimSpace(s.sshPortFlag()), "fingerprint": fp}
}

// sshOverview is the console's view of the gateway.
func (s *server) sshOverview() map[string]any {
	fp := s.sshFingerprint()
	out := map[string]any{"enabled": fp != ""}
	if fp == "" || s.cfg == nil {
		return out
	}
	c := s.cfg.SSH
	out["port"] = c.Port
	out["on_https"] = c.OnHTTPSPort
	out["fingerprint"] = fp
	out["command"] = "ssh " + s.sshPortFlag() + "-R0:localhost:3000 " + s.tunnelHost()
	out["anonymous"] = c.Anonymous
	if c.Anonymous {
		p := s.sshAnonPolicy()
		out["anon_policy"] = map[string]any{"ttl_minutes": int(p.ttl / time.Minute), "max_per_ip": p.maxPerIP, "max_total": p.maxTotal,
			"bandwidth_kbps": c.AnonBandwidthKBps, "quota_mb": c.AnonQuotaMB, "warning": p.warning, "tcp": p.allowTCP}
	}
	return out
}

func (g *sshGateway) close() {
	if g.listener != nil {
		_ = g.listener.Close()
	}
}

// sshTunnel is one SSH connection; it owns at most one forward.
type sshTunnel struct {
	g      *sshGateway
	conn   *ssh.ServerConn
	nc     net.Conn
	ip     string
	mode   string
	uid    string
	user   string
	userQR bool

	ctx    context.Context
	cancel context.CancelFunc

	mu sync.Mutex
	// Registration and teardown share ownership until publication finishes.
	// Cancellation happens before teardown waits for this mutex.
	registrationMu sync.Mutex
	cleanupOnce    sync.Once
	session        *clientSession
	bindAddr       string
	fwdPort        uint32
	ready          chan struct{} // closed once the forward succeeded or failed
	readyErr       string
	readyMu        sync.Once
	lang           string
	pty            bool
	meter          *sshMeter
	streams        chan struct{}

	// Options arrive as the SSH command, shortly after the forward. Traffic
	// waits on optsReady so access control is in place before the first byte.
	opts        atomic.Pointer[httpproxy.TunnelOptions]
	optsReady   chan struct{}
	optsOnce    sync.Once
	optProblems []string

	term  *sshTerminal
	reqs  *requestRing
	insp  *sshInspector
	inspM sync.Mutex
}

func (g *sshGateway) handle(nc net.Conn, finish func()) {
	defer finish()
	_ = nc.SetDeadline(time.Now().Add(sshHandshakeTimeout))
	conn, chans, reqs, err := ssh.NewServerConn(nc, g.config)
	finish() // the handshake slot is released; the session is now accounted elsewhere
	if err != nil {
		_ = nc.Close()
		return
	}
	_ = nc.SetDeadline(time.Time{})
	if tc, ok := nc.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}

	t := &sshTunnel{
		g: g, conn: conn, nc: nc, ip: remoteIPOf(nc.RemoteAddr()),
		mode:      conn.Permissions.Extensions["mode"],
		uid:       conn.Permissions.Extensions["uid"],
		user:      conn.Permissions.Extensions["user"],
		userQR:    conn.Permissions.Extensions["qr"] == "1",
		ready:     make(chan struct{}),
		optsReady: make(chan struct{}),
		reqs:      newRequestRing(200),
	}
	t.ctx, t.cancel = context.WithCancel(context.Background())
	t.term = newSSHTerminal(t.ctx)
	defer t.cleanup()

	go t.handleGlobalRequests(reqs)
	go t.handleChannels(chans)
	go t.keepalive()
	go func() {
		// A connection that never asks for a forward is closed: the gateway
		// is not a shell and must not hold idle slots.
		select {
		case <-t.ready:
			// Failed initial forwards must not disable the no-forward timeout.
			// A short bounded grace lets an existing terminal print its help,
			// including when the peer never reads the forwarding reply.
			if t.readyErr != "" {
				select {
				case <-time.After(sshFailureGrace):
					_ = conn.Close()
				case <-t.ctx.Done():
				}
			}
		case <-time.After(sshForwardWait + 5*time.Second):
			t.fail("no -R forward requested")
			t.term.flush(time.Second)
			_ = conn.Close()
		case <-t.ctx.Done():
		}
	}()

	_ = conn.Wait()
}

func (t *sshTunnel) cleanup() {
	t.cleanupOnce.Do(func() {
		t.cancel()
		t.fail("connection closed")
		t.finalizeOptions(nil)
		// A forward may be waiting for the server-wide registration lock or
		// allocating a port. It must observe cancellation or finish publishing
		// before teardown decides whether there is a session to remove.
		t.registrationMu.Lock()
		defer t.registrationMu.Unlock()
		t.mu.Lock()
		session := t.session
		t.mu.Unlock()
		if session != nil {
			t.g.s.removeClient(session)
			t.releaseEphemeralPort(session)
			atomic.AddInt64(&t.g.s.activeConnections, -1)
		}
		t.closeInspector()
	})
}

func (t *sshTunnel) releaseEphemeralPort(session *clientSession) {
	if session.ephemeral && session.publicPort > 0 && t.g.s.ports != nil {
		t.g.s.ports.release(session.publicPort, session.key)
	}
}

func (t *sshTunnel) fail(msg string) {
	t.readyMu.Do(func() {
		t.readyErr = msg
		close(t.ready)
	})
}

func (t *sshTunnel) succeed() {
	t.readyMu.Do(func() { close(t.ready) })
}

func (t *sshTunnel) anonymous() bool { return t.uid == "" }

func (t *sshTunnel) vi() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.HasPrefix(t.lang, "vi")
}

// finalizeOptions fixes the tunnel options once (command words, or defaults).
func (t *sshTunnel) finalizeOptions(args []string) {
	if t.optsReady == nil {
		return // not a live connection (constructed by a test)
	}
	t.optsOnce.Do(func() {
		if t.userQR {
			args = append(args, "qr")
		}
		o, problems := httpproxy.ParseTunnelOptions(args)
		httpOnly := o.HasAuth() || o.CORS || o.LocalTLS || o.ClientIPHdr != "" ||
			len(o.AddHeaders)+len(o.SetHeaders)+len(o.RemoveHeaders) > 0
		switch {
		case t.mode == "tcp" && httpOnly:
			problems = append(problems, "HTTP options are ignored for tcp tunnels (only w: and qr apply)")
		case t.mode == "tls" && httpOnly:
			problems = append(problems, "tls tunnels are end-to-end encrypted: only w: and qr apply")
		}
		t.optProblems = problems
		t.opts.Store(o)
		close(t.optsReady)
	})
}

// tunnelOptions blocks until options are final (see OptionsProvider).
func (t *sshTunnel) tunnelOptions(ctx context.Context) (*httpproxy.TunnelOptions, error) {
	select {
	case <-t.optsReady:
		return t.opts.Load(), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-t.ctx.Done():
		return nil, errors.New("tunnel closed")
	}
}

func (t *sshTunnel) handleGlobalRequests(reqs <-chan *ssh.Request) {
	for req := range reqs {
		switch req.Type {
		case "tcpip-forward":
			var fwd tcpipForwardRequest
			if err := ssh.Unmarshal(req.Payload, &fwd); err != nil || len(fwd.Addr) > 255 {
				_ = req.Reply(false, nil)
				continue
			}
			port, err := t.register(fwd)
			if err != nil {
				if t.ctx.Err() == nil {
					events().add(serverEvent{Kind: "tunnel_refused", IP: t.ip, User: t.user, Message: "ssh " + t.mode + ": " + err.Error()})
				}
				t.mu.Lock()
				initial := t.session == nil
				t.mu.Unlock()
				t.fail(err.Error())
				_ = req.Reply(false, nil)
				if initial {
					return
				}
				continue
			}
			var payload []byte
			if fwd.Port == 0 {
				payload = ssh.Marshal(struct{ Port uint32 }{port})
			}
			_ = req.Reply(true, payload)
			t.succeed()
			go func() {
				select {
				case <-time.After(sshOptionsWait):
					t.finalizeOptions(nil)
				case <-t.optsReady:
				case <-t.ctx.Done():
				}
			}()
		case "cancel-tcpip-forward":
			_ = req.Reply(true, nil)
			_ = t.conn.Close()
		default:
			// streamlocal-forward, no-more-sessions, keepalive, ...
			if req.WantReply {
				_ = req.Reply(false, nil)
			}
		}
	}
}

func isLocalInspectorTarget(p directTCPPayload) bool {
	if p.Port != sshInspectorPort {
		return false
	}
	switch strings.ToLower(p.Host) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

func (t *sshTunnel) handleChannels(chans <-chan ssh.NewChannel) {
	termOpened := false
	for nch := range chans {
		switch nch.ChannelType() {
		case "session":
			if termOpened {
				_ = nch.Reject(ssh.Prohibited, "one session per connection")
				continue
			}
			ch, reqs, err := nch.Accept()
			if err != nil {
				continue
			}
			termOpened = true
			go t.handleSession(ch, reqs)
		case "direct-tcpip":
			// -L / -D would turn the gateway into an open proxy into the
			// server's network (SSRF). The only "local forward" is the
			// virtual inspector, served in-process; no socket is dialed.
			var p directTCPPayload
			if ssh.Unmarshal(nch.ExtraData(), &p) != nil || !isLocalInspectorTarget(p) {
				_ = nch.Reject(ssh.Prohibited, "only remote forwarding (-R) and -L4300:localhost:4300 (inspector) are supported")
				continue
			}
			ch, reqs, err := nch.Accept()
			if err != nil {
				continue
			}
			go ssh.DiscardRequests(reqs)
			t.serveInspector(ch)
		default:
			_ = nch.Reject(ssh.Prohibited, "unsupported channel type")
		}
	}
}

// handleSession runs the user's terminal: options from the command, the
// banner, the live request log and Ctrl+C.
func (t *sshTunnel) handleSession(ch ssh.Channel, reqs <-chan *ssh.Request) {
	started := make(chan struct{})
	var once sync.Once
	start := func() { once.Do(func() { close(started) }) }
	go func() {
		for req := range reqs {
			ok := false
			switch req.Type {
			case "pty-req":
				t.mu.Lock()
				t.pty = true
				t.mu.Unlock()
				ok = true
			case "window-change":
				ok = true
			case "env":
				var env struct{ Name, Value string }
				if ssh.Unmarshal(req.Payload, &env) == nil && (env.Name == "LANG" || env.Name == "LC_ALL") {
					t.mu.Lock()
					t.lang = strings.ToLower(env.Value)
					t.mu.Unlock()
				}
				ok = true
			case "shell":
				ok = true
				t.finalizeOptions(nil)
				start()
			case "exec":
				// The "command" carries tunnel options, Pinggy style. Nothing
				// is ever executed.
				var cmd struct{ Command string }
				if ssh.Unmarshal(req.Payload, &cmd) == nil && len(cmd.Command) <= 8192 {
					t.finalizeOptions(splitCommand(cmd.Command))
					ok = true
				}
				start()
			}
			if req.WantReply {
				_ = req.Reply(ok, nil)
			}
		}
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
	case <-t.ctx.Done():
		return
	}
	t.mu.Lock()
	pty := t.pty
	t.mu.Unlock()
	t.term.attach(ch, pty)

	select {
	case <-t.ready:
	case <-t.ctx.Done():
		return
	}
	if t.readyErr != "" {
		t.term.print(t.g.helpText(t, t.readyErr))
		t.term.flush(sshFailureGrace)
		_ = t.conn.Close()
		return
	}
	select {
	case <-t.optsReady:
	case <-t.ctx.Done():
		return
	}
	t.term.print(t.g.bannerText(t))
	// Ctrl+C / Ctrl+D / q closes the tunnel; everything else is ignored.
	buf := make([]byte, 64)
	for {
		n, err := ch.Read(buf)
		if err != nil {
			return
		}
		for _, b := range buf[:n] {
			if b == 3 || b == 4 || b == 'q' || b == 'Q' {
				t.term.print("\nTunnel closed.\n")
				t.term.flush(time.Second)
				_ = t.conn.Close()
				return
			}
		}
	}
}

// splitCommand splits the SSH command into words, honouring quotes.
func splitCommand(s string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	inWord := false
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, inWord = r, true
		case r == ' ' || r == '\t' || r == '\n':
			if inWord {
				out = append(out, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if inWord {
		out = append(out, cur.String())
	}
	return out
}

// notify prints an operator message and is used by kick/expiry/quota.
func (t *sshTunnel) notify(msg string) {
	t.term.print("\n[ProxVN] " + msg + "\n")
	t.term.flush(time.Second)
}

func (t *sshTunnel) keepalive() {
	ticker := time.NewTicker(sshKeepaliveEvery)
	defer ticker.Stop()
	timeout := time.NewTimer(2 * sshKeepaliveEvery)
	defer timeout.Stop()
	for {
		select {
		case <-t.ctx.Done():
			return
		case <-ticker.C:
			reply := make(chan error, 1)
			go func() {
				_, _, err := t.conn.SendRequest("keepalive@openssh.com", true, nil)
				reply <- err
			}()
			if !timeout.Stop() {
				select {
				case <-timeout.C:
				default:
				}
			}
			timeout.Reset(2 * sshKeepaliveEvery)
			select {
			case err := <-reply:
				if err != nil {
					_ = t.conn.Close()
					return
				}
				t.mu.Lock()
				if t.session != nil {
					t.session.mu.Lock()
					t.session.lastSeen = time.Now()
					t.session.mu.Unlock()
				}
				t.mu.Unlock()
			case <-timeout.C:
				_ = t.conn.Close()
				return
			case <-t.ctx.Done():
				return
			}
		}
	}
}

func isWildcardBind(addr string) bool {
	switch strings.ToLower(strings.TrimSpace(addr)) {
	case "", "localhost", "*", "0.0.0.0", "::", "127.0.0.1", "::1":
		return true
	}
	return false
}

// register validates the forward against every limit and publishes it.
func (t *sshTunnel) register(fwd tcpipForwardRequest) (uint32, error) {
	t.registrationMu.Lock()
	defer t.registrationMu.Unlock()
	if err := t.ctx.Err(); err != nil {
		return 0, err
	}
	s := t.g.s
	t.mu.Lock()
	already := t.session != nil
	t.mu.Unlock()
	if already {
		return 0, errors.New("one -R forward per SSH connection; open another ssh for more tunnels")
	}
	if s.shutdown.Load() {
		return 0, errors.New("server is restarting, please retry")
	}
	if until, reason, blocked := s.isBlocked(t.ip); blocked {
		return 0, fmt.Errorf("your IP is blocked until %s: %s", until.Format(time.RFC3339), reason)
	}
	if !s.checkRegistrationRateLimit(t.ip) {
		return 0, errors.New("rate limit exceeded, please slow down")
	}
	anon := t.anonymous()
	policy := s.sshAnonPolicy()
	switch t.mode {
	case "tcp":
		if anon && !policy.allowTCP {
			return 0, errors.New("anonymous TCP tunnels are disabled here; connect with an API key (pvn_...@host)")
		}
	case "tls":
		// A raw TLS tunnel on our domain could serve a publicly trusted
		// certificate the owner obtained for it, with no warning page in
		// between, so it requires an accountable identity.
		if anon {
			return 0, errors.New("tls tunnels need an API key (tls+pvn_KEY@host or tls+login@host)")
		}
		if s.httpProxy == nil || !s.httpProxy.Demux {
			return 0, errors.New("TLS passthrough is not enabled on this server")
		}
	default:
		if s.httpProxy == nil {
			return 0, errors.New("HTTP tunnels are not enabled on this server; use tcp@host")
		}
	}

	requestedSub := ""
	requestedPort := 0
	if !anon {
		// Accounts may choose a subdomain (-R name:80:...) or a TCP port
		// (-R 25565:...). Anonymous users always get random ones, so nobody
		// can mint "paypal-login.<domain>" without an account.
		if !isWildcardBind(fwd.Addr) {
			requestedSub = strings.ToLower(strings.TrimSpace(fwd.Addr))
		}
		if t.mode == "tcp" && fwd.Port >= 1024 && fwd.Port <= 65535 {
			requestedPort = int(fwd.Port)
		}
	}

	id, err := tunnel.GenerateID()
	if err != nil {
		return 0, err
	}
	key, err := tunnel.GenerateID()
	if err != nil {
		return 0, err
	}
	udpSecret, err := tunnel.GenerateKey()
	if err != nil {
		return 0, err
	}
	session := &clientSession{
		server: s, conn: t.nc, clientID: "ssh-" + id[:8], key: key,
		target: "ssh -R", protocol: t.mode, state: tunnel.NewStateMachine(),
		lastSeen: time.Now(), connectedAt: time.Now(), done: make(chan struct{}),
		remoteIP: t.ip, clientVersion: truncate(string(t.conn.ClientVersion()), 64),
		userID: t.uid, username: t.user, udpSecret: udpSecret, udpKey: tunnel.UDPRoutingKey(udpSecret),
		via: "ssh", ephemeral: true, passthrough: t.mode == "tls",
		openStream: t.openStream, notify: t.notify,
		options: t.tunnelOptions, observe: t.observe,
	}
	if err := s.linkPolicy(session, &requestedSub, &requestedPort); err != nil {
		return 0, err
	}
	streams := sshAccountStreams
	if anon {
		session.warn = t.mode == "http" && policy.warning
		session.expiresAt = time.Now().Add(policy.ttl)
		t.meter = newSSHMeter(policy.bytesPerSec, policy.quotaBytes)
		streams = sshAnonStreams
	}
	t.streams = make(chan struct{}, streams)

	s.registrationMu.Lock()
	if err := t.ctx.Err(); err != nil {
		s.registrationMu.Unlock()
		return 0, err
	}
	if err := s.admitSSHSession(session, policy); err != nil {
		s.registrationMu.Unlock()
		return 0, err
	}
	var port uint32
	switch t.mode {
	case "tcp":
		p, err := s.allocatePublicPort(session, requestedPort)
		if err != nil {
			s.registrationMu.Unlock()
			if session.linkPort > 0 {
				return 0, err
			}
			return 0, errors.New("no public ports available right now, please retry later")
		}
		session.publicPort = p
		port = uint32(p) // #nosec G115 -- ports are 1..65535
	default:
		if err := s.registerHTTPClient(session, requestedSub); err != nil {
			s.registrationMu.Unlock()
			return 0, fmt.Errorf("could not allocate a subdomain: %w", err)
		}
		port = 80
		if t.mode == "tls" {
			port = 443
		}
	}
	if err := t.ctx.Err(); err != nil {
		// Allocation can block on the database or a port bind. Roll it back
		// rather than publishing a tunnel after its SSH owner disconnected.
		s.unregisterHTTPClient(session)
		session.Close()
		t.releaseEphemeralPort(session)
		s.registrationMu.Unlock()
		return 0, err
	}
	if fwd.Port != 0 {
		port = fwd.Port // OpenSSH matches forwarded channels on the requested port
	}
	t.mu.Lock()
	t.bindAddr, t.fwdPort = fwd.Addr, port
	t.session = session
	t.mu.Unlock()
	_ = session.state.TransitionTo(tunnel.StateConnecting)
	_ = session.state.TransitionTo(tunnel.StateTLSHandshake)
	_ = session.state.TransitionTo(tunnel.StateAuthenticating)
	_ = session.state.TransitionTo(tunnel.StateRegistering)
	s.addClient(session)
	_ = session.state.TransitionTo(tunnel.StateActive)
	s.registrationMu.Unlock()
	atomic.AddInt64(&s.activeConnections, 1)

	who := "anonymous"
	if !anon {
		who = "user " + t.user
	}
	switch t.mode {
	case "tcp":
		go s.startPublicListener(session)
		log.Printf("[ssh] %s (%s, %s) registered tcp %s:%d", session.clientID, t.ip, who, s.publicHost, session.publicPort)
	case "tls":
		log.Printf("[ssh] %s (%s, %s) registered tls %s.%s", session.clientID, t.ip, who, session.subdomain, s.httpBaseDomain())
	default:
		log.Printf("[ssh] %s (%s, %s) registered HTTP https://%s.%s", session.clientID, t.ip, who, session.subdomain, s.httpBaseDomain())
	}
	if anon {
		go t.enforceLifetime(session, policy.ttl)
	}
	return port, nil
}

func (t *sshTunnel) enforceLifetime(session *clientSession, ttl time.Duration) {
	timer := time.NewTimer(ttl)
	defer timer.Stop()
	select {
	case <-timer.C:
		t.notify(fmt.Sprintf("Anonymous tunnel expired after %s. Reconnect, or use an API key for unlimited time.", humanDuration(ttl, false)))
		_ = t.conn.Close()
	case <-session.done:
	case <-t.ctx.Done():
	}
}

// openStream opens a forwarded-tcpip channel back to the user's ssh client,
// which connects it to the -R target on their machine.
func (t *sshTunnel) openStream(ctx context.Context, originAddr string, originPort uint32) (net.Conn, error) {
	t.mu.Lock()
	session, bindAddr, port := t.session, t.bindAddr, t.fwdPort
	t.mu.Unlock()
	if session == nil {
		return nil, errors.New("tunnel not registered")
	}
	select {
	case t.streams <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-session.done:
		return nil, errors.New("client disconnected")
	}
	release := sync.OnceFunc(func() { <-t.streams })

	if originAddr == "" {
		originAddr = "127.0.0.1"
	}
	payload := ssh.Marshal(&forwardedTCPPayload{Addr: bindAddr, Port: port, OriginAddr: originAddr, OriginPort: originPort})
	type result struct {
		ch   ssh.Channel
		reqs <-chan *ssh.Request
		err  error
	}
	res := make(chan result, 1)
	go func() {
		ch, reqs, err := t.conn.OpenChannel("forwarded-tcpip", payload)
		res <- result{ch, reqs, err}
	}()
	abandon := func() {
		go func() {
			if r := <-res; r.ch != nil {
				_ = r.ch.Close()
			}
			release()
		}()
	}
	select {
	case r := <-res:
		if r.err != nil {
			release()
			return nil, fmt.Errorf("ssh client refused the stream: %w", r.err)
		}
		go ssh.DiscardRequests(r.reqs)
		return &sshChannelConn{
			Channel: r.ch, local: t.nc.LocalAddr(), remote: t.nc.RemoteAddr(),
			meter: t.meter, ctx: t.ctx, onQuota: t.quotaExceeded, release: release,
		}, nil
	case <-ctx.Done():
		abandon()
		return nil, ctx.Err()
	case <-session.done:
		abandon()
		return nil, errors.New("client disconnected")
	}
}

func (t *sshTunnel) quotaExceeded() {
	go func() {
		t.notify("Anonymous traffic quota used up. Reconnect, or use an API key for unlimited traffic.")
		_ = t.conn.Close()
	}()
}

// sshChannelConn adapts an ssh.Channel to net.Conn. Deadlines are not
// supported by SSH channels; callers bound waits with contexts/timers and
// closing the channel unblocks Read/Write.
type sshChannelConn struct {
	ssh.Channel
	local, remote net.Addr
	meter         *sshMeter
	ctx           context.Context
	onQuota       func()
	release       func()
	closed        atomic.Bool
}

func (c *sshChannelConn) Read(p []byte) (int, error) {
	n, err := c.Channel.Read(p)
	if n > 0 && c.meter != nil {
		if merr := c.meter.account(c.ctx, n, c.onQuota); merr != nil {
			return n, merr
		}
	}
	return n, err
}

func (c *sshChannelConn) Write(p []byte) (int, error) {
	if c.meter != nil {
		if err := c.meter.account(c.ctx, len(p), c.onQuota); err != nil {
			return 0, err
		}
	}
	return c.Channel.Write(p)
}

func (c *sshChannelConn) Close() error {
	if !c.closed.CompareAndSwap(false, true) {
		return nil
	}
	err := c.Channel.Close()
	if c.release != nil {
		c.release()
	}
	return err
}

func (c *sshChannelConn) LocalAddr() net.Addr                { return c.local }
func (c *sshChannelConn) RemoteAddr() net.Addr               { return c.remote }
func (c *sshChannelConn) SetDeadline(_ time.Time) error      { return nil }
func (c *sshChannelConn) SetReadDeadline(_ time.Time) error  { return nil }
func (c *sshChannelConn) SetWriteDeadline(_ time.Time) error { return nil }

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
