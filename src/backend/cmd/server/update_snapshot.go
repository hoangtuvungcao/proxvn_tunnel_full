package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Only the stopped database and its SQLite sidecars are copied. The updater
// never walks DATA_DIR, which can itself contain the update state directory.
type updateDatabaseSnapshot struct {
	Path  string               `json:"path"`
	Dir   string               `json:"dir"`
	Files []updateSnapshotFile `json:"files"`
}

type updateSnapshotFile struct {
	Suffix  string      `json:"suffix"`
	Present bool        `json:"present"`
	Mode    os.FileMode `json:"mode"`
	UID     int         `json:"uid"`
	GID     int         `json:"gid"`
	SHA256  string      `json:"sha256,omitempty"`
}

func updateDatabasePath(dsn string) (string, error) {
	if strings.TrimSpace(dsn) == "" || dsn == ":memory:" || strings.HasPrefix(dsn, "file:") ||
		strings.ContainsAny(dsn, "?\x00") || strings.Contains(dsn, "://") {
		return "", fmt.Errorf("offline updates require a plain SQLite file path; unsupported DB_PATH %q", dsn)
	}
	abs, err := filepath.Abs(dsn)
	if err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", fmt.Errorf("resolve database parent: %w", err)
	}
	return filepath.Join(parent, filepath.Base(abs)), nil
}

func updateRegularFile(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path) // #nosec G703 -- callers use operator-configured database paths, private updater state, or generated staging paths; this check rejects links and special files.
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("refusing non-regular update file %s", path)
	}
	return info, nil
}

func updateFileHash(path string) (string, error) {
	f, _, err := openUpdateRegular(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func snapshotUpdateDatabase(dsn, stateDir string) (*updateDatabaseSnapshot, error) {
	path, err := updateDatabasePath(dsn)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(stateDir, "database-")
	if err != nil {
		return nil, err
	}
	snapshot := &updateDatabaseSnapshot{Path: path, Dir: dir}
	for index, suffix := range []string{"", "-wal", "-shm"} {
		entry := updateSnapshotFile{Suffix: suffix, UID: -1, GID: -1}
		info, err := updateRegularFile(path + suffix)
		if os.IsNotExist(err) {
			snapshot.Files = append(snapshot.Files, entry)
			continue
		}
		if err != nil {
			return nil, err
		}
		entry.Present = true
		entry.Mode = info.Mode().Perm()
		entry.UID, entry.GID = updateFileOwnership(info)
		copyPath := filepath.Join(dir, fmt.Sprintf("%d", index))
		if err := copyUpdateFile(path+suffix, copyPath, 0o600, -1, -1); err != nil {
			return nil, fmt.Errorf("snapshot database%s: %w", suffix, err)
		}
		entry.SHA256, err = updateFileHash(copyPath)
		if err != nil {
			return nil, err
		}
		snapshot.Files = append(snapshot.Files, entry)
	}
	if err := syncUpdateDirectory(dir); err != nil {
		return nil, err
	}
	return snapshot, nil
}

func copyUpdateFile(source, target string, mode os.FileMode, uid, gid int) error {
	src, _, err := openUpdateRegular(source)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // #nosec G304,G703 -- destination is a generated private snapshot or database sibling, freshly created with O_EXCL.
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(dst, src)
	if copyErr == nil {
		copyErr = setUpdateFileOwnership(target, uid, gid)
	}
	if copyErr == nil {
		copyErr = dst.Chmod(mode.Perm()) // #nosec G302 -- restore locally captured database permissions through the freshly created file descriptor.
	}
	if copyErr == nil {
		copyErr = dst.Sync()
	}
	if closeErr := dst.Close(); copyErr == nil {
		copyErr = closeErr
	}
	return copyErr
}

func validateUpdateDatabaseSnapshot(snapshot *updateDatabaseSnapshot) error {
	if snapshot == nil || !filepath.IsAbs(snapshot.Path) || !filepath.IsAbs(snapshot.Dir) || len(snapshot.Files) != 3 {
		return fmt.Errorf("invalid database update snapshot")
	}
	for index, suffix := range []string{"", "-wal", "-shm"} {
		entry := snapshot.Files[index]
		if entry.Suffix != suffix {
			return fmt.Errorf("invalid database sidecar in update snapshot")
		}
		if entry.Present {
			hash, err := updateFileHash(filepath.Join(snapshot.Dir, fmt.Sprintf("%d", index)))
			if err != nil {
				return err
			}
			if hash != entry.SHA256 {
				return fmt.Errorf("database update snapshot checksum mismatch")
			}
		}
		if _, err := updateRegularFile(snapshot.Path + suffix); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func restoreUpdateDatabase(snapshot *updateDatabaseSnapshot) error {
	// Validate every snapshot and destination before modifying any database file.
	if err := validateUpdateDatabaseSnapshot(snapshot); err != nil {
		return err
	}
	for index, entry := range snapshot.Files {
		target := snapshot.Path + entry.Suffix
		if !entry.Present {
			if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
				return err
			}
			continue
		}
		tmp, err := os.CreateTemp(filepath.Dir(target), ".proxvn-db-restore-")
		if err != nil {
			return err
		}
		tmpPath := tmp.Name()
		if err := tmp.Close(); err != nil {
			return err
		}
		// copyUpdateFile uses O_EXCL, so relinquish this reserved temporary file.
		if err := os.Remove(tmpPath); err != nil {
			return err
		}
		if err := copyUpdateFile(filepath.Join(snapshot.Dir, fmt.Sprintf("%d", index)), tmpPath, entry.Mode, entry.UID, entry.GID); err != nil {
			return err
		}
		if err := os.Rename(tmpPath, target); err != nil {
			return err
		}
	}
	return syncUpdateDirectory(filepath.Dir(snapshot.Path))
}
