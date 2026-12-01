//go:build !aix && !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !solaris && !windows

package main

import "os"

func updateFileOwnership(os.FileInfo) (uid, gid int) {
	return -1, -1
}

func setUpdateFileOwnership(string, int, int) error {
	return nil
}
