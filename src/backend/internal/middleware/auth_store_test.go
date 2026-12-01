package middleware

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"proxvn/backend/internal/auth"
	"proxvn/backend/internal/database"
	"proxvn/backend/internal/models"
)

func TestUnavailableAuthenticationStoreDoesNotExpireSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "unavailable.db"))
	if err != nil {
		t.Fatal(err)
	}
	u := &models.User{Username: "admin-unavailable", Email: "admin-unavailable@example.test", Password: "hash", Role: models.UserRoleAdmin}
	if err := db.CreateUser(u); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	service := auth.NewAuthService("test-signing-key", time.Hour)
	token, err := service.GenerateToken(u)
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.GET("/admin", AuthMiddleware(service, db), AdminMiddleware(), func(c *gin.Context) { c.Status(http.StatusOK) })
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("unavailable account store returned %d; want 503", w.Code)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("authentication response cache policy = %q", got)
	}
}

func TestLongLivedSessionChecksCurrentAuthorization(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "long-lived.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	u := &models.User{Username: "stream-admin", Email: "stream-admin@example.test", Password: "original-hash", Role: models.UserRoleAdmin}
	if err := db.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateUser(&models.User{Username: "retained-admin", Email: "retained-admin@example.test", Password: "hash", Role: models.UserRoleAdmin}); err != nil {
		t.Fatal(err)
	}
	service := auth.NewAuthService("stream-signing-key", time.Hour)
	var context *gin.Context
	router := gin.New()
	router.GET("/stream", AuthMiddleware(service, db), func(c *gin.Context) {
		context = c.Copy()
		c.Status(http.StatusOK)
	})
	open := func() {
		t.Helper()
		raw, err := service.GenerateToken(u)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodGet, "/stream", nil)
		req.Header.Set("Authorization", "Bearer "+raw)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK || context == nil {
			t.Fatalf("stream authentication: %d %s", w.Code, w.Body)
		}
	}
	open()
	if !SessionAuthorized(context, models.UserRoleAdmin) {
		t.Fatal("fresh administrator session was rejected")
	}
	if err := db.SetUserRole(u.ID.String(), models.UserRoleUser); err != nil {
		t.Fatal(err)
	}
	if SessionAuthorized(context, models.UserRoleAdmin) || !SessionAuthorized(context, "") {
		t.Fatal("long-lived session retained administrator rights after demotion")
	}
	if err := db.UpdateUserPassword(u.ID.String(), "replacement-hash"); err != nil {
		t.Fatal(err)
	}
	if SessionAuthorized(context, "") {
		t.Fatal("password change did not revoke a long-lived session")
	}
	u.Password, u.Role = "replacement-hash", models.UserRoleUser
	open()
	value, _ := context.Get(sessionContextKey)
	session := value.(*authenticatedSession)
	originalExpiry := session.claims.ExpiresAt
	session.claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute))
	if SessionAuthorized(context, "") {
		t.Fatal("expired stream token remained authorized")
	}
	session.claims.ExpiresAt = originalExpiry
	if !SessionAuthorized(context, "") {
		t.Fatal("new session was rejected after password change")
	}
	if err := db.DeleteUser(u.ID.String()); err != nil {
		t.Fatal(err)
	}
	if SessionAuthorized(context, "") {
		t.Fatal("deleted account retained access to a long-lived response")
	}
	missing, _ := gin.CreateTestContext(httptest.NewRecorder())
	if SessionAuthorized(missing, models.UserRoleAdmin) {
		t.Fatal("missing authentication context was accepted")
	}
}
