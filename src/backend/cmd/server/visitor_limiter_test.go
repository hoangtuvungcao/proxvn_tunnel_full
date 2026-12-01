package main

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/time/rate"
	"proxvn/backend/internal/config"
)

func TestAllowVisitorConfiguredLimits(t *testing.T) {
	tests := []struct {
		name      string
		rps       int
		burst     int
		wantRPS   int
		wantBurst int
	}{
		{"below previous floor", 1, 2, 1, 2},
		{"independent burst", 125, 7, 125, 7},
		{"config defaults", 10, 20, 10, 20},
		{"zero settings", 0, 0, 10, 20},
		{"negative settings", -1, -2, 10, 20},
		{"only rate needs fallback", 0, 3, 10, 3},
		{"only burst needs fallback", 4, 0, 4, 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &server{
				cfg: &config.Config{RateLimit: config.RateLimitConfig{
					RPS: tt.rps, Burst: tt.burst,
				}},
				visitorLimiters: make(map[string]*visitorLimiter),
			}
			if !s.allowVisitor("198.51.100.10") {
				t.Fatal("first visitor request was rejected")
			}
			lim := s.visitorLimiters["198.51.100.10"].lim
			if got := lim.Limit(); got != rate.Limit(tt.wantRPS) {
				t.Errorf("request rate = %v, want %d", got, tt.wantRPS)
			}
			if got := lim.Burst(); got != tt.wantBurst {
				t.Errorf("burst = %d, want %d", got, tt.wantBurst)
			}
		})
	}
}

func TestAllowVisitorConcurrentRequestsSharePerIPBurst(t *testing.T) {
	const burst = 5
	s := &server{
		cfg: &config.Config{RateLimit: config.RateLimitConfig{
			RPS: 1, Burst: burst,
		}},
		visitorLimiters: make(map[string]*visitorLimiter),
	}
	const ip = "198.51.100.10"
	if !s.allowVisitor(ip) {
		t.Fatal("first visitor request was rejected")
	}
	// Freeze replenishment so scheduling cannot change the remaining burst.
	s.visitorLimiters[ip].lim.SetLimit(0)
	remaining := int(s.visitorLimiters[ip].lim.Tokens())
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.allowVisitor(ip) {
				accepted.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := accepted.Load(); got != int32(remaining) {
		t.Fatalf("accepted %d additional requests, want %d", got, remaining)
	}
	if s.allowVisitor(ip) {
		t.Fatal("exhausted visitor bucket accepted another request")
	}
	if !s.allowVisitor("198.51.100.11") {
		t.Fatal("another IP did not receive its own visitor bucket")
	}
	if got := len(s.visitorLimiters); got != 2 {
		t.Fatalf("visitor buckets = %d, want 2", got)
	}
}

func TestCleanupBlocksCompactsExpiredEntries(t *testing.T) {
	s := &server{blocked: make(map[string]blockEntry)}
	now := time.Now()
	s.blocked["198.51.100.1"] = blockEntry{Until: now.Add(-time.Second), Reason: "expired"}
	s.blocked["198.51.100.2"] = blockEntry{Until: now.Add(time.Hour), Reason: "active"}
	s.cleanupBlocks()
	if _, exists := s.blocked["198.51.100.1"]; exists {
		t.Fatal("expired block survived cleanupBlocks")
	}
	if _, _, blocked := s.isBlocked("198.51.100.2"); !blocked {
		t.Fatal("active block was wrongly removed")
	}
}
