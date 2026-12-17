package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func protectedAPITestRouter() *gin.Engine {
	r := gin.New()
	_ = r.SetTrustedProxies(nil)
	r.Use(apiProtectionMiddleware()...)
	return r
}

func TestPasswordWorkBudgetSharedAcrossRoutesAndReleases(t *testing.T) {
	r := protectedAPITestRouter()
	ready := make(chan struct{}, maxPasswordWork)
	release := make(chan struct{})
	var closeOnce sync.Once
	stop := func() { closeOnce.Do(func() { close(release) }) }
	t.Cleanup(stop)
	work := func(c *gin.Context) {
		ready <- struct{}{}
		<-release
		c.Status(http.StatusOK)
	}
	r.POST("/api/auth/login", work)
	r.POST("/api/auth/register", work)
	r.POST("/api/auth/reset-password", work)
	r.POST("/api/admin/users", work)
	r.PUT("/api/profile/password", work)
	r.PUT("/api/profile/email", work)
	r.GET("/api/public/test", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.GET("/health", func(c *gin.Context) { c.Status(http.StatusOK) })
	var wg sync.WaitGroup
	for i := 0; i < maxPasswordWork; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
			req.RemoteAddr = fmt.Sprintf("198.18.1.%d:1234", i+1)
			r.ServeHTTP(httptest.NewRecorder(), req)
		}(i)
	}
	for i := 0; i < maxPasswordWork; i++ {
		select {
		case <-ready:
		case <-time.After(5 * time.Second):
			t.Fatal("admitted password handler did not start")
		}
	}
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/api/auth/register"},
		{http.MethodPost, "/api/auth/reset-password"},
		{http.MethodPost, "/api/admin/users"},
		{http.MethodPut, "/api/profile/password"},
		{http.MethodPut, "/api/profile/email"},
	} {
		req := httptest.NewRequest(route.method, route.path, nil)
		req.RemoteAddr = "198.18.1.100:1234"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") == "" || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s did not share auth budget: %d %v", route.path, w.Code, w.Header())
		}
	}
	for _, path := range []string{"/api/public/test", "/health"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "198.18.1.101:1234"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("password work blocked %s: %d", path, w.Code)
		}
	}
	stop()
	wg.Wait()
	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", nil)
	req.RemoteAddr = "198.18.1.102:1234"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("password budget was not released: %d", w.Code)
	}
}

func TestAPIProtectionBoundsBodiesIncludingChunkedAuth(t *testing.T) {
	for _, tt := range []struct {
		path string
		size int
	}{
		{"/api/auth/login", maxAuthRequestBytes + 1},
		{"/api/public/echo", (1 << 20) + 1},
	} {
		t.Run(tt.path, func(t *testing.T) {
			r := protectedAPITestRouter()
			r.POST(tt.path, func(c *gin.Context) {
				if _, err := io.Copy(io.Discard, c.Request.Body); err != nil {
					c.Status(http.StatusRequestEntityTooLarge)
					return
				}
				c.Status(http.StatusOK)
			})
			req := httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(strings.Repeat("x", tt.size)))
			req.RemoteAddr = "198.18.2.1:1234"
			req.ContentLength = -1
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusRequestEntityTooLarge {
				t.Fatalf("oversized chunked request was accepted: %d", w.Code)
			}
		})
	}
}

func TestAPIPathRotationHasOneBudgetAndHealthStaysAvailable(t *testing.T) {
	r := protectedAPITestRouter()
	r.GET("/health", func(c *gin.Context) { c.Status(http.StatusOK) })
	limited := false
	for i := 0; i < 100; i++ {
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/missing/%d", i), nil)
		req.RemoteAddr = "198.18.3.1:1234"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code == http.StatusTooManyRequests {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("rotating unknown API paths bypassed aggregate rate limit")
	}
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.RemoteAddr = "198.18.3.1:1234"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("exhausted API budget blocked local health: %d", w.Code)
	}
}

func TestPublicMCPSharesAPIBudgetAndHealthStaysAvailable(t *testing.T) {
	r := protectedAPITestRouter()
	r.POST("/mcp", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.GET("/health", func(c *gin.Context) { c.Status(http.StatusOK) })
	for i := 0; i < 100; i++ {
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/missing/%d", i), nil)
		req.RemoteAddr = "198.18.4.1:1234"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code == http.StatusTooManyRequests {
			break
		}
	}
	for _, tt := range []struct {
		method string
		path   string
		status int
	}{
		{http.MethodPost, "/mcp", http.StatusTooManyRequests},
		{http.MethodGet, "/health", http.StatusOK},
	} {
		req := httptest.NewRequest(tt.method, tt.path, nil)
		req.RemoteAddr = "198.18.4.1:1234"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tt.status {
			t.Fatalf("%s returned %d, want %d", tt.path, w.Code, tt.status)
		}
	}
}
