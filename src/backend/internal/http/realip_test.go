package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIPTrustChain(t *testing.T) {
	for _, tc := range []struct {
		name, peer, real, forwarded, cloudflare, want string
	}{
		{"direct spoof ignored", "203.0.113.10:1234", "127.0.0.1", "127.0.0.1", "127.0.0.1", "203.0.113.10"},
		{"edge visitor", "173.245.48.1:1234", "", "", "198.51.100.12", "198.51.100.12"},
		{"edge cannot claim loopback", "173.245.48.1:1234", "", "", "127.0.0.1", "173.245.48.1"},
		{"edge cannot claim mapped loopback", "173.245.48.1:1234", "", "", "::ffff:127.0.0.1", "173.245.48.1"},
		{"edge cannot claim private network", "173.245.48.1:1234", "", "", "10.0.0.1", "173.245.48.1"},
		{"edge cannot claim private IPv6", "173.245.48.1:1234", "", "", "fd00::1", "173.245.48.1"},
		{"edge cannot claim unspecified", "173.245.48.1:1234", "", "", "::", "173.245.48.1"},
		{"edge cannot claim list", "173.245.48.1:1234", "", "", "127.0.0.1, 198.51.100.12", "173.245.48.1"},
		{"edge IPv6 visitor", "[2606:4700::1]:1234", "", "", "2001:db8:1::2", "2001:db8:1::2"},
		{"local bridge direct visitor", "127.0.0.1:1234", "203.0.113.10", "", "127.0.0.1", "203.0.113.10"},
		{"local bridge edge visitor", "127.0.0.1:1234", "173.245.48.1", "", "198.51.100.12", "198.51.100.12"},
		{"local bridge malformed identity", "127.0.0.1:1234", "garbage", "", "", ""},
		{"local bridge ambiguous identity", "127.0.0.1:1234", "127.0.0.1, 203.0.113.10", "", "", ""},
		{"appended XFF does not trust first hop", "127.0.0.1:1234", "", "127.0.0.1, 203.0.113.10", "", "203.0.113.10"},
		{"appended edge XFF", "127.0.0.1:1234", "", "127.0.0.1, 173.245.48.1", "198.51.100.12", "198.51.100.12"},
		{"local request without bridge", "127.0.0.1:1234", "", "", "127.0.0.2", "127.0.0.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "https://example.test/", nil)
			r.RemoteAddr = tc.peer
			if tc.real != "" {
				r.Header.Set("X-Real-IP", tc.real)
			}
			if tc.forwarded != "" {
				r.Header.Set("X-Forwarded-For", tc.forwarded)
			}
			if tc.cloudflare != "" {
				r.Header.Set("CF-Connecting-IP", tc.cloudflare)
			}
			if got := ClientIP(r); got != tc.want {
				t.Fatalf("ClientIP = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestClientIPRejectsDuplicateIdentityHeaders(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "https://example.test/", nil)
	r.RemoteAddr = "173.245.48.1:1234"
	r.Header.Add("CF-Connecting-IP", "127.0.0.1")
	r.Header.Add("CF-Connecting-IP", "198.51.100.12")
	if got := ClientIP(r); got != "173.245.48.1" {
		t.Fatalf("duplicate edge identity accepted: %q", got)
	}
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Add("X-Real-IP", "127.0.0.1")
	r.Header.Add("X-Real-IP", "198.51.100.12")
	if got := ClientIP(r); got != "" {
		t.Fatalf("duplicate bridge identity accepted: %q", got)
	}
}
