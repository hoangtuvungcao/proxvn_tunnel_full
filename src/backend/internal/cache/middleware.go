package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// Bound memory retained by each response, including streamed responses.
const maxCachedResponseBytes = 1 << 20

// CacheMiddleware caches anonymous GET responses that permit shared caching.
func CacheMiddleware(cache *Cache) gin.HandlerFunc {
	return func(c *gin.Context) {
		if cache == nil || !cacheableRequest(c.Request) {
			c.Next()
			return
		}

		// Generate cache key from request
		cacheKey := generateCacheKey(c.Request)

		// Try to get from cache
		if cached, found := cache.Get(cacheKey); found {
			if response, ok := cached.(*CachedResponse); ok {
				// Serve from cache
				for key, values := range response.Headers {
					c.Writer.Header()[key] = append([]string(nil), values...)
				}
				if !response.storedAt.IsZero() {
					age, _ := strconv.ParseUint(response.Headers.Get("Age"), 10, 32)
					elapsed := time.Since(response.storedAt) / time.Second
					if elapsed < 0 {
						elapsed = 0
					}
					c.Header("Age", strconv.FormatUint(age+uint64(elapsed), 10))
				}
				c.Header("X-Cache", "HIT")
				c.Data(response.StatusCode, response.ContentType, response.Body)
				c.Abort()
				return
			}
		}

		// Cache miss - capture response
		c.Header("X-Cache", "MISS")

		// Use custom writer to capture response
		originalWriter := c.Writer
		writer := &responseWriter{ResponseWriter: originalWriter}
		c.Writer = writer
		defer func() { c.Writer = originalWriter }()

		c.Next()

		// Cache the response if successful
		if !writer.uncacheable && writer.Status() == http.StatusOK && len(writer.body) > 0 && cacheableResponse(writer.Header()) {
			ttl := responseCacheTTL(writer.Header(), cache.ttl)
			if ttl <= 0 {
				return
			}
			headers := writer.Header().Clone()
			storedAt := time.Now()
			if headers.Get("Date") == "" {
				headers.Set("Date", storedAt.UTC().Format(http.TimeFormat))
			}
			for _, name := range []string{"X-Cache", "Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "TE", "Trailer", "Transfer-Encoding", "Upgrade"} {
				headers.Del(name)
			}
			cached := &CachedResponse{
				StatusCode:  writer.Status(),
				Headers:     headers,
				Body:        append([]byte(nil), writer.body...),
				ContentType: headers.Get("Content-Type"),
				storedAt:    storedAt,
			}
			cache.setWithTTL(cacheKey, cached, ttl)
		}
	}
}

func cacheableRequest(req *http.Request) bool {
	if req.Method != http.MethodGet || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
		return false
	}
	// Upgrade handshakes and GETs with a body are not interchangeable with a
	// normal navigation to the same URL. Neither is represented in the key.
	if req.Header.Get("Upgrade") != "" || req.ContentLength != 0 || (req.Body != nil && req.Body != http.NoBody) {
		return false
	}
	for _, name := range []string{"Range", "If-Match", "If-None-Match", "If-Modified-Since", "If-Unmodified-Since", "If-Range"} {
		if req.Header.Get(name) != "" {
			return false
		}
	}
	return !hasCacheDirective(req.Header.Values("Cache-Control"), "no-cache", "no-store", "max-age", "min-fresh") &&
		!strings.EqualFold(strings.TrimSpace(req.Header.Get("Pragma")), "no-cache")
}

func cacheableResponse(header http.Header) bool {
	// A surrounding compression writer can transform captured bytes after they
	// pass through this middleware. Do not store an ambiguous encoded body.
	if header.Get("Content-Encoding") != "" || len(header.Values("Set-Cookie")) > 0 || hasCacheDirective(header.Values("Cache-Control"), "private", "no-store", "no-cache", "max-age=0", "s-maxage=0") || strings.HasPrefix(strings.ToLower(header.Get("Content-Type")), "text/event-stream") {
		return false
	}
	// Reuse only variants whose request headers are included in the cache key.
	for _, value := range header.Values("Vary") {
		for _, name := range strings.Split(value, ",") {
			switch strings.ToLower(strings.TrimSpace(name)) {
			case "", "accept", "accept-encoding", "accept-language":
			default:
				return false
			}
		}
	}
	return true
}

func hasCacheDirective(values []string, directives ...string) bool {
	for _, value := range values {
		for _, directive := range strings.Split(value, ",") {
			parts := strings.SplitN(strings.ToLower(strings.TrimSpace(directive)), "=", 2)
			name := strings.TrimSpace(parts[0])
			for _, wanted := range directives {
				if name == wanted || (strings.HasSuffix(wanted, "=0") && name == strings.TrimSuffix(wanted, "=0") && len(parts) == 2 && strings.Trim(parts[1], " \t\"") == "0") {
					return true
				}
			}
		}
	}
	return false
}

// A configured TTL must never extend an origin's shorter freshness lifetime.
func responseCacheTTL(header http.Header, ttl time.Duration) time.Duration {
	for _, value := range header.Values("Cache-Control") {
		for _, directive := range strings.Split(value, ",") {
			parts := strings.SplitN(strings.ToLower(strings.TrimSpace(directive)), "=", 2)
			name := strings.TrimSpace(parts[0])
			if name != "max-age" && name != "s-maxage" {
				continue
			}
			if len(parts) != 2 {
				return 0
			}
			seconds, err := strconv.ParseUint(strings.Trim(parts[1], " \t\""), 10, 32)
			if err != nil {
				return 0
			}
			if freshness := time.Duration(seconds) * time.Second; freshness < ttl {
				ttl = freshness
			}
		}
	}
	var age time.Duration
	if value := header.Get("Age"); value != "" {
		seconds, err := strconv.ParseUint(value, 10, 32)
		if err != nil {
			return 0
		}
		age = time.Duration(seconds) * time.Second
	}
	if date, err := http.ParseTime(header.Get("Date")); err == nil {
		if apparentAge := time.Since(date); apparentAge > age {
			age = apparentAge
		}
	}
	ttl -= age
	if value := header.Get("Expires"); value != "" {
		expires, err := http.ParseTime(value)
		if err != nil {
			return 0
		}
		if freshness := time.Until(expires); freshness < ttl {
			ttl = freshness
		}
	}
	return ttl
}

// CachedResponse represents a cached HTTP response
type CachedResponse struct {
	StatusCode  int
	Headers     http.Header
	Body        []byte
	ContentType string
	storedAt    time.Time
}

// responseWriter wraps gin.ResponseWriter to capture response body
type responseWriter struct {
	gin.ResponseWriter
	body        []byte
	uncacheable bool
}

func (w *responseWriter) Write(b []byte) (int, error) {
	n, err := w.ResponseWriter.Write(b)
	if err != nil || n != len(b) {
		w.uncacheable = true
		w.body = nil
	} else {
		w.capture(b[:n])
	}
	return n, err
}

func (w *responseWriter) WriteString(s string) (int, error) {
	// Keep large string responses streaming; converting the full string to a
	// byte slice would allocate before capture can enforce its size limit.
	n, err := w.ResponseWriter.WriteString(s)
	if err != nil || n != len(s) || len(s) > maxCachedResponseBytes-len(w.body) {
		w.uncacheable = true
		w.body = nil
	} else if !w.uncacheable {
		w.body = append(w.body, s...)
	}
	return n, err
}

func (w *responseWriter) capture(b []byte) {
	if w.uncacheable {
		return
	}
	if len(b) > maxCachedResponseBytes-len(w.body) {
		w.uncacheable = true
		w.body = nil
		return
	}
	w.body = append(w.body, b...)
}

func (w *responseWriter) Flush() {
	w.uncacheable = true
	w.body = nil
	w.ResponseWriter.Flush()
}

// generateCacheKey creates a unique cache key from request
func generateCacheKey(req *http.Request) string {
	h := sha256.New()
	scheme := req.URL.Scheme
	if scheme == "" {
		scheme = "http"
		if req.TLS != nil {
			scheme = "https"
		}
	}
	for _, part := range []string{req.Method, scheme, req.Host, req.URL.String(), strings.Join(req.Header.Values("Accept"), ","), strings.Join(req.Header.Values("Accept-Encoding"), ","), strings.Join(req.Header.Values("Accept-Language"), ",")} {
		io.WriteString(h, part)
		h.Write([]byte{0})
	}
	return "http:" + hex.EncodeToString(h.Sum(nil))
}
