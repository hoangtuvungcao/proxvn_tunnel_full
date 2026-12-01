package main

// Admin activity feed: a bounded, in-memory ring of operational events
// (tunnels opened/closed/kicked/refused, IP blocks). Nothing is persisted and
// visitor traffic is never logged here. Identical consecutive events within
// eventCoalesce are merged into one entry with a count, so a flood of
// refusals cannot push every other event out of the ring.

import (
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const (
	eventRingSize = 500
	eventCoalesce = 30 * time.Second
)

type serverEvent struct {
	Seq     uint64 `json:"seq"`
	Time    int64  `json:"time"`
	Kind    string `json:"kind"`
	Message string `json:"message"`
	IP      string `json:"ip,omitempty"`
	User    string `json:"user,omitempty"`
	Tunnel  string `json:"tunnel,omitempty"`
	Count   int    `json:"count"`
}

type eventRing struct {
	mu    sync.Mutex
	items []serverEvent
	seq   uint64
}

var (
	eventsOnce sync.Once
	eventsLog  *eventRing
)

// events is process-wide so every code path (including tests that build a
// bare server) can record without initialization order concerns.
func events() *eventRing {
	eventsOnce.Do(func() { eventsLog = &eventRing{} })
	return eventsLog
}

func (r *eventRing) add(e serverEvent) {
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	if n := len(r.items); n > 0 {
		last := &r.items[n-1]
		if last.Kind == e.Kind && last.IP == e.IP && last.Message == e.Message && now.Unix()-last.Time <= int64(eventCoalesce/time.Second) {
			last.Count++
			last.Time = now.Unix()
			r.seq++
			last.Seq = r.seq
			return
		}
	}
	r.seq++
	e.Seq, e.Time, e.Count = r.seq, now.Unix(), 1
	r.items = append(r.items, e)
	if len(r.items) > eventRingSize {
		r.items = append(r.items[:0:0], r.items[len(r.items)-eventRingSize:]...)
	}
}

// list returns events newest first, optionally only those changed after seq.
func (r *eventRing) list(after uint64, limit int) []serverEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]serverEvent, 0, len(r.items))
	for i := len(r.items) - 1; i >= 0 && (limit <= 0 || len(out) < limit); i-- {
		if r.items[i].Seq > after {
			out = append(out, r.items[i])
		}
	}
	return out
}

func tunnelLabel(c *clientSession, base string) string {
	switch {
	case c.subdomain != "" && c.protocol == "tls":
		return "tls://" + c.subdomain + "." + base
	case c.subdomain != "":
		return "https://" + c.subdomain + "." + base
	case c.publicPort > 0:
		return c.protocol + " :" + strconv.Itoa(c.publicPort)
	}
	return c.protocol
}

func sessionVia(c *clientSession) string {
	if c.via == "ssh" {
		if c.userID == "" {
			return "ssh, anonymous"
		}
		return "ssh"
	}
	return "client"
}

func (s *server) eventTunnelOpen(c *clientSession) {
	events().add(serverEvent{Kind: "tunnel_open", IP: c.remoteIP, User: c.username, Tunnel: c.clientID,
		Message: fmt.Sprintf("%s (%s)", tunnelLabel(c, s.httpBaseDomain()), sessionVia(c))})
}

func (s *server) eventTunnelClose(c *clientSession) {
	events().add(serverEvent{Kind: "tunnel_close", IP: c.remoteIP, User: c.username, Tunnel: c.clientID,
		Message: fmt.Sprintf("%s · %s · %s", tunnelLabel(c, s.httpBaseDomain()),
			humanBytes(c.bytesTotal()), time.Since(c.connectedAt).Round(time.Second))})
}

func (c *clientSession) bytesTotal() uint64 {
	return atomic.LoadUint64(&c.bytesUp) + atomic.LoadUint64(&c.bytesDown)
}
