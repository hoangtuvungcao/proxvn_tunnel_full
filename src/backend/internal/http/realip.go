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
// front door. Forwarding headers are only honoured from trusted hops:
//   - a loopback peer (local nginx bridge) may set X-Real-IP / X-Forwarded-For,
//   - a Cloudflare edge peer may set CF-Connecting-IP.
//
// Anything else uses the TCP peer address, so the header cannot be spoofed
// by clients connecting to the origin directly.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer := net.ParseIP(host)
	if peer == nil {
		return host
	}
	if peer.IsLoopback() {
		if v := firstIP(r.Header.Get("X-Real-IP")); v != nil {
			peer = v
		} else if v := lastIP(r.Header.Get("X-Forwarded-For")); v != nil {
			peer = v
		}
	}
	if IsCloudflareIP(peer) {
		if v := firstIP(r.Header.Get("CF-Connecting-IP")); v != nil {
			return v.String()
		}
	}
	return peer.String()
}

func firstIP(s string) net.IP {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, ','); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	return net.ParseIP(s)
}

func lastIP(s string) net.IP {
	parts := strings.Split(s, ",")
	return net.ParseIP(strings.TrimSpace(parts[len(parts)-1]))
}
