package database

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrSubdomainTaken is returned when a subdomain is already claimed.
var ErrSubdomainTaken = errors.New("subdomain already claimed")

// ErrSubdomainLimitReached is returned when another claim would exceed the
// account's configured limit.
var ErrSubdomainLimitReached = errors.New("subdomain claim limit reached")

// SubdomainClaim is a permanent subdomain owned by a registered user.
type SubdomainClaim struct {
	Subdomain string    `json:"subdomain"`
	UserID    string    `json:"user_id"`
	Username  string    `json:"username,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// GetSubdomainOwner returns the owning user ID ("" if unclaimed).
func (d *Database) GetSubdomainOwner(sub string) (string, error) {
	var owner string
	err := d.db.QueryRow(`SELECT user_id FROM subdomain_claims WHERE subdomain = ?`, strings.ToLower(sub)).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return owner, err
}

// ClaimSubdomain reserves sub for userID permanently.
func (d *Database) ClaimSubdomain(userID, sub string) error {
	return d.ClaimSubdomainWithLimit(userID, sub, 0)
}

// ClaimSubdomainWithLimit checks the limit and inserts in one write
// transaction. A non-positive limit allows an unlimited number of claims.
func (d *Database) ClaimSubdomainWithLimit(userID, sub string, limit int) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	uid := NormID(userID)
	if limit > 0 {
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM subdomain_claims WHERE user_id = ?`, uid).Scan(&count); err != nil {
			return err
		}
		if count >= limit {
			return ErrSubdomainLimitReached
		}
	}
	_, err = tx.Exec(`INSERT INTO subdomain_claims (subdomain, user_id) VALUES (?, ?)`, strings.ToLower(strings.TrimSpace(sub)), uid)
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return ErrSubdomainTaken
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// ReleaseSubdomain removes a claim; admins pass userID "" to remove any claim.
func (d *Database) ReleaseSubdomain(userID, sub string) error {
	var res sql.Result
	var err error
	if userID == "" {
		res, err = d.db.Exec(`DELETE FROM subdomain_claims WHERE subdomain = ?`, strings.ToLower(sub))
	} else {
		res, err = d.db.Exec(`DELETE FROM subdomain_claims WHERE subdomain = ? AND user_id = ?`, strings.ToLower(sub), NormID(userID))
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("not found")
	}
	return nil
}

// ListSubdomainClaims lists claims for a user, or all claims when userID is "".
func (d *Database) ListSubdomainClaims(userID string) ([]SubdomainClaim, error) {
	q := `SELECT c.subdomain, c.user_id, COALESCE(u.username, ''), c.created_at FROM subdomain_claims c LEFT JOIN users u ON u.id = c.user_id`
	var rows *sql.Rows
	var err error
	if userID == "" {
		rows, err = d.db.Query(q + ` ORDER BY c.created_at DESC`)
	} else {
		rows, err = d.db.Query(q+` WHERE c.user_id = ? ORDER BY c.created_at DESC`, NormID(userID))
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SubdomainClaim{}
	for rows.Next() {
		var c SubdomainClaim
		if err := rows.Scan(&c.Subdomain, &c.UserID, &c.Username, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// NewAPIKey returns a fresh random API key ("pvn_" + 32 hex chars).
func NewAPIKey() string { return "pvn_" + strings.ReplaceAll(uuid.New().String(), "-", "") }

// TouchSubdomainClaim records that the owner just used a reserved name.
func (d *Database) TouchSubdomainClaim(sub string) {
	_, _ = d.db.Exec(`UPDATE subdomain_claims SET last_used_at = CURRENT_TIMESTAMP WHERE subdomain = ?`, strings.ToLower(sub))
}

// ExpireIdleSubdomainClaims releases reserved names that have not been used
// for the given number of days, so abandoned names return to the pool.
func (d *Database) ExpireIdleSubdomainClaims(days int) (int64, error) {
	if days <= 0 {
		return 0, nil
	}
	res, err := d.db.Exec(`DELETE FROM subdomain_claims WHERE COALESCE(last_used_at, created_at) < datetime('now', ?)`, "-"+strconv.Itoa(days)+" days")
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// SetUserDisplayName stores a user-selected display label. Validation of
// Unicode length/control characters belongs at the API boundary; this method
// still rejects an impossible oversized database value.
func (d *Database) SetUserDisplayName(userID, name string) error {
	if len(name) > 256 {
		return errors.New("display name is too long")
	}
	res, err := d.db.Exec(`UPDATE users SET display_name = ? WHERE id = ?`, name, NormID(userID))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrUserNotFound
	}
	return nil
}

const MaxAvatarBytes = 2 << 20

// SetUserAvatar stores an already-decoded, metadata-stripped normalized image.
func (d *Database) SetUserAvatar(userID string, image []byte) error {
	if len(image) == 0 || len(image) > MaxAvatarBytes {
		return errors.New("avatar size is invalid")
	}
	res, err := d.db.Exec(`UPDATE users SET avatar = ? WHERE id = ?`, image, NormID(userID))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrUserNotFound
	}
	return nil
}

// GetUserAvatar returns only the current user's normalized avatar bytes.
func (d *Database) GetUserAvatar(userID string) ([]byte, error) {
	var image []byte
	err := d.db.QueryRow(`SELECT avatar FROM users WHERE id = ? AND avatar IS NOT NULL`, NormID(userID)).Scan(&image)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	return image, err
}

func (d *Database) DeleteUserAvatar(userID string) error {
	res, err := d.db.Exec(`UPDATE users SET avatar = NULL WHERE id = ?`, NormID(userID))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrUserNotFound
	}
	return nil
}

// RegenerateAPIKey issues a new API key for the user and returns it.
func (d *Database) RegenerateAPIKey(userID string) (string, error) {
	key := NewAPIKey()
	res, err := d.db.Exec(`UPDATE users SET api_key = ? WHERE id = ?`, key, NormID(userID))
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", errors.New("user not found")
	}
	return key, nil
}

// SetUserRole changes a user's role.
func (d *Database) SetUserRole(userID, role string) error {
	if role != "admin" && role != "user" {
		return ErrInvalidUserRole
	}
	result, err := d.db.Exec(`UPDATE users SET role = ? WHERE id = ? AND
		(COALESCE(role, 'user') <> 'admin' OR ? = 'admin' OR (SELECT COUNT(*) FROM users WHERE role = 'admin') > 1)`, role, NormID(userID), role)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return d.adminMutationDenied(userID)
	}
	return nil
}
