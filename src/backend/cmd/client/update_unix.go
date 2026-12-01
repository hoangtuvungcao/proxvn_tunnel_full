//go:build !windows

package main

import (
	"context"
	"syscall"
)

func runClientUpdateHelper(args []string) (bool, int) { return false, 0 }

func activateClientUpdateAtStartup(ctx context.Context, u *clientUpdater, args, env []string) (bool, error) {
	return false, activateClientUpdate(ctx, u, args, env, relaunchClientUpdate)
}

func applyClientUpdate(ctx context.Context, u *clientUpdater, _ []string) (bool, bool, error) {
	changed, err := u.manager.Activate(ctx, probeClientUpdate)
	return false, changed, err
}

// Replacing this process preserves the PID, working directory, credentials,
// inherited environment and stdio, including when launched by an MCP host.
func relaunchClientUpdate(target string, args, env []string) error {
	return syscall.Exec(target, append([]string{target}, args...), env) // #nosec G204,G702 -- target is the resolved current executable after verified update activation; argv is passed directly without a shell.
}
