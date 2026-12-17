package main

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"proxvn/backend/internal/middleware"
)

const (
	maxAPIRequests      = 128
	maxPasswordWork     = 4
	maxAuthRequestBytes = 64 << 10
)

// Each router owns one shared gate, rather than a fresh gate per endpoint.
// Apply it before authentication, JSON decoding, DB queries and request logging
// so rejected traffic cannot turn those operations into an unbounded work queue.
func apiProtectionMiddleware() []gin.HandlerFunc {
	authWork := middleware.AuthConcurrencyLimitMiddleware(maxPasswordWork)
	return []gin.HandlerFunc{
		onlyAPIRequests(middleware.GlobalRateLimitMiddleware(30, 60)),
		onlyAPIRequests(middleware.ConcurrencyLimitMiddleware(maxAPIRequests)),
		onlyAPIRequests(apiRequestSizeLimit()),
		func(c *gin.Context) {
			if !passwordWorkRequest(c.Request.Method, c.FullPath()) {
				c.Next()
				return
			}
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxAuthRequestBytes)
			authWork(c)
		},
	}
}

// apiRequestSizeLimit keeps ordinary JSON endpoints at 1 MiB while allowing
// the profile-avatar handler to enforce its own 2 MiB file plus multipart
// overhead limit. It runs after Gin has selected the route, so the exemption
// is limited to the exact upload endpoint.
func apiRequestSizeLimit() gin.HandlerFunc {
	limitJSON := middleware.RequestSizeLimitMiddleware(1)
	limitAvatar := middleware.RequestSizeLimitMiddleware(3)
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodPost && c.FullPath() == "/api/profile/avatar" {
			limitAvatar(c)
			return
		}
		limitJSON(c)
	}
}

func onlyAPIRequests(handler gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		// The public MCP tools perform the same documentation work as search.
		// Share the API admission budget before decoding or executing a call.
		if c.Request.URL.Path == "/mcp" || c.Request.URL.Path == "/api" || strings.HasPrefix(c.Request.URL.Path, "/api/") {
			handler(c)
			return
		}
		c.Next()
	}
}

func passwordWorkRequest(method, route string) bool {
	if method == http.MethodPost {
		switch route {
		case "/api/auth/login", "/api/auth/register", "/api/auth/reset-password", "/api/admin/users", "/api/profile/2fa/disable":
			return true
		}
	}
	return method == http.MethodPut && (route == "/api/profile/password" || route == "/api/profile/email")
}
