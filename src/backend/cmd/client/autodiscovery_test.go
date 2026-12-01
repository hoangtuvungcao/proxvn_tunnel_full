package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAutoDiscoveryCandidates(t *testing.T) {
	for addr, want := range map[string][]string{
		"tunnel.example.com:8882":  {"https://tunnel.example.com/api/public/connection", "https://example.com/api/public/connection"},
		"TUNNEL.Example.com.:8882": {"https://tunnel.example.com/api/public/connection", "https://example.com/api/public/connection"},
		"vpn.example.com:8882":     {"https://vpn.example.com/api/public/connection"},
		"tunnel.com:8882":          {"https://tunnel.com/api/public/connection"}, // never the public suffix "com"
		"203.0.113.10:8882":        nil,
		"[2001:db8::1]:8882":       nil,
		"localhost:8882":           nil,
		"no-port":                  nil,
	} {
		if got := autoDiscoveryCandidates(addr); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: got %v want %v", addr, got, want)
		}
	}
}

// discoveryRedirectClient sends every request to srv while verifying TLS for
// the requested name, like a real resolver pointing all names at one host.
// httptest certificates are valid for example.com and 127.0.0.1 only.
func discoveryRedirectClient(srv *httptest.Server) *http.Client {
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	return &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
		},
	}}
}

func discoveryServer(t *testing.T, addr string, pins []string, hits *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{
			"version": 1, "tunnel_addr": addr, "cert_pins": pins,
		}})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestAutoDiscoveryUsesWebsitePinsForManualServer(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	pin := strings.Repeat("c", 64)
	var hits atomic.Int32
	srv := discoveryServer(t, "tunnel.example.com:8882", []string{pin}, &hits)
	c := &client{serverAddr: "tunnel.example.com:8882", disableDefaultDiscovery: true, discoveryHTTP: discoveryRedirectClient(srv)}

	// tunnel.example.com is not covered by the test certificate, so this also
	// proves the fallback to the website domain (installer layout).
	ep, err := c.resolveConnectionEndpoint()
	if err != nil {
		t.Fatal(err)
	}
	if !ep.autoPinned || ep.address != "tunnel.example.com:8882" || len(ep.pins) != 1 || ep.pins[0] != pin {
		t.Fatalf("endpoint %+v", ep)
	}
	if !c.autoDiscoveryActive() || !c.canRefreshDiscoveryAfterPinMismatch() {
		t.Fatal("a certificate mismatch must trigger a discovery refresh in auto mode")
	}
	if c.sessionStoreIdentity() != "tunnel.example.com:8882" {
		t.Fatalf("auto discovery must not change saved-session identity: %q", c.sessionStoreIdentity())
	}
}

func TestAutoDiscoveryIsLockedToTheChosenServer(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var hits atomic.Int32
	srv := discoveryServer(t, "attacker.example.net:8882", []string{strings.Repeat("d", 64)}, &hits)
	c := &client{serverAddr: "tunnel.example.com:8882", disableDefaultDiscovery: true, discoveryHTTP: discoveryRedirectClient(srv)}
	ep, err := c.resolveConnectionEndpoint()
	if err != nil {
		t.Fatal(err)
	}
	if ep.autoPinned || len(ep.pins) != 0 || ep.address != "tunnel.example.com:8882" {
		t.Fatalf("website redirected the client: %+v", ep)
	}
	// Negative result is cached: no request storm on every reconnect.
	before := hits.Load()
	if _, err := c.resolveConnectionEndpoint(); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != before {
		t.Fatal("discovery retried immediately after failing")
	}
}

func TestAutoDiscoveryRespectsExplicitChoices(t *testing.T) {
	var hits atomic.Int32
	srv := discoveryServer(t, "tunnel.example.com:8882", []string{strings.Repeat("e", 64)}, &hits)
	for name, c := range map[string]*client{
		"explicit pin": {serverAddr: "tunnel.example.com:8882", disableDefaultDiscovery: true, certFingerprint: strings.Repeat("f", 64)},
		"insecure":     {serverAddr: "tunnel.example.com:8882", disableDefaultDiscovery: true, insecureSkipVerify: true},
		"ip address":   {serverAddr: "203.0.113.10:8882", disableDefaultDiscovery: true},
	} {
		c.discoveryHTTP = discoveryRedirectClient(srv)
		ep, err := c.resolveConnectionEndpoint()
		if err != nil || ep.autoPinned || len(ep.pins) != 0 {
			t.Fatalf("%s: auto discovery overrode an explicit choice: %+v %v", name, ep, err)
		}
	}
	if hits.Load() != 0 {
		t.Fatal("discovery contacted although the user chose a pin, insecure mode or an IP")
	}
}

func TestAutoPinnedCertificateRefreshesTrustOnFirstUseStore(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	oldCert, newCert := []byte("old-vps-cert"), []byte("new-vps-cert")
	c := &client{serverAddr: "tunnel.example.com:8882", disableDefaultDiscovery: true}
	if err := c.rememberPinForAddress(c.serverAddr, discoveryPinFor(oldCert)); err != nil {
		t.Fatal(err)
	}
	state := tls.ConnectionState{PeerCertificates: []*x509.Certificate{{Raw: newCert}}}

	// Without authenticated pins a changed certificate is refused (TOFU).
	if err := c.buildTLSConfigForEndpoint(connectionEndpoint{address: c.serverAddr}).VerifyConnection(state); err == nil {
		t.Fatal("TOFU accepted a changed certificate")
	}
	// The website now lists the new certificate: accepted and remembered.
	ep := connectionEndpoint{address: c.serverAddr, pins: []string{discoveryPinFor(newCert)}, autoPinned: true}
	if err := c.buildTLSConfigForEndpoint(ep).VerifyConnection(state); err != nil {
		t.Fatalf("authenticated rotation rejected: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(home, ".proxvn", "known_servers.json"))
	if err != nil || !strings.Contains(string(raw), discoveryPinFor(newCert)) || strings.Contains(string(raw), discoveryPinFor(oldCert)) {
		t.Fatalf("store not refreshed: %s %v", raw, err)
	}
	// Later, with the website unreachable, the remembered new certificate works.
	if err := c.buildTLSConfigForEndpoint(connectionEndpoint{address: c.serverAddr}).VerifyConnection(state); err != nil {
		t.Fatalf("fallback after rotation: %v", err)
	}
}
