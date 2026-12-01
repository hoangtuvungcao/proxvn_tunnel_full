//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package main

import (
	"os"
	"syscall"
)

func updateFileOwnership(info os.FileInfo) (uid, gid int) {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return int(stat.Uid), int(stat.Gid)
	}
	return -1, -1
}

func setUpdateFileOwnership(path string, uid, gid int) error {
	if uid < 0 && gid < 0 {
		return nil
	}
	info, err := os.Stat(path) // #nosec G703 -- callers supply only freshly created snapshot copies or the operator-configured update target, never request or archive paths.
	if err != nil {
		return err
	}
	currentUID, currentGID := updateFileOwnership(info)
	if (uid < 0 || uid == currentUID) && (gid < 0 || gid == currentGID) {
		return nil
	}
	return os.Chown(path, uid, gid) // #nosec G703 -- restore locally captured ownership on the same validated update file; uid and gid do not come from the release archive.
}
