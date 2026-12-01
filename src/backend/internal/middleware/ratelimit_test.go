package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestClientRateLimitKeyCanonicalization(t *testing.T) {
	for _, tc := range []struct{ ip, key string }{
		{"192.0.2.1", "192.0.2.1"},
		{"::ffff:192.0.2.1", "192.0.2.1"},
		{"2001:0db8:0:1:0:0:0:1", "2001:db8:0:1::/64"},
		{"2001:db8:0:1:ffff:ffff:ffff:ffff", "2001:db8:0:1::/64"},
		{"fe80::1%eth0", "fe80::/64"},
		{"forged", "unknown"},
		{"", "unknown"},
	} {
		if got := clientRateLimitKey(tc.ip); got != tc.key {
			t.Errorf("clientRateLimitKey(%q) = %q, want %q", tc.ip, got, tc.key)
		}
	}
}

func TestRateLimitStateIsBoundedWithoutEviction(t *testing.T) {
	rl := &advancedRateLimiter{}
	first := rl.getLimiter("retained", "login", 1, 1)
	if !first.Allow() {
		t.Fatal("first request denied")
	}
	for n := 0; n < maxRateLimitVisitors+100; n++ {
		rl.getLimiter(strconv.Itoa(n), "login", 1, 1)
	}
	if len(rl.visitors) != maxRateLimitVisitors {
		t.Fatalf("visitor count %d exceeds cap %d", len(rl.visitors), maxRateLimitVisitors)
	}
	if rl.getLimiter("retained", "login", 1, 1) != first {
		t.Fatal("identity flood evicted existing client's limiter")
	}
	a := rl.getLimiter("overflow-a", "login", 1, 1)
	b := rl.getLimiter("overflow-b", "login", 1, 1)
	if a != b {
		t.Fatal("new identities do not share overflow budget")
	}
	if !a.Allow() || b.Allow() {
		t.Fatal("shared overflow limiter did not enforce a common budget")
	}
	for n := 0; n < maxVisitorBuckets*2; n++ {
		rl.getLimiter("retained", fmt.Sprintf("path-%d", n), 1, 1)
	}
	if got := len(rl.visitors["retained"].limiters); got > maxVisitorBuckets {
		t.Fatalf("per-visitor bucket count %d exceeds cap %d", got, maxVisitorBuckets)
	}
	if got := rl.getLimiter("retained", "login", 1, 1); got != first {
		t.Fatal("route flood evicted the pre-existing limiter")
	}
	shared := rl.getLimiter("retained", "permissive-new-route", 1000, 1000)
	if shared.Burst() != 1 || shared.Limit() != 1 {
		t.Fatal("overflow inherited permissive settings that could bypass a stricter route")
	}
}

func TestRateLimitCleanupPreservesActiveAndBlockedState(t *testing.T) {
	now := time.Now()
	rl := &advancedRateLimiter{visitors: map[string]*visitorInfo{
		"idle":    {lastSeen: now.Add(-visitorIdleTimeout - time.Minute)},
		"active":  {lastSeen: now.Add(-visitorIdleTimeout - time.Minute), inFlight: 1},
		"blocked": {lastSeen: now.Add(-visitorIdleTimeout - time.Minute), blocked: true, blockUntil: now.Add(time.Minute)},
		"recent":  {lastSeen: now},
	}}
	rl.cleanupOldVisitors()
	if len(rl.visitors) != 3 || rl.visitors["idle"] != nil {
		t.Fatalf("cleanup removed active/blocked state or retained idle state: %#v", rl.visitors)
	}
}

func TestGlobalRateLimitRejectsPathRotationAndUntrustedHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rl := &advancedRateLimiter{}
	router := gin.New()
	if err := router.SetTrustedProxies(nil); err != nil {
		t.Fatal(err)
	}
	router.Use(rateLimitMiddleware(rl, 1, 2, true))
	router.GET("/a", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.GET("/b", func(c *gin.Context) { c.Status(http.StatusOK) })
	for n, path := range []string{"/a", "/b", "/rotated-unknown-path"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "192.0.2.11:1234"
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", n))
		req.Header.Set("X-Real-IP", fmt.Sprintf("203.0.113.%d", n))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		want := http.StatusOK
		if n == 2 {
			want = http.StatusTooManyRequests
		}
		if w.Code != want {
			t.Fatalf("request %d returned %d; want %d", n, w.Code, want)
		}
		if n == 2 {
			if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Retry-After") != "1" {
				t.Fatalf("rate-limit response lacks safe retry/cache headers: %v", w.Header())
			}
		}
	}
	if len(rl.visitors) != 1 {
		t.Fatalf("forged forwarded headers created %d identities", len(rl.visitors))
	}
}

func TestIPv6AddressesWithinSubnetShareRateLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rl := &advancedRateLimiter{}
	router := gin.New()
	_ = router.SetTrustedProxies(nil)
	router.GET("/", rateLimitMiddleware(rl, 1, 1, false), func(c *gin.Context) { c.Status(http.StatusOK) })
	for n, addr := range []string{"[2001:db8:1:2::1]:123", "[2001:0db8:1:2:ffff:ffff:ffff:ffff]:456"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = addr
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if n == 0 && w.Code != http.StatusOK || n == 1 && w.Code != http.StatusTooManyRequests {
			t.Fatalf("request %d returned %d", n, w.Code)
		}
	}
}

func TestBruteForceReservesBeforePasswordCheckAndExpiresFailures(t *testing.T) {
	rl := &advancedRateLimiter{}
	a, _ := rl.beginLogin("client")
	b, _ := rl.beginLogin("client")
	if a == nil || b == nil {
		t.Fatal("initial admitted logins denied")
	}
	if v, retry := rl.beginLogin("client"); v != nil || retry <= 0 {
		t.Fatal("concurrent login bypassed admission before results were known")
	}
	rl.finishLogin(a, http.StatusUnauthorized)
	rl.finishLogin(b, http.StatusUnauthorized)
	for range maxLoginFailures - 2 {
		v, _ := rl.beginLogin("client")
		if v == nil {
			t.Fatal("login rejected before failure threshold")
		}
		rl.finishLogin(v, http.StatusUnauthorized)
	}
	if v, retry := rl.beginLogin("client"); v != nil || retry < loginBlockDuration-time.Second {
		t.Fatal("failed login threshold did not cause a timed block")
	}
	rl.visitors["client"].blockUntil = time.Now().Add(-time.Second)
	v, retry := rl.beginLogin("client")
	if v == nil || retry != 0 {
		t.Fatal("expired block did not allow login")
	}
	rl.finishLogin(v, http.StatusUnauthorized)
	v.lastFailure = time.Now().Add(-loginFailureWindow - time.Second)
	v, _ = rl.beginLogin("client")
	if v == nil || v.attempts != 0 {
		t.Fatal("failures survived the configured rolling window")
	}
	rl.finishLogin(v, http.StatusOK)
}

func TestConcurrencyLimitRejectsWithoutQueueingAndRecovers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	entered := make(chan struct{})
	release := make(chan struct{})
	router := gin.New()
	admission := ConcurrencyLimitMiddleware(1)
	router.GET("/stream", admission, func(c *gin.Context) {
		close(entered)
		<-release
		c.Status(http.StatusOK)
	})
	router.GET("/other", admission, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	var wg sync.WaitGroup
	wg.Add(1)
	first := httptest.NewRecorder()
	go func() {
		defer wg.Done()
		router.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/stream", nil))
	}()
	<-entered
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/other", nil))
	close(release)
	wg.Wait()
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") != "1" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("overload response = %d, %v", w.Code, w.Header())
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/other", nil))
	if first.Code != http.StatusOK || w.Code != http.StatusNoContent {
		t.Fatalf("response was interrupted or admission did not recover: %d %d", first.Code, w.Code)
	}
}

func TestBruteForcePanicReleasesSlotWithoutResettingFailures(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rl := &advancedRateLimiter{}
	v, _ := rl.beginLogin("192.0.2.25")
	rl.finishLogin(v, http.StatusUnauthorized)
	router := gin.New()
	router.Use(gin.CustomRecovery(func(c *gin.Context, _ interface{}) { c.AbortWithStatus(http.StatusInternalServerError) }))
	router.GET("/", bruteForceProtectionMiddleware(rl), func(c *gin.Context) { panic("failed handler") })
	req := httptest.NewRequest(http.MethodGet, "/", strings.NewReader(""))
	req.RemoteAddr = "192.0.2.25:1234"
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError || v.inFlight != 0 || v.attempts != 1 {
		t.Fatalf("panic leaked admission or reset failures: status %d, state %#v", w.Code, v)
	}
}

func TestRateLimitBlockResponseAdvertisesRemainingDuration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rl := &advancedRateLimiter{}
	rl.blockIP("192.0.2.26", 5*time.Second)
	router := gin.New()
	_ = router.SetTrustedProxies(nil)
	router.GET("/", rateLimitMiddleware(rl, 10, 20, true), func(c *gin.Context) {
		t.Error("blocked request reached protected handler")
		c.Status(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.0.2.26:1234"
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("blocked response = %d %v", w.Code, w.Header())
	}
	if got, err := strconv.Atoi(w.Header().Get("Retry-After")); err != nil || got < 4 || got > 5 {
		t.Fatalf("Retry-After must reflect remaining block time, got %q", w.Header().Get("Retry-After"))
	}
}
