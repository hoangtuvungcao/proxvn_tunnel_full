package http

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestFrontDoorRejectsExcessInFlightRequests(t *testing.T) {
	for _, tc := range []struct {
		name              string
		global, visitor   int
		firstIP, secondIP string
		want              int
	}{
		{"visitor bound", 3, 1, "203.0.113.1:1", "203.0.113.1:2", http.StatusTooManyRequests},
		{"global bound", 1, 3, "203.0.113.1:1", "203.0.113.2:2", http.StatusServiceUnavailable},
		{"IPv6 prefix bound", 3, 1, "[2001:db8:1:2::1]:1", "[2001:db8:1:2::2]:2", http.StatusTooManyRequests},
		{"mapped IPv4 bound", 3, 1, "203.0.113.1:1", "[::ffff:203.0.113.1]:2", http.StatusTooManyRequests},
	} {
		t.Run(tc.name, func(t *testing.T) {
			started := make(chan struct{})
			release := make(chan struct{})
			var releaseOnce sync.Once
			unblock := func() { releaseOnce.Do(func() { close(release) }) }
			defer unblock()
			p := NewHTTPProxyServer(nil, "example.test", "example.test", 443, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/hold" {
					close(started)
					<-release
				}
				w.WriteHeader(http.StatusNoContent)
			}), nil)
			p.requests = newAdmissionGuard(tc.global, tc.visitor)
			first := httptest.NewRequest(http.MethodGet, "https://example.test/hold", nil)
			first.RemoteAddr = tc.firstIP
			done := make(chan struct{})
			go func() {
				defer close(done)
				p.handleRequest(httptest.NewRecorder(), first)
			}()
			select {
			case <-started:
			case <-time.After(5 * time.Second):
				t.Fatal("first request did not enter site handler")
			}
			second := httptest.NewRequest(http.MethodGet, "https://example.test/", nil)
			second.RemoteAddr = tc.secondIP
			w := httptest.NewRecorder()
			p.handleRequest(w, second)
			if w.Code != tc.want || w.Header().Get("Retry-After") == "" || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("rejection: status=%d headers=%v", w.Code, w.Header())
			}
			unblock()
			<-done
			w = httptest.NewRecorder()
			p.handleRequest(w, second)
			if w.Code != http.StatusNoContent {
				t.Fatalf("reservation not released after response: %d", w.Code)
			}
			if len(p.requests.visitors) != 0 || p.requests.active != 0 {
				t.Fatalf("inactive visitors retained: %+v", p.requests)
			}
		})
	}
}

func TestRejectRequestUsesBrandedPageForBrowser(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "https://example.test/", nil)
	r.Header.Set("Accept", "text/html,application/xhtml+xml")
	r.Header.Set("Accept-Language", "vi,en;q=0.8")
	w := httptest.NewRecorder()
	rejectRequest(w, r, http.StatusServiceUnavailable, "example.test")

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusServiceUnavailable)
	}
	if got := w.Header().Get("Retry-After"); got != "1" {
		t.Fatalf("Retry-After = %q, want 1", got)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if got := w.Header().Get("Content-Type"); !strings.Contains(got, "text/html") {
		t.Fatalf("browser Content-Type = %q, want HTML", got)
	}
	body := w.Body.String()
	if strings.Contains(body, "%!") {
		t.Fatal("error page template contains an unexpanded format placeholder")
	}
	for _, want := range []string{"Dịch vụ tạm thời quá tải", "ProxVN", "#141414"} {
		if !strings.Contains(body, want) {
			t.Errorf("branded HTML error missing %q", want)
		}
	}
	if strings.Contains(body, "linearGradient") || strings.Contains(body, "cloudflare.com") {
		t.Fatal("error page contains stale or third-party branding")
	}
}

func TestRejectRequestKeepsNonHTMLResponse(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "https://example.test/api", nil)
	r.Header.Set("Accept", "application/json")
	w := httptest.NewRecorder()
	rejectRequest(w, r, http.StatusServiceUnavailable, "example.test")
	if w.Code != http.StatusServiceUnavailable || strings.Contains(w.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("non-HTML rejection changed response: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
}

func TestFrontDoorRateLimitCoversAllHostsAndPlainRedirects(t *testing.T) {
	for _, tc := range []struct {
		name, url, peer, proto string
		plain                  bool
	}{
		{"site", "https://example.test/", "203.0.113.10:1", "", false},
		{"offline tunnel", "https://offline.example.test/", "203.0.113.10:1", "", false},
		{"unknown host", "https://unrelated.test/", "203.0.113.10:1", "", false},
		{"plain redirect", "http://example.test/", "203.0.113.10:1", "", true},
		{"plain edge HTTPS", "http://example.test/", "173.245.48.1:1", "https", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := NewHTTPProxyServer(nil, "example.test", "example.test", 443, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				t.Error("rate-limited request reached the site")
			}), nil)
			calls := 0
			p.AllowVisitor = func(ip string) bool {
				calls++
				if ip != remoteIP(tc.peer).String() {
					t.Errorf("spoofed identity reached limiter: %s", ip)
				}
				return false
			}
			r := httptest.NewRequest(http.MethodGet, tc.url, nil)
			r.RemoteAddr = tc.peer
			r.Header.Set(RealIPHeader, "127.0.0.1")
			r.Header.Set("X-Real-IP", "127.0.0.1")
			r.Header.Set("X-Forwarded-For", "127.0.0.1")
			r.Header.Set("X-Forwarded-Proto", tc.proto)
			w := httptest.NewRecorder()
			if tc.plain {
				p.handlePlainHTTP(w, r)
			} else {
				p.handleRequest(w, r)
			}
			if w.Code != http.StatusTooManyRequests || calls != 1 {
				t.Fatalf("status=%d limiter calls=%d", w.Code, calls)
			}
			if len(p.requests.visitors) != 0 || p.requests.active != 0 {
				t.Fatal("rate-limit rejection leaked a reservation")
			}
		})
	}
}

func TestMalformedBridgeIdentityNeverBecomesLocal(t *testing.T) {
	p := NewHTTPProxyServer(nil, "example.test", "example.test", 443, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := net.ParseIP(r.Header.Get(RealIPHeader))
		if ip == nil || ip.IsLoopback() {
			t.Errorf("malformed bridge identity fell back to local peer: %v", r.Header)
		}
		w.WriteHeader(http.StatusNoContent)
	}), nil)
	r := httptest.NewRequest(http.MethodGet, "https://example.test/", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("X-Real-IP", "unparseable")
	p.handleRequest(httptest.NewRecorder(), r)
}

type addressedConn struct {
	net.Conn
	addr net.Addr
}

func (c *addressedConn) RemoteAddr() net.Addr { return c.addr }

func testPeerConn(t *testing.T, ip string) net.Conn {
	t.Helper()
	left, right := net.Pipe()
	t.Cleanup(func() { _ = left.Close(); _ = right.Close() })
	return &addressedConn{Conn: left, addr: &net.TCPAddr{IP: net.ParseIP(ip), Port: 1234}}
}

func TestConnectionAdmissionBoundsAndReleases(t *testing.T) {
	g := newConnectionGuard(3, 1)
	first, ok := g.wrap(testPeerConn(t, "203.0.113.10"))
	if !ok {
		t.Fatal("first connection rejected")
	}
	if _, ok := g.wrap(testPeerConn(t, "203.0.113.10")); ok {
		t.Fatal("same peer bypassed connection bound")
	}
	// Edges aggregate visitors, but still count toward the hard global limit.
	edge1, ok := g.wrap(testPeerConn(t, "173.245.48.1"))
	if !ok {
		t.Fatal("edge connection rejected")
	}
	edge2, ok := g.wrap(testPeerConn(t, "173.245.48.1"))
	if !ok {
		t.Fatal("trusted edge was penalized by per-peer bound")
	}
	if _, ok := g.wrap(testPeerConn(t, "198.51.100.10")); ok {
		t.Fatal("global connection bound bypassed")
	}
	_ = first.Close()
	_ = first.Close()
	replacement, ok := g.wrap(testPeerConn(t, "203.0.113.10"))
	if !ok {
		t.Fatal("closing connection did not release reservation")
	}
	_ = replacement.Close()
	_ = edge1.Close()
	_ = edge2.Close()
	if g.active != 0 || len(g.peers) != 0 {
		t.Fatalf("connections retained after close: %+v", g)
	}
}

func TestLimitedListenerDropsRejectedConnectionsBeforeServing(t *testing.T) {
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	g := newConnectionGuard(1, 1)
	listener := &limitedListener{Listener: raw, guard: g}
	client1, err := net.Dial("tcp", raw.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client1.Close()
	accepted1, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer accepted1.Close()
	result := make(chan net.Conn, 1)
	go func() {
		conn, _ := listener.Accept()
		result <- conn
	}()
	client2, err := net.Dial("tcp", raw.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client2.Close()
	_ = client2.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := client2.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("rejected connection remained open: %v", err)
	}
	_ = accepted1.Close()
	client3, err := net.Dial("tcp", raw.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client3.Close()
	select {
	case accepted3 := <-result:
		if accepted3 == nil {
			t.Fatal("listener failed after rejecting excess connection")
		}
		_ = accepted3.Close()
	case <-time.After(3 * time.Second):
		t.Fatal("listener did not resume after a reservation was released")
	}
}

func TestConnectionGuardReclaimsIdleKeepAlivesAtCapacity(t *testing.T) {
	g := newConnectionGuard(2, 8)
	busy, ok := g.wrap(testPeerConn(t, "173.245.48.1"))
	if !ok {
		t.Fatal("first edge connection rejected")
	}
	idle, ok := g.wrap(testPeerConn(t, "173.245.48.1"))
	if !ok {
		t.Fatal("second edge connection rejected")
	}
	g.connState(busy, http.StateActive)
	if _, ok := g.wrap(testPeerConn(t, "173.245.48.2")); ok {
		t.Fatal("admitted past the bound with no idle connection to reclaim")
	}
	g.connState(idle, http.StateIdle)
	fresh, ok := g.wrap(testPeerConn(t, "173.245.48.2"))
	if !ok {
		t.Fatal("an idle keep-alive blocked a new connection at capacity")
	}
	if !idle.(*limitedConn).released {
		t.Fatal("idle connection was not closed to make room")
	}
	if g.active != 2 || len(g.idle) != 0 {
		t.Fatalf("accounting after reclaim: active=%d idle=%d", g.active, len(g.idle))
	}
	g.connState(idle, http.StateIdle) // late state change for a closed conn
	if len(g.idle) != 0 {
		t.Fatal("closed connection re-entered the idle set")
	}
	_ = busy.Close()
	_ = fresh.Close()
	if g.active != 0 {
		t.Fatalf("connections retained after close: active=%d", g.active)
	}
}
