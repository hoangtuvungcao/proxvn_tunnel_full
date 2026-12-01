package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"proxvn/backend/internal/models"
)

func TestTokenValidationRejectsUnsafeClaims(t *testing.T) {
	service := NewAuthService("test-signing-key", time.Hour)
	user := &models.User{ID: uuid.New(), Username: "test-user", Role: models.UserRoleUser, Password: "stored-hash"}
	raw, err := service.GenerateToken(user)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := service.ValidateToken(raw)
	if err != nil || !service.MatchesUser(claims, user) {
		t.Fatalf("valid token rejected: %v", err)
	}
	user.Password = "new-password-hash"
	if service.MatchesUser(claims, user) {
		t.Fatal("password change must invalidate old sessions")
	}
	for _, tc := range []struct {
		name   string
		method jwt.SigningMethod
		modify func(*Claims)
	}{
		{"wrong algorithm", jwt.SigningMethodHS512, func(*Claims) {}},
		{"missing expiry", jwt.SigningMethodHS256, func(c *Claims) { c.ExpiresAt = nil }},
		{"missing issuer", jwt.SigningMethodHS256, func(c *Claims) { c.Issuer = "" }},
		{"missing issued at", jwt.SigningMethodHS256, func(c *Claims) { c.IssuedAt = nil }},
		{"invalid user id", jwt.SigningMethodHS256, func(c *Claims) { c.UserID = "not-a-uuid" }},
		{"invalid role", jwt.SigningMethodHS256, func(c *Claims) { c.Role = "superuser" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := *claims
			tc.modify(&copy)
			raw, err := jwt.NewWithClaims(tc.method, &copy).SignedString([]byte("test-signing-key"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := service.ValidateToken(raw); err == nil {
				t.Fatal("unsafe token accepted")
			}
		})
	}
}

func TestEmptySigningSecretFailsClosed(t *testing.T) {
	service := NewAuthService("", time.Hour)
	if _, err := service.GenerateToken(&models.User{ID: uuid.New(), Username: "test-user"}); err == nil {
		t.Fatal("empty secret must not generate tokens")
	}
	if _, err := service.ValidateToken("anything"); err == nil {
		t.Fatal("empty secret must not validate tokens")
	}
}
