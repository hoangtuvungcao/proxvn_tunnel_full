package main

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/time/rate"
	"proxvn/backend/internal/tunnel"
)

type transportTestConn struct {
	remote net.Addr
	reads  atomic.Int32
	closed atomic.Bool
}

func (c *transportTestConn) Read([]byte) (int, error)         { c.reads.Add(1); return 0, io.EOF }
func (c *transportTestConn) Write(p []byte) (int, error)      { return len(p), nil }
func (c *transportTestConn) Close() error                     { c.closed.Store(true); return nil }
func (c *transportTestConn) LocalAddr() net.Addr              { return c.remote }
func (c *transportTestConn) RemoteAddr() net.Addr             { return c.remote }
func (c *transportTestConn) SetDeadline(time.Time) error      { return nil }
func (c *transportTestConn) SetReadDeadline(time.Time) error  { return nil }
func (c *transportTestConn) SetWriteDeadline(time.Time) error { return nil }

func testTransportConn(ip string) *transportTestConn {
	return &transportTestConn{remote: &net.TCPAddr{IP: net.ParseIP(ip), Port: 12345}}
}

func TestTransportLimiterTableBoundedAndActiveEntriesPreserved(t *testing.T) {
	s := sessionTestServer()
	for i := 0; i < maxTransportLimiterKeys; i++ {
		if s.getRateLimiter(fmt.Sprintf("198.18.%d.%d", i/256, i%256)) == nil {
			t.Fatalf("entry %d rejected before capacity", i)
		}
	}
	if s.checkRegistrationRateLimit("203.0.113.1") || s.checkUDPSessionRateLimit("203.0.113.1") || s.checkHTTPRequestRateLimit("203.0.113.1") {
		t.Fatal("unknown source accepted after limiter table filled")
	}
	if len(s.rateLimiters) != maxTransportLimiterKeys {
		t.Fatalf("limiter table grew past capacity: %d", len(s.rateLimiters))
	}
	if !s.checkRegistrationRateLimit("198.18.0.0") {
		t.Fatal("table exhaustion evicted a previously admitted source")
	}
	old := time.Now().Add(-2 * transportLimiterTTL)
	s.rateLimiters["198.18.0.0"].lastSeen = old
	s.rateLimiters["198.18.0.0"].handshakes = 1
	s.rateLimiters["198.18.0.1"].lastSeen = old
	s.rateLimiters["198.18.0.1"].publicStreams = 1
	s.rateLimiters["198.18.0.2"].lastSeen = old
	s.cleanupRateLimitersLocked(time.Now())
	if s.rateLimiters["198.18.0.0"] == nil || s.rateLimiters["198.18.0.1"] == nil {
		t.Fatal("cleanup removed an entry with active admission slots")
	}
	if !s.checkRegistrationRateLimit("203.0.113.1") || len(s.rateLimiters) != maxTransportLimiterKeys {
		t.Fatal("expired idle state did not free exactly one limiter slot")
	}
}

func TestTransportAdmissionSharesIPv4AndIPv6PrefixBuckets(t *testing.T) {
	s := sessionTestServer()
	if s.getRateLimiter("198.51.100.10") != s.getRateLimiter("::ffff:198.51.100.10") {
		t.Fatal("mapped IPv4 address bypassed its transport bucket")
	}
	if s.getRateLimiter("2001:db8:1:2::1") != s.getRateLimiter("2001:db8:1:2::ffff") {
		t.Fatal("IPv6 privacy address bypassed its /64 transport bucket")
	}
	if s.getRateLimiter("2001:db8:1:2::1") == s.getRateLimiter("2001:db8:1:3::1") {
		t.Fatal("distinct IPv6 /64 networks unexpectedly shared a bucket")
	}
}

func TestControlAdmissionConcurrentPerIPCapAndIdempotentRelease(t *testing.T) {
	s := sessionTestServer()
	var wg sync.WaitGroup
	releases := make(chan func(), 128)
	for i := 0; i < 128; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if release, ok := s.admitControlConnection("198.51.100.10"); ok {
				releases <- release
			}
		}()
	}
	wg.Wait()
	close(releases)
	if len(releases) != maxPendingHandshakesPerIP || s.handshakes != maxPendingHandshakesPerIP {
		t.Fatalf("pending handshakes = %d, admitted %d", s.handshakes, len(releases))
	}
	for release := range releases {
		release()
		release()
	}
	if s.handshakes != 0 || s.getRateLimiter("198.51.100.10").handshakes != 0 {
		t.Fatal("handshake slots leaked or were released twice")
	}
}

func TestControlAdmissionGlobalCapAndPreReadBlock(t *testing.T) {
	s := sessionTestServer()
	var releases []func()
	defer func() {
		for _, release := range releases {
			release()
		}
	}()
	for i := 0; i < maxPendingHandshakes; i++ {
		ip := fmt.Sprintf("198.51.100.%d", i/maxPendingHandshakesPerIP)
		release, ok := s.admitControlConnection(ip)
		if !ok {
			t.Fatalf("admission %d rejected before capacity", i)
		}
		releases = append(releases, release)
	}
	conn := testTransportConn("203.0.113.10")
	s.handleConnection(conn)
	if !conn.closed.Load() || conn.reads.Load() != 0 || s.handshakes != maxPendingHandshakes {
		t.Fatal("over-capacity peer reached TLS/JSON reads or leaked an admission slot")
	}
	blocked := sessionTestServer()
	blocked.blocked = map[string]blockEntry{"203.0.113.10": {Until: time.Now().Add(time.Hour)}}
	conn = testTransportConn("203.0.113.10")
	blocked.handleConnection(conn)
	if !conn.closed.Load() || conn.reads.Load() != 0 || len(blocked.rateLimiters) != 0 {
		t.Fatal("blocked peer reached decoding or allocated transport state")
	}
}

func TestPublicTCPAdmissionCapsWaitingSocketsAndClosesWithOwner(t *testing.T) {
	s := sessionTestServer()
	owner := testClientSession(s, "owner", "key")
	s.getRateLimiter("198.51.100.10").publicTCP.SetLimit(0)
	var raw []*transportTestConn
	for i := 0; i < maxPublicStreamsPerIP; i++ {
		conn := testTransportConn("198.51.100.10")
		if s.admitPublicConnection(owner, conn) == nil {
			t.Fatalf("stream %d rejected early", i)
		}
		raw = append(raw, conn)
	}
	if s.admitPublicConnection(owner, testTransportConn("198.51.100.10")) != nil {
		t.Fatal("per-source waiting-socket cap was bypassed")
	}
	if len(owner.streams) != maxPublicStreamsPerIP || s.publicStreams != maxPublicStreamsPerIP {
		t.Fatal("waiting sockets were not owned and counted before dispatch")
	}
	owner.Close()
	for _, conn := range raw {
		if !conn.closed.Load() {
			t.Fatal("owner close leaked a waiting public socket")
		}
	}
	if len(owner.streams) != 0 || s.publicStreams != 0 || s.getRateLimiter("198.51.100.10").publicStreams != 0 {
		t.Fatal("public TCP admission counters leaked after owner close")
	}
	late := testTransportConn("203.0.113.10")
	if s.admitPublicConnection(owner, late) != nil || !late.closed.Load() || s.publicStreams != 0 {
		t.Fatal("closed owner accepted a socket or leaked its reservation")
	}
}

func TestUDPSessionAdmissionUsesPeerAndOwnerBudgets(t *testing.T) {
	s := sessionTestServer()
	owner := testClientSession(s, "owner", "key")
	peer := "203.0.113.10"
	limiter := s.getRateLimiter(peer)
	limiter.udpSessions.SetLimit(0)
	if !limiter.udpSessions.AllowN(time.Now(), 100) {
		t.Fatal("unable to exhaust peer bucket")
	}
	if s.admitUDPSession(owner, peer) {
		t.Fatal("peer bypassed exhausted source budget")
	}
	if !s.admitUDPSession(owner, "203.0.113.11") {
		t.Fatal("another peer was charged the tunnel owner's source bucket")
	}
	owner.udpSessionRate.SetLimit(0)
	if !owner.udpSessionRate.AllowN(time.Now(), int(owner.udpSessionRate.Tokens())) {
		t.Fatal("unable to exhaust owner budget")
	}
	if s.admitUDPSession(owner, "203.0.113.12") {
		t.Fatal("rotating source addresses bypassed tunnel creation budget")
	}
}

func TestUDPSessionConcurrentCapacityAndCleanup(t *testing.T) {
	s := sessionTestServer()
	owner := testClientSession(s, "owner", "key")
	owner.udpKey = "udp-owner"
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 2*maxUDPSessionsPerTunnel; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			if s.registerUDPSession(&udpServerSession{id: fmt.Sprintf("flow-%d", id), owner: owner, closed: make(chan struct{})}) {
				accepted.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if accepted.Load() != maxUDPSessionsPerTunnel || owner.udpSessionCount != maxUDPSessionsPerTunnel || len(s.udpSessions) != maxUDPSessionsPerTunnel {
		t.Fatalf("concurrent UDP cap: accepted %d, owned %d, total %d", accepted.Load(), owner.udpSessionCount, len(s.udpSessions))
	}
	s.closeOwnedUDPSession(owner, "flow-0")
	owner.Close()
	if owner.udpSessionCount != 0 || len(s.udpSessions) != 0 {
		t.Fatal("closing owner leaked UDP capacity")
	}
	if s.registerUDPSession(&udpServerSession{id: "late", owner: owner, closed: make(chan struct{})}) {
		t.Fatal("closed owner accepted a UDP session")
	}
}

func TestUDPByteBudgetAppliedAfterAuthenticationWithoutConsumingRejectedNonce(t *testing.T) {
	s := sessionTestServer()
	owner := testClientSession(s, "owner", "key")
	owner.udpSecret = bytes.Repeat([]byte{3}, 32)
	owner.udpKey = tunnel.UDPRoutingKey(owner.udpSecret)
	owner.udpPacketRate = rate.NewLimiter(0, 10)
	owner.udpByteRate = rate.NewLimiter(0, 1)
	s.addClient(owner)
	defer owner.Close()
	proof, err := tunnel.EncryptUDPPacket(owner.udpSecret, udpMsgHandshake, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	packet := buildUDPMessage(udpMsgHandshake, owner.udpKey, "", proof)
	addr := &net.UDPAddr{IP: net.ParseIP("198.51.100.10"), Port: 12345}
	s.handleUDPControlPacket(packet, addr)
	if len(s.udpClientAddrs) != 0 {
		t.Fatal("over-budget packet authenticated and learned a return address")
	}
	owner.udpByteRate = rate.NewLimiter(rate.Inf, 1)
	s.handleUDPControlPacket(packet, addr)
	if s.udpClientAddrs[owner.udpKey] == nil {
		t.Fatal("over-budget packet consumed the replay nonce before admission")
	}
}

func TestInvalidUDPAuthenticationAndReplayCannotSpendOwnerBudget(t *testing.T) {
	s := sessionTestServer()
	owner := testClientSession(s, "owner", "key")
	owner.udpSecret = bytes.Repeat([]byte{4}, 32)
	owner.udpKey = tunnel.UDPRoutingKey(owner.udpSecret)
	owner.udpPacketRate = rate.NewLimiter(0, 3)
	owner.udpByteRate = rate.NewLimiter(0, 4096)
	s.addClient(owner)
	defer owner.Close()
	proof, err := tunnel.EncryptUDPPacket(owner.udpSecret, udpMsgHandshake, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	packet := buildUDPMessage(udpMsgHandshake, owner.udpKey, "", proof)
	invalid := bytes.Clone(packet)
	invalid[len(invalid)-1] ^= 1
	addr := &net.UDPAddr{IP: net.ParseIP("198.51.100.10"), Port: 12345}
	for i := 0; i < 100; i++ {
		spoofed := &net.UDPAddr{IP: net.IPv4(203, 0, 113, byte(i)), Port: 12345}
		s.handleUDPControlPacket(invalid, spoofed)
	}
	if owner.udpPacketRate.Tokens() != 3 || owner.udpByteRate.Tokens() != 4096 || len(s.udpClientAddrs) != 0 {
		t.Fatal("invalid authentication consumed victim throughput or registered a return address")
	}
	if len(s.rateLimiters) != 0 {
		t.Fatal("unauthenticated UDP sources allocated shared transport limiter state")
	}
	s.handleUDPControlPacket(packet, addr)
	if owner.udpPacketRate.Tokens() != 2 || owner.udpByteRate.Tokens() != 4096-float64(len(packet)) || s.udpClientAddrs[owner.udpKey] == nil {
		t.Fatal("valid packet did not receive the owner's untouched throughput capacity")
	}
	s.handleUDPControlPacket(packet, addr)
	if owner.udpPacketRate.Tokens() != 2 || owner.udpByteRate.Tokens() != 4096-float64(len(packet)) {
		t.Fatal("replayed authenticated packet consumed owner throughput")
	}
}

func TestUDPAuthenticationWorkUsesIndependentFixedGlobalBudget(t *testing.T) {
	s := sessionTestServer()
	owner := testClientSession(s, "owner", "key")
	owner.udpSecret = bytes.Repeat([]byte{5}, 32)
	owner.udpKey = tunnel.UDPRoutingKey(owner.udpSecret)
	owner.udpPacketRate = rate.NewLimiter(0, 3)
	owner.udpByteRate = rate.NewLimiter(0, 4096)
	s.udpAuthPackets = rate.NewLimiter(0, 0)
	s.udpAuthBytes = rate.NewLimiter(0, 4096)
	s.addClient(owner)
	defer owner.Close()
	proof, err := tunnel.EncryptUDPPacket(owner.udpSecret, udpMsgHandshake, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	packet := buildUDPMessage(udpMsgHandshake, owner.udpKey, "", proof)
	addr := &net.UDPAddr{IP: net.ParseIP("198.51.100.10"), Port: 12345}
	s.handleUDPControlPacket(packet, addr)
	if len(s.udpClientAddrs) != 0 || owner.udpPacketRate.Tokens() != 3 || owner.udpByteRate.Tokens() != 4096 {
		t.Fatal("exhausted authentication-work bucket leaked into the owner's throughput budget")
	}
	s.udpAuthPackets = rate.NewLimiter(0, 1)
	s.handleUDPControlPacket(packet, addr)
	if s.udpClientAddrs[owner.udpKey] == nil || owner.udpPacketRate.Tokens() != 2 {
		t.Fatal("authentication-work rejection consumed a replay nonce or owner's capacity")
	}
}

func TestAuthenticatedUDPDefaultBurstFitsReplayCacheCapacity(t *testing.T) {
	s := sessionTestServer()
	owner := testClientSession(s, "owner", "key")
	owner.udpSecret = bytes.Repeat([]byte{6}, 32)
	owner.udpKey = tunnel.UDPRoutingKey(owner.udpSecret)
	s.addClient(owner)
	defer owner.Close()
	if !hasUDPDatagramCapacityLocked(owner, 1) {
		t.Fatal("owner quota not initialized")
	}
	if owner.udpPacketRate.Limit() != 1000 || owner.udpPacketRate.Burst() != 2000 {
		t.Fatalf("unsafe UDP packet quota: rate %v burst %d", owner.udpPacketRate.Limit(), owner.udpPacketRate.Burst())
	}
	if int(owner.udpPacketRate.Limit())*60+owner.udpPacketRate.Burst() > 65536 {
		t.Fatal("authenticated UDP window exceeds bounded replay cache capacity")
	}
	// Freeze replenishment so the test observes exactly the documented burst.
	owner.udpPacketRate.SetLimit(0)
	for i := 0; i <= udpPacketBurst; i++ {
		proof, err := tunnel.EncryptUDPPacket(owner.udpSecret, udpMsgHandshake, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		packet := buildUDPMessage(udpMsgHandshake, owner.udpKey, "", proof)
		addr := &net.UDPAddr{IP: net.ParseIP("198.51.100.10"), Port: 10000 + i}
		s.handleUDPControlPacket(packet, addr)
		learned := s.udpClientAddrs[owner.udpKey]
		if i < udpPacketBurst && (learned == nil || learned.Port != addr.Port) {
			t.Fatalf("valid authenticated burst packet %d rejected", i)
		}
		if i == udpPacketBurst && (learned == nil || learned.Port == addr.Port) {
			t.Fatal("authenticated packet bypassed the documented burst cap")
		}
	}
}

func TestUDPDatagramBudgetSharedAcrossFlowsAndDirections(t *testing.T) {
	s := sessionTestServer()
	owner := testClientSession(s, "owner", "key")
	owner.udpPacketRate = rate.NewLimiter(0, 3)
	owner.udpByteRate = rate.NewLimiter(0, 100)
	if !s.allowUDPDatagram(owner, 40) || !s.allowUDPDatagram(owner, 40) {
		t.Fatal("datagrams rejected before aggregate byte capacity")
	}
	if s.allowUDPDatagram(owner, 40) {
		t.Fatal("flows could bypass shared byte capacity")
	}
	if s.allowUDPDatagram(owner, 1) {
		t.Fatal("rejected large datagram bypassed packet accounting")
	}
	other := testClientSession(s, "other", "key")
	if !s.allowUDPDatagram(other, 40) {
		t.Fatal("another tunnel did not receive its independent UDP capacity")
	}
	owner.Close()
	if s.allowUDPDatagram(owner, 0) {
		t.Fatal("closed tunnel accepted UDP traffic")
	}
}
