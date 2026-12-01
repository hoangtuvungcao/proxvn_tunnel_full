package update

import (
	"errors"
	"fmt"
	"os"
	"runtime"
)

// OS locks are released after a crash; the persistent lock file is never
// unlinked, which prevents two processes locking different inodes by mistake.
func lockRoot(root *os.Root, name string) (func(), error) {
	if err := rejectRootSpecial(root, name); err != nil {
		return nil, err
	}
	file, err := root.OpenFile(name, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	before, err := root.Lstat(name)
	if err != nil {
		closeQuietly(file)
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil || !before.Mode().IsRegular() || !os.SameFile(before, opened) {
		closeQuietly(file)
		return nil, errors.New("update lock changed while opening")
	}
	if err = lockFile(file); err != nil {
		closeQuietly(file)
		return nil, err
	}
	return func() { unlockFile(file); closeQuietly(file) }, nil
}

func (m *Manager) lockState() (*os.Root, func(), error) {
	if err := rejectSpecialPath(m.opts.StateDir, true); err != nil {
		return nil, nil, err
	}
	if err := os.MkdirAll(m.opts.StateDir, 0700); err != nil {
		return nil, nil, err
	}
	info, err := os.Lstat(m.opts.StateDir)
	if err != nil {
		return nil, nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return nil, nil, fmt.Errorf("update state directory must be private (0700): %s", m.opts.StateDir)
	}
	root, err := os.OpenRoot(m.opts.StateDir)
	if err != nil {
		return nil, nil, err
	}
	unlock, err := lockRoot(root, ".update.lock")
	if err != nil {
		closeQuietly(root)
		return nil, nil, err
	}
	return root, func() { unlock(); closeQuietly(root) }, nil
}
