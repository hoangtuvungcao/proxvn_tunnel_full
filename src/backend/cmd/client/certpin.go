package main

import (
	"crypto/sha256"
	"crypto/subtle"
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

	if err := validateCertPin(expectedFingerprint); err != nil {
		return err
	}
	// Compare with expected
	if subtle.ConstantTimeCompare([]byte(actualFingerprint), []byte(strings.ToLower(expectedFingerprint))) != 1 {
		return fmt.Errorf("certificate fingerprint mismatch: expected %s, got %s",
			expectedFingerprint, actualFingerprint)
	}

	return nil
}

var knownMu sync.Mutex

var errCertChanged = fmt.Errorf("server certificate changed")
var errInvalidCertPin = fmt.Errorf("invalid server certificate pin")

func validateCertPin(pin string) error {
	decoded, err := hex.DecodeString(pin)
	if err != nil || len(decoded) != sha256.Size {
		return fmt.Errorf("%w: expected 64 hexadecimal characters", errInvalidCertPin)
	}
	return nil
}

func knownServersFile() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".proxvn", "known_servers.json")
}

func loadKnownServers() (map[string]string, error) {
	m := map[string]string{}
	if f := knownServersFile(); f != "" {
		b, err := os.ReadFile(f) // #nosec G304 -- user's own file
		if err == nil {
			if err := json.Unmarshal(b, &m); err != nil || m == nil {
				return nil, fmt.Errorf("invalid trusted server store %s", f)
			}
		} else if !os.IsNotExist(err) {
			return nil, fmt.Errorf("read trusted server store: %w", err)
		}
	}
	return m, nil
}

// expectedPin returns the fingerprint the server must present:
// --cert-pin or config cert_pin > pin remembered on first use.
// An empty result means "first contact": accept and remember (like SSH).
func (c *client) expectedPin() (pin, source string, err error) {
	return c.expectedPinForAddress(c.serverAddr)
}

func (c *client) expectedPinForAddress(address string) (pin, source string, err error) {
	if c.certFingerprint != "" {
		return c.certFingerprint, "--cert-pin", nil
	}
	knownMu.Lock()
	defer knownMu.Unlock()
	known, err := loadKnownServers()
	if err != nil {
		return "", "known_servers", err
	}
	return known[strings.ToLower(address)], "known_servers", nil
}

func (c *client) rememberPin(fp string) error {
	return c.rememberPinForAddress(c.serverAddr, fp)
}

func (c *client) rememberPinForAddress(address, fp string) error {
	if err := validateCertPin(fp); err != nil {
		return err
	}
	f := knownServersFile()
	if f == "" {
		return fmt.Errorf("cannot locate trusted certificate store")
	}
	knownMu.Lock()
	defer knownMu.Unlock()
	m, err := loadKnownServers()
	if err != nil {
		return err
	}
	key := strings.ToLower(address)
	if known := m[key]; known != "" {
		if !strings.EqualFold(known, fp) {
			return errCertChanged
		}
		return nil
	}
	m[key] = fp
	if err := writePrivateJSON(f, m); err != nil {
		return fmt.Errorf("save trusted server certificate: %w", err)
	}
	log.Printf(T("[client] trusting %s on first use (fingerprint %s…) — saved to %s", "[client] tin cậy %s ở lần kết nối đầu (fingerprint %s…) — đã lưu vào %s"), address, fp[:16], f)
	return nil
}

// buildTLSConfig creates the TLS config for control and data connections.
// The control certificate is self-signed, so authenticity comes from
// certificate pinning: pins from authenticated HTTPS discovery, explicit user
// pins, or trust-on-first-use for directly configured self-hosted servers.
func (c *client) buildTLSConfig() *tls.Config {
	return c.buildTLSConfigForEndpoint(connectionEndpoint{address: c.serverAddr})
}

func (c *client) buildTLSConfigForEndpoint(endpoint connectionEndpoint) *tls.Config {
	endpoint.pins = append([]string(nil), endpoint.pins...)
	config := &tls.Config{
		MinVersion: tls.VersionTLS12,
		// #nosec G402 -- verification is done by VerifyConnection (pinning)
		InsecureSkipVerify: true,
	}
	if host, _, err := net.SplitHostPort(endpoint.address); err == nil {
		config.ServerName = host
	}
	// VerifyConnection runs on resumed sessions too, so changing a stored or
	// explicit pin cannot be bypassed by an earlier cached TLS session.
	c.tlsCacheOnce.Do(func() { c.tlsCache = tls.NewLRUClientSessionCache(64) })
	config.ClientSessionCache = c.tlsCache

	if c.insecureSkipVerify && len(endpoint.pins) == 0 && c.certFingerprint == "" {
		return config
	}
	config.VerifyConnection = func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) == 0 {
			return fmt.Errorf("server presented no certificate")
		}
		sum := sha256.Sum256(state.PeerCertificates[0].Raw)
		got := hex.EncodeToString(sum[:])
		pins, src := endpoint.pins, "HTTPS discovery"
		if c.certFingerprint != "" || len(pins) == 0 {
			want, source, err := c.expectedPinForAddress(endpoint.address)
			if err != nil {
				return err
			}
			if want == "" {
				if strings.EqualFold(endpoint.address, defaultServerAddr) || c.discoveryURL != "" {
					return fmt.Errorf("%w: no authenticated certificate pins were resolved", errInvalidDiscovery)
				}
				return c.rememberPinForAddress(endpoint.address, got)
			}
			pins, src = []string{want}, source
		}
		for _, want := range pins {
			if err := validateCertPin(want); err != nil {
				return err
			}
			if subtle.ConstantTimeCompare([]byte(strings.ToLower(want)), []byte(got)) == 1 {
				if endpoint.autoPinned {
					// Keep the fallback store current: if the website is down
					// later, the newest authenticated certificate still works.
					if err := c.storeAuthenticatedPin(endpoint.address, got); err != nil {
						log.Printf("[client] could not update trusted server store: %v", err)
					}
				}
				return nil
			}
		}
		return fmt.Errorf("%w: "+T("server certificate does not match trusted %s pins (received %s…). Verify the server configuration before changing trusted pins.",
			"chứng chỉ server không khớp pin %s tin cậy (nhận %s…). Hãy xác minh cấu hình server trước khi thay đổi pin."), errCertChanged, src, got[:12])
	}
	return config
}
