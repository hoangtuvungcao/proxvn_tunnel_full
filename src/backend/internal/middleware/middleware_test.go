package middleware

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"proxvn/backend/internal/auth"
	"proxvn/backend/internal/database"
	"proxvn/backend/internal/models"
)

func TestCORSOriginBoundaries(t *testing.T) {
	for _, tc := range []struct {
		origin  string
		allowed bool
	}{
		{"https://example.com", true},
		{"https://example.com:443", true},
		{"http://localhost:3000", true},
		{"http://127.0.0.1:3000", true},
		{"http://[::1]:3000", true},
		{"https://attackerexample.com", false},
		{"https://tunnel.example.com", false},
		{"http://localhost.attacker.test", false},
		{"http://127.0.0.1.attacker.test", false},
		{"https://example.com.attacker.test", false},
		{"https://attacker.test/example.com", false},
		{"https://attacker.test@example.com", false},
		{"https://example.com:444", false},
		{"http://example.com", false},
		{"null", false},
	} {
		t.Run(tc.origin, func(t *testing.T) {
			if got := corsOriginAllowed(tc.origin, ".example.com"); got != tc.allowed {
				t.Fatalf("allowed = %v; want %v", got, tc.allowed)
			}
		})
	}
}

func TestRateLimitBucketsAndConcurrentUnblock(t *testing.T) {
	rl := &advancedRateLimiter{visitors: make(map[string]*visitorInfo)}
	if !rl.getLimiter("ip", "POST:/login", 1, 1).Allow() {
		t.Fatal("first login rejected")
	}
	if rl.getLimiter("ip", "POST:/login", 1, 1).Allow() {
		t.Fatal("same bucket must be rate limited")
	}
	if !rl.getLimiter("ip", "POST:/register", 1, 1).Allow() {
		t.Fatal("unrelated endpoint inherited login bucket")
	}
	rl.blockIP("ip", -time.Second)
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = rl.isBlocked("ip")
			_ = rl.getLimiter("ip", "POST:/login", 1, 1).Allow()
		}()
	}
	wg.Wait()
	if rl.isBlocked("ip") {
		t.Fatal("expired block did not clear")
	}
}

func TestAuthUsesCurrentUserAndRevokesSessions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	u := &models.User{ID: uuid.New(), Username: "admin-test", Email: "admin@example.test", Password: "stored-hash", Role: models.UserRoleAdmin, APIKey: database.NewAPIKey()}
	if err := db.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateUser(&models.User{Username: "second-admin", Email: "second@example.test", Password: "stored-hash", Role: models.UserRoleAdmin, APIKey: database.NewAPIKey()}); err != nil {
		t.Fatal(err)
	}
	service := auth.NewAuthService("test-signing-key", time.Hour)
	token, err := service.GenerateToken(u)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.GET("/profile", AuthMiddleware(service, db), func(c *gin.Context) { c.Status(http.StatusOK) })
	router.GET("/admin", AuthMiddleware(service, db), AdminMiddleware(), func(c *gin.Context) { c.Status(http.StatusOK) })
	request := func(path, authorization string) int {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		if authorization != "" {
			r.Header.Set("Authorization", authorization)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w.Code
	}
	if got := request("/profile?token="+token, ""); got != http.StatusUnauthorized {
		t.Fatalf("query token accepted: %d", got)
	}
	if got := request("/profile", token); got != http.StatusUnauthorized {
		t.Fatalf("non-Bearer token accepted: %d", got)
	}
	if got := request("/admin", "Bearer "+token); got != http.StatusOK {
		t.Fatalf("valid admin rejected: %d", got)
	}
	if err := db.SetUserRole(u.ID.String(), models.UserRoleUser); err != nil {
		t.Fatal(err)
	}
	if got := request("/admin", "Bearer "+token); got != http.StatusForbidden {
		t.Fatalf("stale admin role survived demotion: %d", got)
	}
	if err := db.UpdateUserPassword(u.ID.String(), "new-stored-hash"); err != nil {
		t.Fatal(err)
	}
	if got := request("/profile", "Bearer "+token); got != http.StatusUnauthorized {
		t.Fatalf("session survived password change: %d", got)
	}
	u.Password = "new-stored-hash"
	token, err = service.GenerateToken(u)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteUser(u.ID.String()); err != nil {
		t.Fatal(err)
	}
	if got := request("/profile", "Bearer "+token); got != http.StatusUnauthorized {
		t.Fatalf("deleted user token accepted: %d", got)
	}
}

func TestAuthenticationFailsClosedWithoutDatabase(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := auth.NewAuthService("test-signing-key", time.Hour)
	u := &models.User{ID: uuid.New(), Username: "test-user", Password: "hash", Role: models.UserRoleAdmin}
	token, err := service.GenerateToken(u)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.GET("/admin", AuthMiddleware(service), AdminMiddleware(), func(c *gin.Context) { c.Status(http.StatusOK) })
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("authentication without account store returned %d", w.Code)
	}
}
