package main

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// verifyCertFingerprint is a custom certificate verification callback
// that checks if the server's certificate matches the expected fingerprint
func verifyCertFingerprint(rawCerts [][]byte, expectedFingerprint string) error {
	if expectedFingerprint == "" {
		// No pinning required
		return nil
	}

	if len(rawCerts) == 0 {
		return fmt.Errorf("no certificates presented by server")
	}

	// Parse the leaf certificate
	cert, err := x509.ParseCertificate(rawCerts[0])
	if err != nil {
		return fmt.Errorf("failed to parse certificate: %w", err)
	}

	// Calculate SHA256 fingerprint
	fingerprint := sha256.Sum256(cert.Raw)
	actualFingerprint := hex.EncodeToString(fingerprint[:])

	// Compare with expected
	if actualFingerprint != expectedFingerprint {
		return fmt.Errorf("certificate fingerprint mismatch: expected %s, got %s",
			expectedFingerprint, actualFingerprint)
	}

	return nil
}

// builtinPins are the control-certificate fingerprints of official servers.
// They make the default setup MITM-proof with zero configuration.
var builtinPins = map[string]string{
	"tunnel.proxvn.io.vn": "006c9ded5961b33eb8545e5469c58ca5c905e7736577896a5e427221e367ca63",
	"15.235.254.191":      "006c9ded5961b33eb8545e5469c58ca5c905e7736577896a5e427221e367ca63",
}

var knownMu sync.Mutex

var errCertChanged = fmt.Errorf("server certificate changed")

func knownServersFile() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".proxvn", "known_servers.json")
}

func loadKnownServers() map[string]string {
	m := map[string]string{}
	if f := knownServersFile(); f != "" {
		if b, err := os.ReadFile(f); err == nil { // #nosec G304 -- user's own file
			_ = json.Unmarshal(b, &m)
		}
	}
	return m
}

// expectedPin returns the fingerprint the server must present:
// --cert-pin > built-in pin for official servers > pin remembered on first use.
// An empty result means "first contact": accept and remember (like SSH).
func (c *client) expectedPin() (pin, source string) {
	if c.certFingerprint != "" {
		return c.certFingerprint, "--cert-pin"
	}
	host := c.serverAddr
	if h, _, err := net.SplitHostPort(c.serverAddr); err == nil {
		host = h
	}
	if p, ok := builtinPins[strings.ToLower(host)]; ok {
		return p, "built-in"
	}
	knownMu.Lock()
	defer knownMu.Unlock()
	return loadKnownServers()[strings.ToLower(c.serverAddr)], "known_servers"
}

func (c *client) rememberPin(fp string) {
	f := knownServersFile()
	if f == "" {
		return
	}
	knownMu.Lock()
	defer knownMu.Unlock()
	m := loadKnownServers()
	key := strings.ToLower(c.serverAddr)
	if m[key] != "" {
		return
	}
	m[key] = fp
	_ = os.MkdirAll(filepath.Dir(f), 0o700)
	b, _ := json.MarshalIndent(m, "", "  ")
	_ = os.WriteFile(f, b, 0o600)
	log.Printf(T("[client] trusting %s on first use (fingerprint %s…) — saved to %s", "[client] tin cậy %s ở lần kết nối đầu (fingerprint %s…) — đã lưu vào %s"), c.serverAddr, fp[:16], f)
}

// buildTLSConfig creates the TLS config for control and data connections.
// The control certificate is self-signed, so authenticity comes from
// certificate pinning, which is automatic: built-in pins for official servers
// and trust-on-first-use for self-hosted ones.
func (c *client) buildTLSConfig() *tls.Config {
	config := &tls.Config{
		MinVersion: tls.VersionTLS12,
		// #nosec G402 -- verification is done by VerifyPeerCertificate (pinning)
		InsecureSkipVerify: true,
	}
	// Session resumption makes every extra data stream much cheaper. Resumed
	// sessions come only from full handshakes that already passed the pin check.
	c.tlsCacheOnce.Do(func() { c.tlsCache = tls.NewLRUClientSessionCache(64) })
	config.ClientSessionCache = c.tlsCache

	if c.insecureSkipVerify {
		return config
	}
	config.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
		if len(rawCerts) == 0 {
			return fmt.Errorf("server presented no certificate")
		}
		sum := sha256.Sum256(rawCerts[0])
		got := hex.EncodeToString(sum[:])
		want, src := c.expectedPin()
		if want == "" {
			c.rememberPin(got)
			return nil
		}
		if !strings.EqualFold(want, got) {
			return fmt.Errorf(T("server certificate changed (%s pin %s…, got %s…). This can mean a man-in-the-middle attack. If the server was reinstalled, remove its entry from ~/.proxvn/known_servers.json or pass --cert-pin %s",
				"chứng chỉ server đã thay đổi (pin %s %s…, nhận %s…). Có thể bị tấn công giả mạo. Nếu server vừa cài lại, xóa dòng tương ứng trong ~/.proxvn/known_servers.json hoặc dùng --cert-pin %s"),
				src, want[:12], got[:12], got)
		}
		return nil
	}
	return config
}
