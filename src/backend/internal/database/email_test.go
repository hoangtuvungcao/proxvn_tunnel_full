package database

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func testEmailToken(t *testing.T, d *Database, userID, purpose, data string) string {
	t.Helper()
	raw, err := d.CreateEmailToken(userID, purpose, data, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestVerificationTokenIsBoundAndSingleUse(t *testing.T) {
	d := testDatabase(t)
	u := testUser(t, d, "verify")
	raw := testEmailToken(t, d, u.ID.String(), TokenVerify, " VERIFY@EXAMPLE.TEST ")
	if kind, err := d.ApplyEmailVerificationToken(raw); err != nil || kind != TokenVerify {
		t.Fatalf("verify: kind=%q, err=%v", kind, err)
	}
	if got, err := d.GetUserByID(u.ID.String()); err != nil || !got.EmailVerified {
		t.Fatalf("verification was not applied: %+v, %v", got, err)
	}
	if _, err := d.ApplyEmailVerificationToken(raw); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("replayed token was accepted: %v", err)
	}
	stale := testEmailToken(t, d, u.ID.String(), TokenVerify, u.Email)
	// Simulate a concurrent/legacy update that did not use SetUserEmail.
	if _, err := d.db.Exec(`UPDATE users SET email = 'changed@example.test', email_verified = 0 WHERE id = ?`, NormID(u.ID.String())); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ApplyEmailVerificationToken(stale); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("old address verified a new address: %v", err)
	}
	if got, err := d.GetUserByID(u.ID.String()); err != nil || got.EmailVerified {
		t.Fatalf("new address unexpectedly verified: %+v, %v", got, err)
	}
}

func TestEmailTokenCooldownPreservesCurrentLink(t *testing.T) {
	d := testDatabase(t)
	u := testUser(t, d, "cooldown")
	first, err := d.CreateEmailToken(u.ID.String(), TokenReset, u.Email, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateEmailToken(u.ID.String(), TokenReset, u.Email, time.Hour); !errors.Is(err, ErrEmailTokenRateLimited) {
		t.Fatalf("rapid token request was not limited: %v", err)
	}
	var kept int
	if err := d.db.QueryRow(`SELECT COUNT(*) FROM email_tokens WHERE token_hash = ?`, hashToken(first)).Scan(&kept); err != nil || kept != 1 {
		t.Fatalf("rate-limited request invalidated current link: kept=%d, err=%v", kept, err)
	}
	if _, err := d.db.Exec(`UPDATE email_tokens SET created_at = datetime('now', '-61 seconds') WHERE token_hash = ?`, hashToken(first)); err != nil {
		t.Fatal(err)
	}
	second, err := d.CreateEmailToken(u.ID.String(), TokenReset, u.Email, time.Hour)
	if err != nil {
		t.Fatalf("request after cooldown: %v", err)
	}
	if first == second {
		t.Fatal("new token unexpectedly reused the old token")
	}
	if _, err := d.ApplyPasswordResetToken(first, "old-hash"); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("superseded link remained usable: %v", err)
	}
}

func TestLegacyVerificationTokensFailClosed(t *testing.T) {
	d := testDatabase(t)
	u := testUser(t, d, "legacy")
	raw := strings.Repeat("a", 64)
	if _, err := d.db.Exec(`INSERT INTO email_tokens (token_hash, user_id, purpose, data, expires_at) VALUES (?, ?, ?, '', datetime('now', '+1 hour'))`, hashToken(raw), NormID(u.ID.String()), TokenVerify); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ApplyEmailVerificationToken(raw); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("unbound legacy token accepted: %v", err)
	}
	if _, err := d.CreateEmailToken(u.ID.String(), TokenVerify, "", time.Hour); err == nil {
		t.Fatal("created an unbound verification link")
	}
}

func TestChangeEmailConflictRollsBackToken(t *testing.T) {
	d := testDatabase(t)
	u, other := testUser(t, d, "owner"), testUser(t, d, "other")
	// A legacy token without the matching pending_email record cannot change
	// ownership of the account.
	raw := testEmailToken(t, d, u.ID.String(), TokenChangeEmail, other.Email)
	if _, err := d.ApplyEmailVerificationToken(raw); err == nil {
		t.Fatal("changed email to another account's address")
	}
	if got, err := d.GetUserByID(u.ID.String()); err != nil || got.Email != u.Email || got.EmailVerified {
		t.Fatalf("failed change mutated user: %+v, %v", got, err)
	}
	var remaining int
	if err := d.db.QueryRow(`SELECT COUNT(*) FROM email_tokens WHERE token_hash = ?`, hashToken(raw)).Scan(&remaining); err != nil || remaining != 1 {
		t.Fatalf("failed change consumed token: remaining=%d, err=%v", remaining, err)
	}
	// The pending-email flow enforces the same one-minute cooldown as regular
	// change-email tokens. Age the intentionally malformed legacy token so
	// this test can exercise a subsequent valid change request.
	if _, err := d.db.Exec(`UPDATE email_tokens SET created_at = datetime('now', '-61 seconds') WHERE token_hash = ?`, hashToken(raw)); err != nil {
		t.Fatal(err)
	}
	if err := d.SetUserEmail(other.ID.String(), "new-other@example.test", false); err != nil {
		t.Fatal(err)
	}
	reset := testEmailToken(t, d, u.ID.String(), TokenReset, u.Email)
	change, err := d.CreatePendingEmailChange(u.ID.String(), other.Email, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if kind, err := d.ApplyEmailVerificationToken(change); err != nil || kind != TokenChangeEmail {
		t.Fatalf("change email: kind=%q, err=%v", kind, err)
	}
	if got, err := d.GetUserByID(u.ID.String()); err != nil || got.Email != other.Email || !got.EmailVerified {
		t.Fatalf("change email not applied: %+v, %v", got, err)
	}
	if _, err := d.ApplyPasswordResetToken(reset, "new-hash"); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("old address reset link survived email change: %v", err)
	}
}

func TestPendingEmailChangeKeepsOldAddressUntilSingleUseConfirmation(t *testing.T) {
	d := testDatabase(t)
	u := testUser(t, d, "pending-email")
	if err := d.SetEmailVerified(u.ID.String(), true); err != nil {
		t.Fatal(err)
	}
	token, err := d.CreatePendingEmailChange(u.ID.String(), " NEW@EXAMPLE.TEST ", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.GetUserByID(u.ID.String())
	if err != nil || got.Email != u.Email || !got.EmailVerified || got.PendingEmail != "new@example.test" {
		t.Fatalf("pending change replaced old email too early: %+v err=%v", got, err)
	}
	if kind, err := d.ApplyEmailVerificationToken(token); err != nil || kind != TokenChangeEmail {
		t.Fatalf("confirm pending address: %q %v", kind, err)
	}
	got, err = d.GetUserByID(u.ID.String())
	if err != nil || got.Email != "new@example.test" || !got.EmailVerified || got.PendingEmail != "" {
		t.Fatalf("confirmed email was not committed: %+v err=%v", got, err)
	}
	if _, err := d.ApplyEmailVerificationToken(token); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("confirmed email token replayed: %v", err)
	}
}

func TestPendingEmailChangeCanBeCancelledAndCannotClaimUsedAddress(t *testing.T) {
	d := testDatabase(t)
	u, other := testUser(t, d, "pending-owner"), testUser(t, d, "pending-other")
	if _, err := d.CreatePendingEmailChange(u.ID.String(), other.Email, time.Hour); err == nil {
		t.Fatal("staged an address already owned by another account")
	}
	token, err := d.CreatePendingEmailChange(u.ID.String(), "next@example.test", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.CancelPendingEmailChange(u.ID.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ApplyEmailVerificationToken(token); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("cancelled email token remained usable: %v", err)
	}
	got, err := d.GetUserByID(u.ID.String())
	if err != nil || got.Email != u.Email || got.PendingEmail != "" {
		t.Fatalf("email cancellation changed current email: %+v err=%v", got, err)
	}
}

func TestPasswordResetIsAtomicAndSingleUse(t *testing.T) {
	d := testDatabase(t)
	u := testUser(t, d, "reset")
	raw := testEmailToken(t, d, u.ID.String(), TokenReset, u.Email)
	verify := testEmailToken(t, d, u.ID.String(), TokenVerify, u.Email)
	if _, err := d.db.Exec(`CREATE TRIGGER reject_password_update BEFORE UPDATE OF password ON users BEGIN SELECT RAISE(ABORT, 'test rejection'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ApplyPasswordResetToken(raw, "new-hash"); err == nil {
		t.Fatal("expected rejected password update")
	}
	if got, err := d.GetUserByID(u.ID.String()); err != nil || got.Password != "old-hash" {
		t.Fatalf("failed reset changed password: %+v, %v", got, err)
	}
	if _, err := d.db.Exec(`DROP TRIGGER reject_password_update`); err != nil {
		t.Fatal(err)
	}
	uid, err := d.ApplyPasswordResetToken(raw, "new-hash")
	if err != nil || uid != NormID(u.ID.String()) {
		t.Fatalf("reset after rollback: uid=%q, err=%v", uid, err)
	}
	if got, err := d.GetUserByID(u.ID.String()); err != nil || got.Password != "new-hash" || !got.EmailVerified {
		t.Fatalf("password reset not applied: %+v, %v", got, err)
	}
	if _, err := d.ApplyPasswordResetToken(raw, "other-hash"); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("replayed reset accepted: %v", err)
	}
	if _, err := d.ApplyEmailVerificationToken(verify); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("outstanding email link survived reset: %v", err)
	}
}

func TestSetUserEmailRevokesStaleLinks(t *testing.T) {
	d := testDatabase(t)
	u := testUser(t, d, "change")
	verify := testEmailToken(t, d, u.ID.String(), TokenVerify, u.Email)
	reset := testEmailToken(t, d, u.ID.String(), TokenReset, u.Email)
	change := testEmailToken(t, d, u.ID.String(), TokenChangeEmail, "pending@example.test")
	if err := d.SetUserEmail(u.ID.String(), " NEW@EXAMPLE.TEST ", false); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{verify, change} {
		if _, err := d.ApplyEmailVerificationToken(raw); !errors.Is(err, ErrTokenInvalid) {
			t.Fatalf("stale verification link survived email change: %v", err)
		}
	}
	if _, err := d.ApplyPasswordResetToken(reset, "new-hash"); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("stale reset link survived email change: %v", err)
	}
}

func TestExpiredAndMalformedEmailTokens(t *testing.T) {
	d := testDatabase(t)
	u := testUser(t, d, "expiry")
	raw := testEmailToken(t, d, u.ID.String(), TokenReset, u.Email)
	if _, err := d.db.Exec(`UPDATE email_tokens SET expires_at = datetime('now', '-1 second')`); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{raw, "", strings.Repeat("z", 64)} {
		if _, err := d.ApplyPasswordResetToken(token, "new-hash"); !errors.Is(err, ErrTokenInvalid) {
			t.Fatalf("invalid reset token accepted: %v", err)
		}
	}
}

func TestResetTokenMustMatchCurrentEmailSnapshot(t *testing.T) {
	d := testDatabase(t)
	u := testUser(t, d, "snapshot")
	// A request can read the old email before an overlapping email change
	// and only create its reset token after that change commits.
	if err := d.SetUserEmail(u.ID.String(), "changed@example.test", false); err != nil {
		t.Fatal(err)
	}
	raw := testEmailToken(t, d, u.ID.String(), TokenReset, u.Email)
	if _, err := d.ApplyPasswordResetToken(raw, "new-hash"); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("reset sent to an old address was accepted: %v", err)
	}
	if got, err := d.GetUserByID(u.ID.String()); err != nil || got.Password != "old-hash" || got.EmailVerified {
		t.Fatalf("stale reset changed the account: %+v, %v", got, err)
	}
	legacyRaw := strings.Repeat("b", 64)
	if _, err := d.db.Exec(`INSERT INTO email_tokens (token_hash, user_id, purpose, data, expires_at) VALUES (?, ?, ?, '', datetime('now', '+1 hour'))`, hashToken(legacyRaw), NormID(u.ID.String()), TokenReset); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ApplyPasswordResetToken(legacyRaw, "new-hash"); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("unbound legacy reset token was accepted: %v", err)
	}
}
