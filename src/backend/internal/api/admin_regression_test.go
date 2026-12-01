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
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"proxvn/backend/internal/auth"
	"proxvn/backend/internal/database"
	"proxvn/backend/internal/models"
)

func adminRegressionHandler(t *testing.T) (*Handler, *database.Database) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "api.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewHandler(db, auth.NewAuthService("api-test-signing-key", time.Hour)), db
}

func TestAdminCreationBindsBeforeValidation(t *testing.T) {
	h, db := adminRegressionHandler(t)
	router := gin.New()
	router.POST("/users", h.CreateUserByAdmin)
	post := func(body map[string]string) *httptest.ResponseRecorder {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(string(payload)))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	w := post(map[string]string{"username": " admin.user ", "email": "Admin@Example.Test", "password": "StrongPass123!", "role": "admin"})
	if w.Code != http.StatusCreated {
		t.Fatalf("valid admin creation: status=%d, body=%s", w.Code, w.Body)
	}
	u, err := db.GetUserByUsername("admin.user")
	if err != nil || u.Email != "admin@example.test" || u.Role != models.UserRoleAdmin || !u.EmailVerified {
		t.Fatalf("created account: user=%+v, err=%v", u, err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.Password), []byte("StrongPass123!")); err != nil {
		t.Fatalf("stored password: %v", err)
	}
	if strings.Contains(w.Body.String(), u.Password) || strings.Contains(w.Body.String(), "StrongPass123!") {
		t.Fatal("creation response leaked a password")
	}
	w = post(map[string]string{"username": "different-user", "email": "ADMIN@example.test", "password": "StrongPass123!"})
	if w.Code != http.StatusConflict {
		t.Fatalf("duplicate email: status=%d, body=%s", w.Code, w.Body)
	}
}

func TestAdminUserDeletionStatusesAndCredentialRedaction(t *testing.T) {
	h, db := adminRegressionHandler(t)
	admin := &models.User{Username: "administrator", Email: "admin@example.test", Password: "private-password-hash", Role: models.UserRoleAdmin, APIKey: "private-api-key"}
	if err := db.CreateUser(admin); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("user_id", admin.ID.String()); c.Next() })
	router.GET("/users", h.GetAllUsers)
	router.DELETE("/users/:id", h.DeleteUser)
	for _, tc := range []struct {
		id     string
		status int
	}{
		{"malformed", http.StatusBadRequest},
		{uuid.Nil.String(), http.StatusBadRequest},
		{uuid.New().String(), http.StatusNotFound},
		{strings.ToUpper(database.NormID(admin.ID.String())), http.StatusBadRequest},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/users/"+tc.id, nil))
		if w.Code != tc.status {
			t.Fatalf("delete %q: status=%d, want=%d, body=%s", tc.id, w.Code, tc.status, w.Body)
		}
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/users", nil))
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), admin.Password) || strings.Contains(w.Body.String(), admin.APIKey) {
		t.Fatalf("user listing exposed credentials: status=%d, body=%s", w.Code, w.Body)
	}
}
