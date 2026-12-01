package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"proxvn/backend/internal/database"
)

func TestRateLimitKeyCanonicalizesAddresses(t *testing.T) {
	for _, tt := range []struct{ input, want string }{
		{"198.51.100.10", "198.51.100.10"},
		{"::ffff:198.51.100.10", "198.51.100.10"},
		{"2001:0db8:abcd:1234::1", "2001:db8:abcd:1234::/64"},
		{"2001:db8:abcd:1234:ffff:ffff:ffff:ffff", "2001:db8:abcd:1234::/64"},
		{"untrusted-input", "invalid"},
		{"another-untrusted-input", "invalid"},
	} {
		if got := rateLimitKey(tt.input); got != tt.want {
			t.Errorf("rateLimitKey(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestVisitorAddressRotationCannotGrowStateWithoutBound(t *testing.T) {
	s := &server{}
	const retained = "203.0.113.25"
	if !s.allowVisitor(retained) {
		t.Fatal("initial request rejected")
	}
	original := s.visitorLimiters[retained]
	for i := 0; len(s.visitorLimiters) < maxVisitorLimiters; i++ {
		key := fmt.Sprintf("192.0.%d.%d", i/256, i%256)
		s.visitorLimiters[key] = &visitorLimiter{lastSeen: time.Now()}
	}
	if s.allowVisitor("203.0.113.26") {
		t.Fatal("unseen address admitted while limiter state was full")
	}
	if !s.allowVisitor(retained) || s.visitorLimiters[retained] != original {
		t.Fatal("retained visitor lost its existing budget under address churn")
	}
	s.visitorLimiters["192.0.0.0"].lastSeen = time.Now().Add(-11 * time.Minute)
	s.cleanupVisitors()
	if !s.allowVisitor("203.0.113.26") || len(s.visitorLimiters) != maxVisitorLimiters {
		t.Fatal("expired state was not reclaimed for a new visitor")
	}
}

func TestVisitorsShareIPv6PrefixAndMappedIPv4Budgets(t *testing.T) {
	for _, pair := range [][2]string{
		{"198.51.100.10", "::ffff:198.51.100.10"},
		{"2001:db8:beef:1::1", "2001:db8:beef:1::ffff"},
	} {
		s := &server{}
		if !s.allowVisitor(pair[0]) {
			t.Fatal("first request rejected")
		}
		limiter := s.visitorLimiters[rateLimitKey(pair[0])].lim
		limiter.SetLimit(0)
		for limiter.Allow() {
		}
		if s.allowVisitor(pair[1]) || len(s.visitorLimiters) != 1 {
			t.Fatalf("address notation/rotation reset budget: %v", pair)
		}
	}
}

func TestIPBlocksUseCanonicalExactAddresses(t *testing.T) {
	s := &server{}
	s.blockIP("::ffff:198.51.100.42", time.Hour, "test")
	if _, _, blocked := s.isBlocked("198.51.100.42"); !blocked || s.allowVisitor("198.51.100.42") {
		t.Fatal("mapped address bypassed exact IP block or visitor admission")
	}
	s.unblockIP("198.51.100.42")
	if _, _, blocked := s.isBlocked("::ffff:198.51.100.42"); blocked {
		t.Fatal("unblocking equivalent address did not remove block")
	}
	s.blockIP("2001:0db8:0:0::1", time.Hour, "test")
	if _, _, blocked := s.isBlocked("2001:db8::1"); !blocked {
		t.Fatal("alternate IPv6 notation bypassed IP block")
	}
	if _, _, blocked := s.isBlocked("2001:db8::2"); blocked {
		t.Fatal("exact-address block unexpectedly blocked the whole prefix")
	}
}

func TestLoadIPBlocksNormalizesLegacyAddressesAndSkipsExpired(t *testing.T) {
	db, err := database.NewDatabase(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	later := time.Now().Add(2 * time.Hour)
	if err := db.SetSetting("blocked_ips", map[string]blockEntry{
		"::ffff:198.51.100.42": {Until: later, Reason: "later"},
		"198.51.100.42":        {Until: time.Now().Add(time.Hour), Reason: "earlier"},
		"203.0.113.10":         {Until: time.Now().Add(-time.Hour)},
		"invalid":              {Until: later},
	}); err != nil {
		t.Fatal(err)
	}
	s := &server{db: db}
	s.loadBlocks()
	until, reason, blocked := s.isBlocked("198.51.100.42")
	if !blocked || !until.Equal(later) || reason != "later" || len(s.blocked) != 1 {
		t.Fatalf("legacy blocks not normalized safely: %#v", s.blocked)
	}
}

func TestThrottledLogStateHasHardBound(t *testing.T) {
	s := &server{throttledLogs: make(map[string]time.Time, maxThrottledLogKeys)}
	now := time.Now()
	for i := 0; i < maxThrottledLogKeys; i++ {
		s.throttledLogs[fmt.Sprintf("key-%d", i)] = now
	}
	s.logOnce("new attacker-controlled event", strings.Repeat("x", 4096))
	if len(s.throttledLogs) != maxThrottledLogKeys {
		t.Fatalf("throttled log state grew past %d: %d", maxThrottledLogKeys, len(s.throttledLogs))
	}
	s.throttledLogs["key-0"] = now.Add(-11 * time.Minute)
	s.logOnce("event within sweep interval", "new-key")
	if !s.throttledLogs["new-key"].IsZero() {
		t.Fatal("new keys triggered an unbounded cleanup scan")
	}
	s.throttleSweep = now.Add(-2 * time.Minute)
	s.logOnce("event after stale slot", "new-key")
	if len(s.throttledLogs) != maxThrottledLogKeys || s.throttledLogs["new-key"].IsZero() {
		t.Fatal("stale log state was not reclaimed when the map reached capacity")
	}
}
