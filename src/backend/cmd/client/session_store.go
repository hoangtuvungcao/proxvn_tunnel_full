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

func loadSessions() map[string]savedSession {
	m := map[string]savedSession{}
	if f := sessionFile(); f != "" {
		if b, err := os.ReadFile(f); err == nil { // #nosec G304 -- user's own file
			_ = json.Unmarshal(b, &m)
		}
	}
	return m
}

// restoreSession fills key/port/subdomain from a previous run (if recent).
func (c *client) restoreSession() {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	s, ok := loadSessions()[sessionID(c.serverAddr, c.protocol, c.localAddr)]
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
	m[sessionID(c.serverAddr, c.protocol, c.localAddr)] = savedSession{Key: c.key, Port: c.remotePort, Subdomain: c.subdomain, SavedAt: now.Unix()}
	_ = os.MkdirAll(filepath.Dir(f), 0o700)
	b, _ := json.MarshalIndent(m, "", "  ")
	tmp := f + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, f)
	}
}
