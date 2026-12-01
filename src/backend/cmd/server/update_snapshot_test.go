package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestUpdateDatabaseSnapshotRestoresDatabaseAndSQLiteSidecars(t *testing.T) {
	dir := t.TempDir()
	databasePath := filepath.Join(dir, "proxvn.db")
	stateDir := filepath.Join(dir, "updates")
	if err := os.Mkdir(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	originals := map[string][]byte{"": []byte("database-v1"), "-wal": []byte("wal-v1"), "-shm": []byte("shm-v1")}
	for suffix, content := range originals {
		if err := os.WriteFile(databasePath+suffix, content, 0o640); err != nil {
			t.Fatal(err)
		}
	}
	snapshot, err := snapshotUpdateDatabase(databasePath, stateDir)
	if err != nil {
		t.Fatal(err)
	}
	for suffix := range originals {
		if err := os.WriteFile(databasePath+suffix, []byte("database-v2"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := restoreUpdateDatabase(snapshot); err != nil {
		t.Fatal(err)
	}
	for suffix, want := range originals {
		got, err := os.ReadFile(databasePath + suffix)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("restored %q = %q, want %q", suffix, got, want)
		}
		info, err := os.Stat(databasePath + suffix)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0o640 {
			t.Errorf("restored %q mode = %04o, want 0640", suffix, info.Mode().Perm())
		}
	}
}

func TestUpdateDatabaseSnapshotRemovesFilesCreatedByFailedUpdate(t *testing.T) {
	dir := t.TempDir()
	databasePath := filepath.Join(dir, "new.db")
	stateDir := filepath.Join(dir, "updates")
	if err := os.Mkdir(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	snapshot, err := snapshotUpdateDatabase(databasePath, stateDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.WriteFile(databasePath+suffix, []byte("created during update"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := restoreUpdateDatabase(snapshot); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if _, err := os.Lstat(databasePath + suffix); !os.IsNotExist(err) {
			t.Errorf("database sidecar %q remains after restoring an absent snapshot: %v", suffix, err)
		}
	}
}

func TestUpdateDatabaseSnapshotRejectsUnsafePathsAndSymlinks(t *testing.T) {
	stateDir := t.TempDir()
	for _, dsn := range []string{":memory:", "file:proxvn.db", "proxvn.db?mode=memory", "postgres://localhost/proxvn"} {
		if _, err := snapshotUpdateDatabase(dsn, stateDir); err == nil {
			t.Errorf("snapshotUpdateDatabase(%q) unexpectedly succeeded", dsn)
		}
	}
	outside := filepath.Join(t.TempDir(), "outside.db")
	if err := os.WriteFile(outside, []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "proxvn.db")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("cannot create symlink on this platform: %v", err)
	}
	if _, err := snapshotUpdateDatabase(link, stateDir); err == nil {
		t.Fatal("snapshotUpdateDatabase accepted a symlinked database")
	}
}
