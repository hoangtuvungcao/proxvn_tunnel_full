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
	_, err := d.db.Exec(`INSERT INTO subdomain_claims (subdomain, user_id) VALUES (?, ?)`, strings.ToLower(sub), NormID(userID))
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return ErrSubdomainTaken
	}
	return err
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
	_, err := d.db.Exec(`UPDATE users SET role = ? WHERE id = ?`, role, NormID(userID))
	return err
}
