package http

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	subdomainLength = 6
)

// ClientSession is a connected tunnel client that serves HTTP traffic.
//
// Requests are streamed: for every upstream connection the proxy asks the
// client to open a raw data stream to its local service (the same mechanism
// TCP tunnels use) and speaks plain HTTP/1.1 over it. Bodies are never
// buffered in memory, so uploads/downloads of any size, Server-Sent Events
// and WebSockets all work with a fixed, small amount of RAM per connection.
type ClientSession interface {
	GetID() string
	GetKey() string
	// OpenStream returns a new byte stream connected to the client's local service.
	OpenStream(ctx context.Context) (net.Conn, error)
	// LocalTarget is the host:port the client forwards to (e.g. localhost:3000).
	LocalTarget() string
	// Done is closed when the client disconnects.
	Done() <-chan struct{}
}

// tunnelRoute is one registered subdomain.
type tunnelRoute struct {
	client    ClientSession
	transport *http.Transport
	proxy     *httputil.ReverseProxy
	requests  atomic.Uint64
	active    chan struct{}
	warn      bool // anonymous tunnel: show the abuse interstitial to browsers
	// passthrough: TLS for this subdomain is relayed raw to the owner (tls@).
	passthrough bool
	suspect     Suspicion // failed to open a stream a moment ago (pool.go)
}

// HTTPProxyServer terminates HTTPS for *.HTTP_DOMAIN and the site domain.
type HTTPProxyServer struct {
	mu         sync.RWMutex
	subdomains map[string]*tunnelRoute
	standby    map[string][]*tunnelRoute // other machines of the same tunnel (pool.go)

	httpServer  *http.Server
	plainServer *http.Server
	certs       *CertReloader

	baseDomain string       // tunnel zone, e.g. proxvn.io.vn → <id>.proxvn.io.vn
	siteDomain string       // landing/admin domain (defaults to baseDomain)
	httpPort   int          // HTTPS port
	site       http.Handler // handler for the site domain (landing, docs, admin, API)

	reserved map[string]struct{}

	// RealIP extracts the visitor IP (Cloudflare aware). Set by the server.
	RealIP func(r *http.Request) string
	// AllowVisitor is an optional per-visitor rate limiter for all front-door traffic.
	AllowVisitor func(ip string) bool
	// Blocked is the operator's blocklist. AllowVisitor includes it; requests
	// a WAF edge signed skip the limits there, but not this.
	Blocked func(ip string) bool
	// Demux enables protocol detection on the HTTPS port (SSH and TLS
	// passthrough tunnels). SSHHandoff receives SSH connections (nil = drop).
	// Both must be set before Start.
	Demux      bool
	SSHHandoff func(net.Conn)
	// EdgeGate verifies the X-ProxVN-Edge signature of a request for an
	// edge-only tunnel (an origin linked to NovaWAF). Edge-only tunnels
	// answer as offline to anything without a valid signature, so visitors
	// cannot go around the WAF. nil = no edge-only tunnels.
	EdgeGate func(r *http.Request, subdomain string) bool
	// ExternalTLS, when set, receives raw TLS connections whose SNI is not
	// a ProxVN name (for example NovaWAF sites sharing port 443). It owns
	// the connection.
	ExternalTLS func(c net.Conn, sni string) bool

	passthroughCount int // guarded by mu

	bufPool     httputil.BufferPool
	warnKey     []byte // HMAC key for interstitial tokens/cookies (per process)
	requests    *admissionGuard
	connections *connectionGuard
}

// HTTPRequest / HTTPResponse are kept for the legacy JSON request path used
// by very old clients and the control-protocol message definitions.
type HTTPRequest struct {
	ID      string
	Method  string
	Path    string
	Headers map[string]string
	Body    []byte
}

type HTTPResponse struct {
	StatusCode int
	Headers    map[string]string
	Body       []byte
}

// DefaultReservedSubdomains can never be assigned to a tunnel.
var DefaultReservedSubdomains = []string{
	"www", "api", "admin", "dashboard", "app", "tunnel", "t", "mail", "smtp", "imap", "pop",
	"ftp", "ns", "ns1", "ns2", "dns", "cdn", "static", "assets", "docs", "blog", "status",
	"help", "support", "billing", "pay", "login", "auth", "account", "secure", "vpn", "proxy",
	"proxvn", "root", "server", "node", "edge", "dev", "test", "staging", "beta", "m", "wap",
	"webmail", "cpanel", "whm", "autodiscover", "autoconfig", "_dmarc", "_domainkey",
}

// NewHTTPProxyServer creates the HTTPS front door. site may be nil.
func NewHTTPProxyServer(certs *CertReloader, baseDomain, siteDomain string, httpPort int, site http.Handler, extraReserved []string) *HTTPProxyServer {
	baseDomain = strings.ToLower(strings.Trim(baseDomain, ". "))
	siteDomain = strings.ToLower(strings.Trim(siteDomain, ". "))
	if siteDomain == "" {
		siteDomain = baseDomain
	}
	reserved := make(map[string]struct{})
	for _, s := range append(append([]string{}, DefaultReservedSubdomains...), extraReserved...) {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" {
			reserved[s] = struct{}{}
		}
	}
	warnKey := make([]byte, 32)
	if _, err := rand.Read(warnKey); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return &HTTPProxyServer{
		warnKey:     warnKey,
		subdomains:  make(map[string]*tunnelRoute),
		standby:     make(map[string][]*tunnelRoute),
		certs:       certs,
		baseDomain:  baseDomain,
		siteDomain:  siteDomain,
		httpPort:    httpPort,
		site:        site,
		reserved:    reserved,
		bufPool:     newBufferPool(32 * 1024),
		requests:    newAdmissionGuard(maxFrontDoorRequests, maxVisitorRequests),
		connections: newConnectionGuard(maxFrontDoorConnections, maxPeerConnections),
	}
}

// GenerateSubdomain creates a random subdomain string.
func GenerateSubdomain() (string, error) {
	b := make([]byte, subdomainLength/2+1)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	s := hex.EncodeToString(b)[:subdomainLength]
	// Make sure it starts with a letter so it never looks like an IP fragment.
	if s[0] >= '0' && s[0] <= '9' {
		s = string(rune('a'+(s[0]-'0'))) + s[1:]
	}
	return s, nil
}

// IsReserved reports whether a subdomain is reserved for the service itself.
func (p *HTTPProxyServer) IsReserved(sub string) bool {
	_, ok := p.reserved[strings.ToLower(sub)]
	return ok
}

// RegisterClient registers a client with a subdomain.
func (p *HTTPProxyServer) RegisterClient(subdomain string, client ClientSession) error {
	subdomain = strings.ToLower(subdomain)
	if !ValidateSubdomain(subdomain) {
		return fmt.Errorf("invalid subdomain %q", subdomain)
	}
	if p.IsReserved(subdomain) {
		return fmt.Errorf("subdomain %s is reserved", subdomain)
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if primary, exists := p.subdomains[subdomain]; exists {
		if p.joinPool(subdomain, primary, client) {
			log.Printf("[http] Standby connection for %s.%s: client %s", subdomain, p.baseDomain, client.GetID())
			return nil
		}
		return fmt.Errorf("subdomain %s already registered", subdomain)
	}
	route := p.newRoute(client)
	p.subdomains[subdomain] = route
	if route.passthrough {
		p.passthroughCount++
	}
	log.Printf("[http] Registered subdomain: %s.%s for client %s", subdomain, p.baseDomain, client.GetID())
	return nil
}

// UnregisterClient removes a client's subdomain (only if still owned by client).
func (p *HTTPProxyServer) UnregisterClient(subdomain string, client ClientSession) {
	p.mu.Lock()
	route := p.leavePool(subdomain, client)
	if route != nil && route.passthrough {
		p.passthroughCount--
	}
	p.mu.Unlock()
	if route != nil {
		route.transport.CloseIdleConnections()
		log.Printf("[http] Unregistered subdomain: %s.%s for client %s", subdomain, p.baseDomain, client.GetID())
	}
}

func (p *HTTPProxyServer) newRoute(client ClientSession) *tunnelRoute {
	target := client.LocalTarget()
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		host, port = target, "80"
	}
	useTLS := port == "443" || port == "8443"
	scheme := "http"
	if useTLS {
		scheme = "https"
	}
	// Match the legacy behaviour: loopback targets see "localhost" so dev
	// servers with host checks (Vite, Django, webpack) accept the request.
	hostHeader := target
	if isLoopbackHost(host) {
		hostHeader = "localhost"
		if port != "80" && port != "443" {
			hostHeader = "localhost:" + port
		}
	}

	// With another machine ready to serve, a silent one is given up early.
	wait := func(ctx context.Context) time.Duration {
		if attemptFrom(ctx) != nil {
			return standbyDialWait
		}
		return 15 * time.Second
	}
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		ctx, cancel := context.WithTimeout(ctx, wait(ctx))
		defer cancel()
		c, err := client.OpenStream(ctx)
		if err != nil {
			return nil, &openError{err}
		}
		return c, nil
	}
	tr := &http.Transport{
		DialContext:           dial,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   16,
		MaxConnsPerHost:       maxTunnelRequests,
		IdleConnTimeout:       60 * time.Second,
		ResponseHeaderTimeout: 3 * time.Minute,
		ExpectContinueTimeout: 1 * time.Second,
		DisableCompression:    true, // pass-through, never re-encode user content
		ForceAttemptHTTP2:     false,
		WriteBufferSize:       32 * 1024,
		ReadBufferSize:        32 * 1024,
	}
	// The TLS dialer is used for https URLs only: ports 443/8443, or any
	// target when the owner chose x:localtls (decided per request in Rewrite).
	tr.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		// Transport.TLSHandshakeTimeout does not apply when DialTLSContext
		// is supplied. Bound both stream setup and a silent local TLS peer.
		ctx, cancel := context.WithTimeout(ctx, wait(ctx))
		defer cancel()
		raw, err := client.OpenStream(ctx)
		if err != nil {
			return nil, &openError{err}
		}
		// Local HTTPS dev servers almost always use self-signed certs and
		// the hop is the user's own machine.
		serverName := host
		if o, _ := ctx.Value(optionsKey{}).(*TunnelOptions); o != nil && o.LocalSNI != "" {
			serverName = o.LocalSNI
		}
		// #nosec G402
		tc := tls.Client(raw, &tls.Config{InsecureSkipVerify: true, ServerName: serverName})
		if err := tc.HandshakeContext(ctx); err != nil {
			raw.Close()
			return nil, &openError{err}
		}
		return tc, nil
	}

	route := &tunnelRoute{client: client, transport: tr, active: make(chan struct{}, maxTunnelRequests)}
	if aw, ok := client.(AbuseWarner); ok && aw.AbuseWarning() {
		route.warn = true
	}
	if tp, ok := client.(TLSPassthrough); ok && tp.TLSPassthrough() {
		route.passthrough = true
	}
	route.proxy = &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			opts := optionsFrom(pr.In)
			pr.Out.URL.Scheme = scheme
			if opts != nil && opts.LocalTLS {
				pr.Out.URL.Scheme = "https"
			}
			pr.Out.URL.Host = target
			pr.Out.Host = hostHeader
			ip := pr.In.Header.Get(RealIPHeader)
			stripIdentityHeaders(pr.Out.Header)
			if ip != "" {
				pr.Out.Header.Set("X-Forwarded-For", ip)
				pr.Out.Header.Set("X-Real-IP", ip)
			}
			pr.Out.Header.Set("X-Forwarded-Host", pr.In.Host)
			pr.Out.Header.Set("X-Forwarded-Proto", "https")
			// Internal routing headers must not leak to user apps.
			pr.Out.Header.Del(RealIPHeader)
			pr.Out.Header.Del(skipHeader)
			stripAckCookie(pr.Out.Header)
			opts.applyRequestRules(pr.Out, ip)
		},
		ModifyResponse: func(resp *http.Response) error {
			if !attemptFrom(resp.Request.Context()).answered() {
				return errMachineGone
			}
			route.suspect.Clear()
			if o, _ := resp.Request.Context().Value(optionsKey{}).(*TunnelOptions); o != nil && o.CORS && resp.Header.Get("Access-Control-Allow-Origin") == "" {
				writeCORSHeaders(resp.Header, resp.Request)
			}
			if route.warn {
				// Anonymous content must never be indexed under our domain.
				resp.Header.Set("X-Robots-Tag", "noindex, nofollow")
			}
			return nil
		},
		Transport:     tr,
		FlushInterval: -1, // stream immediately (SSE, long polling, chunked)
		BufferPool:    p.bufPool,
		ErrorLog:      log.New(io.Discard, "", 0),
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if attemptFrom(r.Context()).handOver(route, err) {
				return // servePool asks the next machine
			}
			if errors.Is(err, context.Canceled) {
				return // visitor went away
			}
			t := html.EscapeString(target)
			// Return 503 so reverse proxies (such as Cloudflare) pass through
			// ProxVN's branded error page instead of replacing 502/504 with their own.
			status := http.StatusServiceUnavailable
			title := Msg{"Local service is not responding", "Dịch vụ local không phản hồi"}
			msg := Msg{
				fmt.Sprintf("The tunnel is connected, but the app at <code>%s</code> on the owner's machine did not respond. Make sure it is running.", t),
				fmt.Sprintf("Tunnel đang kết nối nhưng ứng dụng tại <code>%s</code> trên máy của chủ tunnel không phản hồi. Hãy kiểm tra ứng dụng đã chạy chưa.", t),
			}
			if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "timeout") {
				title = Msg{"Gateway timeout", "Hết thời gian chờ"}
				msg = Msg{"The local app took too long to respond.", "Ứng dụng local phản hồi quá chậm."}
			}
			WriteErrorPageL(w, r, status, title, msg, p.siteDomain)
		},
	}
	return route
}

// Start serves HTTPS on the configured port (blocking).
func (p *HTTPProxyServer) Start() error {
	return p.StartReady(nil)
}

// StartReady reports readiness only once the configured HTTPS socket is bound.
// The caller can combine it with the tunnel listener before confirming updates.
func (p *HTTPProxyServer) StartReady(ready func()) error {
	p.httpServer = &http.Server{
		Addr:              fmt.Sprintf(":%d", p.httpPort),
		Handler:           http.HandlerFunc(p.handleRequest),
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
		TLSConfig: &tls.Config{
			MinVersion:     tls.VersionTLS12,
			GetCertificate: p.certs.GetCertificate,
		},
		ErrorLog:  log.New(&filteredWriter{}, "[https] ", 0),
		ConnState: p.connections.connState,
	}
	log.Printf("[http] HTTPS proxy on :%d — tunnels *.%s, site %s", p.httpPort, p.baseDomain, p.siteDomain)
	listener, err := net.Listen("tcp", p.httpServer.Addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	if ready != nil {
		ready()
	}
	var ln net.Listener = &limitedListener{Listener: listener, guard: p.connections}
	if p.Demux {
		ln = newDemuxListener(ln, p)
	}
	return p.httpServer.ServeTLS(ln, "", "")
}

// StartPlainHTTP serves plain HTTP on addr (blocking). Requests that already
// arrived over HTTPS at Cloudflare (Flexible SSL) are served; direct
// plaintext visitors are redirected to HTTPS.
func (p *HTTPProxyServer) StartPlainHTTP(addr string) error {
	return p.StartPlainHTTPReady(addr, nil)
}

// StartPlainHTTPReady reports readiness after the configured HTTP socket binds.
func (p *HTTPProxyServer) StartPlainHTTPReady(addr string, ready func()) error {
	p.plainServer = &http.Server{
		Addr:              addr,
		Handler:           http.HandlerFunc(p.handlePlainHTTP),
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          log.New(&filteredWriter{}, "[http] ", 0),
		ConnState:         p.connections.connState,
	}
	log.Printf("[http] Plain HTTP listener on %s (Cloudflare Flexible / redirect)", addr)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	if ready != nil {
		ready()
	}
	return p.plainServer.Serve(&limitedListener{Listener: listener, guard: p.connections})
}

func (p *HTTPProxyServer) handlePlainHTTP(w http.ResponseWriter, r *http.Request) {
	peer := forwardingPeer(r)
	trustedProxy := peer != nil && (peer.IsLoopback() || IsCloudflareIP(peer))
	edgeHTTPS := trustedProxy && (strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") ||
		strings.Contains(r.Header.Get("CF-Visitor"), `"scheme":"https"`))
	// A WAF edge on this machine (loopback TCP peer) forwarding a signed
	// request: it already terminated TLS for the visitor.
	if tcpPeer := remoteIP(r.RemoteAddr); tcpPeer != nil && tcpPeer.IsLoopback() && r.Header.Get(EdgeHeader) != "" {
		edgeHTTPS = true
	}
	// A NovaWAF control panel on this machine calling the signed link API
	// directly (not a visitor relayed by a local reverse proxy). The API
	// checks the HMAC itself; this only skips the HTTPS redirect.
	if peer != nil && peer.IsLoopback() && r.Header.Get("X-Link-Sig") != "" && strings.HasPrefix(r.URL.Path, "/api/link/v1/") {
		edgeHTTPS = true
	}
	if edgeHTTPS {
		p.handleRequest(w, r)
		return
	}
	release, status := p.admitRequest(p.visitorIP(r))
	if status != 0 {
		rejectRequest(w, r, status, p.siteDomain)
		return
	}
	defer release()
	host := r.Host
	if host == "" {
		host = p.siteDomain
	}
	// #nosec G710 -- host is only used to build an https URL on the same host
	http.Redirect(w, r, "https://"+stripPort(host)+r.URL.RequestURI(), http.StatusMovedPermanently)
}

// Shutdown gracefully stops the listeners.
func (p *HTTPProxyServer) Shutdown(ctx context.Context) {
	if p.httpServer != nil {
		_ = p.httpServer.Shutdown(ctx)
	}
	if p.plainServer != nil {
		_ = p.plainServer.Shutdown(ctx)
	}
}

// Stop is kept for API compatibility.
func (p *HTTPProxyServer) Stop() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p.Shutdown(ctx)
	return nil
}

func (p *HTTPProxyServer) handleRequest(w http.ResponseWriter, r *http.Request) {
	// Compute the trusted visitor IP once and hand it to downstream handlers.
	ip := p.visitorIP(r)
	edgeSub := p.signedEdge(r)
	if edgeSub != "" {
		// the edge names its own visitor, wherever it runs
		if v := singleIP(r.Header.Values("X-Real-IP")); isPublicVisitor(v) {
			ip = v.String()
		}
	}
	stripIdentityHeaders(r.Header)
	if ip != "" {
		r.Header.Set(RealIPHeader, ip)
		r.Header.Set("X-Real-IP", ip)
		r.Header.Set("X-Forwarded-For", ip)
	}
	release, status := func() {}, 0
	if edgeSub != "" {
		// the edge limits each visitor itself, by the rules its customer set
		if p.Blocked != nil && p.Blocked(ip) {
			status = http.StatusForbidden
		} else {
			release, status = p.requests.acquireEdge()
		}
	} else {
		release, status = p.admitRequest(ip)
	}
	if status != 0 {
		rejectRequest(w, r, status, p.siteDomain)
		return
	}
	defer release()

	host := strings.ToLower(stripPort(r.Host))

	// www → apex (canonical URL for SEO).
	if host == "www."+p.siteDomain {
		http.Redirect(w, r, "https://"+p.siteDomain+r.URL.RequestURI(), http.StatusMovedPermanently) // #nosec G710 -- host comes only from operator configuration; request contributes path/query only.
		return
	}
	if host == p.siteDomain || host == p.baseDomain || host == "" || net.ParseIP(host) != nil {
		if p.site != nil {
			defer limitAPIBodyRead(w, r, 10*time.Second)()
			p.site.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
		return
	}

	subdomain := p.extractSubdomain(host)
	if subdomain == "" {
		WriteErrorPageL(w, r, http.StatusNotFound, Msg{"Not found", "Không tìm thấy"}, Msg{"This hostname is not served by ProxVN.", "Tên miền này không thuộc ProxVN."}, p.siteDomain)
		return
	}

	p.mu.RLock()
	route, exists := p.subdomains[subdomain]
	standby := p.standby[subdomain]
	p.mu.RUnlock()
	trusted := edgeSub == subdomain
	if exists && isEdgeOnly(route.client) && !trusted {
		exists = false // never reveal that an edge-only origin exists
	}
	if trusted {
		if !exists {
			// the website is down, not gone: a 404 would make search
			// engines drop its pages
			w.Header().Set("Retry-After", "10")
			WriteErrorPageL(w, r, http.StatusServiceUnavailable, Msg{"Origin not connected", ""}, Msg{}, p.siteDomain)
			return
		}
	}
	if !exists {
		h := html.EscapeString(subdomain + "." + p.baseDomain)
		WriteErrorPageL(w, r, http.StatusNotFound, Msg{"Tunnel offline", "Tunnel không hoạt động"}, Msg{
			fmt.Sprintf("No tunnel is running at <code>%s</code>. It may have been stopped, or the client is reconnecting.", h),
			fmt.Sprintf("Không có tunnel nào đang chạy tại <code>%s</code>. Có thể tunnel đã tắt hoặc client đang kết nối lại.", h),
		}, p.siteDomain)
		return
	}

	p.servePool(w, r, subdomain, ip, inOrder(route, standby))
}

// signedEdge returns the tunnel name a WAF edge signed this request for, or
// "". It takes the signature off and marks the request (fromEdge).
func (p *HTTPProxyServer) signedEdge(r *http.Request) string {
	if r.Header.Get(EdgeHeader) == "" {
		return ""
	}
	defer r.Header.Del(EdgeHeader)
	sub := p.extractSubdomain(strings.ToLower(stripPort(r.Host)))
	if sub == "" || p.EdgeGate == nil || !p.EdgeGate(r, sub) {
		return ""
	}
	p.mu.RLock()
	route := p.subdomains[sub]
	p.mu.RUnlock()
	if route != nil && !isEdgeOnly(route.client) {
		return "" // somebody's ordinary tunnel: the edge has no say there
	}
	*r = *r.WithContext(context.WithValue(r.Context(), edgeKey{}, true))
	p.connections.trustEdge(remoteIP(r.RemoteAddr))
	return sub
}

func (p *HTTPProxyServer) visitorIP(r *http.Request) string {
	if p.RealIP != nil {
		if ip := net.ParseIP(p.RealIP(r)); ip != nil {
			return ip.String()
		}
	}
	if ip := ClientIP(r); ip != "" {
		return ip
	}
	// Preserve a non-loopback identity for malformed local proxy headers.
	// Leaving it empty would make downstream frameworks fall back to the
	// local bridge's RemoteAddr and potentially grant local-only privileges.
	return net.IPv4zero.String()
}

func (p *HTTPProxyServer) admitRequest(ip string) (func(), int) {
	release, status := p.requests.acquire(ip)
	if status != 0 {
		return nil, status
	}
	if p.AllowVisitor != nil && !p.AllowVisitor(ip) {
		release()
		return nil, http.StatusTooManyRequests
	}
	return release, 0
}

// extractSubdomain returns the single label in front of baseDomain.
func (p *HTTPProxyServer) extractSubdomain(host string) string {
	suffix := "." + p.baseDomain
	if !strings.HasSuffix(host, suffix) {
		return ""
	}
	sub := strings.TrimSuffix(host, suffix)
	if strings.Contains(sub, ".") || !ValidateSubdomain(sub) {
		return ""
	}
	return sub
}

// RequestCount returns how many requests a subdomain has served.
func (p *HTTPProxyServer) RequestCount(subdomain string) uint64 {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if r, ok := p.subdomains[subdomain]; ok {
		n := r.requests.Load()
		for _, o := range p.standby[subdomain] {
			n += o.requests.Load()
		}
		return n
	}
	return 0
}

// GetActiveSubdomains returns a list of all active subdomains.
func (p *HTTPProxyServer) GetActiveSubdomains() []string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]string, 0, len(p.subdomains))
	for s := range p.subdomains {
		out = append(out, s)
	}
	return out
}

// IsRegistered reports whether a subdomain is currently in use.
func (p *HTTPProxyServer) IsRegistered(sub string) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	_, ok := p.subdomains[sub]
	return ok
}

// ValidateSubdomain checks if a subdomain label is valid.
func ValidateSubdomain(subdomain string) bool {
	if len(subdomain) == 0 || len(subdomain) > 63 {
		return false
	}
	for _, ch := range subdomain {
		if !((ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '-') {
			return false
		}
	}
	return subdomain[0] != '-' && subdomain[len(subdomain)-1] != '-'
}

// GetFullDomain returns the full domain for a subdomain.
func (p *HTTPProxyServer) GetFullDomain(subdomain string) string {
	return fmt.Sprintf("%s.%s", subdomain, p.baseDomain)
}

// GetBaseDomain returns the tunnel base domain.
func (p *HTTPProxyServer) GetBaseDomain() string { return p.baseDomain }

// GetSiteDomain returns the site domain.
func (p *HTTPProxyServer) GetSiteDomain() string { return p.siteDomain }

func stripPort(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return host
}

func isLoopbackHost(h string) bool {
	if h == "localhost" || h == "" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// bufferPool implements httputil.BufferPool on top of sync.Pool.
type bufferPool struct{ p sync.Pool }

func newBufferPool(size int) *bufferPool {
	return &bufferPool{p: sync.Pool{New: func() any { b := make([]byte, size); return &b }}}
}
func (b *bufferPool) Get() []byte  { return *(b.p.Get().(*[]byte)) }
func (b *bufferPool) Put(x []byte) { b.p.Put(&x) }

// filteredWriter drops the noisy TLS handshake errors produced by scanners.
type filteredWriter struct{}

func (filteredWriter) Write(p []byte) (int, error) {
	s := string(p)
	if strings.Contains(s, "TLS handshake error") || strings.Contains(s, "URL query contains semicolon") {
		return len(p), nil
	}
	log.Print(strings.TrimRight(s, "\n"))
	return len(p), nil
}
