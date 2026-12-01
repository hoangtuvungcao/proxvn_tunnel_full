package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"proxvn/backend/internal/models"
)

func TestTOTPGenerateVerifyEncryptAndChallengeIsolation(t *testing.T) {
	svc := NewAuthService("super-secret-jwt-key-for-tests-1234", time.Hour)
	secret, err := GenerateTOTPSecret()
	if err != nil || len(secret) < 16 {
		t.Fatalf("GenerateTOTPSecret: %q err=%v", secret, err)
	}
	sealed, err := svc.EncryptTOTPSecret(secret)
	if err != nil || strings.Contains(sealed, secret) {
		t.Fatalf("EncryptTOTPSecret leaked plaintext or failed: %q %v", sealed, err)
	}
	plain, err := svc.DecryptTOTPSecret(sealed)
	if err != nil || plain != secret {
		t.Fatalf("DecryptTOTPSecret mismatch: got %q want %q err=%v", plain, secret, err)
	}

	now := time.Unix(1_700_000_000, 0).UTC()
	key, err := base32NoPad.DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	code := totpCodeAtStep(key, now.Unix()/totpPeriodSeconds)
	if step, ok := VerifyTOTPCode(secret, code, now); !ok || step != now.Unix()/totpPeriodSeconds {
		t.Fatalf("VerifyTOTPCode failed for valid code %q: step=%d ok=%v", code, step, ok)
	}
	if _, ok := VerifyTOTPCode(secret, "000000", now.Add(10*time.Minute)); ok && code != "000000" {
		t.Fatal("VerifyTOTPCode accepted code outside window")
	}

	uri := TOTPAuthURI("ProxVN", "alice", secret)
	svg, err := RenderTOTPQRSVG(uri)
	if err != nil || !strings.HasPrefix(svg, "data:image/svg+xml;base64,") {
		t.Fatalf("RenderTOTPQRSVG: %q %v", svg, err)
	}

	user := &models.User{ID: uuid.New(), Username: "alice", Password: "hashed-password", Role: models.UserRoleAdmin, TOTPEnabled: true}
	challenge, err := svc.Generate2FAChallenge(user)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ValidateToken(challenge); err == nil {
		t.Fatal("ValidateToken must reject 2FA challenge token")
	}
	claims, err := svc.Validate2FAChallenge(challenge)
	if err != nil || !svc.MatchesUser(claims, user) {
		t.Fatalf("Validate2FAChallenge failed: %+v %v", claims, err)
	}
}
