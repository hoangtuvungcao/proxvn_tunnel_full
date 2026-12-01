//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !solaris && !windows

package main

import (
	"fmt"
	"io"
	"runtime"
)

func acquireServerUpdateLock(string) (io.Closer, error) {
	return nil, fmt.Errorf("server update locking is not supported on %s", runtime.GOOS)
}
