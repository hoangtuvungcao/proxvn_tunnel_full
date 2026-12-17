package main

import (
	"net"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	maxTransportLimiterKeys   = 16384
	transportLimiterTTL       = 10 * time.Minute
	maxPendingHandshakes      = 1024
	maxPendingHandshakesPerIP = 32
	maxPublicStreamsPerIP     = 128
	maxUDPSessionsPerTunnel   = 256
	udpPacketsPerSecond       = 1000
	udpPacketBurst            = 2000
)

// getRateLimiter gets or creates a rate limiter for a client IP
func (s *server) getRateLimiter(clientIP string) *rateLimiter {
	s.rateLimitersMu.Lock()
	defer s.rateLimitersMu.Unlock()
	return s.getRateLimiterLocked(clientIP, time.Now())
}

// New addresses fail closed when the bounded table is full. Active entries are
// never evicted: otherwise a flood of new addresses could reset existing limits.
func (s *server) getRateLimiterLocked(clientIP string, now time.Time) *rateLimiter {
	clientIP = rateLimitKey(clientIP)
	if s.rateLimiters == nil {
		s.rateLimiters = make(map[string]*rateLimiter)
	}
	if len(s.rateLimiters) >= maxTransportLimiterKeys && now.Sub(s.rateLimitSweep) >= time.Minute {
		s.cleanupRateLimitersLocked(now)
	}

	limiter, exists := s.rateLimiters[clientIP]
	if !exists {
		if len(s.rateLimiters) >= maxTransportLimiterKeys {
			return nil
		}
		limiter = &rateLimiter{
			// Registration: 5 attempts per minute, burst of 10
			registrations: rate.NewLimiter(rate.Every(12*time.Second), 10),
			// HTTP Requests: 100 requests per second, burst of 200
			httpRequests: rate.NewLimiter(100, 200),
			// UDP Sessions: 50 new sessions per minute, burst of 100
			udpSessions: rate.NewLimiter(rate.Every(1200*time.Millisecond), 100),
			connections: rate.NewLimiter(100, 200),
			publicTCP:   rate.NewLimiter(100, 200),
			lastSeen:    now,
		}
		s.rateLimiters[clientIP] = limiter
	} else {
		limiter.lastSeen = now
	}

	return limiter
}

// checkRegistrationRateLimit returns true if allowed, false if rate limited
func (s *server) checkRegistrationRateLimit(clientIP string) bool {
	limiter := s.getRateLimiter(clientIP)
	return limiter != nil && limiter.registrations.Allow()
}

// checkHTTPRequestRateLimit returns true if allowed, false if rate limited
func (s *server) checkHTTPRequestRateLimit(clientIP string) bool {
	limiter := s.getRateLimiter(clientIP)
	return limiter != nil && limiter.httpRequests.Allow()
}

// checkUDPSessionRateLimit returns true if allowed, false if rate limited
func (s *server) checkUDPSessionRateLimit(clientIP string) bool {
	limiter := s.getRateLimiter(clientIP)
	return limiter != nil && limiter.udpSessions.Allow()
}

// admitControlConnection runs before a goroutine or TLS handshake is started.
// Slots cover only the bounded first-message/TLS phase, not live control sessions.
func (s *server) admitControlConnection(clientIP string) (func(), bool) {
	if _, _, blocked := s.isBlocked(clientIP); blocked || s.shutdown.Load() {
		return nil, false
	}
	now := time.Now()
	s.rateLimitersMu.Lock()
	if s.handshakeRate == nil {
		s.handshakeRate = rate.NewLimiter(1000, 2000)
	}
	if s.handshakes >= maxPendingHandshakes {
		s.rateLimitersMu.Unlock()
		return nil, false
	}
	limiter := s.getRateLimiterLocked(clientIP, now)
	if limiter == nil || limiter.handshakes >= maxPendingHandshakesPerIP || !limiter.connections.AllowN(now, 1) || !s.handshakeRate.AllowN(now, 1) {
		s.rateLimitersMu.Unlock()
		return nil, false
	}
	s.handshakes++
	limiter.handshakes++
	s.rateLimitersMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			s.rateLimitersMu.Lock()
			s.handshakes--
			limiter.handshakes--
			limiter.lastSeen = time.Now()
			s.rateLimitersMu.Unlock()
		})
	}, true
}

// Admission happens in the accept loop so rejected peers cannot create waiting
// goroutines, control writes, or proxy waiters. Both sides of accepted streams
// remain owned by the tunnel and close when its control session disconnects.
func (s *server) admitPublicConnection(owner *clientSession, conn net.Conn) net.Conn {
	ip, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
	if _, _, blocked := s.isBlocked(ip); blocked || s.shutdown.Load() {
		return nil
	}
	s.rateLimitersMu.Lock()
	limiter := s.getRateLimiterLocked(ip, time.Now())
	if limiter == nil || s.publicStreams >= maxConnections || limiter.publicStreams >= maxPublicStreamsPerIP || !limiter.publicTCP.Allow() {
		s.rateLimitersMu.Unlock()
		return nil
	}
	s.publicStreams++
	limiter.publicStreams++
	s.rateLimitersMu.Unlock()
	admitted := &admissionConn{Conn: conn, release: func() {
		s.rateLimitersMu.Lock()
		s.publicStreams--
		limiter.publicStreams--
		limiter.lastSeen = time.Now()
		s.rateLimitersMu.Unlock()
	}}
	owned := owner.ownStream(admitted)
	if owned == nil && owner.linkPort > 0 { // full: a standby takes the overflow
		for _, m := range s.portMembers(owner.linkPort, owner.protocol) {
			if owned = m.ownStream(admitted); owned != nil {
				break
			}
		}
	}
	if owned == nil {
		_ = admitted.Close()
	}
	return owned
}

// Both the peer address and its tunnel owner have independent session budgets.
// A distributed source flood cannot exhaust the global UDP session table using
// one public tunnel, and a source cannot bypass its budget by changing tunnels.
func (s *server) admitUDPSession(owner *clientSession, peerIP string) bool {
	if _, _, blocked := s.isBlocked(peerIP); blocked || s.shutdown.Load() || !s.checkUDPSessionRateLimit(peerIP) {
		return false
	}
	s.udpMu.Lock()
	defer s.udpMu.Unlock()
	select {
	case <-owner.done:
		return false
	default:
	}
	if len(s.udpSessions) >= maxConnections || owner.udpSessionCount >= maxUDPSessionsPerTunnel {
		return false
	}
	if owner.udpSessionRate == nil {
		owner.udpSessionRate = rate.NewLimiter(rate.Every(1200*time.Millisecond), 100)
	}
	return owner.udpSessionRate.Allow()
}

func (s *server) registerUDPSession(session *udpServerSession) bool {
	s.udpMu.Lock()
	defer s.udpMu.Unlock()
	owner := session.owner
	if owner == nil || s.udpSessions[session.id] != nil || len(s.udpSessions) >= maxConnections || owner.udpSessionCount >= maxUDPSessionsPerTunnel {
		return false
	}
	select {
	case <-owner.done:
		return false
	default:
	}
	if s.udpSessions == nil {
		s.udpSessions = make(map[string]*udpServerSession)
	}
	s.udpSessions[session.id] = session
	owner.udpSessionCount++
	return true
}

// Account bytes and packets before forwarding public/remote datagrams, or after
// successful control-packet authentication and replay rejection. The budget is
// shared across flows and directions for this control session. At most 62000
// packets fit in a 60-second window, below the replay cache's 65536 nonce limit.
func (s *server) allowUDPDatagram(owner *clientSession, size int) bool {
	s.udpMu.Lock()
	defer s.udpMu.Unlock()
	return allowUDPDatagramLocked(owner, size)
}

func initializeUDPDatagramLimitsLocked(owner *clientSession, size int) bool {
	if owner == nil || size < 0 {
		return false
	}
	select {
	case <-owner.done:
		return false
	default:
	}
	if owner.udpPacketRate == nil {
		owner.udpPacketRate = rate.NewLimiter(udpPacketsPerSecond, udpPacketBurst)
		owner.udpByteRate = rate.NewLimiter(32*1024*1024, 64*1024*1024)
	}
	return true
}

func hasUDPDatagramCapacityLocked(owner *clientSession, size int) bool {
	if !initializeUDPDatagramLimitsLocked(owner, size) {
		return false
	}
	now := time.Now()
	packetsAvailable := owner.udpPacketRate.Limit() == rate.Inf || owner.udpPacketRate.TokensAt(now) >= 1
	bytesAvailable := owner.udpByteRate.Limit() == rate.Inf || owner.udpByteRate.TokensAt(now) >= float64(size)
	return packetsAvailable && bytesAvailable
}

func allowUDPDatagramLocked(owner *clientSession, size int) bool {
	if !initializeUDPDatagramLimitsLocked(owner, size) {
		return false
	}
	now := time.Now()
	return owner.udpPacketRate.AllowN(now, 1) && owner.udpByteRate.AllowN(now, size)
}

// Bound unauthenticated decryption work separately. A public routing token is
// not a credential: invalid ciphertext must never spend a victim's throughput.
// Caller holds udpMu. The two global buckets allocate constant state and do not
// insert attacker-selected IPs into the shared transport limiter table.
func (s *server) allowUDPAuthenticationLocked(size int) bool {
	if size < 0 {
		return false
	}
	if s.udpAuthPackets == nil {
		s.udpAuthPackets = rate.NewLimiter(10000, 20000)
		s.udpAuthBytes = rate.NewLimiter(64*1024*1024, 128*1024*1024)
	}
	now := time.Now()
	return s.udpAuthPackets.AllowN(now, 1) && s.udpAuthBytes.AllowN(now, size)
}

// Caller holds udpMu. Instance checking prevents late cleanup from deleting a
// replacement flow that reused an ID.
func (s *server) removeUDPSessionLocked(session *udpServerSession) {
	if s.udpSessions[session.id] == session {
		delete(s.udpSessions, session.id)
		if session.owner != nil && session.owner.udpSessionCount > 0 {
			session.owner.udpSessionCount--
		}
	}
}

func (s *server) cleanupRateLimitersLocked(now time.Time) {
	s.rateLimitSweep = now
	deleted := 0
	for ip, limiter := range s.rateLimiters {
		if now.Sub(limiter.lastSeen) > transportLimiterTTL && limiter.handshakes == 0 && limiter.publicStreams == 0 {
			delete(s.rateLimiters, ip)
			deleted++
		}
	}
	if deleted > 0 {
		s.rateLimiters = compactMap(s.rateLimiters, deleted)
	}
}

// cleanupRateLimiters removes idle entries without resetting active budgets.
func (s *server) cleanupRateLimiters() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		s.rateLimitersMu.Lock()
		s.cleanupRateLimitersLocked(time.Now())
		s.rateLimitersMu.Unlock()
		s.cleanupBlocks()
	}
}
