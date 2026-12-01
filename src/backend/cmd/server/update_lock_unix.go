//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// acquireServerUpdateLock serializes server startup and binary replacement. The
// file stays in place after Close: removing it could allow two processes to lock
// different inodes at the same path.
func acquireServerUpdateLock(dataDir string) (io.Closer, error) {
	if err := os.MkdirAll(dataDir, 0700); err != nil { // #nosec G703 -- dataDir is the local operator's configured data or updater directory, never a release-controlled path.
		return nil, fmt.Errorf("create server lock directory: %w", err)
	}
	lockPath := filepath.Join(dataDir, ".server.lock")
	fd, err := unix.Open(lockPath, unix.O_RDWR|unix.O_CREAT|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0600)
	if err != nil {
		return nil, fmt.Errorf("open server update lock: %w", err)
	}
	file := os.NewFile(uintptr(fd), lockPath)
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("stat server update lock: %w", err)
	}
	if !info.Mode().IsRegular() {
		file.Close()
		return nil, fmt.Errorf("server update lock must be a regular file")
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		file.Close()
		return nil, fmt.Errorf("server is running or another update holds the server lock: %w", err)
	}
	if os.Geteuid() == 0 {
		// A privileged pre-start updater must leave the lock usable by the
		// service account that owns DATA_DIR when the server subsequently starts.
		dirInfo, err := os.Stat(dataDir) // #nosec G703 -- inspect ownership of the same operator-configured directory whose lock was opened above with O_NOFOLLOW.
		if err != nil {
			file.Close()
			return nil, fmt.Errorf("stat server lock directory: %w", err)
		}
		uid, gid := updateFileOwnership(dirInfo)
		currentUID, currentGID := updateFileOwnership(info)
		if (uid >= 0 && uid != currentUID) || (gid >= 0 && gid != currentGID) {
			if err := file.Chown(uid, gid); err != nil {
				file.Close()
				return nil, fmt.Errorf("preserve server lock directory ownership: %w", err)
			}
		}
	}
	if err := file.Chmod(0600); err != nil {
		file.Close()
		return nil, fmt.Errorf("set server update lock permissions: %w", err)
	}
	return file, nil
}
