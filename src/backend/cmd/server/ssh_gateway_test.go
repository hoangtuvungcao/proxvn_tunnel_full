package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"proxvn/backend/internal/config"
	"proxvn/backend/internal/database"
	httpproxy "proxvn/backend/internal/http"
	"proxvn/backend/internal/models"

	"golang.org/x/crypto/ssh"
)

const sshTestKey = "pvn_0123456789abcdef0123456789abcdef"

// sshTestServer starts a gateway on 127.0.0.1 with HTTP tunnels enabled and
// one account whose API key is sshTestKey.
func sshTestServer(t *testing.T, edit func(*config.SSHConfig)) (*server, string) {
	t.Helper()
	s := sessionTestServer()
	s.cfg = &config.Config{
		Server: config.ServerConfig{DataDir: t.TempDir()},
		SSH: config.SSHConfig{Port: 2222, Anonymous: true, AnonymousTCP: true, AnonTTL: time.Hour,
			AnonMaxPerIP: 2, AnonMaxTotal: 10, AnonBandwidthKBps: 0, AnonQuotaMB: 0, AnonWarning: true},
	}
	if edit != nil {
		edit(&s.cfg.SSH)
	}
	s.connSemaphore = make(chan struct{}, 64)
	s.rateLimiters = make(map[string]*rateLimiter)
	s.blocked = make(map[string]blockEntry)
	s.ports = newPortPool(43100, 43199, nil)
	s.httpProxy = httpproxy.NewHTTPProxyServer(nil, "example.test", "example.test", 443, nil, nil)

	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "ssh.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.CreateUser(&models.User{Username: "alice", Email: "alice@example.test", Password: "x", Role: models.UserRoleUser, APIKey: sshTestKey}); err != nil {
		t.Fatal(err)
	}
	s.db = db

	g, err := newSSHGateway(s)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	g.listener = ln
	s.sshGateway = g
	go g.serve()
	t.Cleanup(func() {
		s.shutdown.Store(true)
		g.close()
	})
	return s, ln.Addr().String()
}

func sshDial(t *testing.T, addr, user string, auth ...ssh.AuthMethod) (*ssh.Client, error) {
	t.Helper()
	c, err := ssh.Dial("tcp", addr, &ssh.ClientConfig{
		User: user, Auth: auth, Timeout: 5 * time.Second,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // #nosec G106 -- test server
	})
	if err == nil {
		t.Cleanup(func() { _ = c.Close() })
	}
	return c, err
}

func waitSSHSession(t *testing.T, s *server, pred func(*clientSession) bool) *clientSession {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		s.clientsMu.RLock()
		for _, c := range s.clients {
			if c.via == "ssh" && pred(c) {
				s.clientsMu.RUnlock()
				return c
			}
		}
		s.clientsMu.RUnlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("ssh session did not register")
	return nil
}

func sshSessionCount(s *server) int {
	s.clientsMu.RLock()
	defer s.clientsMu.RUnlock()
	n := 0
	for _, c := range s.clients {
		if c.via == "ssh" {
			n++
		}
	}
	return n
}

// serveForwarded answers every forwarded-tcpip channel with a fixed HTTP
// response, playing the role of the user's local app behind ssh -R.
func serveForwarded(c *ssh.Client, body string) {
	chans := c.HandleChannelOpen("forwarded-tcpip")
	go func() {
		for nch := range chans {
			ch, reqs, err := nch.Accept()
			if err != nil {
				continue
			}
			go ssh.DiscardRequests(reqs)
			go func() {
				defer ch.Close()
				req, err := http.ReadRequest(bufio.NewReader(ch))
				if err != nil {
					return
				}
				_ = req.Body.Close()
				_, _ = fmt.Fprintf(ch, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body), body)
			}()
		}
	}()
}

func TestParseSSHUser(t *testing.T) {
	for user, want := range map[string]sshUserOptions{
		"":                                {mode: "http"},
		"vantrong":                        {mode: "http"},
		"tcp":                             {mode: "tcp"},
		"TCP+" + sshTestKey:               {mode: "tcp", apiKey: sshTestKey},
		sshTestKey:                        {mode: "http", apiKey: sshTestKey},
		"login":                           {mode: "http", login: true},
		"tcp,login":                       {mode: "tcp", login: true},
		strings.Repeat("a", 300) + "+tcp": {mode: "http"},
	} {
		if got := parseSSHUser(user); got != want {
			t.Errorf("parseSSHUser(%.20q) = %+v, want %+v", user, got, want)
		}
	}
}

func TestSSHAnonymousTCPEndToEnd(t *testing.T) {
	s, addr := sshTestServer(t, nil)
	c, err := sshDial(t, addr, "tcp")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := c.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(conn, conn); _ = conn.Close() }()
		}
	}()
	sess := waitSSHSession(t, s, func(c *clientSession) bool { return c.protocol == "tcp" })
	if sess.userID != "" || sess.expiresAt.IsZero() || !sess.ephemeral || sess.warn {
		t.Fatalf("anonymous TCP session flags: user=%q expires=%v ephemeral=%v warn=%v", sess.userID, sess.expiresAt, sess.ephemeral, sess.warn)
	}
	if got := ln.Addr().(*net.TCPAddr).Port; got != sess.publicPort {
		t.Fatalf("client was told port %d, public port is %d", got, sess.publicPort)
	}

	pub, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", sess.publicPort), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer pub.Close()
	_ = pub.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := pub.Write([]byte("ping\n")); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(pub).ReadString('\n')
	if err != nil || line != "ping\n" {
		t.Fatalf("echo through tunnel: %q %v", line, err)
	}

	// A second forward on the same connection is refused.
	if _, err := c.Listen("tcp", "0.0.0.0:0"); err == nil {
		t.Fatal("second -R on one connection accepted")
	}

	_ = c.Close()
	deadline := time.Now().Add(5 * time.Second)
	for sshSessionCount(s) != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if sshSessionCount(s) != 0 {
		t.Fatal("session survived ssh disconnect")
	}
	// The port is released after the session's listener is closed.
	portOwners := func() int {
		s.ports.mu.Lock()
		defer s.ports.mu.Unlock()
		return len(s.ports.owners)
	}
	for portOwners() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if owners := portOwners(); owners != 0 {
		t.Fatalf("ephemeral SSH disconnect retained %d public-port allocations", owners)
	}
	if ok, _, _ := s.reservations.GetReservedPort(sess.key); ok != 0 {
		t.Fatal("ephemeral SSH session reserved its port")
	}
}

func TestSSHRefusesLocalAndDynamicForwarding(t *testing.T) {
	_, addr := sshTestServer(t, nil)
	c, err := sshDial(t, addr, "tcp")
	if err != nil {
		t.Fatal(err)
	}
	// -L / -D would let anyone reach the server's private network (SSRF).
	if conn, err := c.Dial("tcp", "127.0.0.1:22"); err == nil {
		_ = conn.Close()
		t.Fatal("direct-tcpip channel accepted")
	}
}

func TestSSHAnonymousHTTPWarnsAndAccountDoesNot(t *testing.T) {
	s, addr := sshTestServer(t, nil)

	// Anonymous: asks for "paypal-login" but must get a random subdomain,
	// the visitor warning and a hard lifetime.
	anon, err := sshDial(t, addr, "someone")
	if err != nil {
		t.Fatal(err)
	}
	serveForwarded(anon, "anon-app")
	if ok, _, err := anon.SendRequest("tcpip-forward", true, ssh.Marshal(&tcpipForwardRequest{Addr: "paypal-login", Port: 80})); err != nil || !ok {
		t.Fatalf("anonymous forward: %v %v", ok, err)
	}
	a := waitSSHSession(t, s, func(c *clientSession) bool { return c.userID == "" })
	if a.subdomain == "paypal-login" || a.subdomain == "" {
		t.Fatalf("anonymous user chose subdomain %q", a.subdomain)
	}
	if !a.AbuseWarning() || a.expiresAt.IsZero() {
		t.Fatal("anonymous HTTP tunnel lacks warning or lifetime")
	}

	// Account: key in the username, custom subdomain honoured, no warning,
	// no lifetime.
	acct, err := sshDial(t, addr, sshTestKey)
	if err != nil {
		t.Fatal(err)
	}
	serveForwarded(acct, "account-app")
	if ok, _, err := acct.SendRequest("tcpip-forward", true, ssh.Marshal(&tcpipForwardRequest{Addr: "myapp", Port: 80})); err != nil || !ok {
		t.Fatalf("account forward: %v %v", ok, err)
	}
	u := waitSSHSession(t, s, func(c *clientSession) bool { return c.userID != "" })
	if u.subdomain != "myapp" || u.username != "alice" {
		t.Fatalf("account session: sub=%q user=%q", u.subdomain, u.username)
	}
	if u.AbuseWarning() || !u.expiresAt.IsZero() {
		t.Fatal("account tunnel must have no warning and no lifetime")
	}

	// Both serve real traffic through the same stream path the HTTPS proxy uses.
	for sess, want := range map[*clientSession]string{a: "anon-app", u: "account-app"} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		conn, err := sess.OpenStream(ctx)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(conn, "GET / HTTP/1.1\r\nHost: localhost\r\n\r\n")
		resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = conn.Close()
		if string(body) != want {
			t.Fatalf("got %q want %q", body, want)
		}
	}

	// Console sees the distinction.
	for _, lt := range s.liveTunnels() {
		if lt.Via != "ssh" {
			t.Fatalf("via=%q", lt.Via)
		}
		if (lt.Owner == "alice") == lt.Anonymous || (lt.ExpiresAt != 0) != lt.Anonymous {
			t.Fatalf("console row inconsistent: %+v", lt)
		}
	}
}

func TestSSHLoginPromptsForAPIKey(t *testing.T) {
	s, addr := sshTestServer(t, nil)
	if _, err := sshDial(t, addr, "login"); err == nil {
		t.Fatal("login@ connected without a key")
	}
	if _, err := sshDial(t, addr, "login", ssh.Password("pvn_wrongwrongwrongwrongwrongwrong00")); err == nil {
		t.Fatal("wrong key accepted")
	}
	c, err := sshDial(t, addr, "login", ssh.Password(sshTestKey))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Listen("tcp", "0.0.0.0:0"); err != nil {
		t.Fatal(err)
	}
	if sess := waitSSHSession(t, s, func(*clientSession) bool { return true }); sess.username != "alice" {
		t.Fatalf("user %q", sess.username)
	}
}

func TestSSHAnonymousDisabledAndTCPPolicy(t *testing.T) {
	_, addr := sshTestServer(t, func(c *config.SSHConfig) { c.Anonymous = false })
	if _, err := sshDial(t, addr, "anyone"); err == nil {
		t.Fatal("anonymous login accepted while disabled")
	}
	if _, err := sshDial(t, addr, sshTestKey); err != nil {
		t.Fatalf("account rejected while anonymous is disabled: %v", err)
	}

	_, addr = sshTestServer(t, func(c *config.SSHConfig) { c.AnonymousTCP = false })
	c, err := sshDial(t, addr, "tcp")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Listen("tcp", "0.0.0.0:0"); err == nil {
		t.Fatal("anonymous TCP accepted while disabled")
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("failed initial forward retained its SSH connection slot")
	}
}

type sshTestConnMetadata struct{ ssh.Conn }

func (sshTestConnMetadata) ClientVersion() []byte { return []byte("SSH-2.0-test") }

func TestSSHDisconnectDuringBlockedRegistrationCannotPublish(t *testing.T) {
	s := sessionTestServer()
	s.cfg = &config.Config{SSH: config.SSHConfig{Anonymous: true, AnonymousTCP: true, AnonMaxPerIP: 2, AnonMaxTotal: 10}}
	s.maxTunnelsPerIP = 20
	s.ports = newPortPool(43100, 43199, nil)
	tunnelCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tunnelConn := &sshTunnel{
		g: &sshGateway{s: s}, ctx: tunnelCtx, cancel: cancel,
		ip: "198.51.100.50", mode: "tcp", ready: make(chan struct{}),
		conn: &ssh.ServerConn{Conn: sshTestConnMetadata{}},
	}

	// Hold the publication lock so the forward pauses after spending its
	// admission token, then emulate disconnect cleanup before allowing it on.
	s.registrationMu.Lock()
	registered := make(chan error, 1)
	go func() {
		_, err := tunnelConn.register(tcpipForwardRequest{Addr: "0.0.0.0", Port: 0})
		registered <- err
	}()
	deadline := time.Now().Add(3 * time.Second)
	for {
		s.rateLimitersMu.Lock()
		limiter := s.rateLimiters[rateLimitKey(tunnelConn.ip)]
		admitted := limiter != nil && limiter.registrations.Tokens() < 10
		s.rateLimitersMu.Unlock()
		if admitted {
			break
		}
		if time.Now().After(deadline) {
			s.registrationMu.Unlock()
			t.Fatal("forward did not reach registration admission")
		}
		time.Sleep(time.Millisecond)
	}
	cleaned := make(chan struct{})
	go func() { tunnelConn.cleanup(); close(cleaned) }()
	// cleanup cancels first, then waits for register's ownership lock.
	for tunnelConn.ctx.Err() == nil && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if tunnelConn.ctx.Err() == nil {
		s.registrationMu.Unlock()
		t.Fatal("disconnect cleanup did not cancel registration")
	}
	s.registrationMu.Unlock()
	select {
	case err := <-registered:
		if err == nil {
			t.Fatal("registration succeeded after owner cancellation")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("registration remained blocked after publication lock release")
	}
	select {
	case <-cleaned:
	case <-time.After(3 * time.Second):
		t.Fatal("cleanup did not finish after registration stopped")
	}
	if len(s.clients) != 0 || atomic.LoadInt64(&s.activeConnections) != 0 || len(s.ports.owners) != 0 {
		t.Fatalf("disconnected SSH owner leaked published state: clients=%d active=%d ports=%d", len(s.clients), atomic.LoadInt64(&s.activeConnections), len(s.ports.owners))
	}
}

func TestSSHAnonymousLifetimeEnforced(t *testing.T) {
	s, addr := sshTestServer(t, func(c *config.SSHConfig) { c.AnonTTL = 300 * time.Millisecond })
	c, err := sshDial(t, addr, "tcp")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Listen("tcp", "0.0.0.0:0"); err != nil {
		t.Fatal(err)
	}
	waitSSHSession(t, s, func(*clientSession) bool { return true })
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("anonymous session outlived its TTL")
	}
}

func TestSSHAnonymousConcurrencyLimits(t *testing.T) {
	s := sessionTestServer()
	s.maxTunnelsPerIP = 20
	p := sshAnonPolicy{maxPerIP: 2, maxTotal: 3}
	add := func(id, ip, uid string) {
		c := testClientSession(s, id, id)
		c.remoteIP, c.userID, c.via = ip, uid, "ssh"
		s.clients[id] = c
	}
	try := func(ip, uid string) error {
		c := testClientSession(s, "new", "new")
		c.remoteIP, c.userID, c.via = ip, uid, "ssh"
		return s.admitSSHSession(c, p)
	}
	add("a", "203.0.113.5", "")
	add("b", "203.0.113.5", "")
	if try("203.0.113.5", "") == nil {
		t.Fatal("third anonymous tunnel from one IP accepted")
	}
	if err := try("203.0.113.5", "u1"); err != nil {
		t.Fatalf("account from the same IP rejected: %v", err)
	}
	// IPv6 privacy addresses in one /64 share the budget.
	add("c", "2001:db8:1:1::1", "")
	add("d", "2001:db8:1:1::2", "")
	delete(s.clients, "a")
	if try("2001:db8:1:1::ffff", "") == nil {
		t.Fatal("same /64 bypassed the per-IP limit")
	}
	// Server-wide anonymous cap.
	if err := try("198.51.100.1", ""); err == nil {
		t.Fatal("server-wide anonymous cap not enforced")
	}
}

func TestSSHFailedKeysBlockIP(t *testing.T) {
	s := sessionTestServer()
	s.rateLimiters = make(map[string]*rateLimiter)
	s.blocked = make(map[string]blockEntry)
	g := &sshGateway{s: s}
	for i := 0; i < sshAuthFailBurst; i++ {
		g.authFailed("203.0.113.9")
	}
	if _, _, blocked := s.isBlocked("203.0.113.9"); blocked {
		t.Fatal("blocked before the budget was spent")
	}
	g.authFailed("203.0.113.9")
	if _, _, blocked := s.isBlocked("203.0.113.9"); !blocked {
		t.Fatal("IP not blocked after exhausting failed-key budget")
	}
}

func TestSSHMeterQuotaAndThrottle(t *testing.T) {
	calls := 0
	m := newSSHMeter(0, 100)
	if err := m.account(context.Background(), 60, func() { calls++ }); err != nil {
		t.Fatal(err)
	}
	if err := m.account(context.Background(), 60, func() { calls++ }); !errors.Is(err, errSSHQuota) {
		t.Fatalf("quota not enforced: %v", err)
	}
	if err := m.account(context.Background(), 1, func() { calls++ }); !errors.Is(err, errSSHQuota) || calls != 1 {
		t.Fatalf("quota callback calls=%d err=%v", calls, err)
	}

	// 64 KiB/s with a 64 KiB burst: 192 KiB must take about 2 s; a cancelled
	// context aborts the wait instead of hanging a stream.
	slow := newSSHMeter(64*1024, 0)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if err := slow.account(ctx, 192*1024, nil); err == nil {
		t.Fatal("throttle did not delay traffic beyond the burst")
	}
}

func TestSplitCommand(t *testing.T) {
	got := splitCommand(`b:u:p  "a:X-Note:hello world" 'k:abc def12' qr`)
	want := []string{"b:u:p", "a:X-Note:hello world", "k:abc def12", "qr"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
}

func TestRenderQR(t *testing.T) {
	q := renderQR("https://abc123.example.test")
	lines := strings.Split(strings.TrimRight(q, "\n"), "\n")
	if len(lines) < 12 || !strings.Contains(q, "█") {
		t.Fatalf("unexpected QR rendering (%d lines)", len(lines))
	}
}

// Options given as the ssh command (Pinggy style) gate traffic before it flows.
func TestSSHCommandOptionsAndTCPAllowlist(t *testing.T) {
	s, addr := sshTestServer(t, nil)
	c, err := sshDial(t, addr, "tcp")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := c.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(conn, conn); _ = conn.Close() }()
		}
	}()
	term, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	out := &lockedBuffer{}
	term.Stdout = out
	if err := term.Start(`w:198.51.100.0/24 qr bogus`); err != nil {
		t.Fatal(err)
	}
	sess := waitSSHSession(t, s, func(*clientSession) bool { return true })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	opts, err := sess.TunnelOptions(ctx)
	cancel()
	if err != nil || len(opts.AllowIPs) != 1 || !opts.QR {
		t.Fatalf("options from command: %+v %v", opts, err)
	}
	// 127.0.0.1 is outside the allowlist: the connection is dropped unanswered.
	pub, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", sess.publicPort), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = pub.SetDeadline(time.Now().Add(3 * time.Second))
	_, _ = pub.Write([]byte("ping\n"))
	if n, _ := pub.Read(make([]byte, 8)); n != 0 {
		t.Fatal("allowlist bypassed on a tcp tunnel")
	}
	_ = pub.Close()
	// The banner reports the bad option and draws the QR code.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && !strings.Contains(out.String(), "unknown option bogus") {
		time.Sleep(20 * time.Millisecond)
	}
	if got := out.String(); !strings.Contains(got, "unknown option bogus") || !strings.Contains(got, "█") || !strings.Contains(got, "tcp://") {
		t.Fatalf("banner: %q", got)
	}
}

func TestSSHInspectorIsVirtualAndLocalOnly(t *testing.T) {
	s, addr := sshTestServer(t, nil)
	c, err := sshDial(t, addr, "someone")
	if err != nil {
		t.Fatal(err)
	}
	serveForwarded(c, "hello")
	if ok, _, err := c.SendRequest("tcpip-forward", true, ssh.Marshal(&tcpipForwardRequest{Addr: "", Port: 80})); err != nil || !ok {
		t.Fatalf("forward: %v %v", ok, err)
	}
	sess := waitSSHSession(t, s, func(*clientSession) bool { return true })
	sess.ObserveRequest(httpproxy.RequestLog{Time: time.Now(), Method: "GET", URI: "/seen", Status: 200})

	httpc := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DialContext: func(context.Context, string, string) (net.Conn, error) { return c.Dial("tcp", "localhost:4300") },
	}}
	resp, err := httpc.Get("http://localhost:4300/api/requests")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), `"/seen"`) || !strings.Contains(string(body), `"anonymous":true`) {
		t.Fatalf("inspector api: %d %s", resp.StatusCode, body)
	}
	// DNS-rebinding style Host is refused.
	req, _ := http.NewRequest("GET", "http://localhost:4300/api/requests", nil)
	req.Host = "attacker.example"
	resp, err = httpc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("rebinding host got %d", resp.StatusCode)
	}
	// Any other -L target is still refused.
	for _, target := range []string{"localhost:4301", "127.0.0.1:8881", "10.0.0.1:4300"} {
		if conn, err := c.Dial("tcp", target); err == nil {
			_ = conn.Close()
			t.Fatalf("-L %s accepted", target)
		}
	}
}

func TestSSHTLSModeRequiresAccount(t *testing.T) {
	s, addr := sshTestServer(t, nil)
	s.httpProxy.Demux = true
	anon, err := sshDial(t, addr, "tls")
	if err != nil {
		t.Fatal(err)
	}
	if ok, _, _ := anon.SendRequest("tcpip-forward", true, ssh.Marshal(&tcpipForwardRequest{Port: 443})); ok {
		t.Fatal("anonymous tls tunnel accepted")
	}
	acct, err := sshDial(t, addr, "tls+"+sshTestKey)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _, err := acct.SendRequest("tcpip-forward", true, ssh.Marshal(&tcpipForwardRequest{Addr: "mytls", Port: 443})); err != nil || !ok {
		t.Fatalf("account tls tunnel: %v %v", ok, err)
	}
	sess := waitSSHSession(t, s, func(c *clientSession) bool { return c.protocol == "tls" })
	if !sess.TLSPassthrough() || sess.subdomain != "mytls" || sess.AbuseWarning() {
		t.Fatalf("tls session: passthrough=%v sub=%q", sess.TLSPassthrough(), sess.subdomain)
	}
}

type lockedBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func TestSSHDocsPlaceholders(t *testing.T) {
	s := sessionTestServer()
	s.cfg = &config.Config{Server: config.ServerConfig{HTTPPort: 443}}
	if got := s.sshPortFlag(); got != "-p 443 " {
		t.Fatalf("disabled default: %q", got)
	}
	if sshStateText(s.sshFingerprint()) != "off" || sshFingerprintText(s.sshFingerprint()) != "n/a" {
		t.Fatal("disabled gateway must render as off")
	}
	s.cfg.SSH = config.SSHConfig{Port: 2222}
	if got := s.sshPortFlag(); got != "-p 2222 " {
		t.Fatalf("dedicated port: %q", got)
	}
	s.cfg.SSH.OnHTTPSPort = true // the HTTPS port is preferred: it passes strict firewalls
	if got := s.sshPortFlag(); got != "-p 443 " {
		t.Fatalf("on https: %q", got)
	}
	s.cfg.SSH = config.SSHConfig{Port: 22}
	if got := s.sshPortFlag(); got != "" {
		t.Fatalf("port 22 needs no flag: %q", got)
	}
	s.sshGateway = &sshGateway{fingerprint: "SHA256:abc"}
	if sshStateText(s.sshFingerprint()) != "on" || s.sshOverview()["fingerprint"] != "SHA256:abc" {
		t.Fatal("enabled gateway not reported")
	}
}
