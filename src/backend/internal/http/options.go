package http

import (
	"bufio"
	"context"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

// TunnelOptions are per-tunnel HTTP features chosen by the tunnel owner
// (SSH gateway: `ssh ... host "b:user:pass" "w:1.2.3.0/24" co`). The proxy
// enforces them, so they work no matter what runs on the owner's machine.
type TunnelOptions struct {
	BasicAuth     []BasicCredential // b:user:pass
	BearerKeys    []string          // k:token  (Authorization: Bearer token)
	AllowIPs      []netip.Prefix    // w:ip[/bits][,ip...]
	AddHeaders    [][2]string       // a:Name:Value   add a request header
	SetHeaders    [][2]string       // u:Name:Value   replace a request header
	RemoveHeaders []string          // r:Name         drop a request header
	CORS          bool              // co | x:cors
	PassPreflight bool              // x:passpreflight  OPTIONS skips auth
	ClientIPHdr   string            // x:xff[:Name]  extra header carrying the visitor IP
	LocalTLS      bool              // x:localtls[:sni]  the local app speaks HTTPS
	LocalSNI      string
	QR            bool // qr          print a QR code of the URL
	NoLog         bool // x:nolog     no live request log in the terminal
}

// BasicCredential is one accepted user/password pair.
type BasicCredential struct{ User, Pass string }

// OptionsProvider is implemented by sessions that carry TunnelOptions. The
// call blocks until the options are final (the SSH gateway learns them a
// moment after the forward is registered) so no request can slip through
// before access control is in place.
type OptionsProvider interface {
	TunnelOptions(ctx context.Context) (*TunnelOptions, error)
}

// RequestObserver receives one record per request that reached the tunnel
// (including requests the proxy refused on the owner's behalf).
type RequestObserver interface {
	WantsRequestLog() bool
	ObserveRequest(RequestLog)
}

// RequestLog describes one proxied request for the owner's inspector.
type RequestLog struct {
	Time        time.Time   `json:"time"`
	Method      string      `json:"method"`
	URI         string      `json:"uri"`
	Host        string      `json:"host"`
	Status      int         `json:"status"`
	DurationMS  int64       `json:"duration_ms"`
	Bytes       int64       `json:"bytes"`
	ClientIP    string      `json:"client_ip"`
	ReqHeaders  http.Header `json:"request_headers"`
	RespHeaders http.Header `json:"response_headers"`
	Note        string      `json:"note,omitempty"` // why the proxy answered itself
}

const (
	maxOptionArgs   = 32
	maxOptionLength = 512
)

func validHeaderName(name string) bool {
	if name == "" || len(name) > 128 {
		return false
	}
	for _, r := range name {
		if !(r == '-' || r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
			return false
		}
	}
	// The proxy's own identity header is never under the owner's control.
	return !strings.EqualFold(name, RealIPHeader)
}

func validHeaderValue(v string) bool {
	return len(v) <= 1024 && !strings.ContainsAny(v, "\r\n\x00")
}

// ParseTunnelOptions parses Pinggy-style option words. Unknown words are
// reported back so the user sees typos in the terminal instead of silently
// running without protection.
func ParseTunnelOptions(args []string) (*TunnelOptions, []string) {
	o := &TunnelOptions{}
	var problems []string
	if len(args) > maxOptionArgs {
		problems = append(problems, fmt.Sprintf("only the first %d options are used", maxOptionArgs))
		args = args[:maxOptionArgs]
	}
	for _, arg := range args {
		arg = strings.TrimSpace(arg)
		if arg == "" {
			continue
		}
		if len(arg) > maxOptionLength {
			problems = append(problems, "option too long: "+arg[:32]+"…")
			continue
		}
		kind, rest, _ := strings.Cut(arg, ":")
		switch strings.ToLower(kind) {
		case "b":
			user, pass, ok := strings.Cut(rest, ":")
			if !ok || user == "" || pass == "" {
				problems = append(problems, "b: needs user:password")
				continue
			}
			o.BasicAuth = append(o.BasicAuth, BasicCredential{user, pass})
		case "k":
			if len(rest) < 8 {
				problems = append(problems, "k: token must be at least 8 characters")
				continue
			}
			o.BearerKeys = append(o.BearerKeys, rest)
		case "w":
			for _, item := range strings.Split(rest, ",") {
				item = strings.TrimSpace(item)
				if item == "" {
					continue
				}
				var p netip.Prefix
				var err error
				if strings.Contains(item, "/") {
					p, err = netip.ParsePrefix(item)
				} else {
					var a netip.Addr
					if a, err = netip.ParseAddr(item); err == nil {
						p = netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen())
					}
				}
				if err != nil {
					problems = append(problems, "w: invalid address "+item)
					continue
				}
				o.AllowIPs = append(o.AllowIPs, p.Masked())
			}
		case "a", "u":
			name, value, ok := strings.Cut(rest, ":")
			if !ok || !validHeaderName(name) || !validHeaderValue(value) {
				problems = append(problems, kind+": needs Name:Value")
				continue
			}
			if strings.EqualFold(kind, "a") {
				o.AddHeaders = append(o.AddHeaders, [2]string{name, value})
			} else {
				o.SetHeaders = append(o.SetHeaders, [2]string{name, value})
			}
		case "r":
			if !validHeaderName(rest) {
				problems = append(problems, "r: needs a header name")
				continue
			}
			o.RemoveHeaders = append(o.RemoveHeaders, rest)
		case "co", "cors":
			o.CORS = true
		case "qr":
			o.QR = true
		case "x":
			sub, val, _ := strings.Cut(rest, ":")
			switch strings.ToLower(sub) {
			case "cors":
				o.CORS = true
			case "passpreflight":
				o.PassPreflight = true
			case "xff":
				o.ClientIPHdr = "X-Forwarded-For"
				if val != "" {
					if !validHeaderName(val) {
						problems = append(problems, "x:xff: invalid header name")
						continue
					}
					o.ClientIPHdr = val
				}
			case "localtls", "localservertls":
				o.LocalTLS = true
				if val != "" {
					if len(val) > 253 || strings.ContainsAny(val, "/: \t") {
						problems = append(problems, "x:localtls: invalid server name")
						continue
					}
					o.LocalSNI = val
				}
			case "nolog":
				o.NoLog = true
			case "https":
				// Tunnels are HTTPS-only already; accepted for Pinggy compatibility.
			default:
				problems = append(problems, "unknown option "+arg)
			}
		default:
			problems = append(problems, "unknown option "+arg)
		}
	}
	return o, problems
}

// HasAuth reports whether the owner protected the tunnel.
func (o *TunnelOptions) HasAuth() bool {
	return o != nil && (len(o.BasicAuth) > 0 || len(o.BearerKeys) > 0)
}

// Summary is a short human description for the terminal banner.
func (o *TunnelOptions) Summary() []string {
	if o == nil {
		return nil
	}
	var out []string
	if len(o.BasicAuth) > 0 {
		out = append(out, fmt.Sprintf("basic auth (%d user)", len(o.BasicAuth)))
	}
	if len(o.BearerKeys) > 0 {
		out = append(out, "bearer key")
	}
	if len(o.AllowIPs) > 0 {
		out = append(out, fmt.Sprintf("IP allowlist (%d)", len(o.AllowIPs)))
	}
	if n := len(o.AddHeaders) + len(o.SetHeaders) + len(o.RemoveHeaders); n > 0 {
		out = append(out, fmt.Sprintf("%d header rule(s)", n))
	}
	if o.CORS {
		out = append(out, "CORS")
	}
	if o.ClientIPHdr != "" {
		out = append(out, "client IP in "+o.ClientIPHdr)
	}
	if o.LocalTLS {
		out = append(out, "local HTTPS")
	}
	return out
}

// AllowsIP checks the allowlist (empty list = everyone).
func (o *TunnelOptions) AllowsIP(ip string) bool {
	if o == nil || len(o.AllowIPs) == 0 {
		return true
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, p := range o.AllowIPs {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// authorized checks basic/bearer credentials in constant time and reports
// whether the Authorization header was consumed by the proxy.
func (o *TunnelOptions) authorized(r *http.Request) bool {
	if !o.HasAuth() {
		return true
	}
	h := r.Header.Get("Authorization")
	scheme, cred, _ := strings.Cut(h, " ")
	cred = strings.TrimSpace(cred)
	ok := 0
	switch strings.ToLower(scheme) {
	case "basic":
		raw, err := base64.StdEncoding.DecodeString(cred)
		if err != nil {
			return false
		}
		user, pass, _ := strings.Cut(string(raw), ":")
		for _, c := range o.BasicAuth {
			ok |= subtle.ConstantTimeCompare([]byte(user), []byte(c.User)) & subtle.ConstantTimeCompare([]byte(pass), []byte(c.Pass))
		}
	case "bearer":
		for _, k := range o.BearerKeys {
			ok |= subtle.ConstantTimeCompare([]byte(cred), []byte(k))
		}
	}
	return ok == 1
}

// applyRequestRules rewrites the outgoing request to the local app.
func (o *TunnelOptions) applyRequestRules(out *http.Request, clientIP string) {
	if o == nil {
		return
	}
	if o.HasAuth() {
		// The credentials belong to the tunnel, not to the app behind it.
		out.Header.Del("Authorization")
	}
	for _, name := range o.RemoveHeaders {
		out.Header.Del(name)
		if strings.EqualFold(name, "Host") {
			out.Host = ""
		}
	}
	for _, kv := range o.SetHeaders {
		if strings.EqualFold(kv[0], "Host") {
			out.Host = kv[1]
			continue
		}
		out.Header.Set(kv[0], kv[1])
	}
	for _, kv := range o.AddHeaders {
		if strings.EqualFold(kv[0], "Host") {
			out.Host = kv[1]
			continue
		}
		out.Header.Add(kv[0], kv[1])
	}
	if o.ClientIPHdr != "" && clientIP != "" {
		out.Header.Set(o.ClientIPHdr, clientIP)
	}
}

func writeCORSHeaders(w http.Header, r *http.Request) {
	origin := r.Header.Get("Origin")
	if origin == "" {
		origin = "*"
	} else {
		w.Set("Access-Control-Allow-Credentials", "true")
		w.Add("Vary", "Origin")
	}
	w.Set("Access-Control-Allow-Origin", origin)
}

// statusRecorder captures what the visitor received, for the inspector.
type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(p []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(p)
	s.bytes += int64(n)
	return n, err
}

func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Hijack keeps WebSocket upgrades working through the recorder.
func (s *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := s.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("hijack not supported")
	}
	if s.status == 0 {
		s.status = http.StatusSwitchingProtocols
	}
	return h.Hijack()
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// serveWithOptions runs the owner's access rules, CORS and the request log
// around the reverse proxy. It returns after the response is complete.
func (p *HTTPProxyServer) serveTunnel(w http.ResponseWriter, r *http.Request, sub, ip string, route *tunnelRoute) {
	var opts *TunnelOptions
	if prov, ok := route.client.(OptionsProvider); ok {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		o, err := prov.TunnelOptions(ctx)
		cancel()
		if err != nil {
			rejectRequest(w, r, http.StatusServiceUnavailable, p.siteDomain)
			return
		}
		opts = o
	}
	obs, _ := route.client.(RequestObserver)
	if obs != nil && !obs.WantsRequestLog() {
		obs = nil
	}
	start := time.Now()
	rec := &statusRecorder{ResponseWriter: w}
	var reqHeaders http.Header
	if obs != nil {
		reqHeaders = r.Header.Clone()
		reqHeaders.Del(RealIPHeader)
	}
	note := ""
	defer func() {
		if obs == nil {
			return
		}
		status := rec.status
		if status == 0 {
			status = http.StatusBadGateway
		}
		obs.ObserveRequest(RequestLog{
			Time: start, Method: r.Method, URI: r.URL.RequestURI(), Host: r.Host, Status: status,
			DurationMS: time.Since(start).Milliseconds(), Bytes: rec.bytes, ClientIP: ip,
			ReqHeaders: reqHeaders, RespHeaders: rec.Header().Clone(), Note: note,
		})
	}()

	if opts != nil {
		if !opts.AllowsIP(ip) {
			note = "blocked by IP allowlist"
			WriteErrorPageL(rec, r, http.StatusForbidden, Msg{"Access denied", "Không có quyền truy cập"},
				Msg{"Your IP address is not allowed to open this tunnel.", "Địa chỉ IP của bạn không được phép mở tunnel này."}, p.siteDomain)
			return
		}
		preflight := r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != ""
		if opts.CORS {
			// Browsers must be able to read the proxy's own 401/403 answers too.
			writeCORSHeaders(rec.Header(), r)
			if preflight {
				note = "CORS preflight answered by proxy"
				h := rec.Header()
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS, HEAD")
				if req := r.Header.Get("Access-Control-Request-Headers"); req != "" && validHeaderValue(req) {
					h.Set("Access-Control-Allow-Headers", req)
				}
				h.Set("Access-Control-Max-Age", "600")
				rec.WriteHeader(http.StatusNoContent)
				return
			}
		}
		if !(preflight && opts.PassPreflight) && !opts.authorized(r) {
			note = "authentication required"
			if len(opts.BasicAuth) > 0 {
				rec.Header().Set("WWW-Authenticate", `Basic realm="ProxVN tunnel", charset="UTF-8"`)
			} else {
				rec.Header().Set("WWW-Authenticate", `Bearer realm="ProxVN tunnel"`)
			}
			rec.Header().Set("Cache-Control", "no-store")
			http.Error(rec, "401 Unauthorized", http.StatusUnauthorized)
			return
		}
	}
	if route.warn && p.serveInterstitial(rec, r, sub, ip, route) {
		note = "anonymous-tunnel warning page"
		return
	}
	if opts != nil && opts.CORS {
		// The app's own CORS headers win; ModifyResponse fills them in otherwise.
		for _, h := range []string{"Access-Control-Allow-Origin", "Access-Control-Allow-Credentials"} {
			rec.Header().Del(h)
		}
	}
	route.requests.Add(1)
	r = r.WithContext(context.WithValue(r.Context(), optionsKey{}, opts))
	route.proxy.ServeHTTP(rec, r)
}

type optionsKey struct{}

func optionsFrom(r *http.Request) *TunnelOptions {
	o, _ := r.Context().Value(optionsKey{}).(*TunnelOptions)
	return o
}
