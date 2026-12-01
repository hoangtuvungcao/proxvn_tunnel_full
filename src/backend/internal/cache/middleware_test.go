package cache

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"proxvn/backend/internal/compression"
)

func performRequest(router http.Handler, headers http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for name, values := range headers {
		req.Header[name] = values
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder
}

func TestMiddlewareCachesStringAndClonesHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cache := NewCache(10, time.Minute)
	defer cache.Close()
	calls := 0
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Next(); c.Header("X-After", "request-specific") }, CacheMiddleware(cache))
	router.GET("/", func(c *gin.Context) {
		calls++
		c.Writer.Header().Add("X-Multi", "one")
		c.Writer.Header().Add("X-Multi", "two")
		_, _ = c.Writer.WriteString("hello")
	})
	performRequest(router, nil)
	response := performRequest(router, nil)
	if calls != 1 || response.Header().Get("X-Cache") != "HIT" || response.Body.String() != "hello" {
		t.Fatalf("cache miss or missing body: calls=%d response=%v", calls, response)
	}
	if got := response.Header().Values("X-Multi"); len(got) != 2 {
		t.Fatalf("lost multi-value headers: %v", got)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	item, _ := cache.Get(generateCacheKey(req))
	if item.(*CachedResponse).Headers.Get("X-After") != "" {
		t.Fatal("cached headers were mutated after capture")
	}
}

func TestMiddlewareSkipsPrivateAndConditionalRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, headers := range []http.Header{
		{"Cookie": {"session=secret"}}, {"Authorization": {"Bearer secret"}},
		{"Cache-Control": {"no-cache"}}, {"Cache-Control": {"no-store"}},
		{"Cache-Control": {"max-age = 0"}}, {"If-None-Match": {"\"one\""}}, {"Range": {"bytes=0-10"}},
		{"Connection": {"Upgrade"}, "Upgrade": {"websocket"}},
	} {
		cache := NewCache(10, time.Minute)
		calls := 0
		router := gin.New()
		router.Use(CacheMiddleware(cache))
		router.GET("/", func(c *gin.Context) { calls++; c.String(200, "private") })
		performRequest(router, headers)
		performRequest(router, headers)
		cache.Close()
		if calls != 2 {
			t.Fatalf("request was incorrectly cached: %v", headers)
		}
	}
}

func TestMiddlewareDoesNotReuseNavigationForUpgradeOrRequestBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cache := NewCache(10, time.Minute)
	defer cache.Close()
	router := gin.New()
	router.Use(CacheMiddleware(cache))
	router.GET("/", func(c *gin.Context) {
		if c.GetHeader("Upgrade") != "" {
			c.Status(http.StatusSwitchingProtocols)
			return
		}
		if c.Request.Body != nil {
			body, _ := io.ReadAll(c.Request.Body)
			if len(body) > 0 {
				c.String(http.StatusOK, "body: %s", body)
				return
			}
		}
		c.String(http.StatusOK, "navigation")
	})
	performRequest(router, nil) // Seed a normal navigation in the shared cache.
	upgrade := performRequest(router, http.Header{"Connection": {"Upgrade"}, "Upgrade": {"websocket"}})
	if upgrade.Code != http.StatusSwitchingProtocols || upgrade.Header().Get("X-Cache") == "HIT" {
		t.Fatalf("upgrade received a cached navigation: %v", upgrade)
	}
	req := httptest.NewRequest(http.MethodGet, "/", strings.NewReader("request-specific"))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	if response.Body.String() != "body: request-specific" || response.Header().Get("X-Cache") == "HIT" {
		t.Fatalf("GET body received a cached navigation: %v", response)
	}
}

type stringResponseWriter struct {
	gin.ResponseWriter
	shortWrite bool
}

func (w *stringResponseWriter) Write(b []byte) (int, error) {
	if w.shortWrite {
		return len(b) - 1, nil
	}
	panic("WriteString unnecessarily converted the response to bytes")
}

func (w *stringResponseWriter) WriteString(s string) (int, error) {
	if w.shortWrite {
		return len(s) - 1, nil
	}
	return len(s), nil
}

func TestResponseWriterStreamsOversizedStringsWithoutCapture(t *testing.T) {
	writer := &responseWriter{ResponseWriter: &stringResponseWriter{}}
	payload := strings.Repeat("x", 4*maxCachedResponseBytes)
	n, err := writer.WriteString(payload)
	if err != nil || n != len(payload) {
		t.Fatalf("string forwarding failed: %d %v", n, err)
	}
	if !writer.uncacheable || writer.body != nil {
		t.Fatal("oversized response was retained by the cache writer")
	}
}

func TestResponseWriterDoesNotCacheShortWrites(t *testing.T) {
	for _, writeString := range []bool{false, true} {
		writer := &responseWriter{ResponseWriter: &stringResponseWriter{shortWrite: true}}
		writer.capture([]byte("earlier data"))
		if writeString {
			_, _ = writer.WriteString("partial")
		} else {
			_, _ = writer.Write([]byte("partial"))
		}
		if !writer.uncacheable || writer.body != nil {
			t.Fatal("partial response remained cacheable")
		}
	}
}

func BenchmarkResponseWriterOversizedString(b *testing.B) {
	payload := strings.Repeat("x", 4*maxCachedResponseBytes)
	destination := &stringResponseWriter{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		writer := responseWriter{ResponseWriter: destination}
		_, _ = writer.WriteString(payload)
	}
}

func TestMiddlewareSkipsUncacheableResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, headers := range []http.Header{
		{"Set-Cookie": {"session=secret"}}, {"Cache-Control": {"private"}},
		{"Cache-Control": {"no-store"}}, {"Cache-Control": {"no-cache"}},
		{"Cache-Control": {"max-age=0"}}, {"Vary": {"Origin"}}, {"Vary": {"*"}},
		{"Content-Type": {"text/event-stream"}},
	} {
		cache := NewCache(10, time.Minute)
		calls := 0
		router := gin.New()
		router.Use(CacheMiddleware(cache))
		router.GET("/", func(c *gin.Context) {
			calls++
			for name, values := range headers {
				c.Writer.Header()[name] = values
			}
			c.String(200, "private")
		})
		performRequest(router, nil)
		performRequest(router, nil)
		cache.Close()
		if calls != 2 {
			t.Fatalf("response was incorrectly cached: %v", headers)
		}
	}
}

func TestMiddlewareBoundedAndStreamingResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, mode := range []string{"oversized", "streaming", "not-found"} {
		cache := NewCache(10, time.Minute)
		calls := 0
		router := gin.New()
		router.Use(CacheMiddleware(cache))
		router.GET("/", func(c *gin.Context) {
			calls++
			switch mode {
			case "oversized":
				c.String(200, strings.Repeat("x", maxCachedResponseBytes+1))
			case "streaming":
				_, _ = c.Writer.WriteString("one")
				c.Writer.Flush()
				_, _ = c.Writer.WriteString("two")
			case "not-found":
				c.Status(404)
				_, _ = c.Writer.WriteString("not found")
			}
		})
		performRequest(router, nil)
		performRequest(router, nil)
		cache.Close()
		if calls != 2 {
			t.Fatalf("%s response was cached", mode)
		}
	}
}

func TestCacheKeysSeparateHostLanguageAndAmbiguousHeaders(t *testing.T) {
	a := httptest.NewRequest("GET", "/", nil)
	b := httptest.NewRequest("GET", "/", nil)
	a.Host = "one.example"
	b.Host = "two.example"
	if generateCacheKey(a) == generateCacheKey(b) {
		t.Fatal("hosts share cache keys")
	}
	b.Host = a.Host
	a.Header.Set("Accept-Language", "vi")
	b.Header.Set("Accept-Language", "en")
	if generateCacheKey(a) == generateCacheKey(b) {
		t.Fatal("languages share cache keys")
	}
	a.Header = http.Header{"Accept": {"ab"}, "Accept-Encoding": {"c"}}
	b.Header = http.Header{"Accept": {"a"}, "Accept-Encoding": {"bc"}}
	if generateCacheKey(a) == generateCacheKey(b) {
		t.Fatal("header concatenation collision")
	}
}

func TestResponseFreshnessLimitsTTL(t *testing.T) {
	for _, tc := range []struct {
		name    string
		headers http.Header
		maxTTL  time.Duration
	}{
		{"max-age", http.Header{"Cache-Control": {"public, max-age=5"}}, 5 * time.Second},
		{"shared-max-age", http.Header{"Cache-Control": {"public, s-maxage=2"}}, 2 * time.Second},
		{"aged", http.Header{"Cache-Control": {"max-age=5"}, "Age": {"3"}}, 2 * time.Second},
		{"already-stale", http.Header{"Cache-Control": {"max-age=5"}, "Age": {"6"}}, 0},
		{"invalid", http.Header{"Cache-Control": {"max-age=invalid"}}, 0},
		{"expired", http.Header{"Expires": {time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat)}}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := responseCacheTTL(tc.headers, time.Minute)
			if tc.maxTTL > 0 && (got <= 0 || got > tc.maxTTL) {
				t.Fatalf("invalid freshness %v", got)
			}
			if tc.maxTTL == 0 && got > 0 {
				t.Fatalf("stale response was cacheable for %v", got)
			}
		})
	}
}

func TestMiddlewareCompositionWithCompression(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, cacheFirst := range []bool{true, false} {
		cache := NewCache(10, time.Minute)
		router := gin.New()
		if cacheFirst {
			router.Use(CacheMiddleware(cache), compression.Middleware())
		} else {
			router.Use(compression.Middleware(), CacheMiddleware(cache))
		}
		router.GET("/", func(c *gin.Context) { c.String(200, "hello world") })
		for i := 0; i < 2; i++ {
			response := performRequest(router, http.Header{"Accept-Encoding": {"gzip"}})
			reader, err := gzip.NewReader(bytes.NewReader(response.Body.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(reader)
			reader.Close()
			if err != nil || string(body) != "hello world" {
				t.Fatal(fmt.Sprintf("cache/compression corrupt body: %q (%v)", body, err))
			}
		}
		cache.Close()
	}
}
