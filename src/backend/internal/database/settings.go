package database

import (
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
	run := func() {
		if _, err := d.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);"); err != nil {
			log.Printf("[database] checkpoint: %v", err)
		}
		_, _ = d.db.Exec("PRAGMA optimize;")
		_, _ = d.db.Exec("DELETE FROM reservations WHERE expires_at < CURRENT_TIMESTAMP")
		if err := os.MkdirAll(backupDir, 0o750); err != nil {
			log.Printf("[database] backup dir: %v", err)
			return
		}
		name := filepath.Join(backupDir, "proxvn-"+time.Now().Format("20060102-150405")+".db")
		if _, err := d.db.Exec("VACUUM INTO ?", name); err != nil {
			log.Printf("[database] backup failed: %v", err)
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
	go func() {
		time.Sleep(2 * time.Minute)
		run()
		t := time.NewTicker(every)
		defer t.Stop()
		for range t.C {
			run()
		}
	}()
}
