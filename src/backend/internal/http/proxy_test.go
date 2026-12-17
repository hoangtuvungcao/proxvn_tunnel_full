package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPlainHTTPTrustsSchemeOnlyFromProxy(t *testing.T) {
	for _, tc := range []struct {
		name, peer, proto, visitor string
		want                       int
	}{
		{"direct spoofed forwarded proto", "203.0.113.10:1234", "https", "", http.StatusMovedPermanently},
		{"direct spoofed cloudflare", "203.0.113.10:1234", "", `{"scheme":"https"}`, http.StatusMovedPermanently},
		{"cloudflare HTTPS", "173.245.48.1:1234", "https", "", http.StatusNoContent},
		{"cloudflare visitor HTTPS", "173.245.48.1:1234", "", `{"scheme":"https"}`, http.StatusNoContent},
		{"local bridge HTTPS", "127.0.0.1:1234", "https", "", http.StatusNoContent},
		{"plaintext cloudflare", "173.245.48.1:1234", "http", "", http.StatusMovedPermanently},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := NewHTTPProxyServer(nil, "example.test", "example.test", 443, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }), nil)
			r := httptest.NewRequest(http.MethodGet, "http://example.test/a?b=c", nil)
			r.RemoteAddr = tc.peer
			r.Header.Set("X-Forwarded-Proto", tc.proto)
			r.Header.Set("CF-Visitor", tc.visitor)
			w := httptest.NewRecorder()
			p.handlePlainHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status %d, want %d", w.Code, tc.want)
			}
			if tc.want == http.StatusMovedPermanently && w.Header().Get("Location") != "https://example.test/a?b=c" {
				t.Fatalf("redirect: %s", w.Header().Get("Location"))
			}
		})
	}
}

func TestPlainHTTPBridgeDoesNotTrustPublicSchemeClaims(t *testing.T) {
	for _, tc := range []struct {
		name, forwardedPeer string
		want                int
	}{
		{"direct visitor through nginx", "203.0.113.10", http.StatusMovedPermanently},
		{"cloudflare through nginx", "173.245.48.1", http.StatusNoContent},
		{"malformed bridge identity", "not-an-ip", http.StatusMovedPermanently},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := NewHTTPProxyServer(nil, "example.test", "example.test", 443, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			}), nil)
			r := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
			r.RemoteAddr = "127.0.0.1:1234"
			r.Header.Set("X-Real-IP", tc.forwardedPeer)
			r.Header.Set("X-Forwarded-Proto", "https")
			r.Header.Set("CF-Visitor", `{"scheme":"https"}`)
			w := httptest.NewRecorder()
			p.handlePlainHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status %d, want %d", w.Code, tc.want)
			}
		})
	}
}

func TestPlainHTTPLinkAPIFromLocalPanel(t *testing.T) {
	for _, tc := range []struct {
		name, peer, realIP, path, sig string
		want                          int
	}{
		{"local panel, signed link call", "127.0.0.1:1234", "", "/api/link/v1/hello", "x", http.StatusNoContent},
		{"local panel, unsigned", "127.0.0.1:1234", "", "/api/link/v1/hello", "", http.StatusMovedPermanently},
		{"local panel, other path", "127.0.0.1:1234", "", "/api/admin/users", "x", http.StatusMovedPermanently},
		{"visitor relayed by local nginx", "127.0.0.1:1234", "203.0.113.10", "/api/link/v1/hello", "x", http.StatusMovedPermanently},
		{"remote caller", "203.0.113.10:1234", "", "/api/link/v1/hello", "x", http.StatusMovedPermanently},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := NewHTTPProxyServer(nil, "example.test", "example.test", 443, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			}), nil)
			r := httptest.NewRequest(http.MethodGet, "http://example.test"+tc.path, nil)
			r.RemoteAddr = tc.peer
			if tc.realIP != "" {
				r.Header.Set("X-Real-IP", tc.realIP)
			}
			if tc.sig != "" {
				r.Header.Set("X-Link-Sig", tc.sig)
			}
			w := httptest.NewRecorder()
			p.handlePlainHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status %d, want %d", w.Code, tc.want)
			}
		})
	}
}
