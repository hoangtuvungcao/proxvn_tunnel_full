package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"proxvn/backend/internal/tunnel"
	"proxvn/backend/internal/update"
)

const (
	defaultClientUpdateSource = "https://proxvn.io.vn/bin"
	clientUpdateInterval      = 6 * time.Hour
	clientUpdateReexecKey     = "PROXVN_UPDATE_REEXEC"
)

type clientUpdateManager interface {
	Check(context.Context) (*update.Release, error)
	Stage(context.Context) (*update.Release, error)
	Status() (*update.Pending, error)
	Activate(context.Context, func(context.Context, string, string) error) (bool, error)
	Rollback() error
}

type clientUpdater struct {
	manager  clientUpdateManager
	target   string
	stateDir string
	source   string
	// managedBy is "deb" or "rpm" when the system package manager owns the
	// executable; such a binary never replaces itself.
	managedBy string
}

// The .deb and .rpm packages install this marker next to /usr/bin/proxvn.
// dpkg/rpm track the packaged file, so self-replacement would make the
// package database lie; proxvn-package-update.timer upgrades it instead.
var (
	packageMarkerPath = "/usr/lib/proxvn/package-managed"
	packageBinaryDir  = "/usr/bin"
)

func packageManagedBy(target string) string {
	if runtime.GOOS != "linux" || filepath.Dir(target) != packageBinaryDir {
		return ""
	}
	data, err := os.ReadFile(packageMarkerPath)
	if err != nil {
		return ""
	}
	switch kind := strings.TrimSpace(string(data)); kind {
	case "deb", "rpm":
		return kind
	}
	return ""
}

func packageUpdateHint(kind string) string {
	if kind == "deb" {
		return T("ProxVN was installed with apt and updates automatically through proxvn-package-update.timer.\nUpdate now: sudo apt update && sudo apt install --only-upgrade proxvn",
			"ProxVN được cài bằng apt và tự cập nhật qua proxvn-package-update.timer.\nCập nhật ngay: sudo apt update && sudo apt install --only-upgrade proxvn")
	}
	return T("ProxVN was installed as an RPM package and updates automatically through proxvn-package-update.timer.\nUpdate now: sudo dnf upgrade --refresh proxvn (openSUSE: sudo zypper update proxvn)",
		"ProxVN được cài bằng gói RPM và tự cập nhật qua proxvn-package-update.timer.\nCập nhật ngay: sudo dnf upgrade --refresh proxvn (openSUSE: sudo zypper update proxvn)")
}

func newClientUpdater(source string) (*clientUpdater, error) {
	if source == "" {
		source = strings.TrimSpace(os.Getenv("PROXVN_UPDATE_SOURCE"))
	}
	if source == "" {
		source = defaultClientUpdateSource
	}
	target, err := os.Executable()
	if err != nil {
		return nil, err
	}
	// Keep an installation reached through a symlink associated with the real
	// executable, without replacing the symlink or creating a second state store.
	if resolved, err := filepath.EvalSymlinks(target); err == nil {
		target = resolved
	}
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	installationID := sha256.Sum256([]byte(target))
	stateDir := filepath.Join(homeDir, ".proxvn", "updates", "client", fmt.Sprintf("%x", installationID[:12]))
	major, _, _ := strings.Cut(tunnel.Version, ".")
	protocolMajor, _ := strconv.Atoi(major)
	m, err := update.New(update.Options{
		SourceURL: source, CurrentVersion: tunnel.Version, Component: "client",
		TargetPath: target, StateDir: stateDir, GOOS: runtime.GOOS, GOARCH: runtime.GOARCH,
		ProtocolMajor: protocolMajor,
	})
	if err != nil {
		return nil, err
	}
	return &clientUpdater{manager: m, target: target, stateDir: stateDir, source: source, managedBy: packageManagedBy(target)}, nil
}

func runClientUpdate(args []string) int {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return executeClientUpdate(ctx, args, os.Stdout, os.Stderr, newClientUpdater)
}

func executeClientUpdate(ctx context.Context, args []string, out, errOut io.Writer, factory func(string) (*clientUpdater, error)) int {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(errOut)
	check := fs.Bool("check", false, T("Check for an update without downloading it", "Kiểm tra bản mới, chưa tải về"))
	status := fs.Bool("status", false, T("Show the staged update without accessing the network", "Xem bản đã tải, không truy cập mạng"))
	rollback := fs.Bool("rollback", false, T("Restore the previous binary for future invocations", "Khôi phục bản trước cho lần chạy tiếp theo"))
	source := fs.String("source", "", T("Trusted HTTPS release source", "Nguồn phát hành HTTPS tin cậy"))
	fs.Usage = func() {
		fmt.Fprintln(errOut, "Usage: proxvn update [--check|--status|--rollback] [--source https://host/bin]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	selected := 0
	for _, enabled := range []bool{*check, *status, *rollback} {
		if enabled {
			selected++
		}
	}
	if selected > 1 || fs.NArg() != 0 {
		fs.Usage()
		return 2
	}
	u, err := factory(strings.TrimSpace(*source))
	if err != nil {
		fmt.Fprintf(errOut, "[update] %v\n", err)
		return 1
	}
	fail := func(err error) int {
		fmt.Fprintf(errOut, "[update] %v\n", err)
		return 1
	}
	if u.managedBy != "" && !*check {
		if *status {
			fmt.Fprintf(out, T("Current version: %s.\n", "Phiên bản hiện tại: %s.\n"), tunnel.Version)
		}
		if *rollback {
			fmt.Fprintln(errOut, T("Roll back with the package manager, for example: sudo apt install proxvn=<version> or sudo dnf downgrade proxvn",
				"Hạ phiên bản bằng trình quản lý gói, ví dụ: sudo apt install proxvn=<phiên-bản> hoặc sudo dnf downgrade proxvn"))
			return 1
		}
		fmt.Fprintln(out, packageUpdateHint(u.managedBy))
		return 0
	}
	switch {
	case *status:
		pending, err := u.manager.Status()
		if err != nil {
			return fail(err)
		}
		if pending == nil {
			fmt.Fprintf(out, T("Current version: %s. No update is staged.\n", "Phiên bản hiện tại: %s. Chưa có bản cập nhật đã tải.\n"), tunnel.Version)
		} else {
			fmt.Fprintf(out, T("Current version: %s. Verified update %s is staged for the next safe startup.\n", "Phiên bản hiện tại: %s. Bản %s đã xác minh, sẵn sàng cho lần khởi động tiếp theo.\n"), tunnel.Version, pending.Release.Version)
		}
		return 0
	case *rollback:
		if err := u.manager.Rollback(); err != nil {
			return fail(err)
		}
		fmt.Fprintln(out, T("Previous binary restored. New invocations use it; existing sessions continue.", "Đã khôi phục bản trước. Lần chạy tiếp theo sẽ dùng bản đó; các phiên đang chạy vẫn tiếp tục."))
		return 0
	case *check:
		release, err := u.manager.Check(ctx)
		if err != nil {
			return fail(err)
		}
		if release == nil {
			fmt.Fprintf(out, T("Version %s is current for this protocol.\n", "Phiên bản %s là mới nhất cho giao thức hiện tại.\n"), tunnel.Version)
		} else if u.managedBy != "" {
			fmt.Fprintf(out, T("Update available: %s → %s.\n", "Có bản cập nhật: %s → %s.\n"), tunnel.Version, release.Version)
			fmt.Fprintln(out, packageUpdateHint(u.managedBy))
		} else {
			fmt.Fprintf(out, T("Update available: %s → %s. Run proxvn update to install.\n", "Có bản cập nhật: %s → %s. Chạy proxvn update để cài đặt.\n"), tunnel.Version, release.Version)
		}
		return 0
	}
	release, err := u.manager.Stage(ctx)
	if err != nil {
		return fail(err)
	}
	if release == nil {
		fmt.Fprintf(out, T("Version %s is current for this protocol.\n", "Phiên bản %s là mới nhất cho giao thức hiện tại.\n"), tunnel.Version)
		return 0
	}
	handedOff, changed, err := applyClientUpdate(ctx, u, os.Args[1:])
	if err != nil {
		return fail(fmt.Errorf("update %s remains staged; current sessions continue: %w", release.Version, err))
	}
	if handedOff {
		fmt.Fprintln(out, T("Update handoff started; the current command will continue with the updated client.", "Đã khởi chạy tiến trình cập nhật; lệnh hiện tại sẽ tiếp tục bằng client mới."))
		return 0
	}
	if changed {
		fmt.Fprintf(out, T("Installed %s. New invocations use it; existing sessions continue.\n", "Đã cài %s. Lần chạy tiếp theo sẽ dùng bản mới; các phiên đang chạy vẫn tiếp tục.\n"), release.Version)
	}
	return 0
}

func clientAutoUpdateEnabled(args []string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("PROXVN_AUTO_UPDATE"))) {
	case "0", "false", "no", "off", "disabled":
		return false
	}
	if len(args) > 0 {
		switch strings.ToLower(args[0]) {
		case "version", "--version", "-v", "help", "login", "logout", "lang", "update":
			return false
		}
	}
	for _, arg := range args {
		if arg == "-h" || arg == "--help" || arg == "-help" {
			return false
		}
	}
	return true
}

// This is called before opening a tunnel, folder share or MCP stdio session.
// Only a previously staged payload can activate here; network work runs later
// in the background and never replaces or restarts a live client.
func startClientUpdates(args []string) func() {
	noop := func() {}
	if !clientAutoUpdateEnabled(args) {
		return noop
	}
	u, err := newClientUpdater("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "[update] %v\n", err)
		return noop
	}
	if u.managedBy != "" {
		return noop // the package's systemd timer upgrades /usr/bin/proxvn
	}
	ctx, cancelActivation := context.WithTimeout(context.Background(), 15*time.Second)
	var handedOff bool
	handedOff, err = activateClientUpdateAtStartup(ctx, u, args, os.Environ())
	cancelActivation()
	if handedOff {
		os.Exit(0)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[update] keeping current client: %v\n", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go stageClientUpdates(ctx, u, os.Stderr)
	return cancel
}

func activateClientUpdate(ctx context.Context, u *clientUpdater, args, env []string, relaunch func(string, []string, []string) error) error {
	if clientUpdateReexecGuarded(env) {
		return nil
	}
	pending, err := u.manager.Status()
	if err != nil || pending == nil {
		return err
	}
	changed, err := u.manager.Activate(ctx, probeClientUpdate)
	if err != nil || !changed {
		return err
	}
	if err := relaunch(u.target, args, clientUpdateEnvironment(env, pending.Release.Version)); err != nil {
		if rollbackErr := u.manager.Rollback(); rollbackErr != nil {
			return fmt.Errorf("cannot launch updated client (%v); rollback failed: %w", err, rollbackErr)
		}
		return fmt.Errorf("cannot launch updated client; previous binary restored: %w", err)
	}
	return nil
}

func clientUpdateReexecGuarded(env []string) bool {
	for _, entry := range env {
		key, value, _ := strings.Cut(entry, "=")
		if strings.EqualFold(key, clientUpdateReexecKey) && value == tunnel.Version {
			return true
		}
	}
	return false
}

func clientUpdateEnvironment(env []string, version string) []string {
	clean := make([]string, 0, len(env)+1)
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if !strings.EqualFold(key, clientUpdateReexecKey) {
			clean = append(clean, entry)
		}
	}
	return append(clean, clientUpdateReexecKey+"="+version)
}

func probeClientUpdate(ctx context.Context, candidatePath, expectedVersion string) error {
	probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(probeCtx, candidatePath, "version")
	cmd.WaitDelay = time.Second
	cmd.Env = append(clientUpdateEnvironment(os.Environ(), expectedVersion), "PROXVN_AUTO_UPDATE=false")
	var output limitedUpdateOutput
	cmd.Stdout = &output
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("candidate version probe failed: %w", err)
	}
	if strings.TrimSpace(string(output)) != "proxvn "+strings.TrimPrefix(expectedVersion, "v") {
		return fmt.Errorf("candidate reports an unexpected version (expected %s)", expectedVersion)
	}
	return nil
}

// A broken candidate cannot fill memory by writing an unbounded version string.
type limitedUpdateOutput []byte

func (b *limitedUpdateOutput) Write(p []byte) (int, error) {
	if len(*b)+len(p) > 4096 {
		return 0, errors.New("candidate version output exceeds 4096 bytes")
	}
	*b = append(*b, p...)
	return len(p), nil
}

func stageClientUpdates(ctx context.Context, u *clientUpdater, errOut io.Writer) {
	ticker := time.NewTicker(clientUpdateInterval)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		stageClientUpdateOnce(ctx, u, errOut)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func stageClientUpdateOnce(ctx context.Context, u *clientUpdater, errOut io.Writer) {
	// The stamp persists across short invocations; help/version never enter
	// this path. A failed check is also throttled so an unavailable release
	// server cannot create a request storm.
	stamp := filepath.Join(u.stateDir, "client-last-check")
	if info, err := os.Stat(stamp); err == nil && time.Since(info.ModTime()) < clientUpdateInterval {
		return
	}
	if err := os.MkdirAll(u.stateDir, 0o700); err != nil {
		return
	}
	if err := writePrivateJSON(stamp, time.Now().UTC()); err != nil {
		return
	}
	checkCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	release, err := u.manager.Stage(checkCtx)
	if err != nil && ctx.Err() == nil {
		fmt.Fprintf(errOut, "[update] background check: %v\n", err)
	} else if release != nil {
		fmt.Fprintf(errOut, T("[update] verified %s is ready; it will activate at the next startup. Current sessions continue.\n", "[update] đã xác minh %s; sẽ kích hoạt ở lần khởi động tiếp theo. Các phiên hiện tại vẫn tiếp tục.\n"), release.Version)
	}
}
