//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// openUpdateRegular opens and validates the source through one descriptor. In
// particular, Lstat followed by os.Open would allow a writable service account
// to swap a database for a symlink between the check and privileged read.
func openUpdateRegular(path string) (*os.File, os.FileInfo, error) {
	// O_NONBLOCK prevents a malicious FIFO at a configured path from stalling
	// the privileged updater before fstat can reject the non-regular file.
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	file := os.NewFile(uintptr(fd), filepath.Clean(path))
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		file.Close()
		return nil, nil, fmt.Errorf("refusing non-regular update file %s", path)
	}
	return file, info, nil
}
