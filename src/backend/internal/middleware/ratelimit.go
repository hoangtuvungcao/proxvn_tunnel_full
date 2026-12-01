package middleware

import (
	"fmt"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
	"proxvn/backend/internal/models"
)

const (
	maxRateLimitVisitors = 16384
	maxVisitorBuckets    = 64
	visitorIdleTimeout   = 30 * time.Minute
	loginFailureWindow   = 15 * time.Minute
	loginBlockDuration   = 15 * time.Minute
	maxLoginFailures     = 5
	maxConcurrentLogins  = 2
	overflowBucket       = "\x00overflow"
)

type advancedRateLimiter struct {
	visitors map[string]*visitorInfo
	mu       sync.Mutex
	cleanup  *time.Ticker
	overflow *visitorInfo
}

type visitorInfo struct {
	limiters    map[string]*rate.Limiter
	lastSeen    time.Time
	attempts    int
	lastFailure time.Time
	inFlight    int
	blocked     bool
	blockUntil  time.Time
}

var advLimiter = &advancedRateLimiter{visitors: make(map[string]*visitorInfo)}

func init() {
	advLimiter.cleanup = time.NewTicker(5 * time.Minute)
	go func() {
		for range advLimiter.cleanup.C {
			advLimiter.cleanupOldVisitors()
		}
	}()
}

// clientRateLimitKey consumes Gin's already-resolved client IP. The server must
// configure trusted proxies and sanitize any private front-door header first.
// Canonicalizing mapped IPv4 and grouping IPv6 by /64 prevents equivalent text
// forms or easy address rotation within one IPv6 network from resetting limits.
func clientRateLimitKey(ip string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return "unknown"
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}

// visitorLocked never evicts an existing client's active limit to admit a new
// identity. At capacity, all new identities share one bounded overflow state.
// This also avoids an O(n) eviction scan for every attacker-controlled address.
func (rl *advancedRateLimiter) visitorLocked(ip string, now time.Time) *visitorInfo {
	if v := rl.visitors[ip]; v != nil {
		v.lastSeen = now
		return v
	}
	if len(rl.visitors) >= maxRateLimitVisitors {
		if rl.overflow == nil {
			rl.overflow = &visitorInfo{limiters: make(map[string]*rate.Limiter)}
		}
		rl.overflow.lastSeen = now
		return rl.overflow
	}
	if rl.visitors == nil {
		rl.visitors = make(map[string]*visitorInfo)
	}
	v := &visitorInfo{limiters: make(map[string]*rate.Limiter), lastSeen: now}
	rl.visitors[ip] = v
	return v
}

func (rl *advancedRateLimiter) lookupVisitorLocked(ip string) *visitorInfo {
	if v := rl.visitors[ip]; v != nil {
		return v
	}
	if len(rl.visitors) >= maxRateLimitVisitors {
		return rl.overflow
	}
	return nil
}

func (rl *advancedRateLimiter) cleanupOldVisitors() {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-visitorIdleTimeout)
	deleted := 0
	for ip, v := range rl.visitors {
		if v.inFlight == 0 && v.lastSeen.Before(cutoff) && (!v.blocked || !now.Before(v.blockUntil)) {
			delete(rl.visitors, ip)
			deleted++
		}
	}
	if len(rl.visitors) == 0 {
		rl.visitors = make(map[string]*visitorInfo)
	} else if deleted >= 128 && len(rl.visitors)*4 <= deleted {
		shrunk := make(map[string]*visitorInfo, len(rl.visitors))
		for ip, v := range rl.visitors {
			shrunk[ip] = v
		}
		rl.visitors = shrunk
	}
	if v := rl.overflow; v != nil && v.inFlight == 0 && v.lastSeen.Before(cutoff) && (!v.blocked || !now.Before(v.blockUntil)) {
		rl.overflow = nil
	}
}

func (rl *advancedRateLimiter) getLimiter(ip, bucket string, rps, burst int) *rate.Limiter {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	v := rl.visitorLocked(ip, time.Now())
	if v.limiters == nil {
		v.limiters = make(map[string]*rate.Limiter)
	}
	if limiter := v.limiters[bucket]; limiter != nil {
		return limiter
	}
	// Reserve the last slot for unknown route/method combinations instead of
	// allowing a global middleware's NoRoute traffic to grow this map forever.
	if len(v.limiters) >= maxVisitorBuckets-1 {
		bucket = overflowBucket
		// Overflow must never inherit a more permissive route's settings and
		// thereby weaken a later, stricter authentication endpoint's budget.
		rps, burst = 1, 1
	}
	if limiter := v.limiters[bucket]; limiter != nil {
		return limiter
	}
	limiter := rate.NewLimiter(rate.Limit(max(rps, 1)), max(burst, 1))
	v.limiters[bucket] = limiter
	return limiter
}

func (rl *advancedRateLimiter) blockIP(ip string, duration time.Duration) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	v := rl.visitorLocked(ip, now)
	v.blocked = true
	v.blockUntil = now.Add(duration)
}

func blockedFor(v *visitorInfo, now time.Time) time.Duration {
	if v == nil || !v.blocked {
		return 0
	}
	if now.Before(v.blockUntil) {
		return v.blockUntil.Sub(now)
	}
	v.blocked = false
	v.attempts = 0
	return 0
}

func (rl *advancedRateLimiter) blockedFor(ip string) time.Duration {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	return blockedFor(rl.lookupVisitorLocked(ip), time.Now())
}

func (rl *advancedRateLimiter) isBlocked(ip string) bool {
	return rl.blockedFor(ip) > 0
}

func rejectLimited(c *gin.Context, status int, retry time.Duration, message string) {
	c.Header("Cache-Control", "no-store")
	c.Header("Retry-After", strconv.FormatInt(max(1, int64(math.Ceil(retry.Seconds()))), 10))
	c.AbortWithStatusJSON(status, models.APIResponse{Success: false, Error: message})
}

// RateLimitMiddleware bounds each client's token buckets and backing memory.
// Mount before expensive authentication/JSON decoding. Each route has a separate
// budget; use GlobalRateLimitMiddleware for an additional aggregate route budget.
func RateLimitMiddleware(rps, burst int) gin.HandlerFunc {
	return rateLimitMiddleware(advLimiter, rps, burst, false)
}

// GlobalRateLimitMiddleware shares one per-client budget across all routes,
// including unknown paths, so changing paths cannot multiply the permitted load.
func GlobalRateLimitMiddleware(rps, burst int) gin.HandlerFunc {
	return rateLimitMiddleware(advLimiter, rps, burst, true)
}

func rateLimitMiddleware(rl *advancedRateLimiter, rps, burst int, aggregate bool) gin.HandlerFunc {
	rps, burst = max(rps, 1), max(burst, 1)
	return func(c *gin.Context) {
		ip := clientRateLimitKey(c.ClientIP())
		if retry := rl.blockedFor(ip); retry > 0 {
			rejectLimited(c, http.StatusTooManyRequests, retry, "IP temporarily blocked due to excessive requests")
			return
		}
		bucket := c.Request.Method + ":" + c.FullPath()
		if c.FullPath() == "" {
			bucket = "unmatched"
		}
		if aggregate {
			bucket = "global"
		}
		// Distinct configurations must not accidentally inherit another
		// middleware's more permissive token bucket on the same route.
		bucket = fmt.Sprintf("%d:%d:%s", rps, burst, bucket)
		limiter := rl.getLimiter(ip, bucket, rps, burst)
		if !limiter.Allow() {
			c.Header("X-RateLimit-Limit", strconv.Itoa(burst))
			c.Header("X-RateLimit-Remaining", "0")
			rejectLimited(c, http.StatusTooManyRequests, time.Duration(math.Ceil(float64(time.Second)/float64(rps))), "Rate limit exceeded. Please try again later.")
			return
		}
		c.Next()
	}
}

func (rl *advancedRateLimiter) beginLogin(ip string) (*visitorInfo, time.Duration) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	v := rl.visitorLocked(ip, now)
	if retry := blockedFor(v, now); retry > 0 {
		return nil, retry
	}
	if now.Sub(v.lastFailure) >= loginFailureWindow {
		v.attempts = 0
	}
	if v.inFlight >= maxConcurrentLogins || v.attempts+v.inFlight >= maxLoginFailures {
		return nil, time.Second
	}
	v.inFlight++
	return v, 0
}

func (rl *advancedRateLimiter) finishLogin(v *visitorInfo, status int) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	v.inFlight--
	now := time.Now()
	v.lastSeen = now
	if status == http.StatusUnauthorized {
		v.attempts++
		v.lastFailure = now
		if v.attempts >= maxLoginFailures {
			v.blocked = true
			v.blockUntil = now.Add(loginBlockDuration)
		}
	} else if status >= http.StatusOK && status < http.StatusMultipleChoices && !v.blocked {
		v.attempts = 0
		v.lastFailure = time.Time{}
	}
}

// BruteForceProtectionMiddleware reserves a bounded login slot before password
// hashing, so concurrent requests cannot all run before a failed result arrives.
func BruteForceProtectionMiddleware() gin.HandlerFunc {
	return bruteForceProtectionMiddleware(advLimiter)
}

func bruteForceProtectionMiddleware(rl *advancedRateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		v, retry := rl.beginLogin(clientRateLimitKey(c.ClientIP()))
		if v == nil {
			rejectLimited(c, http.StatusTooManyRequests, retry, "Too many login attempts. Please try again later.")
			return
		}
		// A panic must release admission without being mistaken for a successful
		// login merely because the response still has its default 200 status.
		status := 0
		defer func() { rl.finishLogin(v, status) }()
		c.Next()
		status = c.Writer.Status()
	}
}

// ConcurrencyLimitMiddleware admits requests without queueing extra goroutines.
// Share one returned handler across routes to enforce one aggregate cap. Slots
// remain occupied until the full handler returns, including streaming responses.
func ConcurrencyLimitMiddleware(maxInFlight int) gin.HandlerFunc {
	slots := make(chan struct{}, max(maxInFlight, 1))
	return func(c *gin.Context) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
			c.Next()
		default:
			rejectLimited(c, http.StatusServiceUnavailable, time.Second, "Server busy. Please try again later.")
		}
	}
}

// AuthConcurrencyLimitMiddleware should be shared by all routes that perform
// password hashing/verification or other expensive unauthenticated operations.
func AuthConcurrencyLimitMiddleware(maxInFlight int) gin.HandlerFunc {
	return ConcurrencyLimitMiddleware(maxInFlight)
}
