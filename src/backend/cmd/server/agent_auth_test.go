package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAgentAuthDiscoveryUsesConfiguredOriginAndHTTPValidators(t *testing.T) {
	st := newTestStaticSite(t)
	st.s.cfg.Server.SiteDomain = "self-host.example.org"
	r := httptest.NewRequest(http.MethodGet, "/auth.md", nil)
	r.Host = "untrusted.example"
	w := httptest.NewRecorder()
	st.ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/markdown") {
		t.Fatalf("auth.md unavailable: %d %v", w.Code, w.Header())
	}
	body := w.Body.String()
	for _, required := range []string{"# auth.md", "https://self-host.example.org/console/", "https://self-host.example.org/mcp", "--discovery-url https://self-host.example.org/api/public/connection --insecure=false", "does not forward the API key", "does not revoke"} {
		if !strings.Contains(body, required) {
			t.Errorf("missing supported authentication guidance %q", required)
		}
	}
	for _, internal := range []string{"JWT", "administrat", "/api/me", "/api/auth", "/api/profile", "%!"} {
		if strings.Contains(body, internal) {
			t.Errorf("public document describes the server's inside: %q", internal)
		}
	}
	if strings.Contains(body, "untrusted.example") || strings.Contains(body, "proxvn.io.vn") {
		t.Fatal("authentication document ignored the configured deployment origin")
	}
	head := serveStatic(st, http.MethodHead, "/auth.md")
	if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Length") != w.Header().Get("Content-Length") {
		t.Fatalf("invalid HEAD: %d %v", head.Code, head.Header())
	}
	r = httptest.NewRequest(http.MethodGet, "/auth.md", nil)
	r.Header.Set("If-None-Match", w.Header().Get("ETag"))
	w = httptest.NewRecorder()
	st.ServeHTTP(w, r)
	if w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Fatalf("auth.md did not revalidate: %d", w.Code)
	}
}

func TestPublicDiscoveryDoesNotAdvertiseUnsupportedOAuth(t *testing.T) {
	st := newTestStaticSite(t)
	w := serveStatic(st, http.MethodGet, "/openapi.json")
	var api struct {
		Security []any `json:"security"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &api); err != nil || api.Security == nil || len(api.Security) != 0 {
		t.Fatalf("public API must explicitly require no credentials: %v %s", err, w.Body.String())
	}
	for _, p := range []string{"/.well-known/openid-configuration", "/.well-known/oauth-authorization-server", "/.well-known/oauth-protected-resource"} {
		if w := serveStatic(st, http.MethodGet, p); w.Code != http.StatusNotFound {
			t.Fatalf("unsupported OAuth discovery %s returned %d", p, w.Code)
		}
	}
}
