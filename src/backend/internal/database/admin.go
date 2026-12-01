package database

import (
	"database/sql"
	"errors"
	"strings"
)

var (
	ErrUserNotFound      = errors.New("user not found")
	ErrLastAdministrator = errors.New("cannot remove the last administrator")
	ErrInvalidUserRole   = errors.New("role must be admin or user")
	ErrTunnelNotFound    = errors.New("tunnel not found")
)

// NormID converts a UUID in any form (dashed or not) to the 32-char hex form
// stored in the users table.
func NormID(id string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(id), "-", ""))
}

// DeleteUser xóa user (admin only)
func (d *Database) DeleteUser(userID string) error {
	// Check and mutate in one SQLite write statement. Separate count/delete
	// operations would allow concurrent requests to remove every administrator.
	query := `DELETE FROM users WHERE id = ? AND
		(COALESCE(role, 'user') <> 'admin' OR (SELECT COUNT(*) FROM users WHERE role = 'admin') > 1)`
	result, err := d.db.Exec(query, NormID(userID))
	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rows == 0 {
		return d.adminMutationDenied(userID)
	}

	return nil
}

func (d *Database) adminMutationDenied(userID string) error {
	var role sql.NullString
	err := d.db.QueryRow(`SELECT role FROM users WHERE id = ?`, NormID(userID)).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrUserNotFound
	}
	if err != nil {
		return err
	}
	return ErrLastAdministrator
}

// DeleteTunnelByAdmin xóa tunnel bất kỳ (admin only)
func (d *Database) DeleteTunnelByAdmin(tunnelID string) error {
	query := `DELETE FROM tunnels WHERE id = ?`
	result, err := d.db.Exec(query, NormID(tunnelID))
	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rows == 0 {
		return ErrTunnelNotFound
	}

	return nil
}
