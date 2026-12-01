package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"proxvn/backend/internal/update"
)

var windowsUpdateFixtureCache = struct {
	sync.Mutex
	data map[string][]byte
}{data: make(map[string][]byte)}

// Native Windows CI builds these executables itself. A cross-platform runner
// can provide the same host-cross-built fixtures when running tests in Wine.
func windowsUpdateFixture(t *testing.T, name string) []byte {
	t.Helper()
	windowsUpdateFixtureCache.Lock()
	defer windowsUpdateFixtureCache.Unlock()
	if data, ok := windowsUpdateFixtureCache.data[name]; ok {
		return data
	}
	var target string
	if dir := os.Getenv("PROXVN_TEST_WINDOWS_FIXTURES"); dir != "" {
		target = filepath.Join(dir, name+".exe")
	} else {
		target = filepath.Join(t.TempDir(), name+".exe")
		args := []string{"build", "-trimpath", "-o", target}
		if name == "client" {
			args = append(args, ".")
		} else {
			version := strings.TrimPrefix(name, "candidate-")
			args = append(args, "-ldflags=-X main.version="+version, "./testdata/update")
		}
		if output, err := exec.Command("go", args...).CombinedOutput(); err != nil {
			t.Fatalf("build Windows update fixture %s: %v\n%s", name, err, output)
		}
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read Windows update fixture %s: %v", name, err)
	}
	windowsUpdateFixtureCache.data[name] = data
	return data
}

func windowsUpdateInstallation(t *testing.T, original, candidate []byte) (*clientUpdater, string, *atomic.Int32) {
	t.Helper()
	dir := t.TempDir()
	target := filepath.Join(dir, "proxvn-windows-"+runtime.GOARCH+".exe")
	if err := os.WriteFile(target, original, 0o755); err != nil {
		t.Fatal(err)
	}
	target, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(dir, "private home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	installationID := sha256.Sum256([]byte(target))
	state := filepath.Join(home, ".proxvn", "updates", "client", fmt.Sprintf("%x", installationID[:12]))
	asset := filepath.Base(target)
	checksum := sha256.Sum256(candidate)
	requests := &atomic.Int32{}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path == "/bin/releases/9.0.1/client/"+asset {
			_, _ = w.Write(candidate)
			return
		}
		if r.URL.Path != "/bin/releases/stable.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"schema": 1, "version": "9.0.1", "protocol_major": 9,
			"published_at": "2026-12-01T00:00:00Z",
			"assets": map[string]any{asset: map[string]any{
				"url":    "releases/9.0.1/client/" + asset,
				"sha256": hex.EncodeToString(checksum[:]), "size": len(candidate),
			}},
		})
	}))
	t.Cleanup(server.Close)
	manager, err := update.New(update.Options{
		SourceURL: server.URL + "/bin", CurrentVersion: "9.0.0", Component: "client",
		TargetPath: target, StateDir: state, GOOS: "windows", GOARCH: runtime.GOARCH,
		HTTPClient: server.Client(), ProtocolMajor: 9,
	})
	if err != nil {
		t.Fatal(err)
	}
	if release, err := manager.Stage(context.Background()); err != nil || release == nil {
		t.Fatalf("stage Windows update: release=%v err=%v", release, err)
	}
	return &clientUpdater{manager: manager, target: target, stateDir: state, source: server.URL + "/bin"}, home, requests
}

func windowsUpdateTestEnv(home, source string) []string {
	var env []string
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "USERPROFILE", "PROXVN_UPDATE_SOURCE", "PROXVN_AUTO_UPDATE", "PROXVN_UPDATE_REEXEC", "PROXVN_TEST_TOKEN":
			continue
		}
		env = append(env, entry)
	}
	return append(env, "USERPROFILE="+home, "PROXVN_UPDATE_SOURCE="+source, "PROXVN_AUTO_UPDATE=true", "PROXVN_TEST_TOKEN=preserved dấu và khoảng trắng")
}

func waitWindowsUpdate(t *testing.T, description string, ready func() bool, diagnostic func() string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if ready() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s: %s", description, diagnostic())
}

// This runs the installed client itself, rather than a mock relaunch callback.
// Windows locks that executable while it is loaded, so successful activation
// requires the production startup -> copied helper -> parent exit handoff.
func TestWindowsClientUpdateStartupPreservesContext(t *testing.T) {
	candidate := windowsUpdateFixture(t, "candidate-9.0.1")
	u, home, requests := windowsUpdateInstallation(t, windowsUpdateFixture(t, "client"), candidate)
	before := requests.Load()
	cwd := filepath.Join(t.TempDir(), "working directory dấu")
	if err := os.Mkdir(cwd, 0o700); err != nil {
		t.Fatal(err)
	}
	outPath, errPath := filepath.Join(t.TempDir(), "stdout"), filepath.Join(t.TempDir(), "stderr")
	out, err := os.Create(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	errOut, err := os.Create(errPath)
	if err != nil {
		t.Fatal(err)
	}
	defer errOut.Close()
	// An intentionally unknown flag makes a broken fallback exit immediately
	// without opening a public tunnel. The candidate records these exact args.
	args := []string{"http", "3000", "--invalid-test-option", "giữ nguyên dấu và khoảng trắng"}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, u.target, args...)
	cmd.Dir, cmd.Env = cwd, windowsUpdateTestEnv(home, u.source)
	cmd.Stdout, cmd.Stderr = out, errOut
	if err := cmd.Run(); err != nil {
		data, _ := os.ReadFile(errPath)
		t.Fatalf("original client did not hand off successfully: %v\n%s", err, data)
	}
	var got struct {
		Args  []string `json:"args"`
		Guard string   `json:"guard"`
		Token string   `json:"token"`
		CWD   string   `json:"cwd"`
	}
	waitWindowsUpdate(t, "the helper to relaunch the installed candidate", func() bool {
		data, _ := os.ReadFile(outPath)
		return json.Unmarshal(data, &got) == nil
	}, func() string { data, _ := os.ReadFile(errPath); return string(data) })
	if !reflect.DeepEqual(got.Args, args) || got.Guard != "9.0.1" || got.Token != "preserved dấu và khoảng trắng" || !strings.EqualFold(got.CWD, cwd) {
		t.Fatalf("startup handoff changed command context: %+v", got)
	}
	installed, err := os.ReadFile(u.target)
	if err != nil || !bytes.Equal(installed, candidate) {
		t.Fatalf("helper did not install the verified candidate: %v", err)
	}
	if requests.Load() != before {
		t.Fatal("Windows startup activation accessed the release source")
	}
	if pending, err := u.manager.Status(); err != nil || pending != nil {
		t.Fatalf("successful helper left a staged update: pending=%v err=%v", pending, err)
	}
}

func TestWindowsClientUpdateHelperWaitsForLoadedTarget(t *testing.T) {
	original := windowsUpdateFixture(t, "candidate-9.0.0")
	candidate := windowsUpdateFixture(t, "candidate-9.0.1")
	u, home, requests := windowsUpdateInstallation(t, original, candidate)
	before := requests.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	live := exec.CommandContext(ctx, u.target, "echo")
	input, err := live.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := live.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := live.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = input.Close(); _ = live.Process.Kill(); _ = live.Wait() }()
	reader := bufio.NewReader(output)
	echo := func(value string) {
		t.Helper()
		if _, err := io.WriteString(input, value+"\n"); err != nil {
			t.Fatal(err)
		}
		got, err := reader.ReadString('\n')
		if err != nil || got != value+"\n" {
			t.Fatalf("helper interrupted a loaded target: got=%q err=%v", got, err)
		}
	}
	echo("before helper")
	helperDir, err := os.MkdirTemp(u.stateDir, ".helper-")
	if err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(helperDir, "helper.exe")
	if err := os.WriteFile(helper, windowsUpdateFixture(t, "client"), 0o700); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(windowsUpdateFixture(t, "client"))
	parent, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, true, uint32(live.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(parent)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	requestPath := filepath.Join(helperDir, "request.json")
	request := clientUpdateHelperRequest{
		Schema: 1, Source: u.source, Target: u.target, StateDir: u.stateDir,
		CurrentVersion: "9.0.0", ExpectedVersion: "9.0.1", HelperPath: helper,
		HelperSHA256: hex.EncodeToString(digest[:]), ParentHandle: uint64(parent), ParentPID: uint32(live.Process.Pid),
		Args: []string{"echo"}, CWD: cwd,
	}
	if err := writePrivateJSON(requestPath, request); err != nil {
		t.Fatal(err)
	}
	var helperOutput, helperErrors bytes.Buffer
	cmd := exec.CommandContext(ctx, helper, clientUpdateHelperArg, requestPath)
	cmd.Env = windowsUpdateTestEnv(home, u.source)
	cmd.Stdin = strings.NewReader("after parent exit\n")
	cmd.Stdout, cmd.Stderr = &helperOutput, &helperErrors
	cmd.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: []syscall.Handle{syscall.Handle(parent)}}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	waitWindowsUpdate(t, "the helper to validate and consume its request", func() bool {
		_, err := os.Stat(requestPath)
		return os.IsNotExist(err)
	}, func() string { return "helper request was not consumed" })
	// Consumption occurs before waiting for the real process handle. A stream
	// through the still-loaded target must remain usable during that wait.
	echo("while helper waits")
	installed, err := os.ReadFile(u.target)
	if err != nil || !bytes.Equal(installed, original) {
		t.Fatalf("helper changed a loaded target: %v", err)
	}
	if err := input.Close(); err != nil {
		t.Fatal(err)
	}
	if err := live.Wait(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("helper did not complete after parent exit: %v\n%s", err, &helperErrors)
	}
	if helperOutput.String() != "after parent exit\n" {
		t.Fatalf("candidate lost inherited stdio: stdout=%q stderr=%q", &helperOutput, &helperErrors)
	}
	installed, err = os.ReadFile(u.target)
	if err != nil || !bytes.Equal(installed, candidate) {
		t.Fatalf("helper did not replace the exited target: %v\n%s", err, &helperErrors)
	}
	if requests.Load() != before {
		t.Fatal("Windows helper activation accessed the release source")
	}
}
