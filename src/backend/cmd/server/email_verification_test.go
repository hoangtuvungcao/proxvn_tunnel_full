package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"proxvn/backend/internal/api"
	"proxvn/backend/internal/auth"
	"proxvn/backend/internal/database"
	"proxvn/backend/internal/mailer"
	"proxvn/backend/internal/middleware"
	"proxvn/backend/internal/models"
)

func TestExistingJWTRespectsCurrentEmailVerificationPolicy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "verification-policy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	previous := siteStore
	siteStore = &siteSettingsStore{cur: siteSettings{}}
	t.Cleanup(func() { siteStore = previous })
	u := &models.User{Username: "pending-user", Email: "pending@example.test", Password: "test-hash", APIKey: "private-test-key", Role: models.UserRoleUser}
	if err := db.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	authService := auth.NewAuthService("test-only-secret", time.Hour)
	// This session already exists when the administrator enables verification.
	token, err := authService.GenerateToken(u)
	if err != nil {
		t.Fatal(err)
	}
	s := &server{db: db, mail: &accountMail{db: db, m: mailer.New(mailer.Config{})}}
	h := api.NewHandler(db, authService)
	router := gin.New()
	protected := router.Group("/api", middleware.AuthMiddleware(authService, db), s.enforceEmailVerification())
	protected.GET("/profile", h.GetProfile)
	allow := func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"success": true}) }
	protected.GET("/me/summary", allow)
	protected.GET("/me/tunnels", allow)
	protected.GET("/me/subdomains", allow)
	protected.POST("/me/subdomains", allow)
	protected.DELETE("/me/subdomains/:sub", allow)
	protected.POST("/me/api-key", allow)
	protected.PUT("/profile/password", allow)
	protected.PUT("/profile/email", allow)
	protected.PUT("/profile/prefs", allow)
	protected.POST("/profile/resend-verification", allow)
	s.registerProfileRoutes(protected)
	request := func(method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(`{}`))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	if w := request(http.MethodPost, "/api/me/api-key"); w.Code != http.StatusOK {
		t.Fatalf("policy disabled status = %d", w.Code)
	}
	siteStore.cur.RequireEmailVerification = true
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/me/summary"}, {http.MethodGet, "/api/me/tunnels"}, {http.MethodGet, "/api/me/subdomains"},
		{http.MethodPost, "/api/me/subdomains"}, {http.MethodDelete, "/api/me/subdomains/demo"}, {http.MethodPost, "/api/me/api-key"},
	} {
		w := request(route.method, route.path)
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), `"code":"email_not_verified"`) {
			t.Fatalf("existing JWT accessed %s %s: %d %s", route.method, route.path, w.Code, w.Body.String())
		}
	}
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/profile"}, {http.MethodPut, "/api/profile/password"}, {http.MethodPut, "/api/profile/email"},
		{http.MethodPut, "/api/profile/prefs"}, {http.MethodPost, "/api/profile/resend-verification"},
	} {
		if w := request(route.method, route.path); w.Code != http.StatusOK {
			t.Fatalf("recovery %s unavailable: %d", route.path, w.Code)
		}
	}
	for _, route := range []struct {
		method, path string
		status       int
	}{
		{http.MethodPut, "/api/profile/display-name", http.StatusOK},
		{http.MethodGet, "/api/profile/avatar", http.StatusNotFound},
		{http.MethodDelete, "/api/profile/avatar", http.StatusOK},
		{http.MethodGet, "/api/profile/export", http.StatusOK},
	} {
		if w := request(route.method, route.path); w.Code != route.status {
			t.Fatalf("profile recovery %s %s: got %d, want %d (%s)", route.method, route.path, w.Code, route.status, w.Body.String())
		}
	}
	var profile struct {
		Data struct {
			Key           string `json:"api_key"`
			Required      bool   `json:"email_verification_required"`
			Blocked       bool   `json:"email_verification_blocked"`
			MailAvailable bool   `json:"verification_email_available"`
		} `json:"data"`
	}
	w := request(http.MethodGet, "/api/profile")
	if err := json.Unmarshal(w.Body.Bytes(), &profile); err != nil {
		t.Fatal(err)
	}
	if profile.Data.Key != "" || !profile.Data.Required || !profile.Data.Blocked || profile.Data.MailAvailable {
		t.Fatalf("blocked profile exposed key or wrong verification state: %+v", profile.Data)
	}
	if err := db.SetEmailVerified(u.ID.String(), true); err != nil {
		t.Fatal(err)
	}
	if w := request(http.MethodPost, "/api/me/api-key"); w.Code != http.StatusOK {
		t.Fatalf("same JWT not restored after verification: %d", w.Code)
	}
	if err := db.SetEmailVerified(u.ID.String(), false); err != nil {
		t.Fatal(err)
	}
	siteStore.cur.RequireEmailVerification = false
	w = request(http.MethodGet, "/api/profile")
	if !strings.Contains(w.Body.String(), `"api_key":"private-test-key"`) {
		t.Fatal("policy disabled profile unexpectedly redacted key")
	}
	siteStore.cur.RequireEmailVerification = true
	if err := db.SetUserRole(u.ID.String(), models.UserRoleAdmin); err != nil {
		t.Fatal(err)
	}
	if w := request(http.MethodPost, "/api/me/api-key"); w.Code != http.StatusOK {
		t.Fatalf("administrator could not repair the service during mail outage: %d", w.Code)
	}
}

func TestEmailVerificationRemainsRequiredDuringMailOutage(t *testing.T) {
	previous := siteStore
	siteStore = &siteSettingsStore{cur: siteSettings{RequireEmailVerification: true}}
	t.Cleanup(func() { siteStore = previous })
	am := &accountMail{m: mailer.New(mailer.Config{})}
	if !am.requireVerification() {
		t.Fatal("disabled SMTP silently disabled verification policy")
	}
	hook := am.hooks().BeforeLogin
	for _, test := range []struct {
		role              string
		verified, blocked bool
	}{
		{models.UserRoleUser, false, true}, {models.UserRoleUser, true, false}, {models.UserRoleAdmin, false, false},
	} {
		_, code := hook(&models.User{Role: test.role, EmailVerified: test.verified})
		if (code == "email_not_verified") != test.blocked {
			t.Fatalf("incorrect login restriction for %+v", test)
		}
	}
}

func TestProfileResendUsesSafeUnavailableResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "resend-unavailable.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	u := &models.User{Username: "pending-mail", Email: "pending@example.test", Password: "test-hash", Role: models.UserRoleUser}
	if err := db.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	am := &accountMail{db: db, m: mailer.New(mailer.Config{})}
	router := gin.New()
	p := router.Group("/api", func(c *gin.Context) { c.Set("user_id", u.ID.String()); c.Next() })
	am.registerProtected(p)
	r := httptest.NewRequest(http.MethodPost, "/api/profile/resend-verification", strings.NewReader(`{}`))
	r.RemoteAddr = "198.51.100.63:12345"
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), `"code":"verification_unavailable"`) {
		t.Fatalf("resend unavailable response: %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), mailer.ErrDisabled.Error()) || strings.Contains(w.Body.String(), u.Email) {
		t.Fatal("resend leaked internal mail error or account information")
	}
}
