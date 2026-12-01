package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"proxvn/backend/internal/models"
)

type AuthService struct {
	jwtSecret   string
	tokenExpiry time.Duration
}

type Claims struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	// CredentialVersion revokes existing sessions when the stored password changes.
	CredentialVersion string `json:"cv"`
	Purpose           string `json:"purpose,omitempty"`
	jwt.RegisteredClaims
}

func NewAuthService(jwtSecret string, tokenExpiry time.Duration) *AuthService {
	return &AuthService{
		jwtSecret:   jwtSecret,
		tokenExpiry: tokenExpiry,
	}
}

func (a *AuthService) HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func (a *AuthService) CheckPassword(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

func (a *AuthService) GenerateToken(user *models.User) (string, error) {
	if user == nil || user.ID == uuid.Nil || user.Username == "" || a.jwtSecret == "" || a.tokenExpiry <= 0 {
		return "", errors.New("invalid token configuration or user")
	}
	now := time.Now()
	claims := &Claims{
		UserID:            user.ID.String(),
		Username:          user.Username,
		Role:              user.Role,
		CredentialVersion: passwordVersion(user.Password),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(a.tokenExpiry)),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    "proxvn",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(a.jwtSecret))
}

func (a *AuthService) ValidateToken(tokenString string) (*Claims, error) {
	if a.jwtSecret == "" {
		return nil, errors.New("token validation is not configured")
	}
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("invalid signing method")
		}
		return []byte(a.jwtSecret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired(), jwt.WithIssuer("proxvn"), jwt.WithIssuedAt())

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		uid, err := uuid.Parse(claims.UserID)
		if err != nil || uid == uuid.Nil || claims.Username == "" || claims.IssuedAt == nil || claims.Purpose != "" ||
			(claims.Role != models.UserRoleUser && claims.Role != models.UserRoleAdmin) {
			return nil, errors.New("invalid token claims")
		}
		return claims, nil
	}

	return nil, errors.New("invalid token")
}

// MatchesUser ensures deleted accounts and password changes invalidate sessions.
// Authorization must use the role loaded from the database, rather than a stale
// role embedded in a previously issued token.
func (a *AuthService) MatchesUser(claims *Claims, user *models.User) bool {
	return claims != nil && user != nil && claims.UserID == user.ID.String() &&
		claims.Username == user.Username && claims.CredentialVersion != "" &&
		claims.CredentialVersion == passwordVersion(user.Password)
}

func passwordVersion(passwordHash string) string {
	hash := sha256.Sum256([]byte(passwordHash))
	return hex.EncodeToString(hash[:])
}

func (a *AuthService) GenerateAPIKey() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		// Never issue predictable credentials when secure randomness is unavailable.
		panic("auth: secure random source unavailable")
	}
	return "proxvn_" + hex.EncodeToString(b)
}
