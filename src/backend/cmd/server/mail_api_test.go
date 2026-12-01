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
	"golang.org/x/crypto/bcrypt"
	"proxvn/backend/internal/database"
	"proxvn/backend/internal/mailer"
	"proxvn/backend/internal/models"
)

func TestResetPasswordValidatesBeforeConsumingToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	u := &models.User{Username: "reset-user", Email: "reset@example.test", Password: "old-hash", Role: models.UserRoleUser, APIKey: database.NewAPIKey()}
	if err := db.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	token, err := db.CreateEmailToken(u.ID.String(), database.TokenReset, u.Email, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	am := &accountMail{db: db, m: mailer.New(mailer.Config{})}
	router := gin.New()
	am.registerPublic(router.Group("/api"))
	request := func(password string) int {
		body, _ := json.Marshal(map[string]string{"token": token, "password": password})
		r := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(string(body)))
		r.RemoteAddr = "198.51.100.71:12345"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w.Code
	}
	if got := request(strings.Repeat("a", 73)); got != http.StatusBadRequest {
		t.Fatalf("long password status = %d; want 400", got)
	}
	if got := request("new-strong-password"); got != http.StatusOK {
		t.Fatalf("valid reset status = %d; want 200", got)
	}
	updated, err := db.GetUserByID(u.ID.String())
	if err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(updated.Password), []byte("new-strong-password")) != nil || !updated.EmailVerified {
		t.Fatal("reset did not atomically update password and mailbox verification")
	}
	if got := request("another-password"); got != http.StatusBadRequest {
		t.Fatalf("reused token status = %d; want 400", got)
	}
}

func TestMalformedPreferencesDoNotChangeSettings(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "prefs.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	u := &models.User{Username: "prefs-user", Email: "prefs@example.test", Password: "hash", Role: models.UserRoleUser, Lang: "en", MarketingOptIn: true}
	if err := db.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	am := &accountMail{db: db, m: mailer.New(mailer.Config{})}
	router := gin.New()
	p := router.Group("/api")
	p.Use(func(c *gin.Context) { c.Set("user_id", u.ID.String()); c.Next() })
	am.registerProtected(p)
	r := httptest.NewRequest(http.MethodPut, "/api/profile/prefs", strings.NewReader(`{"lang":`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("malformed prefs status = %d; want 400", w.Code)
	}
	updated, err := db.GetUserByID(u.ID.String())
	if err != nil || updated.Lang != "en" || !updated.MarketingOptIn {
		t.Fatalf("malformed request changed preferences: err=%v", err)
	}
}
