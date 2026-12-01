package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func discoveryPinFor(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func discoveryTLSClient(server *httptest.Server, verify bool) *http.Client {
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	if verify {
		roots := x509.NewCertPool()
		roots.AddCert(server.Certificate())
		transport.TLSClientConfig.RootCAs = roots
	}
	return &http.Client{Transport: transport}
}

func TestFetchConnectionDiscoveryValidatesHTTPSAndPinList(t *testing.T) {
	current := strings.Repeat("a", 64)
	next := strings.Repeat("b", 64)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/public/connection" || r.Header.Get("Accept") != "application/json" {
			t.Errorf("unexpected discovery request: %s %s headers=%v", r.Method, r.URL.Path, r.Header)
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{
			"version": 1, "tunnel_addr": "[2001:db8::10]:9443", "cert_pins": []string{current, next},
		}})
	}))
	defer server.Close()

	endpoint, err := fetchConnectionDiscovery(context.Background(), server.URL+"/api/public/connection", discoveryTLSClient(server, true))
	if err != nil {
		t.Fatal(err)
	}
	if endpoint.address != "[2001:db8::10]:9443" || len(endpoint.pins) != 2 || endpoint.pins[0] != current || endpoint.pins[1] != next {
		t.Fatalf("discovered endpoint = %+v", endpoint)
	}
	config := (&client{}).buildTLSConfigForEndpoint(endpoint)
	if err := config.VerifyConnection(tls.ConnectionState{PeerCertificates: []*x509.Certificate{{Raw: []byte("next-vps-cert")}}}); err == nil {
		t.Fatal("unadvertised certificate accepted")
	}

	raw := []byte("next-vps-cert")
	endpoint.pins[1] = discoveryPinFor(raw)
	if err := config.VerifyConnection(tls.ConnectionState{PeerCertificates: []*x509.Certificate{{Raw: raw}}}); err == nil {
		t.Fatal("test expected old copied policy to reject newly mutated pin")
	}
	rotated := (&client{}).buildTLSConfigForEndpoint(endpoint)
	if err := rotated.VerifyConnection(tls.ConnectionState{PeerCertificates: []*x509.Certificate{{Raw: raw}}}); err != nil {
		t.Fatalf("staged next certificate was rejected: %v", err)
	}
}

func TestFetchConnectionDiscoveryFailsClosedOnBadBootstrapOrPayload(t *testing.T) {
	valid := `{"success":true,"data":{"version":1,"tunnel_addr":"edge.example.test:8882","cert_pins":["` + strings.Repeat("a", 64) + `"]}}`
	validJSON, err := json.Marshal(map[string]any{"success": true, "data": map[string]any{
		"version": 1, "tunnel_addr": "edge.example.test:8882", "cert_pins": []string{strings.Repeat("a", 64)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	valid = string(validJSON)
	for _, tc := range []struct {
		name        string
		status      int
		body        string
		contentType string
		location    string
	}{
		{"server error", http.StatusServiceUnavailable, valid, "application/json", ""},
		{"bad content type", http.StatusOK, valid, "text/html", ""},
		{"bad JSON", http.StatusOK, `{"success":true,"data":{"version":2}}`, "application/json", ""},
		{"unknown field", http.StatusOK, strings.Replace(valid, `"version":1`, `"version":1,"private_key":"secret"`, 1), "application/json", ""},
		{"duplicate envelope field", http.StatusOK, strings.Replace(valid, `"success":true`, `"success":false,"success":true`, 1), "application/json", ""},
		{"duplicate endpoint field", http.StatusOK, strings.Replace(valid, `"version":1`, `"version":2,"version":1`, 1), "application/json", ""},
		{"case variant field", http.StatusOK, strings.Replace(valid, `"version":1`, `"Version":1`, 1), "application/json", ""},
		{"bad host", http.StatusOK, strings.Replace(valid, "edge.example.test:8882", "edge.example.test/evil:8882", 1), "application/json", ""},
		{"bad pin", http.StatusOK, strings.Replace(valid, strings.Repeat("a", 64), "short", 1), "application/json", ""},
		{"no pins", http.StatusOK, strings.Replace(valid, `"`+strings.Repeat("a", 64)+`"`, ``, 1), "application/json", ""},
		{"unsuccessful", http.StatusOK, strings.Replace(valid, `"success":true`, `"success":false`, 1), "application/json", ""},
		{"trailing object", http.StatusOK, valid + `{}`, "application/json", ""},
		{"oversized", http.StatusOK, valid + strings.Repeat(" ", maxDiscoveryBytes), "application/json", ""},
		{"redirect", http.StatusFound, valid, "application/json", "https://example.test/elsewhere"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			switch tc.name {
			case "unknown field":
				tc.body = strings.Replace(valid, "data", "private_key", 1)
			case "duplicate envelope field":
				tc.body = "{" + `"success":false,` + strings.TrimPrefix(valid, "{")
			case "duplicate endpoint field":
				tc.body = strings.Replace(valid, "cert_pins", "version", 1)
			case "case variant field":
				tc.body = strings.Replace(valid, "version", "Version", 1)
			case "no pins":
				tc.body = strings.Replace(valid, "cert_pins", "pins", 1)
			case "unsuccessful":
				tc.body = strings.Replace(valid, "true", "false", 1)
			}
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.location != "" {
					http.Redirect(w, r, tc.location, tc.status)
					return
				}
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			_, err := fetchConnectionDiscovery(context.Background(), server.URL+"/api/public/connection", discoveryTLSClient(server, true))
			if err == nil {
				t.Fatal("invalid discovery accepted")
			}
		})
	}

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(valid)) }))
	defer server.Close()
	if _, err := fetchConnectionDiscovery(context.Background(), server.URL+"/api/public/connection", discoveryTLSClient(server, false)); err == nil {
		t.Fatal("unverified HTTPS response accepted")
	}
	for _, rawURL := range []string{
		"http://example.test/api/public/connection", "https://user@example.test/api/public/connection",
		"https://example.test/path?x=1", "https://example.test:65536/api/public/connection",
	} {
		if _, err := fetchConnectionDiscovery(context.Background(), rawURL, &http.Client{}); err == nil {
			t.Errorf("unsafe discovery URL accepted: %s", rawURL)
		}
	}
}

func TestDiscoveryPinOverrideAndAddressValidation(t *testing.T) {
	for _, address := range []string{"example.test:0", "example.test:65536", "https://example.test:443", "example.test/path:443", "[fe80::1%eth0]:443"} {
		if err := validateTunnelAddress(address); err == nil {
			t.Errorf("invalid tunnel address accepted: %s", address)
		}
	}
	for _, address := range []string{"example.test:443", "127.0.0.1:8882", "[2001:db8::1]:443"} {
		if err := validateTunnelAddress(address); err != nil {
			t.Errorf("valid tunnel address rejected: %s: %v", address, err)
		}
	}

	cert := []byte("advertised-certificate")
	custom := []byte("operator-override-certificate")
	endpoint := connectionEndpoint{address: "new-vps.example.test:8882", pins: []string{discoveryPinFor(cert)}}
	plain := (&client{}).buildTLSConfigForEndpoint(endpoint)
	state := tls.ConnectionState{PeerCertificates: []*x509.Certificate{{Raw: cert}}}
	if err := plain.VerifyConnection(state); err != nil {
		t.Fatalf("advertised certificate rejected: %v", err)
	}
	state.PeerCertificates[0] = &x509.Certificate{Raw: custom}
	if err := plain.VerifyConnection(state); !errors.Is(err, errCertChanged) {
		t.Fatalf("unadvertised certificate was not rejected: %v", err)
	}
	operator := &client{certFingerprint: discoveryPinFor(custom)}
	overridden := operator.buildTLSConfigForEndpoint(endpoint)
	if err := overridden.VerifyConnection(state); err != nil {
		t.Fatalf("explicit operator pin was not honored: %v", err)
	}
	operator.insecureSkipVerify = true
	manual := operator.buildTLSConfigForEndpoint(connectionEndpoint{address: endpoint.address})
	state.PeerCertificates[0] = &x509.Certificate{Raw: cert}
	if err := manual.VerifyConnection(state); !errors.Is(err, errCertChanged) {
		t.Fatalf("explicit pin bypassed by insecure flag: %v", err)
	}
	if _, err := (&client{discoveryURL: "http://example.test/api/public/connection"}).resolveConnectionEndpoint(); !errors.Is(err, errInvalidDiscovery) {
		t.Fatalf("invalid configured discovery URL did not fail closed: %v", err)
	}
}

func TestDiscoveryOriginAndPinOverrideSelection(t *testing.T) {
	defaultClient := &client{serverAddr: defaultServerAddr}
	if defaultClient.effectiveDiscoveryURL() != defaultDiscoveryURL || !defaultClient.canRefreshDiscoveryAfterPinMismatch() {
		t.Fatal("official default no longer uses authenticated discovery")
	}
	defaultClient.activeEndpoint = connectionEndpoint{address: "migrated.example.test:9443", pins: []string{strings.Repeat("a", 64)}}
	if defaultClient.effectiveDiscoveryURL() != defaultDiscoveryURL {
		t.Fatal("migrated endpoint replaced the stable bootstrap origin")
	}
	manual := &client{serverAddr: defaultServerAddr, disableDefaultDiscovery: true}
	if manual.effectiveDiscoveryURL() != "" || manual.canRefreshDiscoveryAfterPinMismatch() {
		t.Fatal("explicit --server should remain manual")
	}
	manual.discoveryURL = "https://chosen.example.test/api/public/connection"
	if manual.effectiveDiscoveryURL() != manual.discoveryURL {
		t.Fatal("explicit discovery origin was not honored")
	}
	manual.certFingerprint = strings.Repeat("a", 64)
	if manual.canRefreshDiscoveryAfterPinMismatch() {
		t.Fatal("explicit user pin must not be replaced after mismatch")
	}
	custom := &client{serverAddr: "custom.example.test:8882", certFingerprint: strings.Repeat("b", 64)}
	endpoint, err := custom.resolveConnectionEndpoint()
	if err != nil || endpoint.address != custom.serverAddr || len(endpoint.pins) != 0 {
		t.Fatalf("manual pin/server override = %+v, %v", endpoint, err)
	}
}

func TestDiscoveryOriginSeparatesPersistedSessionKeys(t *testing.T) {
	isolateClientHome(t)
	original := &client{serverAddr: defaultServerAddr, discoveryURL: "https://first.example.test/api/public/connection", protocol: "tcp", localAddr: "127.0.0.1:22", key: "first-private-reconnect-key", remotePort: 12345}
	original.saveSession()
	restored := &client{serverAddr: defaultServerAddr, discoveryURL: original.discoveryURL, protocol: original.protocol, localAddr: original.localAddr}
	restored.restoreSession()
	if restored.key != original.key || restored.remotePort != original.remotePort {
		t.Fatal("same discovery origin lost its reservation")
	}
	changedOrigin := &client{serverAddr: defaultServerAddr, discoveryURL: "https://other.example.test/api/public/connection", protocol: original.protocol, localAddr: original.localAddr}
	changedOrigin.restoreSession()
	if changedOrigin.key != "" || changedOrigin.remotePort != 0 {
		t.Fatal("changing discovery trust origin leaked another server's reconnect key")
	}
}
