package http

import (
	"crypto/tls"
	"log"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	maxFrontDoorConnections = 4096
	maxPeerConnections      = 128
	maxFrontDoorRequests    = 2048
	maxVisitorRequests      = 64
	maxTunnelRequests       = 256
)

// admissionGuard bounds work before entering a site handler or tunnel. Only
// active visitors are retained, so rotating addresses cannot grow a rate table.
// A reservation lives for the entire response, including SSE and WebSockets.
type admissionGuard struct {
	mu         sync.Mutex
	active     int
	edge       int // of active: signed by a WAF edge
	visitors   map[string]int
	maxActive  int
	maxVisitor int
}

func newAdmissionGuard(maxActive, maxVisitor int) *admissionGuard {
	return &admissionGuard{visitors: make(map[string]int), maxActive: maxActive, maxVisitor: maxVisitor}
}

func (g *admissionGuard) acquire(ip string) (func(), int) {
	key := visitorKey(ip)
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.active >= g.maxActive {
		return nil, http.StatusServiceUnavailable
	}
	if g.visitors[key] >= g.maxVisitor {
		return nil, http.StatusTooManyRequests
	}
	g.active++
	g.visitors[key]++
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.active--
		if g.visitors[key]--; g.visitors[key] == 0 {
			delete(g.visitors, key)
		}
	}, 0
}

// acquireEdge admits a request a WAF edge signed: it counts toward the whole,
// not toward one visitor.
func (g *admissionGuard) acquireEdge() (func(), int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.active >= g.maxActive || g.edge >= g.maxActive*3/4 {
		return nil, http.StatusServiceUnavailable
	}
	g.active++
	g.edge++
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.active--
		g.edge--
	}, 0
}

// Treat one IPv6 /64 as one visitor; rotating interface IDs must not bypass
// concurrency bounds. IPv4-mapped IPv6 addresses share their IPv4 identity.
func visitorKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return "unknown"
	}
	addr = addr.Unmap()
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}

// Rejection responses stay small under floods and must never be cached by an
// edge, otherwise one abusive visitor could deny service to other visitors.
func rejectRequest(w http.ResponseWriter, r *http.Request, status int, siteDomain string) {
	w.Header().Set("Retry-After", "1")
	w.Header().Set("Cache-Control", "no-store")
	if r != nil && strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/html") {
		switch status {
		case http.StatusTooManyRequests:
			WriteErrorPageL(w, r, status, Msg{"Too many requests", "Quá nhiều yêu cầu"}, Msg{"This service is receiving too many requests right now. Please wait a moment and try again.", "Dịch vụ đang nhận quá nhiều yêu cầu. Vui lòng đợi một chút rồi thử lại."}, siteDomain)
			return
		case http.StatusServiceUnavailable:
			WriteErrorPageL(w, r, status, Msg{"Service temporarily busy", "Dịch vụ tạm thời quá tải"}, Msg{"The service is temporarily unable to handle this request. Please wait a moment and try again.", "Dịch vụ tạm thời chưa thể xử lý yêu cầu này. Vui lòng đợi một chút rồi thử lại."}, siteDomain)
			return
		}
	}
	http.Error(w, http.StatusText(status), status)
}

type connectionGuard struct {
	mu        sync.Mutex
	active    int
	peers     map[string]int
	edges     map[string]time.Time // trustEdge
	idle      map[*limitedConn]struct{}
	maxActive int
	maxPeer   int
	lastLog   time.Time
}

func newConnectionGuard(maxActive, maxPeer int) *connectionGuard {
	return &connectionGuard{peers: make(map[string]int), idle: make(map[*limitedConn]struct{}), maxActive: maxActive, maxPeer: maxPeer}
}

// edgeTrust: how long an address that sent a signed edge request may open
// more connections than one visitor.
const edgeTrust = time.Hour

func (g *connectionGuard) trustEdge(ip net.IP) {
	if g == nil || ip == nil || ip.IsLoopback() {
		return // loopback is trusted anyway
	}
	key, now := visitorKey(ip.String()), time.Now()
	g.mu.Lock()
	defer g.mu.Unlock()
	if now.Sub(g.edges[key]) < time.Minute {
		return
	}
	if g.edges == nil {
		g.edges = map[string]time.Time{}
	}
	for k, t := range g.edges { // few: only signed requests add to it
		if now.Sub(t) >= edgeTrust {
			delete(g.edges, k)
		}
	}
	g.edges[key] = now
}

func (g *connectionGuard) wrap(conn net.Conn) (net.Conn, bool) {
	ip := remoteIP(conn.RemoteAddr().String())
	key := visitorKey(ip.String())
	// A trusted edge carries many independent visitors. Its connections still
	// count toward the hard global bound, but not the per-origin bound.
	trusted := ip != nil && (ip.IsLoopback() || IsCloudflareIP(ip))
	g.mu.Lock()
	if !trusted && time.Since(g.edges[key]) < edgeTrust {
		trusted = true
	}
	if !trusted && g.peers[key] >= g.maxPeer {
		g.mu.Unlock()
		return nil, false
	}
	var victim *limitedConn
	if g.active >= g.maxActive {
		// A full table of idle keep-alive connections must not lock out new
		// ones: behind a CDN that shows up as TLS handshake failures (525)
		// during a flood. Reclaim an idle connection instead of refusing.
		for c := range g.idle {
			victim = c
			break
		}
		if victim == nil {
			g.logLocked("[https] connection limit reached (%d active, none idle); refusing new connections", g.active)
			g.mu.Unlock()
			return nil, false
		}
		delete(g.idle, victim)
		g.logLocked("[https] connection limit reached (%d active); closing idle keep-alive connections to admit new ones", g.active)
	}
	g.active++
	if !trusted {
		g.peers[key]++
	}
	lc := &limitedConn{Conn: conn}
	lc.release = func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		lc.released = true
		delete(g.idle, lc)
		g.active--
		if !trusted {
			if g.peers[key]--; g.peers[key] == 0 {
				delete(g.peers, key)
			}
		}
	}
	g.mu.Unlock()
	if victim != nil {
		_ = victim.Close()
	}
	return lc, true
}

func (g *connectionGuard) logLocked(format string, args ...any) {
	if now := time.Now(); now.Sub(g.lastLog) >= 10*time.Second {
		g.lastLog = now
		log.Printf(format, args...)
	}
}

// connState is the http.Server ConnState hook: it tracks which admitted
// connections are idle keep-alives that may be reclaimed under pressure.
func (g *connectionGuard) connState(c net.Conn, state http.ConnState) {
	lc := unwrapLimitedConn(c)
	if lc == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if state == http.StateIdle && !lc.released {
		g.idle[lc] = struct{}{}
	} else {
		delete(g.idle, lc)
	}
}

func unwrapLimitedConn(c net.Conn) *limitedConn {
	for i := 0; i < 4 && c != nil; i++ {
		switch v := c.(type) {
		case *limitedConn:
			return v
		case *tls.Conn:
			c = v.NetConn()
		case *peekedConn:
			c = v.Conn
		default:
			return nil
		}
	}
	return nil
}

type limitedListener struct {
	net.Listener
	guard *connectionGuard
}

func (l *limitedListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if accepted, ok := l.guard.wrap(conn); ok {
			return accepted, nil
		}
		// Reject before net/http starts a goroutine or performs a TLS handshake.
		_ = conn.Close()
	}
}

type limitedConn struct {
	net.Conn
	once     sync.Once
	release  func()
	released bool // guarded by the owning connectionGuard's mu
}

func (c *limitedConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(c.release)
	return err
}
