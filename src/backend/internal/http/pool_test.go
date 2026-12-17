package http

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type poolSession struct {
	localTestSession
	id, pool string
	open     func(ctx context.Context) (net.Conn, error)
}

func (s *poolSession) GetID() string       { return s.id }
func (s *poolSession) Pool() (string, int) { return s.pool, 3 }
func (s *poolSession) OpenStream(ctx context.Context) (net.Conn, error) {
	if s.open != nil {
		return s.open(ctx)
	}
	return s.localTestSession.OpenStream(ctx)
}

func machine(t *testing.T, name string) *poolSession {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_, _ = io.WriteString(w, name+":"+string(b))
	}))
	t.Cleanup(up.Close)
	return &poolSession{localTestSession: localTestSession{target: up.Listener.Addr().String()}, id: name, pool: "link:1"}
}

func poolFront(t *testing.T, members ...*poolSession) (*HTTPProxyServer, func(body string) string) {
	p := NewHTTPProxyServer(nil, "example.test", "example.test", 443, nil, nil)
	for _, m := range members {
		if err := p.RegisterClient("svc", m); err != nil {
			t.Fatal(err)
		}
	}
	front := httptest.NewServer(http.HandlerFunc(p.handleRequest))
	t.Cleanup(front.Close)
	return p, func(body string) string {
		var rd io.Reader
		method := http.MethodGet
		if body != "" {
			rd, method = strings.NewReader(body), http.MethodPost
		}
		req, _ := http.NewRequest(method, front.URL, rd)
		req.Host = "svc.example.test"
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			return resp.Status
		}
		return string(b)
	}
}

func TestStandbyTakesOverWhenThePrimaryLeaves(t *testing.T) {
	a, b, c := machine(t, "a"), machine(t, "b"), machine(t, "c")
	p, get := poolFront(t, a, b, c)
	if err := p.RegisterClient("svc", machine(t, "d")); err == nil {
		t.Fatal("more connections than the pool allows")
	}
	if got := get(""); got != "a:" {
		t.Fatalf("primary does not serve: %q", got)
	}
	p.UnregisterClient("svc", b) // a standby leaving changes nothing
	if got := get(""); got != "a:" {
		t.Fatalf("got %q", got)
	}
	p.UnregisterClient("svc", a)
	if got := get(""); got != "c:" {
		t.Fatalf("standby did not take over: %q", got)
	}
	p.UnregisterClient("svc", a) // twice is harmless
	if n := len(p.Sessions("svc")); n != 1 {
		t.Fatalf("%d sessions", n)
	}
	p.UnregisterClient("svc", c)
	if p.IsRegistered("svc") || len(p.standby) != 0 {
		t.Fatal("name still registered")
	}
}

func TestOnlyTheSamePoolSharesAName(t *testing.T) {
	a := machine(t, "a")
	p, _ := poolFront(t, a)
	other := machine(t, "x")
	other.pool = "link:2"
	plain := machine(t, "y")
	plain.pool = ""
	for _, s := range []*poolSession{other, plain} {
		if p.RegisterClient("svc", s) == nil {
			t.Fatalf("%s joined a name of somebody else", s.id)
		}
	}
	if p.RegisterClient("svc", &localTestSession{target: "127.0.0.1:1"}) == nil {
		t.Fatal("an ordinary session joined")
	}
}

func TestFailoverKeepsTheRequest(t *testing.T) {
	a, b := machine(t, "a"), machine(t, "b")
	down := true
	tries := 0
	a.open = func(ctx context.Context) (net.Conn, error) {
		tries++
		if down {
			return nil, errors.New("app is off")
		}
		return a.localTestSession.OpenStream(ctx)
	}
	p, send := poolFront(t, a, b)
	if got := send("order 1"); got != "b:order 1" {
		t.Fatalf("got %q", got)
	}
	if got := send("order 2"); got != "b:order 2" || tries != 1 {
		t.Fatalf("got %q after %d tries: a failed machine is asked again at once", got, tries)
	}
	// back after the pause
	down = false
	p.subdomains["svc"].suspect.until.Store(time.Now().Add(-time.Second).UnixNano())
	if got := send("order 3"); got != "a:order 3" {
		t.Fatalf("got %q", got)
	}
	if !p.subdomains["svc"].suspect.Usable() {
		t.Fatal("still suspected after it answered")
	}
	// nobody left: the usual page, once
	down = true
	a.transportReset(p)
	b.open = a.open
	b.transportReset(p)
	if got := send("order 4"); !strings.HasPrefix(got, "503") {
		t.Fatalf("got %q", got)
	}
}

func (s *poolSession) transportReset(p *HTTPProxyServer) {
	for _, r := range append([]*tunnelRoute{p.subdomains["svc"]}, p.standby["svc"]...) {
		r.transport.CloseIdleConnections()
	}
}

// A machine that cut the line after it got the request may have acted on
// it: the request must not be sent to another one.
func TestNoSecondDeliveryOnceSent(t *testing.T) {
	a, b := machine(t, "a"), machine(t, "b")
	a.open = func(context.Context) (net.Conn, error) {
		c, s := net.Pipe()
		go func() {
			buf := make([]byte, 4096)
			_, _ = s.Read(buf)
			_ = s.Close()
		}()
		return c, nil
	}
	_, send := poolFront(t, a, b)
	if got := send("pay"); !strings.HasPrefix(got, "503") {
		t.Fatalf("got %q", got)
	}
}

func TestSilentMachineIsGivenUpEarly(t *testing.T) {
	a, b := machine(t, "a"), machine(t, "b")
	a.open = func(ctx context.Context) (net.Conn, error) { <-ctx.Done(); return nil, ctx.Err() }
	_, send := poolFront(t, a, b)
	start := time.Now()
	if got := send(""); got != "b:" || time.Since(start) > 2*standbyDialWait {
		t.Fatalf("got %q after %v", got, time.Since(start))
	}
	start = time.Now()
	if got := send(""); got != "b:" || time.Since(start) > time.Second {
		t.Fatalf("second request waited %v (%q)", time.Since(start), got)
	}
}

func TestOverflowGoesToTheStandby(t *testing.T) {
	a, b := machine(t, "a"), machine(t, "b")
	p, send := poolFront(t, a, b)
	for i := 0; i < maxTunnelRequests; i++ {
		p.subdomains["svc"].active <- struct{}{}
	}
	if got := send("x"); got != "b:x" {
		t.Fatalf("got %q", got)
	}
}

func TestLargeUploadThroughAPool(t *testing.T) {
	a, b := machine(t, "a"), machine(t, "b")
	a.open = func(context.Context) (net.Conn, error) { return nil, errors.New("off") }
	_, send := poolFront(t, a, b)
	big := string(bytes.Repeat([]byte("z"), 3<<20))
	if got := send(big); got != "b:"+big {
		t.Fatalf("upload damaged: %d bytes", len(got))
	}
}

// A WAF edge asks for a name whose machines are all away: the website is
// down (503, a bare line the edge replaces), not gone. Anyone else learns
// nothing about the name.
func TestEdgeSeesOfflineAsTemporary(t *testing.T) {
	p := NewHTTPProxyServer(nil, "example.test", "example.test", 443, nil, nil)
	p.EdgeGate = func(r *http.Request, _ string) bool { return r.Header.Get(EdgeHeader) == "good" }
	for sig, want := range map[string]int{"good": 503, "forged": 404, "": 404} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = "svc.example.test"
		r.Header.Set("Accept", "text/html")
		if sig != "" {
			r.Header.Set(EdgeHeader, sig)
		}
		w := httptest.NewRecorder()
		p.handleRequest(w, r)
		if w.Code != want || strings.Contains(w.Body.String(), "<html") == (sig == "good") {
			t.Errorf("%q: %d %.80s", sig, w.Code, w.Body)
		}
	}
}

// What a WAF edge signed has passed its limits already: ours per visitor
// must not cut a page with many images short, and the app sees the visitor.
func TestEdgeTrafficHasItsOwnLimits(t *testing.T) {
	var seen string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Get("X-Forwarded-For") + "|" + r.Header.Get(EdgeHeader)
	}))
	defer up.Close()
	p := NewHTTPProxyServer(nil, "example.test", "example.test", 443, nil, nil)
	p.EdgeGate = func(r *http.Request, sub string) bool { return r.Header.Get(EdgeHeader) == "for-"+sub }
	p.AllowVisitor = func(string) bool { return false } // every visitor is over the limit
	if err := p.RegisterClient("svc", &edgeSession{&poolSession{localTestSession: localTestSession{target: up.Listener.Addr().String()}, id: "a"}}); err != nil {
		t.Fatal(err)
	}
	if err := p.RegisterClient("plain", &poolSession{localTestSession: localTestSession{target: up.Listener.Addr().String()}, id: "p"}); err != nil {
		t.Fatal(err)
	}
	p.Blocked = func(ip string) bool { return ip == "9.9.9.9" }
	ask := func(host, sig string) int {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host, r.RemoteAddr = host, "198.51.100.7:4000"
		r.Header.Set(EdgeHeader, sig)
		r.Header.Set("X-Real-IP", "8.8.4.4")
		w := httptest.NewRecorder()
		p.handleRequest(w, r)
		return w.Code
	}
	if c := ask("svc.example.test", "for-svc"); c != 200 || seen != "8.8.4.4|" {
		t.Fatalf("%d, the app saw %q", c, seen)
	}
	for _, x := range [][2]string{{"plain.example.test", "for-plain"}, {"svc.example.test", "for-other"}, {"example.test", "for-svc"}, {"other.example.test", "for-svc"}} {
		if c := ask(x[0], x[1]); c != 429 {
			t.Errorf("%v: %d", x, c)
		}
	}
	{
		r := httptest.NewRequest("GET", "/", nil)
		r.Host, r.RemoteAddr = "svc.example.test", "198.51.100.7:4000"
		r.Header.Set(EdgeHeader, "for-svc")
		r.Header.Set("X-Real-IP", "9.9.9.9")
		w := httptest.NewRecorder()
		p.handleRequest(w, r)
		if w.Code != 403 {
			t.Errorf("a blocked address got in through the edge: %d", w.Code)
		}
	}
	g := p.connections
	g.maxPeer = 1
	open := func(ip string) bool {
		a, b := net.Pipe()
		t.Cleanup(func() { a.Close(); b.Close() })
		_, ok := g.wrap(peerConn{a, ip})
		return ok
	}
	if !open("198.51.100.7") || !open("198.51.100.7") {
		t.Error("the edge is held to one visitor's connections")
	}
	if !open("198.51.100.8") || open("198.51.100.8") {
		t.Error("a visitor got the edge's allowance")
	}
}

type peerConn struct {
	net.Conn
	ip string
}

func (c peerConn) RemoteAddr() net.Addr { return &net.TCPAddr{IP: net.ParseIP(c.ip), Port: 1} }

type mutedSession struct {
	*poolSession
	silent atomic.Bool
}

func (m *mutedSession) Silent() bool { return m.silent.Load() }

// The machine took the request and then lost power: a GET moves on, a POST
// may have been carried out and does not, and an answer that has begun is
// left alone.
func TestSilentMachineLosesWhatItTook(t *testing.T) {
	took := make(chan string, 4)
	hang := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // else the server does not notice a closed connection
		took <- r.Method
		if r.URL.Path == "/begun" {
			w.(http.Flusher).Flush()
			time.Sleep(5 * time.Second)
			_, _ = io.WriteString(w, "late")
			return
		}
		<-r.Context().Done()
	}))
	defer hang.Close()
	dead := &mutedSession{poolSession: &poolSession{localTestSession: localTestSession{target: hang.Listener.Addr().String()}, id: "dead", pool: "link:1"}}
	p := NewHTTPProxyServer(nil, "example.test", "example.test", 443, nil, nil)
	if err := p.RegisterClient("svc", dead); err != nil {
		t.Fatal(err)
	}
	if err := p.RegisterClient("svc", machine(t, "b")); err != nil {
		t.Fatal(err)
	}
	front := httptest.NewServer(http.HandlerFunc(p.handleRequest))
	defer front.Close()
	do := func(method, path string, wait time.Duration) string {
		ctx, cancel := context.WithTimeout(context.Background(), wait)
		defer cancel()
		var body io.Reader
		if method == "POST" {
			body = strings.NewReader("x")
		}
		req, _ := http.NewRequestWithContext(ctx, method, front.URL+path, body)
		req.Host = "svc.example.test"
		go func() { <-took; time.Sleep(100 * time.Millisecond); dead.silent.Store(true) }()
		defer dead.silent.Store(false)
		defer p.subdomains["svc"].suspect.Clear()
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return "waited"
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}
	if got := do("GET", "/begun", 9*time.Second); got != "late" {
		t.Errorf("an answer under way was cut: %q", got)
	}
	if got := do("GET", "/", 8*time.Second); got != "b:" {
		t.Errorf("GET: %q", got)
	}
	if got := do("POST", "/", 5*time.Second); got != "waited" {
		t.Errorf("POST was sent twice: %q", got)
	}
}

type edgeSession struct{ *poolSession }

func (edgeSession) EdgeOnly() bool { return true }

// Traffic through the WAF cannot take the places of everything else.
func TestEdgeLeavesRoomForOthers(t *testing.T) {
	g := newAdmissionGuard(100, 10)
	n := 0
	for ; n < 200; n++ {
		if _, st := g.acquireEdge(); st != 0 {
			break
		}
	}
	if _, st := g.acquire("9.9.9.9"); st != 0 || n != 75 {
		t.Errorf("%d edge requests, then %d for a visitor", n, st)
	}
}
