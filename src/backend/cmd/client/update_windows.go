package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"proxvn/backend/internal/tunnel"
	"proxvn/backend/internal/update"
)

const clientUpdateHelperArg = "--proxvn-update-helper"

type clientUpdateHelperRequest struct {
	Schema          int      `json:"schema"`
	Source          string   `json:"source"`
	Target          string   `json:"target"`
	StateDir        string   `json:"state_dir"`
	CurrentVersion  string   `json:"current_version"`
	ExpectedVersion string   `json:"expected_version"`
	HelperPath      string   `json:"helper_path"`
	HelperSHA256    string   `json:"helper_sha256"`
	ParentHandle    uint64   `json:"parent_handle"`
	ParentPID       uint32   `json:"parent_pid"`
	Args            []string `json:"args"`
	CWD             string   `json:"cwd"`
}

func activateClientUpdateAtStartup(ctx context.Context, u *clientUpdater, args, env []string) (bool, error) {
	if clientUpdateReexecGuarded(env) {
		return false, nil
	}
	pending, err := u.manager.Status()
	if err != nil || pending == nil {
		return false, err
	}
	if same, err := clientUpdateTargetsSelf(u.target); err != nil || same {
		if err != nil {
			return false, err
		}
		return launchClientUpdateHelper(u, args, env, pending.Release.Version)
	}
	return false, activateClientUpdate(ctx, u, args, env, relaunchClientUpdate)
}

func applyClientUpdate(ctx context.Context, u *clientUpdater, args []string) (bool, bool, error) {
	if same, err := clientUpdateTargetsSelf(u.target); err != nil || same {
		if err != nil {
			return false, false, err
		}
		pending, err := u.manager.Status()
		if err != nil || pending == nil {
			return false, false, err
		}
		handedOff, err := launchClientUpdateHelper(u, args, os.Environ(), pending.Release.Version)
		return handedOff, false, err
	}
	changed, err := u.manager.Activate(ctx, probeClientUpdate)
	return false, changed, err
}

func clientUpdateTargetsSelf(target string) (bool, error) {
	executable, err := os.Executable()
	if err != nil {
		return false, err
	}
	self, err := os.Stat(executable)
	if err != nil {
		return false, err
	}
	installed, err := os.Stat(target)
	if err != nil {
		return false, err
	}
	return os.SameFile(self, installed), nil
}

func launchClientUpdateHelper(u *clientUpdater, args, env []string, expectedVersion string) (bool, error) {
	selfPath, err := os.Executable()
	if err != nil {
		return false, err
	}
	// Each attempt gets a private directory so a running helper is never
	// overwritten, reused or confused with a previous invocation.
	dir, err := os.MkdirTemp(u.stateDir, ".helper-")
	if err != nil {
		return false, err
	}
	started := false
	defer func() {
		if !started {
			_ = os.Remove(filepath.Join(dir, "request.json"))
			_ = os.Remove(filepath.Join(dir, "helper.exe"))
			_ = os.Remove(dir)
		}
	}()
	helperPath := filepath.Join(dir, "helper.exe")
	digest, err := copyClientUpdateHelper(selfPath, helperPath)
	if err != nil {
		return false, err
	}
	// Inherit an actual synchronize-only handle instead of reopening a PID
	// after exit, where PID reuse could make the helper wait on another app.
	parentHandle, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, true, uint32(os.Getpid()))
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(parentHandle)
	cwd, err := os.Getwd()
	if err != nil {
		return false, err
	}
	request := clientUpdateHelperRequest{
		Schema: 1, Source: u.source, Target: u.target, StateDir: u.stateDir,
		CurrentVersion: tunnel.Version, ExpectedVersion: expectedVersion,
		HelperPath: helperPath, HelperSHA256: digest, ParentHandle: uint64(parentHandle), ParentPID: uint32(os.Getpid()),
		Args: args, CWD: cwd,
	}
	requestPath := filepath.Join(dir, "request.json")
	if err := writePrivateJSON(requestPath, request); err != nil {
		return false, err
	}
	cmd := exec.Command(helperPath, clientUpdateHelperArg, requestPath)
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, AdditionalInheritedHandles: []syscall.Handle{syscall.Handle(parentHandle)}}
	if err := cmd.Start(); err != nil {
		return false, err
	}
	_ = cmd.Process.Release()
	started = true
	return true, nil
}

func copyClientUpdateHelper(source, target string) (string, error) {
	in, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700)
	if err != nil {
		return "", err
	}
	defer out.Close()
	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, hash), in); err != nil {
		return "", err
	}
	if err := out.Sync(); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), out.Close()
}

func runClientUpdateHelper(args []string) (bool, int) {
	if len(args) == 0 || args[0] != clientUpdateHelperArg {
		return false, 0
	}
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "[update] invalid private helper request")
		return true, 1
	}
	if err := executeClientUpdateHelper(args[1]); err != nil {
		fmt.Fprintf(os.Stderr, "[update] helper: %v\n", err)
		return true, 1
	}
	return true, 0
}

func executeClientUpdateHelper(requestPath string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	requestPath, err = filepath.Abs(requestPath)
	if err != nil || !strings.EqualFold(filepath.Dir(requestPath), filepath.Dir(self)) || filepath.Base(requestPath) != "request.json" {
		return errors.New("request is not beside its private helper")
	}
	info, err := os.Lstat(requestPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
		return errors.New("invalid helper request file")
	}
	data, err := os.ReadFile(requestPath)
	if err != nil {
		return err
	}
	var request clientUpdateHelperRequest
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return errors.New("trailing data in helper request")
	}
	if request.Schema != 1 || request.CurrentVersion != tunnel.Version || !strings.EqualFold(request.HelperPath, self) || !filepath.IsAbs(request.Target) || !filepath.IsAbs(request.StateDir) || !filepath.IsAbs(request.CWD) || !strings.EqualFold(filepath.Dir(filepath.Dir(self)), request.StateDir) || request.ParentHandle == 0 || request.ParentPID == 0 {
		return errors.New("invalid helper request binding")
	}
	if _, err := hex.DecodeString(request.HelperSHA256); err != nil || len(request.HelperSHA256) != 64 {
		return errors.New("invalid helper checksum")
	}
	selfFile, err := os.Open(self)
	if err != nil {
		return err
	}
	hash := sha256.New()
	_, err = io.Copy(hash, selfFile)
	_ = selfFile.Close()
	if err != nil || hex.EncodeToString(hash.Sum(nil)) != request.HelperSHA256 {
		return errors.New("helper copy checksum mismatch")
	}
	parent := windows.Handle(request.ParentHandle)
	defer windows.CloseHandle(parent)
	buffer := make([]uint16, 32768)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(parent, 0, &buffer[0], &size); err != nil || !strings.EqualFold(windows.UTF16ToString(buffer[:size]), request.Target) {
		return errors.New("helper parent is not the target executable")
	}
	// Consume one-use request before any target mutation. Never terminate the
	// old process or another client which may still be serving traffic.
	if err := os.Remove(requestPath); err != nil {
		return err
	}
	wait, err := windows.WaitForSingleObject(parent, 30_000)
	if err != nil || wait != windows.WAIT_OBJECT_0 {
		return errors.New("parent did not exit within the update handoff deadline")
	}
	major, _, _ := strings.Cut(request.CurrentVersion, ".")
	protocolMajor, _ := strconv.Atoi(major)
	manager, err := update.New(update.Options{
		SourceURL: request.Source, CurrentVersion: request.CurrentVersion, Component: "client",
		TargetPath: request.Target, StateDir: request.StateDir, GOOS: "windows", GOARCH: "amd64", ProtocolMajor: protocolMajor,
	})
	if err != nil {
		return err
	}
	pending, err := manager.Status()
	if err != nil || pending == nil || pending.Release.Version != request.ExpectedVersion {
		return errors.New("staged release changed during helper handoff")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	changed := false
	var activationErr error
	for {
		changed, activationErr = manager.Activate(ctx, probeClientUpdate)
		if activationErr == nil || ctx.Err() != nil || !retryableClientUpdateError(activationErr) {
			break
		}
		timer := time.NewTimer(200 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}
	if activationErr != nil {
		fmt.Fprintf(os.Stderr, "[update] keeping current client; update remains staged: %v\n", activationErr)
	}
	guardVersion := request.CurrentVersion
	if changed {
		guardVersion = request.ExpectedVersion
	}
	if err := os.Chdir(request.CWD); err != nil {
		if changed {
			_ = manager.Rollback()
		}
		return err
	}
	cmd := exec.Command(request.Target, request.Args...)
	cmd.Env = clientUpdateEnvironment(os.Environ(), guardVersion)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		if !changed {
			return err
		}
		if rollbackErr := manager.Rollback(); rollbackErr != nil {
			return fmt.Errorf("launch failed (%v), rollback failed: %w", err, rollbackErr)
		}
		cmd = exec.Command(request.Target, request.Args...)
		cmd.Env = clientUpdateEnvironment(os.Environ(), request.CurrentVersion)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("restored previous binary but cannot launch it: %w", err)
		}
	}
	if err := cmd.Wait(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			os.Exit(exit.ExitCode())
		}
		return err
	}
	return nil
}

func retryableClientUpdateError(err error) bool {
	return errors.Is(err, update.ErrBusy) || errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}

func relaunchClientUpdate(target string, args, env []string) error {
	cmd := exec.Command(target, args...)
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	if err := cmd.Wait(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			os.Exit(exit.ExitCode())
		}
		os.Exit(1)
	}
	os.Exit(0)
	return nil
}
