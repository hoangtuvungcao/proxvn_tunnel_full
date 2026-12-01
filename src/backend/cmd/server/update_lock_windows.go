//go:build windows

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// acquireServerUpdateLock holds the same byte range in both the server and the
// updater. The lock is released when the returned file is closed or the process
// exits; a stale lock file alone never prevents an update.
func acquireServerUpdateLock(dataDir string) (io.Closer, error) {
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, fmt.Errorf("create server lock directory: %w", err)
	}
	lockPath := filepath.Join(dataDir, ".server.lock")
	name, err := windows.UTF16PtrFromString(lockPath)
	if err != nil {
		return nil, fmt.Errorf("server update lock path: %w", err)
	}
	// Open the reparse point itself so a symlink cannot redirect the lock to a
	// different file. Excluding FILE_SHARE_DELETE keeps the locked file in place.
	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_ALWAYS,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, fmt.Errorf("open server update lock: %w", err)
	}
	file := os.NewFile(uintptr(handle), lockPath)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		file.Close()
		return nil, fmt.Errorf("stat server update lock: %w", err)
	}
	fileType, err := windows.GetFileType(handle)
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("get server update lock type: %w", err)
	}
	if fileType != windows.FILE_TYPE_DISK || info.FileAttributes&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT) != 0 {
		file.Close()
		return nil, fmt.Errorf("server update lock must be a regular file without reparse points")
	}
	var overlapped windows.Overlapped
	if err := windows.LockFileEx(handle, windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &overlapped); err != nil {
		file.Close()
		return nil, fmt.Errorf("server is running or another update holds the server lock: %w", err)
	}
	return file, nil
}
