package http

import (
	"net"
	"net/http"
	"strings"
)

// RealIPHeader carries the trusted visitor IP from the HTTPS front door to the
// in-process site/API handler. Incoming copies are always stripped first.
const RealIPHeader = "X-Proxvn-Real-Ip"

// Cloudflare published edge ranges (https://www.cloudflare.com/ips/).
var cloudflareCIDRs = []string{
	"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22",
	"141.101.64.0/18", "108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20",
	"197.234.240.0/22", "198.41.128.0/17", "162.158.0.0/15", "104.16.0.0/13",
	"104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
	"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32",
	"2405:8100::/32", "2a06:98c0::/29", "2c0f:f248::/32",
}

var cloudflareNets = func() []*net.IPNet {
	out := make([]*net.IPNet, 0, len(cloudflareCIDRs))
	for _, c := range cloudflareCIDRs {
		if _, n, err := net.ParseCIDR(c); err == nil {
			out = append(out, n)
		}
	}
	return out
}()

// IsCloudflareIP reports whether ip belongs to Cloudflare's edge.
func IsCloudflareIP(ip net.IP) bool {
	for _, n := range cloudflareNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// ClientIP returns the visitor IP for a request that reached the HTTPS/HTTP
// front door, or an empty string for an ambiguous or invalid peer identity.
// Forwarding headers are only honoured from trusted hops:
//   - a loopback peer (local nginx bridge) may set X-Real-IP / X-Forwarded-For,
//   - a Cloudflare edge peer may set CF-Connecting-IP.
//
// Anything else uses the TCP peer address, so the header cannot be spoofed
// by clients connecting to the origin directly.
func ClientIP(r *http.Request) string {
	peer := forwardingPeer(r)
	if peer == nil {
		return ""
	}
	if IsCloudflareIP(peer) {
		// A public edge cannot receive a visitor from the origin's loopback
		// or private network. Never let a claimed edge identity grant local
		// administration privileges to an otherwise remote request.
		if v := singleIP(r.Header.Values("CF-Connecting-IP")); isPublicVisitor(v) {
			return v.String()
		}
	}
	return peer.String()
}

func remoteIP(addr string) net.IP {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	return net.ParseIP(host)
}

// forwardingPeer identifies the immediate hop before an optional local bridge.
// Inspect the rightmost XFF hop because a bridge may append to untrusted input.
// X-Real-IP is preferred only when it contains one unambiguous numeric address.
func forwardingPeer(r *http.Request) net.IP {
	peer := remoteIP(r.RemoteAddr)
	if peer == nil || !peer.IsLoopback() {
		return peer
	}
	if values := r.Header.Values("X-Real-IP"); len(values) > 0 {
		if ip := singleIP(values); ip != nil {
			return ip
		}
		// A malformed forwarded identity must not fall back to loopback.
		return nil
	}
	if values := r.Header.Values("X-Forwarded-For"); len(values) > 0 {
		last := values[len(values)-1]
		if i := strings.LastIndexByte(last, ','); i >= 0 {
			last = last[i+1:]
		}
		return net.ParseIP(strings.TrimSpace(last))
	}
	return peer
}

func singleIP(values []string) net.IP {
	if len(values) != 1 {
		return nil
	}
	return net.ParseIP(strings.TrimSpace(values[0]))
}

func isPublicVisitor(ip net.IP) bool {
	return ip != nil && ip.IsGlobalUnicast() && !ip.IsPrivate()
}

// Strip visitor-supplied identity aliases before handing a request to the site
// or a tunnel. Downstream apps must see only the identity validated above.
func stripIdentityHeaders(h http.Header) {
	for _, name := range []string{RealIPHeader, "Forwarded", "X-Forwarded-For", "X-Real-IP", "CF-Connecting-IP", "CF-Connecting-IPv6", "True-Client-IP", "X-Client-IP", "X-Original-Forwarded-For"} {
		h.Del(name)
	}
}

// CloudflareCIDRs returns a copy of Cloudflare's published edge ranges.
func CloudflareCIDRs() []string { return append([]string(nil), cloudflareCIDRs...) }
