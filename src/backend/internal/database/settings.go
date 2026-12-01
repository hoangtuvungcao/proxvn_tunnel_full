package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// SetSetting stores any JSON-serialisable value under key.
func (d *Database) SetSetting(key string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = d.db.Exec(`INSERT INTO settings (key, value, updated_at) VALUES (?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = CURRENT_TIMESTAMP`, key, string(b))
	return err
}

// GetSetting loads key into out. ok is false when the key does not exist.
func (d *Database) GetSetting(key string, out any) (bool, error) {
	var raw string
	err := d.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(raw), out)
}

// UpdateUserPassword sets a new bcrypt hash for a user.
func (d *Database) UpdateUserPassword(userID, hash string) error {
	res, err := d.db.Exec(`UPDATE users SET password = ? WHERE id = ?`, hash, NormID(userID))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("user not found")
	}
	return nil
}

// StartMaintenance runs a daily job: WAL truncate, PRAGMA optimize and an
// online backup (VACUUM INTO) with retention. Cheap and keeps disk bounded.
func (d *Database) StartMaintenance(backupDir string, every time.Duration, retentionDays int) {
	if every <= 0 {
		every = 24 * time.Hour
	}
	if retentionDays <= 0 {
		retentionDays = 7
	}
	run := func(ctx context.Context) {
		if _, err := d.db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE);"); err != nil {
			if ctx.Err() == nil {
				log.Printf("[database] checkpoint: %v", err)
			}
			return
		}
		_, _ = d.db.ExecContext(ctx, "DELETE FROM reservations WHERE expires_at < CURRENT_TIMESTAMP")
		_, _ = d.db.ExecContext(ctx, "DELETE FROM email_tokens WHERE expires_at < CURRENT_TIMESTAMP")
		_, _ = d.db.ExecContext(ctx, "DELETE FROM login_ips WHERE last_seen < datetime('now', '-180 days')")
		_, _ = d.db.ExecContext(ctx, "PRAGMA optimize;")
		if ctx.Err() != nil {
			return
		}
		if err := os.MkdirAll(backupDir, 0o750); err != nil {
			log.Printf("[database] backup dir: %v", err)
			return
		}
		name := filepath.Join(backupDir, "proxvn-"+time.Now().Format("20060102-150405")+".db")
		if _, err := d.db.ExecContext(ctx, "VACUUM INTO ?", name); err != nil {
			if ctx.Err() == nil {
				log.Printf("[database] backup failed: %v", err)
			}
			return
		}
		// Retention
		entries, _ := os.ReadDir(backupDir)
		var files []string
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "proxvn-") && strings.HasSuffix(e.Name(), ".db") {
				files = append(files, e.Name())
			}
		}
		sort.Strings(files)
		cutoff := time.Now().AddDate(0, 0, -retentionDays)
		for i, f := range files {
			info, err := os.Stat(filepath.Join(backupDir, f))
			if err != nil {
				continue
			}
			// always keep the newest 2 backups
			if i < len(files)-2 && info.ModTime().Before(cutoff) {
				_ = os.Remove(filepath.Join(backupDir, f))
			}
		}
		log.Printf("[database] maintenance done, backup %s", filepath.Base(name))
	}
	d.startBackground(func(ctx context.Context) {
		delay := time.NewTimer(2 * time.Minute)
		defer delay.Stop()
		select {
		case <-ctx.Done():
			return
		case <-delay.C:
		}
		run(ctx)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				run(ctx)
			}
		}
	})
}
