package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- RFC 6238 TOTP specifies HMAC-SHA1 for authenticator compatibility.
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"proxvn/backend/internal/models"
	"rsc.io/qr"
)

const (
	totpPeriodSeconds = 30
	totpChallengeTTL  = 5 * time.Minute
	totpChallengeKind = "totp_challenge"
)

var base32NoPad = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateTOTPSecret returns a 160-bit random Base32 secret compatible with Authenticator apps.
func GenerateTOTPSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base32NoPad.EncodeToString(b), nil
}

// TOTPAuthURI constructs the otpauth:// provisioning URI.
func TOTPAuthURI(issuer, account, secret string) string {
	label := url.PathEscape(issuer + ":" + account)
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	return "otpauth://totp/" + label + "?" + q.Encode()
}

// RenderTOTPQRSVG encodes an otpauth URI into a self-contained SVG data URI.
func RenderTOTPQRSVG(uri string) (string, error) {
	code, err := qr.Encode(uri, qr.M)
	if err != nil {
		return "", err
	}
	size := code.Size
	const quiet = 2
	dim := size + quiet*2
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="180" height="180" shape-rendering="crispEdges"><rect width="%d" height="%d" fill="#ffffff"/>`, dim, dim, dim, dim)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if code.Black(x, y) {
				fmt.Fprintf(&b, `<rect x="%d" y="%d" width="1" height="1" fill="#141414"/>`, x+quiet, y+quiet)
			}
		}
	}
	b.WriteString(`</svg>`)
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(b.String())), nil
}

func totpCodeAtStep(key []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step)) // #nosec G115 -- Unix timestamp divided by 30 is non-negative.
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[offset]&0x7f)<<24 |
		uint32(sum[offset+1])<<16 |
		uint32(sum[offset+2])<<8 |
		uint32(sum[offset+3])) % 1_000_000
	return fmt.Sprintf("%06d", code)
}

// VerifyTOTPCode checks a 6-digit RFC 6238 code allowing +-1 time step skew.
func VerifyTOTPCode(secret, rawCode string, now time.Time) (int64, bool) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(rawCode), " ", "")
	if len(cleaned) != 6 {
		return 0, false
	}
	for i := 0; i < 6; i++ {
		if cleaned[i] < '0' || cleaned[i] > '9' {
			return 0, false
		}
	}
	key, err := base32NoPad.DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil || len(key) < 10 {
		return 0, false
	}
	currentStep := now.Unix() / totpPeriodSeconds
	for _, skew := range []int64{-1, 0, 1} {
		step := currentStep + skew
		if step < 0 {
			continue
		}
		want := totpCodeAtStep(key, step)
		if subtle.ConstantTimeCompare([]byte(cleaned), []byte(want)) == 1 {
			return step, true
		}
	}
	return 0, false
}

func (a *AuthService) totpAEAD() (cipher.AEAD, error) {
	if a.jwtSecret == "" {
		return nil, errors.New("missing encryption secret")
	}
	key := sha256.Sum256([]byte("proxvn-totp-v1:" + a.jwtSecret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// EncryptTOTPSecret seals a TOTP secret with AES-256-GCM before persisting in SQLite.
func (a *AuthService) EncryptTOTPSecret(plain string) (string, error) {
	gcm, err := a.totpAEAD()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return "v1:" + base64.RawStdEncoding.EncodeToString(sealed), nil
}

// DecryptTOTPSecret unseals a stored TOTP secret.
func (a *AuthService) DecryptTOTPSecret(stored string) (string, error) {
	if !strings.HasPrefix(stored, "v1:") {
		return "", errors.New("unsupported TOTP secret format")
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(stored, "v1:"))
	if err != nil {
		return "", err
	}
	gcm, err := a.totpAEAD()
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("invalid TOTP ciphertext")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// Generate2FAChallenge mints a short-lived token accepted ONLY by Verify2FALogin.
func (a *AuthService) Generate2FAChallenge(user *models.User) (string, error) {
	if user == nil || user.ID == uuid.Nil || user.Username == "" || a.jwtSecret == "" {
		return "", errors.New("invalid challenge user")
	}
	now := time.Now()
	claims := &Claims{
		UserID:            user.ID.String(),
		Username:          user.Username,
		Role:              user.Role,
		CredentialVersion: passwordVersion(user.Password),
		Purpose:           totpChallengeKind,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(totpChallengeTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    "proxvn",
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(a.jwtSecret))
}

// Validate2FAChallenge accepts only single-purpose 2FA login challenge tokens.
func (a *AuthService) Validate2FAChallenge(tokenString string) (*Claims, error) {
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
	if claims, ok := token.Claims.(*Claims); ok && token.Valid && claims.Purpose == totpChallengeKind {
		if uid, err := uuid.Parse(claims.UserID); err == nil && uid != uuid.Nil && claims.Username != "" {
			return claims, nil
		}
	}
	return nil, errors.New("invalid 2FA challenge")
}
