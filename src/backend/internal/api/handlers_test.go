package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"proxvn/backend/internal/auth"
	"proxvn/backend/internal/database"
)

func TestPasswordValidationMatchesBcryptLimits(t *testing.T) {
	for _, tc := range []struct {
		password string
		valid    bool
	}{
		{"1234567", false},
		{"12345678", true},
		{strings.Repeat("a", 72), true},
		{strings.Repeat("a", 73), false},
		{strings.Repeat("ế", 8), true},
		{strings.Repeat("ế", 25), false},
		{string([]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}), false},
	} {
		if got := ValidPassword(tc.password); got != tc.valid {
			t.Errorf("password of %d bytes: valid = %v; want %v", len(tc.password), got, tc.valid)
		}
	}
}

func TestRegisterAndAdminRejectInvalidCredentials(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "accounts.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	handler := NewHandler(db, auth.NewAuthService("test-signing-key", time.Hour))
	router := gin.New()
	router.POST("/register", handler.Register)
	router.POST("/admin", handler.CreateUserByAdmin)
	for _, tc := range []struct{ path, name, password, role string }{
		{"/register", "valid-name", "123456", ""},
		{"/register", "valid-name", strings.Repeat("a", 73), ""},
		{"/register", "bad\nname", "valid-password", ""},
		{"/admin", "valid-name", "valid-password", "superuser"},
	} {
		body, _ := json.Marshal(map[string]string{"username": tc.name, "email": "new@example.test", "password": tc.password, "role": tc.role})
		request := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(string(body)))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d; want 400", tc.path, response.Code)
		}
	}
	users, err := db.GetAllUsers()
	if err != nil || len(users) != 0 {
		t.Fatalf("invalid requests created accounts: users=%d err=%v", len(users), err)
	}
}

func TestWebSocketRejectsForeignOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/ws", (&Handler{}).HandleWebSocket)
	request := httptest.NewRequest(http.MethodGet, "http://example.test/ws", nil)
	request.Header.Set("Connection", "Upgrade")
	request.Header.Set("Upgrade", "websocket")
	request.Header.Set("Sec-WebSocket-Version", "13")
	request.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	request.Header.Set("Origin", "https://attacker.test")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("foreign WebSocket origin status = %d; want 403", response.Code)
	}
}
