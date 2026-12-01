package http

import (
	"net"
	"net/http"
	"net/netip"
	"sync"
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
func rejectRequest(w http.ResponseWriter, status int) {
	w.Header().Set("Retry-After", "1")
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, http.StatusText(status), status)
}

type connectionGuard struct {
	mu        sync.Mutex
	active    int
	peers     map[string]int
	maxActive int
	maxPeer   int
}

func newConnectionGuard(maxActive, maxPeer int) *connectionGuard {
	return &connectionGuard{peers: make(map[string]int), maxActive: maxActive, maxPeer: maxPeer}
}

func (g *connectionGuard) wrap(conn net.Conn) (net.Conn, bool) {
	ip := remoteIP(conn.RemoteAddr().String())
	key := visitorKey(ip.String())
	// A trusted edge carries many independent visitors. Its connections still
	// count toward the hard global bound, but not the per-origin bound.
	trusted := ip != nil && (ip.IsLoopback() || IsCloudflareIP(ip))
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.active >= g.maxActive || (!trusted && g.peers[key] >= g.maxPeer) {
		return nil, false
	}
	g.active++
	if !trusted {
		g.peers[key]++
	}
	return &limitedConn{Conn: conn, release: func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.active--
		if !trusted {
			if g.peers[key]--; g.peers[key] == 0 {
				delete(g.peers, key)
			}
		}
	}}, true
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
	once    sync.Once
	release func()
}

func (c *limitedConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(c.release)
	return err
}
