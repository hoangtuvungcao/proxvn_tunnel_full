package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// The session key identifies a tunnel to the server. Persisting it per
// (server, protocol, local target) lets a restarted client — or a client that
// reconnects after the server crashed — get the same public port / subdomain
// back while the server still holds the reservation (10 min for guests,
// 24 h for logged-in accounts).

type savedSession struct {
	Key       string `json:"key"`
	Port      int    `json:"port,omitempty"`
	Subdomain string `json:"subdomain,omitempty"`
	SavedAt   int64  `json:"saved_at"`
}

var sessionMu sync.Mutex

func sessionFile() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".proxvn", "sessions.json")
}

func sessionID(server, proto, local string) string { return server + "|" + proto + "|" + local }

func (c *client) sessionStoreIdentity() string {
	if discoveryURL := c.effectiveDiscoveryURL(); discoveryURL != "" {
		return "discovery:" + discoveryURL
	}
	return c.serverAddr
}

func loadSessions() map[string]savedSession {
	m := map[string]savedSession{}
	if f := sessionFile(); f != "" {
		if b, err := os.ReadFile(f); err == nil { // #nosec G304 -- user's own file
			_ = json.Unmarshal(b, &m)
		}
	}
	if m == nil {
		m = make(map[string]savedSession)
	}
	return m
}

// restoreSession fills key/port/subdomain from a previous run (if recent).
func (c *client) restoreSession() {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	sessions := loadSessions()
	s, ok := sessions[sessionID(c.sessionStoreIdentity(), c.protocol, c.localAddr)]
	// A one-time upgrade from the official legacy endpoint may retain its own
	// reservation, but a custom discovery trust anchor never inherits another
	// server's persisted reconnect key.
	if !ok && c.discoveryURL == "" && c.effectiveDiscoveryURL() == defaultDiscoveryURL {
		s, ok = sessions[sessionID(defaultServerAddr, c.protocol, c.localAddr)]
	}
	if !ok || time.Since(time.Unix(s.SavedAt, 0)) > 48*time.Hour {
		return
	}
	c.key = s.Key
	if c.remotePort == 0 {
		c.remotePort = s.Port
	}
	if c.subdomain == "" {
		c.subdomain = s.Subdomain
	}
	c.restored = true
}

// saveSession records the current key and address (best effort).
func (c *client) saveSession() {
	f := sessionFile()
	if f == "" || c.key == "" {
		return
	}
	sessionMu.Lock()
	defer sessionMu.Unlock()
	m := loadSessions()
	now := time.Now()
	for k, v := range m { // prune old entries
		if now.Sub(time.Unix(v.SavedAt, 0)) > 7*24*time.Hour {
			delete(m, k)
		}
	}
	m[sessionID(c.sessionStoreIdentity(), c.protocol, c.localAddr)] = savedSession{Key: c.key, Port: c.remotePort, Subdomain: c.subdomain, SavedAt: now.Unix()}
	_ = writePrivateJSON(f, m)
}
