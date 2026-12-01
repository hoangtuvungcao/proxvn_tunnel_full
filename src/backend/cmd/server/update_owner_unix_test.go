//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpdateFileOwnershipPreservesOwner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.db")
	if err := os.WriteFile(path, []byte("snapshot"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	uid, gid := updateFileOwnership(info)
	if uid != os.Getuid() || gid < 0 {
		t.Fatalf("file ownership = (%d, %d), expected current user %d and a valid group", uid, gid, os.Getuid())
	}
	if err := setUpdateFileOwnership(path, uid, gid); err != nil {
		t.Fatalf("preserve existing ownership: %v", err)
	}
	if err := setUpdateFileOwnership(path, -1, -1); err != nil {
		t.Fatalf("ignore unsupported ownership: %v", err)
	}
}

func TestUpdateFileOwnershipRestoresServiceOwner(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("changing file owner requires root")
	}
	path := filepath.Join(t.TempDir(), "database.db")
	if err := os.WriteFile(path, []byte("restored snapshot"), 0600); err != nil {
		t.Fatal(err)
	}
	// An updater running as root must restore a database to the service user's
	// identity, rather than leave it owned by the account running the updater.
	if err := setUpdateFileOwnership(path, 65534, 65534); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	uid, gid := updateFileOwnership(info)
	if uid != 65534 || gid != 65534 {
		t.Fatalf("restored ownership = (%d, %d), want (65534, 65534)", uid, gid)
	}
}

func TestServerUpdateLockInheritsServiceDirectoryOwner(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("changing file owner requires root")
	}
	for _, preexisting := range []bool{false, true} {
		name := "new lock"
		if preexisting {
			name = "existing root-owned lock"
		}
		t.Run(name, func(t *testing.T) {
			dataDir := filepath.Join(t.TempDir(), "service-data")
			if err := os.Mkdir(dataDir, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Chown(dataDir, 65534, 65534); err != nil {
				t.Fatal(err)
			}
			lockPath := filepath.Join(dataDir, ".server.lock")
			if preexisting {
				if err := os.WriteFile(lockPath, nil, 0644); err != nil {
					t.Fatal(err)
				}
			}
			lock, err := acquireServerUpdateLock(dataDir)
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Close()
			info, err := os.Stat(lockPath)
			if err != nil {
				t.Fatal(err)
			}
			uid, gid := updateFileOwnership(info)
			if uid != 65534 || gid != 65534 {
				t.Errorf("lock ownership = (%d, %d), want service account (65534, 65534)", uid, gid)
			}
			if info.Mode().Perm() != 0600 {
				t.Errorf("lock permissions = %o, want 600", info.Mode().Perm())
			}
		})
	}
}
