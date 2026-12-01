//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris || windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

func TestServerUpdateLockExcludesOtherHandlesAndReleases(t *testing.T) {
	dataDir := t.TempDir()
	lockPath := filepath.Join(dataDir, ".server.lock")
	const contents = "existing lock file contents must survive"
	if err := os.WriteFile(lockPath, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	first, err := acquireServerUpdateLock(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { first.Close() })
	if second, err := acquireServerUpdateLock(dataDir); err == nil {
		second.Close()
		t.Fatal("a second open handle acquired a held server lock")
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := acquireServerUpdateLock(dataDir)
	if err != nil {
		t.Fatalf("acquire after releasing lock: %v", err)
	}
	if err := next.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != contents {
		t.Fatalf("lock file was modified: got %q", got)
	}
}

func TestServerUpdateLockCreatesPrivateDirectoryAndFile(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "new-data")
	lock, err := acquireServerUpdateLock(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	for path, mode := range map[string]os.FileMode{
		dataDir: 0700, filepath.Join(dataDir, ".server.lock"): 0600,
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != mode {
			t.Errorf("%s permissions = %o, want %o", path, info.Mode().Perm(), mode)
		}
	}
}

func TestServerUpdateLockRejectsSymlink(t *testing.T) {
	dataDir := t.TempDir()
	target := filepath.Join(t.TempDir(), "target")
	const contents = "do not modify the symlink target"
	if err := os.WriteFile(target, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dataDir, ".server.lock")); err != nil {
		if runtime.GOOS == "windows" && (os.IsPermission(err) || errors.Is(err, syscall.Errno(1314))) {
			t.Skipf("creating symlinks requires Windows developer mode or privilege: %v", err)
		}
		t.Fatal(err)
	}
	if lock, err := acquireServerUpdateLock(dataDir); err == nil {
		lock.Close()
		t.Fatal("server update lock followed a symlink")
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != contents {
		t.Fatalf("symlink target was modified: got %q", got)
	}
}

func TestServerUpdateLockRejectsDirectory(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dataDir, ".server.lock"), 0700); err != nil {
		t.Fatal(err)
	}
	if lock, err := acquireServerUpdateLock(dataDir); err == nil {
		lock.Close()
		t.Fatal("server update lock accepted a directory")
	}
}
