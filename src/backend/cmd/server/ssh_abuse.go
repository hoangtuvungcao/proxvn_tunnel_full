package main

// Abuse controls for the SSH gateway.
//
// Anonymous SSH tunnels need no download, no account and no binary that AV
// vendors could flag, so they are the cheapest tool ProxVN offers to an
// abuser. Defense in depth, from the socket inwards:
//
//  1. Admission (shared with the native port): IP blocklist, per-IP pending
//     handshakes and connection rate, a global handshake rate, a 15 s
//     handshake deadline and the global connection semaphore.
//  2. Protocol surface: only "tcpip-forward" (-R). direct-tcpip (-L/-D),
//     exec, sftp and agent forwarding are refused, so the gateway can never
//     be used as an open proxy into the server's network. One forward per
//     connection; a connection without -R is dropped after a few seconds.
//  3. Credentials: API keys are shape-checked before the database lookup and
//     every failed key spends from a per-IP budget; an exhausted budget
//     blocks the IP (the same blocklist the console manages).
//  4. Anonymous quotas: concurrent sessions per IP (IPv6 grouped per /64)
//     and server-wide, hard lifetime, shared bandwidth throttle, total
//     traffic quota, fewer concurrent streams, random subdomain/port only.
//  5. Visitor protection: browser visitors of anonymous HTTP tunnels get a
//     click-through warning page served by the proxy (internal/http), and
//     responses carry X-Robots-Tag: noindex so phishing pages are not
//     indexed under the operator's domain.
//  6. Accountability: every registration is logged with IP and identity,
//     shown in the console (via=ssh, anonymous, expires_at) and can be
//     kicked or IP-blocked from there.
//
// Sessions authenticated with an API key skip 4 and 5: they are bound to an
// account and fall under MaxTunnelsPerUser like the native client.

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
)

const (
	sshAuthFailBurst    = 10               // failed API keys tolerated per IP...
	sshAuthFailRefill   = time.Minute      // ...refilling one per minute
	sshAuthFailBlockFor = 30 * time.Minute // block once the budget is spent
)

type sshAnonPolicy struct {
	ttl         time.Duration
	maxPerIP    int
	maxTotal    int
	bytesPerSec int64
	quotaBytes  int64
	warning     bool
	allowTCP    bool
}

func (s *server) sshAnonPolicy() sshAnonPolicy {
	c := s.cfg.SSH
	p := sshAnonPolicy{
		ttl: c.AnonTTL, maxPerIP: c.AnonMaxPerIP, maxTotal: c.AnonMaxTotal,
		bytesPerSec: int64(c.AnonBandwidthKBps) * 1024, quotaBytes: int64(c.AnonQuotaMB) * 1024 * 1024,
		warning: c.AnonWarning, allowTCP: c.AnonymousTCP,
	}
	if p.ttl <= 0 || p.ttl > 24*time.Hour {
		p.ttl = 60 * time.Minute
	}
	if p.maxPerIP <= 0 {
		p.maxPerIP = 2
	}
	if p.maxTotal <= 0 {
		p.maxTotal = 300
	}
	return p
}

// admitSSHSession enforces concurrency limits. Caller holds registrationMu so
// two connections from one IP cannot both pass the count.
func (s *server) admitSSHSession(session *clientSession, p sshAnonPolicy) error {
	ipKey := rateLimitKey(session.remoteIP)
	anonFromIP, anonTotal, anyFromIP, perUser := 0, 0, 0, 0
	s.clientsMu.RLock()
	for _, c := range s.clients {
		sameIP := rateLimitKey(c.remoteIP) == ipKey
		if c.userID == "" {
			if sameIP {
				anyFromIP++
			}
			if c.via == "ssh" {
				anonTotal++
				if sameIP {
					anonFromIP++
				}
			}
		}
		if session.userID != "" && c.userID == session.userID {
			perUser++
		}
	}
	s.clientsMu.RUnlock()

	if session.userID != "" {
		if limit := serviceSettings().MaxTunnelsPerUser; limit > 0 && perUser >= limit && session.pool == "" {
			return fmt.Errorf("account limit reached (%d concurrent tunnels)", limit)
		}
		return nil
	}
	if isLoopbackIP(session.remoteIP) {
		return nil
	}
	if anonFromIP >= p.maxPerIP {
		return fmt.Errorf("too many anonymous SSH tunnels from your IP (max %d) - use an API key for more", p.maxPerIP)
	}
	if s.maxTunnelsPerIP > 0 && anyFromIP >= s.maxTunnelsPerIP {
		return fmt.Errorf("too many tunnels from your IP (max %d)", s.maxTunnelsPerIP)
	}
	if anonTotal >= p.maxTotal {
		return errors.New("the server is at its anonymous tunnel capacity - try later or use an API key")
	}
	return nil
}

// authFailed spends one unit of the IP's failed-key budget and blocks the IP
// once it is gone, stopping online guessing of API keys.
func (g *sshGateway) authFailed(ip string) {
	s := g.s
	s.rateLimitersMu.Lock()
	limiter := s.getRateLimiterLocked(ip, time.Now())
	allowed := false
	if limiter != nil {
		if limiter.sshAuthFails == nil {
			limiter.sshAuthFails = rate.NewLimiter(rate.Every(sshAuthFailRefill), sshAuthFailBurst)
		}
		allowed = limiter.sshAuthFails.Allow()
	}
	s.rateLimitersMu.Unlock()
	if !allowed && !isLoopbackIP(ip) {
		s.blockIP(ip, sshAuthFailBlockFor, "SSH gateway: too many invalid API keys")
		s.logOnce(fmt.Sprintf("[ssh] blocked %s for %s: too many invalid API keys", ip, sshAuthFailBlockFor), "ssh_authblock_"+ip, time.Minute)
	}
}

// sshMeter throttles and counts the traffic of one anonymous tunnel, shared
// by all of its streams and both directions.
type sshMeter struct {
	lim       *rate.Limiter
	burst     int
	quota     uint64
	used      atomic.Uint64
	exceeded  atomic.Bool
	quotaOnce sync.Once
}

var errSSHQuota = errors.New("anonymous traffic quota exceeded")

func newSSHMeter(bytesPerSec, quotaBytes int64) *sshMeter {
	m := &sshMeter{}
	if bytesPerSec > 0 {
		burst := int(bytesPerSec)
		if burst < 64*1024 {
			burst = 64 * 1024
		}
		m.lim = rate.NewLimiter(rate.Limit(bytesPerSec), burst)
		m.burst = burst
	}
	if quotaBytes > 0 {
		m.quota = uint64(quotaBytes)
	}
	return m
}

// account waits for bandwidth and charges n bytes against the quota.
func (m *sshMeter) account(ctx context.Context, n int, onQuota func()) error {
	if m == nil || n <= 0 {
		return nil
	}
	if m.exceeded.Load() {
		return errSSHQuota
	}
	if m.lim != nil {
		for left := n; left > 0; {
			chunk := left
			if chunk > m.burst {
				chunk = m.burst
			}
			if err := m.lim.WaitN(ctx, chunk); err != nil {
				return err
			}
			left -= chunk
		}
	}
	if m.quota > 0 && m.used.Add(uint64(n)) > m.quota {
		m.exceeded.Store(true)
		m.quotaOnce.Do(func() {
			if onQuota != nil {
				onQuota()
			}
		})
		return errSSHQuota
	}
	return nil
}
