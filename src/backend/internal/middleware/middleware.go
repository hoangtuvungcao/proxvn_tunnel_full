package middleware

import (
	"compress/gzip"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"proxvn/backend/internal/auth"
	"proxvn/backend/internal/database"
	"proxvn/backend/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

const sessionContextKey = "proxvn.authenticated_session"

type authenticatedSession struct {
	authService *auth.AuthService
	db          *database.Database
	claims      *auth.Claims
}

// SessionAuthorized rechecks the current account for long-lived responses.
// A WebSocket must call this before sending protected data because middleware
// runs only at the initial HTTP upgrade, before later account changes.
func SessionAuthorized(c *gin.Context, requiredRole string) bool {
	value, exists := c.Get(sessionContextKey)
	session, ok := value.(*authenticatedSession)
	if !exists || !ok || session == nil || session.authService == nil || session.db == nil ||
		session.claims == nil || session.claims.ExpiresAt == nil || !time.Now().Before(session.claims.ExpiresAt.Time) {
		return false
	}
	user, err := session.db.GetUserByID(session.claims.UserID)
	return err == nil && session.authService.MatchesUser(session.claims, user) &&
		(requiredRole == "" || user.Role == requiredRole)
}

// AuthMiddleware xác thực JWT token
func AuthMiddleware(authService *auth.AuthService, databases ...*database.Database) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		authHeader := c.GetHeader("Authorization")
		tokenString := ""
		if authHeader != "" {
			parts := strings.Fields(authHeader)
			if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
				tokenString = parts[1]
			}
		}

		// Browser WebSocket clients cannot set Authorization. Do not accept
		// credentials in ordinary URLs, where proxies/history may disclose them.
		if authHeader == "" && c.Request.Method == http.MethodGet && websocket.IsWebSocketUpgrade(c.Request) {
			tokenString = c.Query("token")
		}

		if tokenString == "" || len(tokenString) > 8192 {
			c.JSON(http.StatusUnauthorized, models.APIResponse{
				Success: false,
				Error:   "Authorization required",
			})
			c.Abort()
			return
		}

		claims, err := authService.ValidateToken(tokenString)
		if err != nil {
			c.JSON(http.StatusUnauthorized, models.APIResponse{
				Success: false,
				Error:   "Invalid token",
			})
			c.Abort()
			return
		}

		if len(databases) == 0 || databases[0] == nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, models.APIResponse{Success: false, Error: "Authentication unavailable"})
			return
		}
		user, err := databases[0].GetUserByID(claims.UserID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, models.APIResponse{Success: false, Error: "Authentication temporarily unavailable"})
			return
		}
		if err != nil || !authService.MatchesUser(claims, user) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, models.APIResponse{Success: false, Error: "Invalid token"})
			return
		}
		c.Set("user_id", user.ID.String())
		c.Set("username", user.Username)
		c.Set("role", user.Role)
		c.Set(sessionContextKey, &authenticatedSession{authService: authService, db: databases[0], claims: claims})
		c.Next()
	}
}

// APIKeyMiddleware xác thực API key
func APIKeyMiddleware(db *database.Database) gin.HandlerFunc {
	return func(c *gin.Context) {
		apiKey := c.GetHeader("X-API-Key")
		if apiKey == "" {
			c.JSON(http.StatusUnauthorized, models.APIResponse{
				Success: false,
				Error:   "API key required",
			})
			c.Abort()
			return
		}

		user, err := db.GetUserByAPIKey(apiKey)
		if err != nil {
			c.JSON(http.StatusUnauthorized, models.APIResponse{
				Success: false,
				Error:   "Invalid API key",
			})
			c.Abort()
			return
		}

		c.Set("user_id", user.ID.String())
		c.Set("username", user.Username)
		c.Set("role", user.Role)
		c.Set("api_key", apiKey)
		c.Next()
	}
}

// AdminMiddleware kiểm tra quyền admin
func AdminMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, exists := c.Get("role")
		if !exists || role != models.UserRoleAdmin {
			c.JSON(http.StatusForbidden, models.APIResponse{
				Success: false,
				Error:   "Admin access required",
			})
			c.Abort()
			return
		}
		c.Next()
	}
}

// CORSMiddleware với cấu hình CORS bảo mật
func CORSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.Request.Header.Get("Origin")
		allowed := corsOriginAllowed(origin, os.Getenv("HTTP_DOMAIN"))
		c.Writer.Header().Add("Vary", "Origin")

		if allowed && origin != "" {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Allow-Credentials", "true")
		}

		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS, PATCH")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization, X-API-Key, X-Requested-With, X-Timestamp")
		c.Header("Access-Control-Max-Age", "86400") // 24 hours

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

func corsOriginAllowed(origin, domain string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") ||
		u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	domain = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(domain)), ".")
	// Tunnel subdomains are user controlled and must never inherit the site's
	// credentialed CORS trust. Match only the configured public site origin.
	return domain != "" && host == domain && u.Scheme == "https" && (u.Port() == "" || u.Port() == "443")
}

// SecurityHeadersMiddleware thêm security headers
func SecurityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// HSTS - Force HTTPS
		c.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains; preload")

		// Isolate browsing context while allowing ad/external popups on public pages.
		c.Header("Cross-Origin-Opener-Policy", "same-origin-allow-popups")

		// Prevent clickjacking
		c.Header("X-Frame-Options", "SAMEORIGIN")

		// XSS Protection
		c.Header("X-XSS-Protection", "1; mode=block")

		// Prevent MIME type sniffing
		c.Header("X-Content-Type-Options", "nosniff")

		// Referrer Policy
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")

		// CSP is set per-section (strict for /admin/, permissive for public
		// pages that load ads/analytics) by the static site handler.

		// Permissions Policy
		c.Header("Permissions-Policy", "geolocation=(), microphone=(), camera=()")

		c.Next()
	}
}

// RequestSizeLimitMiddleware giới hạn kích thước request
func RequestSizeLimitMiddleware(maxSizeMB int) gin.HandlerFunc {
	maxSize := int64(maxSizeMB * 1024 * 1024)
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSize)
		c.Next()
	}
}

// LoggingMiddleware với format tùy chỉnh
func LoggingMiddleware() gin.HandlerFunc {
	return gin.LoggerWithFormatter(func(param gin.LogFormatterParams) string {
		path := param.Path
		if param.Request != nil && param.Request.URL != nil {
			// Never log credentials carried by WebSocket query strings.
			path = param.Request.URL.EscapedPath()
		}
		return fmt.Sprintf("[%s] %s %s %d %s %s %s\n",
			param.TimeStamp.Format("2006-01-02 15:04:05"),
			param.Method,
			path,
			param.StatusCode,
			param.Latency,
			param.ClientIP,
			param.ErrorMessage,
		)
	})
}

// RecoveryMiddleware với custom error handling
func RecoveryMiddleware() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered interface{}) {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Internal server error",
		})
	})
}

// TimestampValidationMiddleware ngăn chặn replay attacks bằng cách kiểm tra clock skew
func TimestampValidationMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			tsHeader := c.GetHeader("X-Timestamp")
			if tsHeader != "" {
				ts, err := time.Parse(time.RFC3339, tsHeader)
				if err == nil {
					diff := time.Since(ts)
					if diff < 0 {
						diff = -diff
					}
					if diff > 5*time.Minute {
						c.JSON(http.StatusBadRequest, models.APIResponse{
							Success: false,
							Error:   "Request timestamp skew too large (> 5 minutes)",
						})
						c.Abort()
						return
					}
				} else {
					c.JSON(http.StatusBadRequest, models.APIResponse{
						Success: false,
						Error:   "Invalid X-Timestamp header format (RFC3339 required)",
					})
					c.Abort()
					return
				}
			}
		}
		c.Next()
	}
}

type gzipWriter struct {
	gin.ResponseWriter
	writer io.Writer
}

func (g *gzipWriter) Write(data []byte) (int, error) {
	return g.writer.Write(data)
}

func (g *gzipWriter) WriteString(s string) (int, error) {
	return g.writer.Write([]byte(s))
}

// GzipAndCacheMiddleware nén gzip và thiết lập Cache-Control cho tài nguyên tĩnh
func GzipAndCacheMiddleware() gin.HandlerFunc {
	var gzipPool = sync.Pool{
		New: func() interface{} {
			w, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
			return w
		},
	}

	return func(c *gin.Context) {
		path := c.Request.URL.Path
		isAsset := strings.HasSuffix(path, ".css") ||
			strings.HasSuffix(path, ".js") ||
			strings.HasSuffix(path, ".png") ||
			strings.HasSuffix(path, ".jpg") ||
			strings.HasSuffix(path, ".svg") ||
			strings.HasSuffix(path, ".woff") ||
			strings.HasSuffix(path, ".woff2")

		if isAsset {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
		}

		if !strings.Contains(c.GetHeader("Accept-Encoding"), "gzip") ||
			c.GetHeader("Content-Encoding") != "" {
			c.Next()
			return
		}

		c.Header("Content-Encoding", "gzip")
		c.Header("Vary", "Accept-Encoding")

		gz := gzipPool.Get().(*gzip.Writer)
		gz.Reset(c.Writer)
		defer func() {
			gz.Close()
			gzipPool.Put(gz)
		}()

		c.Writer = &gzipWriter{ResponseWriter: c.Writer, writer: gz}
		c.Next()
	}
}
