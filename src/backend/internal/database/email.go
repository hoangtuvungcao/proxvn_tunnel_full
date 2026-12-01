package database

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"proxvn/backend/internal/models"
)

// Email token purposes.
const (
	TokenVerify      = "verify"
	TokenReset       = "reset"
	TokenChangeEmail = "change_email"
)

// CreatePendingEmailChange stages an address without disabling the current
// mailbox. The pending value and confirmation token are committed together.
func (d *Database) CreatePendingEmailChange(userID, email string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		return "", errors.New("email token lifetime must be positive")
	}
	email = normalizeEmail(email)
	if email == "" {
		return "", errors.New("email is required")
	}
	uid := NormID(userID)
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	raw := hex.EncodeToString(buf)
	tx, err := d.db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var current string
	if err := tx.QueryRow(`SELECT email FROM users WHERE id = ?`, uid).Scan(&current); errors.Is(err, sql.ErrNoRows) {
		return "", ErrUserNotFound
	} else if err != nil {
		return "", err
	}
	if normalizeEmail(current) == email {
		return "", errors.New("email is already current")
	}
	var inUse int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM users WHERE lower(trim(email)) = ? AND id <> ?`, email, uid).Scan(&inUse); err != nil {
		return "", err
	}
	if inUse > 0 {
		return "", errors.New("email already in use")
	}
	var recent int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM email_tokens WHERE user_id = ? AND purpose = ? AND created_at > datetime('now', '-60 seconds')`, uid, TokenChangeEmail).Scan(&recent); err != nil {
		return "", err
	}
	if recent != 0 {
		return "", ErrEmailTokenRateLimited
	}
	if _, err := tx.Exec(`UPDATE users SET pending_email = ? WHERE id = ?`, email, uid); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`DELETE FROM email_tokens WHERE expires_at < CURRENT_TIMESTAMP OR (user_id = ? AND purpose = ?)`, uid, TokenChangeEmail); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`INSERT INTO email_tokens (token_hash, user_id, purpose, data, expires_at) VALUES (?, ?, ?, ?, ?)`,
		hashToken(raw), uid, TokenChangeEmail, email, time.Now().UTC().Add(ttl).Format("2006-01-02 15:04:05")); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return raw, nil
}

// CancelPendingEmailChange clears the staged address and revokes its links.
func (d *Database) CancelPendingEmailChange(userID string) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	uid := NormID(userID)
	result, err := tx.Exec(`UPDATE users SET pending_email = '' WHERE id = ?`, uid)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return ErrUserNotFound
	}
	if _, err := tx.Exec(`DELETE FROM email_tokens WHERE user_id = ? AND purpose = ?`, uid, TokenChangeEmail); err != nil {
		return err
	}
	return tx.Commit()
}

// ErrTokenInvalid is returned for unknown, used or expired email tokens.
var ErrTokenInvalid = errors.New("link is invalid or has expired")

// ErrEmailTokenRateLimited means a fresh link for the same account and
// purpose was issued too recently. Keeping the previous token valid prevents
// a rejected resend from invalidating the only link the user received.
var ErrEmailTokenRateLimited = errors.New("email token request rate limited")

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validRawToken(raw string) bool {
	if len(raw) != 64 {
		return false
	}
	_, err := hex.DecodeString(raw)
	return err == nil
}

func hashToken(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

// CreateEmailToken stores a single-use token (only its SHA-256 is kept) and
// returns the raw value to put in the link. Older tokens of the same
// purpose for that user are revoked, so only the newest link works.
func (d *Database) CreateEmailToken(userID, purpose, data string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		return "", errors.New("email token lifetime must be positive")
	}
	switch purpose {
	case TokenVerify, TokenChangeEmail, TokenReset:
		data = normalizeEmail(data)
		if data == "" {
			return "", errors.New("email token must be bound to an address")
		}
	default:
		return "", errors.New("invalid email token purpose")
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	raw := hex.EncodeToString(buf)
	uid := NormID(userID)
	tx, err := d.db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var recent int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM email_tokens WHERE user_id = ? AND purpose = ? AND created_at > datetime('now', '-60 seconds')`, uid, purpose).Scan(&recent); err != nil {
		return "", err
	}
	if recent != 0 {
		return "", ErrEmailTokenRateLimited
	}
	if _, err := tx.Exec(`DELETE FROM email_tokens WHERE expires_at < CURRENT_TIMESTAMP OR (user_id = ? AND purpose = ?)`, uid, purpose); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`INSERT INTO email_tokens (token_hash, user_id, purpose, data, expires_at) VALUES (?, ?, ?, ?, ?)`,
		hashToken(raw), uid, purpose, data, time.Now().UTC().Add(ttl).Format("2006-01-02 15:04:05")); err != nil {
		return "", err
	}
	return raw, tx.Commit()
}

// ConsumeEmailToken validates and deletes a token, returning its user and data.
func (d *Database) ConsumeEmailToken(raw, purpose string) (userID, data string, err error) {
	raw = strings.TrimSpace(raw)
	if !validRawToken(raw) {
		return "", "", ErrTokenInvalid
	}
	err = d.db.QueryRow(`DELETE FROM email_tokens WHERE token_hash = ? AND purpose = ? AND expires_at > CURRENT_TIMESTAMP RETURNING user_id, data`,
		hashToken(raw), purpose).Scan(&userID, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrTokenInvalid
	}
	return userID, data, err
}

// ApplyEmailVerificationToken consumes a verification/email-change link and
// applies its effect atomically. Verification links are bound to the address
// that existed when the link was issued, including across concurrent changes.
func (d *Database) ApplyEmailVerificationToken(raw string) (kind string, err error) {
	raw = strings.TrimSpace(raw)
	if !validRawToken(raw) {
		return "", ErrTokenInvalid
	}
	tx, err := d.db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var userID, data string
	err = tx.QueryRow(`DELETE FROM email_tokens WHERE token_hash = ? AND purpose IN (?, ?) AND expires_at > CURRENT_TIMESTAMP RETURNING user_id, purpose, data`, hashToken(raw), TokenVerify, TokenChangeEmail).Scan(&userID, &kind, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrTokenInvalid
	}
	if err != nil {
		return "", err
	}
	email := normalizeEmail(data)
	if email == "" {
		// Legacy links without a snapshot cannot prove ownership of the
		// account's current address.
		return "", ErrTokenInvalid
	}
	var result sql.Result
	if kind == TokenVerify {
		result, err = tx.Exec(`UPDATE users SET email_verified = 1 WHERE id = ? AND lower(trim(email)) = ?`, userID, email)
	} else {
		result, err = tx.Exec(`UPDATE users SET email = ?, pending_email = '', email_verified = 1 WHERE id = ? AND lower(trim(pending_email)) = ?`, email, userID, email)
	}
	if err != nil {
		return "", err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return "", err
	}
	if n != 1 {
		return "", ErrTokenInvalid
	}
	// A newly confirmed email also invalidates links delivered to an old
	// address; no old reset or pending email-change link can take over later.
	deleteQuery := `DELETE FROM email_tokens WHERE user_id = ?`
	if kind == TokenVerify {
		// Verifying the current address must not invalidate an independently
		// pending address-change link.
		deleteQuery += ` AND purpose <> '` + TokenChangeEmail + `'`
	}
	if _, err := tx.Exec(deleteQuery, userID); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return kind, nil
}

// ApplyPasswordResetToken consumes the reset link, changes the password and
// revokes other outstanding account email links in one transaction.
func (d *Database) ApplyPasswordResetToken(raw, passwordHash string) (string, error) {
	raw = strings.TrimSpace(raw)
	if !validRawToken(raw) {
		return "", ErrTokenInvalid
	}
	if passwordHash == "" {
		return "", errors.New("password hash is required")
	}
	tx, err := d.db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var userID, data string
	err = tx.QueryRow(`DELETE FROM email_tokens WHERE token_hash = ? AND purpose = ? AND expires_at > CURRENT_TIMESTAMP RETURNING user_id, data`, hashToken(raw), TokenReset).Scan(&userID, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrTokenInvalid
	}
	if err != nil {
		return "", err
	}
	email := normalizeEmail(data)
	if email == "" {
		return "", ErrTokenInvalid
	}
	result, err := tx.Exec(`UPDATE users SET password = ?, email_verified = 1, pending_email = '' WHERE id = ? AND lower(trim(email)) = ?`, passwordHash, userID, email)
	if err != nil {
		return "", err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return "", err
	}
	if n != 1 {
		return "", ErrTokenInvalid
	}
	if _, err := tx.Exec(`DELETE FROM email_tokens WHERE user_id = ?`, userID); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return userID, nil
}

// DeleteEmailTokens revokes every token of a purpose for a user.
func (d *Database) DeleteEmailTokens(userID, purpose string) {
	_, _ = d.db.Exec(`DELETE FROM email_tokens WHERE user_id = ? AND purpose = ?`, NormID(userID), purpose)
}

const userCols = `id, username, email, password, role, api_key, created_at, updated_at, email_verified, lang, marketing_opt_in,
	display_name, pending_email, (avatar IS NOT NULL AND length(avatar) > 0), totp_secret, totp_enabled, last_totp_step`

func scanUser(row interface{ Scan(...any) error }) (*models.User, error) {
	u := &models.User{}
	var key, role sql.NullString
	err := row.Scan(&u.ID, &u.Username, &u.Email, &u.Password, &role, &key, &u.CreatedAt, &u.UpdatedAt, &u.EmailVerified, &u.Lang, &u.MarketingOptIn,
		&u.DisplayName, &u.PendingEmail, &u.AvatarAvailable, &u.TOTPSecret, &u.TOTPEnabled, &u.LastTOTPStep)
	if err != nil {
		return nil, err
	}
	u.APIKey = key.String
	u.Role = role.String
	if u.Role == "" {
		u.Role = models.UserRoleUser
	}
	return u, nil
}

// GetUserByID loads a user by ID.
func (d *Database) GetUserByID(id string) (*models.User, error) {
	return scanUser(d.db.QueryRow(`SELECT `+userCols+` FROM users WHERE id = ?`, NormID(id)))
}

// GetUserByEmail loads a user by email (case-insensitive).
func (d *Database) GetUserByEmail(email string) (*models.User, error) {
	return scanUser(d.db.QueryRow(`SELECT `+userCols+` FROM users WHERE lower(trim(email)) = ?`, normalizeEmail(email)))
}

// EmailInUse reports whether another account already uses this address.
func (d *Database) EmailInUse(email, exceptUserID string) bool {
	var n int
	if err := d.db.QueryRow(`SELECT COUNT(*) FROM users WHERE lower(trim(email)) = ? AND id <> ?`, normalizeEmail(email), NormID(exceptUserID)).Scan(&n); err != nil {
		// This convenience precheck must fail closed. The unique index is the
		// final authority during the subsequent insert or update.
		return true
	}
	return n > 0
}

// SetEmailVerified marks the user's current email as verified (or not).
func (d *Database) SetEmailVerified(userID string, v bool) error {
	_, err := d.db.Exec(`UPDATE users SET email_verified = ? WHERE id = ?`, v, NormID(userID))
	return err
}

// SetUserEmail changes the address and its verified state.
func (d *Database) SetUserEmail(userID, email string, verified bool) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	uid, email := NormID(userID), normalizeEmail(email)
	var previous string
	if err := tx.QueryRow(`SELECT email FROM users WHERE id = ?`, uid).Scan(&previous); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE users SET email = ?, email_verified = ?, pending_email = '' WHERE id = ?`, email, verified, uid); err != nil {
		return err
	}
	if normalizeEmail(previous) != email {
		if _, err := tx.Exec(`DELETE FROM email_tokens WHERE user_id = ?`, uid); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetUserPrefs updates the mail language and the news opt-in.
func (d *Database) SetUserPrefs(userID, lang string, optIn bool) error {
	if lang != "en" {
		lang = "vi"
	}
	_, err := d.db.Exec(`UPDATE users SET lang = ?, marketing_opt_in = ? WHERE id = ?`, lang, optIn, NormID(userID))
	return err
}

// SetMarketingOptIn toggles announcement mail (used by unsubscribe links).
func (d *Database) SetMarketingOptIn(userID string, optIn bool) error {
	res, err := d.db.Exec(`UPDATE users SET marketing_opt_in = ? WHERE id = ?`, optIn, NormID(userID))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("user not found")
	}
	return nil
}

// ListAnnouncementRecipients returns verified users who opted in to news.
func (d *Database) ListAnnouncementRecipients() ([]*models.User, error) {
	rows, err := d.db.Query(`SELECT ` + userCols + ` FROM users WHERE marketing_opt_in = 1 AND email_verified = 1 ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// RecordLoginIP remembers that userID signed in from ip. It reports whether
// the IP is new for this user and whether the user had any earlier IPs
// (the very first login never triggers a "new sign-in" alert).
func (d *Database) RecordLoginIP(userID, ip string) (isNew, hadOthers bool) {
	uid := NormID(userID)
	tx, err := d.db.Begin()
	if err != nil {
		return false, false
	}
	defer tx.Rollback()
	// Keep the table small: forget IPs unused for 180 days.
	if _, err := tx.Exec(`DELETE FROM login_ips WHERE user_id = ? AND last_seen < datetime('now', '-180 days')`, uid); err != nil {
		return false, false
	}
	var known, total int
	if err := tx.QueryRow(`SELECT COUNT(*), COALESCE(SUM(ip = ?), 0) FROM login_ips WHERE user_id = ?`, ip, uid).Scan(&total, &known); err != nil {
		return false, false
	}
	if _, err := tx.Exec(`INSERT INTO login_ips (user_id, ip) VALUES (?, ?) ON CONFLICT(user_id, ip) DO UPDATE SET last_seen = CURRENT_TIMESTAMP`, uid, ip); err != nil {
		return false, false
	}
	if err := tx.Commit(); err != nil {
		return false, false
	}
	return known == 0, total > 0
}
