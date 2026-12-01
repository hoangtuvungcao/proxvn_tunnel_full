package main

// Automatic discovery for self-hosted servers.
//
// A user who only types --server tunnel.example.com:8882 (no --cert-pin, no
// --discovery-url) gets the same certificate rotation and VPS migration
// support as the official service, without a new client download:
//
//   - the client asks https://<host>/api/public/connection and, when the host
//     is named "tunnel.<domain>" as the installer sets it up, the website at
//     https://<domain>/api/public/connection;
//   - the response must be served over WebPKI-verified HTTPS (as for explicit
//     discovery) and its tunnel_addr must be exactly the server the user
//     chose: only the certificate pins are taken, so a website can never
//     redirect the user to a different server;
//   - a certificate accepted through those pins replaces the trust-on-first-
//     use pin in known_servers.json, so the client keeps working with the
//     newest certificate even while the website is unreachable;
//   - when no candidate answers, the client falls back to the existing
//     trust-on-first-use behaviour. Auto discovery therefore never weakens
//     the previous security model; it only adds authenticated pins.

import (
	"context"
	"crypto/tls"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	autoDiscoveryTimeout  = 4 * time.Second
	autoDiscoveryNegative = 10 * time.Minute // retry interval after no candidate answered
)

type autoDiscoveryState struct {
	mu        sync.Mutex
	url       string // candidate that answered last time (tried first)
	noneUntil time.Time
	announced bool
	warned    map[string]bool
}

// autoDiscoveryCandidates returns discovery URLs derived from a tunnel
// address. IP addresses and single-label names have none (no public
// certificate can authenticate them).
func autoDiscoveryCandidates(address string) []string {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "" || net.ParseIP(host) != nil || !strings.Contains(host, ".") || validateConnectionHost(host) != nil {
		return nil
	}
	out := []string{"https://" + host + "/api/public/connection"}
	// The installer convention: tunnel.<domain> for the tunnel, <domain> for
	// the website. Require at least two labels so a public suffix is never
	// consulted.
	if parent, ok := strings.CutPrefix(host, "tunnel."); ok && strings.Count(parent, ".") >= 1 {
		out = append(out, "https://"+parent+"/api/public/connection")
	}
	return out
}

func sameTunnelAddress(a, b string) bool {
	ha, pa, err1 := net.SplitHostPort(a)
	hb, pb, err2 := net.SplitHostPort(b)
	if err1 != nil || err2 != nil || pa != pb {
		return false
	}
	return strings.EqualFold(strings.TrimSuffix(ha, "."), strings.TrimSuffix(hb, "."))
}

func (c *client) autoDiscoveryHTTPClient() *http.Client {
	if c.discoveryHTTP != nil {
		return c.discoveryHTTP
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	transport.DisableKeepAlives = true
	return &http.Client{Transport: transport, Timeout: autoDiscoveryTimeout}
}

// autoDiscoveryAllowed: only for a manually chosen server without an explicit
// pin, explicit discovery URL or an explicit request to skip verification.
func (c *client) autoDiscoveryAllowed() bool {
	return c.certFingerprint == "" && c.discoveryURL == "" && !c.insecureSkipVerify && c.effectiveDiscoveryURL() == ""
}

// autoDiscover returns authenticated pins for c.serverAddr when the server's
// website publishes them.
func (c *client) autoDiscover() (connectionEndpoint, bool) {
	if !c.autoDiscoveryAllowed() {
		return connectionEndpoint{}, false
	}
	candidates := autoDiscoveryCandidates(c.serverAddr)
	if len(candidates) == 0 {
		return connectionEndpoint{}, false
	}
	st := &c.auto
	st.mu.Lock()
	if time.Now().Before(st.noneUntil) {
		st.mu.Unlock()
		return connectionEndpoint{}, false
	}
	if st.url != "" {
		ordered := []string{st.url}
		for _, u := range candidates {
			if u != st.url {
				ordered = append(ordered, u)
			}
		}
		candidates = ordered
	}
	st.mu.Unlock()

	httpClient := c.autoDiscoveryHTTPClient()
	for _, u := range candidates {
		ctx, cancel := context.WithTimeout(context.Background(), autoDiscoveryTimeout)
		ep, err := fetchConnectionDiscovery(ctx, u, httpClient)
		cancel()
		if err != nil {
			continue
		}
		if !sameTunnelAddress(ep.address, c.serverAddr) {
			st.mu.Lock()
			if st.warned == nil {
				st.warned = map[string]bool{}
			}
			if !st.warned[u] {
				st.warned[u] = true
				log.Printf(T("[client] %s publishes a different tunnel address (%s); ignored. Use --discovery-url %s to follow it.",
					"[client] %s công bố địa chỉ tunnel khác (%s); bỏ qua. Dùng --discovery-url %s nếu muốn đi theo."), u, ep.address, u)
			}
			st.mu.Unlock()
			continue
		}
		ep.address = c.serverAddr
		ep.autoPinned = true
		st.mu.Lock()
		st.url, st.noneUntil = u, time.Time{}
		if !st.announced {
			st.announced = true
			log.Printf(T("[client] using authenticated certificate pins from %s", "[client] dùng pin chứng chỉ đã xác thực từ %s"), u)
		}
		st.mu.Unlock()
		return ep, true
	}
	st.mu.Lock()
	st.url, st.noneUntil = "", time.Now().Add(autoDiscoveryNegative)
	st.mu.Unlock()
	return connectionEndpoint{}, false
}

// autoDiscoveryActive reports whether the last resolution used auto pins, so
// a certificate mismatch is retried (the website may already list the new
// certificate) instead of aborting.
func (c *client) autoDiscoveryActive() bool {
	c.auto.mu.Lock()
	defer c.auto.mu.Unlock()
	return c.auto.url != ""
}

// storeAuthenticatedPin replaces the trust-on-first-use pin for address with a
// certificate that was just authenticated by discovery pins.
func (c *client) storeAuthenticatedPin(address, fp string) error {
	if err := validateCertPin(fp); err != nil {
		return err
	}
	f := knownServersFile()
	if f == "" {
		return nil
	}
	knownMu.Lock()
	defer knownMu.Unlock()
	m, err := loadKnownServers()
	if err != nil {
		return err
	}
	key := strings.ToLower(address)
	old := m[key]
	if strings.EqualFold(old, fp) {
		return nil
	}
	m[key] = strings.ToLower(fp)
	if err := writePrivateJSON(f, m); err != nil {
		return err
	}
	if old != "" {
		log.Printf(T("[client] %s rotated its certificate; trusted the new one through authenticated discovery (%s…)",
			"[client] %s đã thay chứng chỉ; tin chứng chỉ mới qua discovery đã xác thực (%s…)"), address, fp[:16])
	}
	return nil
}
