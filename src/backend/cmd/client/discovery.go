package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const defaultDiscoveryURL = "https://" + defaultSiteDomain + "/api/public/connection"

const maxDiscoveryBytes = 16 << 10

var errInvalidDiscovery = errors.New("invalid authenticated connection discovery")

// connectionEndpoint is immutable after a control session is published. Data
// streams use that session's address and pins even while a reconnect discovers
// a replacement server.
type connectionEndpoint struct {
	address string
	pins    []string
	// autoPinned: pins came from automatic discovery for a manually chosen
	// server (see autodiscovery.go); an accepted certificate also refreshes
	// the trust-on-first-use store.
	autoPinned bool
}

type connectionDiscovery struct {
	Version    int      `json:"version"`
	TunnelAddr string   `json:"tunnel_addr"`
	CertPins   []string `json:"cert_pins"`
}

// decodeDiscoveryObject rejects duplicate and case-variant field names as well
// as unknown fields, so proxies and clients cannot interpret different values
// from an ambiguous response.
func decodeDiscoveryObject(raw []byte, names ...string) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return nil, fmt.Errorf("%w: expected JSON object", errInvalidDiscovery)
	}
	allowed := make(map[string]bool, len(names))
	for _, name := range names {
		allowed[name] = true
	}
	fields := make(map[string]json.RawMessage, len(names))
	for decoder.More() {
		keyToken, err := decoder.Token()
		key, ok := keyToken.(string)
		if err != nil || !ok || !allowed[key] || fields[key] != nil {
			return nil, fmt.Errorf("%w: unknown or duplicate JSON field", errInvalidDiscovery)
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, fmt.Errorf("%w: malformed JSON field", errInvalidDiscovery)
		}
		fields[key] = value
	}
	if _, err := decoder.Token(); err != nil {
		return nil, fmt.Errorf("%w: incomplete JSON object", errInvalidDiscovery)
	}
	if err := decoder.Decode(new(any)); err != io.EOF || len(fields) != len(names) {
		return nil, fmt.Errorf("%w: missing or trailing JSON fields", errInvalidDiscovery)
	}
	return fields, nil
}

func validateDiscoveryURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
		return fmt.Errorf("%w: discovery must use an HTTPS URL without credentials, query or fragment", errInvalidDiscovery)
	}
	if err := validateConnectionHost(u.Hostname()); err != nil {
		return fmt.Errorf("%w: invalid discovery hostname", errInvalidDiscovery)
	}
	if u.Port() != "" {
		port, err := strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 {
			return fmt.Errorf("%w: invalid discovery port", errInvalidDiscovery)
		}
	}
	return nil
}

func validateConnectionHost(host string) error {
	if host == "" || strings.ContainsAny(host, " /\\@?#:%\t\r\n") {
		// A colon is only valid inside a parsed IPv6 address.
		if net.ParseIP(host) == nil {
			return fmt.Errorf("invalid tunnel hostname")
		}
	}
	if net.ParseIP(host) != nil {
		return nil
	}
	host = strings.TrimSuffix(host, ".")
	if len(host) == 0 || len(host) > 253 {
		return fmt.Errorf("invalid tunnel hostname")
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return fmt.Errorf("invalid tunnel hostname")
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
				return fmt.Errorf("invalid tunnel hostname")
			}
		}
	}
	return nil
}

func validateTunnelAddress(address string) error {
	host, rawPort, err := net.SplitHostPort(address)
	if err != nil || validateConnectionHost(host) != nil {
		return fmt.Errorf("%w: expected a valid tunnel host:port", errInvalidDiscovery)
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil || port < 1 || port > 65535 || strconv.Itoa(port) != rawPort {
		return fmt.Errorf("%w: invalid tunnel port", errInvalidDiscovery)
	}
	return nil
}

func (d connectionDiscovery) endpoint() (connectionEndpoint, error) {
	if d.Version != 1 {
		return connectionEndpoint{}, fmt.Errorf("%w: unsupported discovery version", errInvalidDiscovery)
	}
	if err := validateTunnelAddress(d.TunnelAddr); err != nil {
		return connectionEndpoint{}, err
	}
	if len(d.CertPins) < 1 || len(d.CertPins) > 2 {
		return connectionEndpoint{}, fmt.Errorf("%w: expected one or two trusted certificate pins", errInvalidDiscovery)
	}
	pins := make([]string, len(d.CertPins))
	for i, pin := range d.CertPins {
		if err := validateCertPin(pin); err != nil {
			return connectionEndpoint{}, fmt.Errorf("%w: malformed certificate pin", errInvalidDiscovery)
		}
		pins[i] = strings.ToLower(pin)
		if i > 0 && pins[i] == pins[0] {
			return connectionEndpoint{}, fmt.Errorf("%w: duplicate certificate pin", errInvalidDiscovery)
		}
	}
	return connectionEndpoint{address: d.TunnelAddr, pins: pins}, nil
}

// fetchConnectionDiscovery never follows redirects or accepts an unverified
// HTTPS response. The HTTPS origin is the stable trust anchor, so DNS can move
// between VPS providers without distributing a new client or a new leaf pin.
func fetchConnectionDiscovery(ctx context.Context, rawURL string, httpClient *http.Client) (connectionEndpoint, error) {
	if err := validateDiscoveryURL(rawURL); err != nil {
		return connectionEndpoint{}, err
	}
	clientCopy := *httpClient
	clientCopy.CheckRedirect = func(*http.Request, []*http.Request) error {
		return fmt.Errorf("%w: discovery redirects are not allowed", errInvalidDiscovery)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return connectionEndpoint{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := clientCopy.Do(req)
	if err != nil {
		return connectionEndpoint{}, fmt.Errorf("authenticated server discovery: %w", err)
	}
	defer resp.Body.Close()
	if resp.TLS == nil || len(resp.TLS.VerifiedChains) == 0 {
		return connectionEndpoint{}, fmt.Errorf("%w: HTTPS certificate was not verified", errInvalidDiscovery)
	}
	if resp.StatusCode != http.StatusOK {
		return connectionEndpoint{}, fmt.Errorf("authenticated server discovery returned HTTP %d", resp.StatusCode)
	}
	contentType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		return connectionEndpoint{}, fmt.Errorf("%w: expected a JSON response", errInvalidDiscovery)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDiscoveryBytes+1))
	if err != nil {
		return connectionEndpoint{}, fmt.Errorf("read authenticated discovery: %w", err)
	}
	if len(body) > maxDiscoveryBytes {
		return connectionEndpoint{}, fmt.Errorf("%w: response exceeds size limit", errInvalidDiscovery)
	}
	envelope, err := decodeDiscoveryObject(body, "success", "data")
	if err != nil {
		return connectionEndpoint{}, err
	}
	var success bool
	if json.Unmarshal(envelope["success"], &success) != nil || !success {
		return connectionEndpoint{}, fmt.Errorf("%w: unsuccessful discovery response", errInvalidDiscovery)
	}
	fields, err := decodeDiscoveryObject(envelope["data"], "version", "tunnel_addr", "cert_pins")
	if err != nil {
		return connectionEndpoint{}, err
	}
	var discovered connectionDiscovery
	if json.Unmarshal(fields["version"], &discovered.Version) != nil || json.Unmarshal(fields["tunnel_addr"], &discovered.TunnelAddr) != nil || json.Unmarshal(fields["cert_pins"], &discovered.CertPins) != nil {
		return connectionEndpoint{}, fmt.Errorf("%w: invalid discovery field types", errInvalidDiscovery)
	}
	return discovered.endpoint()
}

func (c *client) effectiveDiscoveryURL() string {
	if c.discoveryURL != "" {
		return c.discoveryURL
	}
	if c.disableDefaultDiscovery {
		return ""
	}
	// An explicit certificate pin is an operator override and keeps direct
	// connections available without depending on the public discovery service.
	if c.certFingerprint == "" && strings.EqualFold(c.serverAddr, defaultServerAddr) {
		return defaultDiscoveryURL
	}
	return ""
}

func (c *client) resolveConnectionEndpoint() (connectionEndpoint, error) {
	if c.certFingerprint != "" {
		if err := validateCertPin(c.certFingerprint); err != nil {
			return connectionEndpoint{}, err
		}
	}
	if discoveryURL := c.effectiveDiscoveryURL(); discoveryURL != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		defer transport.CloseIdleConnections()
		return fetchConnectionDiscovery(ctx, discoveryURL, &http.Client{Transport: transport, Timeout: 10 * time.Second})
	}
	if err := validateTunnelAddress(c.serverAddr); err != nil {
		return connectionEndpoint{}, err
	}
	if endpoint, ok := c.autoDiscover(); ok {
		return endpoint, nil
	}
	return connectionEndpoint{address: c.serverAddr}, nil
}

func (c *client) sessionEndpoint(session *controlSession) connectionEndpoint {
	if session != nil && session.endpoint.address != "" {
		return session.endpoint
	}
	return connectionEndpoint{address: c.serverAddr}
}

func (c *client) canRefreshDiscoveryAfterPinMismatch() bool {
	return c.certFingerprint == "" && (c.effectiveDiscoveryURL() != "" || c.autoDiscoveryActive())
}
