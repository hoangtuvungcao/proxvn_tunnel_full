package http

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseTunnelOptions(t *testing.T) {
	o, problems := ParseTunnelOptions([]string{
		"b:alice:s3cret", "k:token-123456", "w:203.0.113.0/24,198.51.100.7", "a:X-Env:dev", "u:Host:app.local",
		"r:Cookie", "co", "x:xff:X-Client", "x:localtls:api.local", "x:passpreflight", "qr", "x:nolog", "x:https",
		"bogus", "b:nopass", "k:short", "w:not-an-ip", "a:Bad Header:x", "u:" + RealIPHeader + ":1.2.3.4",
	})
	if len(o.BasicAuth) != 1 || o.BasicAuth[0] != (BasicCredential{"alice", "s3cret"}) || len(o.BearerKeys) != 1 {
		t.Fatalf("auth: %+v %+v", o.BasicAuth, o.BearerKeys)
	}
	if len(o.AllowIPs) != 2 || !o.AllowsIP("203.0.113.99") || !o.AllowsIP("::ffff:198.51.100.7") || o.AllowsIP("198.51.100.8") {
		t.Fatalf("allowlist: %v", o.AllowIPs)
	}
	if !o.CORS || !o.PassPreflight || !o.QR || !o.NoLog || !o.LocalTLS || o.LocalSNI != "api.local" || o.ClientIPHdr != "X-Client" {
		t.Fatalf("flags: %+v", o)
	}
	if len(problems) != 6 {
		t.Fatalf("want 6 problems (bogus, b:, k:, w:, header, internal header), got %q", problems)
	}
	if empty, p := ParseTunnelOptions(nil); empty.HasAuth() || len(p) != 0 || !empty.AllowsIP("1.2.3.4") {
		t.Fatal("defaults must allow everyone")
	}
}

type optSession struct {
	warnTestSession
	opts *TunnelOptions
	mu   sync.Mutex
	logs []RequestLog
}

func (s *optSession) TunnelOptions(context.Context) (*TunnelOptions, error) { return s.opts, nil }
func (s *optSession) WantsRequestLog() bool                                 { return true }
func (s *optSession) ObserveRequest(l RequestLog) {
	s.mu.Lock()
	s.logs = append(s.logs, l)
	s.mu.Unlock()
}

func optFront(t *testing.T, args ...string) (*HTTPProxyServer, *optSession) {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b strings.Builder
		b.WriteString("APP host=" + r.Host)
		for _, h := range []string{"Authorization", "X-Env", "Cookie", "X-Client", "X-Forwarded-For"} {
			b.WriteString(" " + h + "=" + r.Header.Get(h))
		}
		_, _ = io.WriteString(w, b.String())
	}))
	t.Cleanup(upstream.Close)
	o, _ := ParseTunnelOptions(args)
	p := NewHTTPProxyServer(nil, "example.test", "example.test", 443, nil, nil)
	sess := &optSession{warnTestSession: warnTestSession{localTestSession: localTestSession{target: upstream.Listener.Addr().String()}, key: "k"}, opts: o}
	if err := p.RegisterClient("opt01", sess); err != nil {
		t.Fatal(err)
	}
	return p, sess
}

func visit(p *HTTPProxyServer, method, path string, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://opt01.example.test"+path, nil)
	r.RemoteAddr = "203.0.113.7:4444"
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	return serve(p, r)
}

func TestTunnelBasicAndBearerAuth(t *testing.T) {
	p, sess := optFront(t, "b:alice:s3cret", "k:token-123456")
	if w := visit(p, "GET", "/", nil); w.Code != http.StatusUnauthorized || !strings.Contains(w.Header().Get("WWW-Authenticate"), "Basic") {
		t.Fatalf("no credentials: %d %q", w.Code, w.Header())
	}
	bad := "Basic " + base64.StdEncoding.EncodeToString([]byte("alice:wrong"))
	if w := visit(p, "GET", "/", map[string]string{"Authorization": bad}); w.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password accepted: %d", w.Code)
	}
	good := "Basic " + base64.StdEncoding.EncodeToString([]byte("alice:s3cret"))
	w := visit(p, "GET", "/", map[string]string{"Authorization": good})
	if !strings.HasPrefix(w.Body.String(), "APP") || !strings.Contains(w.Body.String(), "Authorization= ") {
		t.Fatalf("basic auth: %q (tunnel credentials must not reach the app)", w.Body.String())
	}
	if w := visit(p, "GET", "/", map[string]string{"Authorization": "Bearer token-123456"}); !strings.HasPrefix(w.Body.String(), "APP") {
		t.Fatalf("bearer: %d", w.Code)
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if len(sess.logs) != 4 || sess.logs[0].Status != 401 || sess.logs[0].Note == "" || sess.logs[2].Status != 200 {
		t.Fatalf("request log: %+v", sess.logs)
	}
	if sess.logs[2].ReqHeaders.Get(RealIPHeader) != "" {
		t.Fatal("internal header leaked into the owner's log")
	}
}

func TestTunnelIPAllowlistAndHeaderRules(t *testing.T) {
	p, _ := optFront(t, "w:198.51.100.0/24", "a:X-Env:dev", "u:Host:app.local", "r:Cookie", "x:xff:X-Client")
	if w := visit(p, "GET", "/", nil); w.Code != http.StatusForbidden {
		t.Fatalf("IP outside allowlist: %d", w.Code)
	}
	p, _ = optFront(t, "w:203.0.113.0/24", "a:X-Env:dev", "u:Host:app.local", "r:Cookie", "x:xff:X-Client")
	got := visit(p, "GET", "/", map[string]string{"Cookie": "secret=1"}).Body.String()
	for _, want := range []string{"host=app.local", "X-Env=dev", "Cookie= ", "X-Client=203.0.113.7", "X-Forwarded-For=203.0.113.7"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
}

func TestTunnelCORS(t *testing.T) {
	p, _ := optFront(t, "co", "k:token-123456", "x:passpreflight")
	w := visit(p, "OPTIONS", "/api", map[string]string{"Origin": "https://ui.example", "Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": "content-type"})
	if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != "https://ui.example" || w.Header().Get("Access-Control-Allow-Headers") != "content-type" {
		t.Fatalf("preflight: %d %v", w.Code, w.Header())
	}
	w = visit(p, "GET", "/api", map[string]string{"Origin": "https://ui.example"})
	if w.Code != http.StatusUnauthorized || w.Header().Get("Access-Control-Allow-Origin") != "https://ui.example" {
		t.Fatalf("401 must be readable cross-origin: %d %v", w.Code, w.Header())
	}
	w = visit(p, "GET", "/api", map[string]string{"Origin": "https://ui.example", "Authorization": "Bearer token-123456"})
	if got := w.Header().Values("Access-Control-Allow-Origin"); len(got) != 1 || got[0] != "https://ui.example" {
		t.Fatalf("CORS on proxied response: %q", got)
	}
}

func TestTunnelLocalTLS(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "TLS-APP sni="+r.TLS.ServerName)
	}))
	defer upstream.Close()
	o, _ := ParseTunnelOptions([]string{"x:localtls:api.local"})
	p := NewHTTPProxyServer(nil, "example.test", "example.test", 443, nil, nil)
	sess := &optSession{warnTestSession: warnTestSession{localTestSession: localTestSession{target: upstream.Listener.Addr().String()}, key: "k"}, opts: o}
	if err := p.RegisterClient("opt01", sess); err != nil {
		t.Fatal(err)
	}
	if got := visit(p, "GET", "/", nil).Body.String(); got != "TLS-APP sni=api.local" {
		t.Fatalf("local TLS: %q", got)
	}
}

// ---- demux on the HTTPS port ----------------------------------------------

type passSession struct {
	localTestSession
}

func (s *passSession) TLSPassthrough() bool { return true }

func TestDemuxRoutesSSHPassthroughAndHTTPS(t *testing.T) {
	// Owner's own TLS server behind a passthrough tunnel.
	owner := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "OWNER-TLS")
	}))
	defer owner.Close()

	certs := testCertReloader(t)
	p := NewHTTPProxyServer(certs, "example.test", "example.test", 0, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "SITE")
	}), nil)
	sshGot := make(chan string, 1)
	p.Demux = true
	p.SSHHandoff = func(c net.Conn) {
		_ = c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		line, _ := bufio.NewReader(c).ReadString('\n')
		sshGot <- line
		_ = c.Close()
	}
	if err := p.RegisterClient("pass01", &passSession{localTestSession{target: owner.Listener.Addr().String()}}); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p.httpServer = &http.Server{Handler: http.HandlerFunc(p.handleRequest), TLSConfig: &tls.Config{GetCertificate: certs.GetCertificate}}
	go func() {
		_ = p.httpServer.ServeTLS(newDemuxListener(&limitedListener{Listener: ln, guard: p.connections}, p), "", "")
	}()
	defer p.httpServer.Close()
	addr := ln.Addr().String()

	// 1. SSH banner → handoff.
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(c, "SSH-2.0-OpenSSH_9.6\r\n")
	select {
	case got := <-sshGot:
		if !strings.HasPrefix(got, "SSH-2.0-OpenSSH") {
			t.Fatalf("handoff got %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("SSH connection was not handed off")
	}
	_ = c.Close()

	// 1b. A silent client (server-speaks-first, e.g. ssh-keyscan) → SSH.
	silent, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	select {
	case got := <-sshGot:
		if got != "" || time.Since(start) < demuxSilentIsSSH/2 {
			t.Fatalf("silent client: %q after %v", got, time.Since(start))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("silent client was not handed to SSH")
	}
	_ = silent.Close()

	// 2. TLS with the passthrough SNI → owner's certificate, not ours.
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
		},
		// #nosec G402 -- test: inspect which certificate answered
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}}
	resp, err := client.Get("https://pass01.example.test/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(body) != "OWNER-TLS" || resp.TLS.PeerCertificates[0].Subject.Organization[0] != "Acme Co" {
		t.Fatalf("passthrough: %q %v", body, resp.TLS.PeerCertificates[0].Subject)
	}

	// 3. Normal HTTPS to the site still terminates at the proxy.
	resp, err = client.Get("https://example.test/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(body) != "SITE" {
		t.Fatalf("site: %q", body)
	}
}

func testCertReloader(t *testing.T) *CertReloader {
	t.Helper()
	dir := t.TempDir()
	certFile, keyFile := dir+"/c.pem", dir+"/k.pem"
	if err := WriteSelfSignedCert(certFile, keyFile, []string{"example.test", "*.example.test"}); err != nil {
		t.Fatal(err)
	}
	r, err := NewCertReloader(certFile, keyFile)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Record lengths whose low byte overlaps the 5-byte header length must not be
// mis-parsed (regression: operator precedence in the length computation).
func TestPeekSNIAllRecordLengths(t *testing.T) {
	// ALPN names are at most 255 bytes; padding them walks the record length
	// through every low-byte value.
	for pad := 1; pad <= 255; pad += 3 {
		c, s := net.Pipe()
		_ = s.SetReadDeadline(time.Now().Add(3 * time.Second))
		// #nosec G402 -- test client
		go func() {
			_ = tls.Client(c, &tls.Config{ServerName: "abc.example.test", InsecureSkipVerify: true, NextProtos: []string{strings.Repeat("p", pad)}}).Handshake()
		}()
		buf := make([]byte, maxClientHello)
		n, err := io.ReadAtLeast(s, buf, 5)
		_ = s.Close()
		_ = c.Close()
		if err != nil {
			t.Fatalf("pad %d: no ClientHello: %v", pad, err)
		}
		if got := peekSNI(bufio.NewReader(strings.NewReader(string(buf[:n])))); got != "abc.example.test" {
			t.Fatalf("pad %d (record %d bytes): got %q", pad, n, got)
		}
	}
}
