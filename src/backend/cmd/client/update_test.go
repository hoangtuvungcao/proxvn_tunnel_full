package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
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
	"sync/atomic"
	"testing"

	"proxvn/backend/internal/tunnel"
	"proxvn/backend/internal/update"
)

func buildClientUpdateFixture(t *testing.T, version string) []byte {
	t.Helper()
	name := "candidate"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	target := filepath.Join(t.TempDir(), name)
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-X main.version="+version, "-o", target, "./testdata/update")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build update fixture: %v\n%s", err, output)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// Real HTTPS metadata, downloads and executables exercise the boundary between
// the updater and the CLI without relying on a public release server.
func clientUpdateTestInstallation(t *testing.T, candidate []byte) (*clientUpdater, *atomic.Int32, []byte) {
	t.Helper()
	dir := t.TempDir()
	name := "proxvn-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	original := buildClientUpdateFixture(t, "9.0.0")
	target := filepath.Join(dir, name)
	if err := os.WriteFile(target, original, 0o755); err != nil {
		t.Fatal(err)
	}
	checksum := sha256.Sum256(candidate)
	manifest := map[string]any{
		"schema": 1, "version": "9.0.1", "protocol_major": 9,
		"published_at": "2026-12-01T00:00:00Z",
		"assets": map[string]any{name: map[string]any{
			"url":    "releases/9.0.1/client/" + name,
			"sha256": hex.EncodeToString(checksum[:]), "size": len(candidate),
		}},
	}
	requests := &atomic.Int32{}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if strings.HasSuffix(r.URL.Path, "/"+name) {
			_, _ = w.Write(candidate)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(manifest)
	}))
	t.Cleanup(server.Close)
	stateDir := filepath.Join(dir, "state")
	manager, err := update.New(update.Options{
		SourceURL: server.URL + "/bin", CurrentVersion: "9.0.0", Component: "client",
		TargetPath: target, StateDir: stateDir, GOOS: runtime.GOOS, GOARCH: runtime.GOARCH,
		HTTPClient: server.Client(), ProtocolMajor: 9,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &clientUpdater{manager: manager, target: target, stateDir: stateDir}, requests, original
}

func TestClientUpdateActivationPreservesCommandAndContext(t *testing.T) {
	u, requests, _ := clientUpdateTestInstallation(t, buildClientUpdateFixture(t, "9.0.1"))
	if release, err := u.manager.Stage(context.Background()); err != nil || release == nil {
		t.Fatalf("stage: release=%v err=%v", release, err)
	}
	beforeActivation := requests.Load()
	args := []string{"mcp", "--server", "custom.example:8882", "--cert-pin", "ab cd"}
	env := append(os.Environ(), "PROXVN_TEST_TOKEN=preserved", clientUpdateReexecKey+"=stale")
	var relaunched bool
	err := activateClientUpdate(context.Background(), u, args, env, func(target string, forwardedArgs, forwardedEnv []string) error {
		relaunched = true
		cmd := exec.Command(target, forwardedArgs...)
		cmd.Env = forwardedEnv
		output, err := cmd.Output()
		if err != nil {
			return err
		}
		var got struct {
			Args  []string `json:"args"`
			Guard string   `json:"guard"`
			Token string   `json:"token"`
			CWD   string   `json:"cwd"`
		}
		if err := json.Unmarshal(output, &got); err != nil {
			return err
		}
		cwd, _ := os.Getwd()
		if !reflect.DeepEqual(got.Args, args) || got.Guard != "9.0.1" || got.Token != "preserved" || got.CWD != cwd {
			t.Errorf("relaunch context changed: %+v", got)
		}
		return nil
	})
	if err != nil || !relaunched {
		t.Fatalf("activate: relaunched=%v err=%v", relaunched, err)
	}
	if requests.Load() != beforeActivation {
		t.Fatal("startup activation performed a network request")
	}
}

func TestClientUpdateFailedProbeLeavesCurrentBinary(t *testing.T) {
	u, _, original := clientUpdateTestInstallation(t, buildClientUpdateFixture(t, "9.0.2"))
	if _, err := u.manager.Stage(context.Background()); err != nil {
		t.Fatal(err)
	}
	called := false
	err := activateClientUpdate(context.Background(), u, []string{"http", "3000"}, nil, func(string, []string, []string) error {
		called = true
		return nil
	})
	if err == nil || called {
		t.Fatalf("bad version probe: err=%v relaunched=%v", err, called)
	}
	got, err := os.ReadFile(u.target)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatal("failed candidate changed the installed executable")
	}
}

func TestClientUpdateRelaunchFailureRollsBack(t *testing.T) {
	u, _, original := clientUpdateTestInstallation(t, buildClientUpdateFixture(t, "9.0.1"))
	if _, err := u.manager.Stage(context.Background()); err != nil {
		t.Fatal(err)
	}
	launchErr := errors.New("cannot spawn child")
	err := activateClientUpdate(context.Background(), u, []string{"tcp", "22"}, nil, func(string, []string, []string) error {
		return launchErr
	})
	if !errors.Is(err, launchErr) {
		t.Fatalf("lost launch failure: %v", err)
	}
	got, err := os.ReadFile(u.target)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatal("launch failure did not restore original executable")
	}
}

func TestClientAutoUpdateOptOutAndInformationalCommands(t *testing.T) {
	t.Setenv("PROXVN_AUTO_UPDATE", "false")
	if clientAutoUpdateEnabled([]string{"http", "3000"}) {
		t.Fatal("explicit auto-update opt-out was ignored")
	}
	startClientUpdates([]string{"mcp"})()
	t.Setenv("PROXVN_AUTO_UPDATE", "true")
	for _, args := range [][]string{{"version"}, {"--version"}, {"login", "key"}, {"logout"}, {"lang", "vi"}, {"--help"}, {"http", "3000", "-h"}} {
		if clientAutoUpdateEnabled(args) {
			t.Errorf("informational command enabled auto updates: %v", args)
		}
	}
	for _, args := range [][]string{nil, {"mcp"}, {"share", "./docs"}, {"tcp", "22"}} {
		if !clientAutoUpdateEnabled(args) {
			t.Errorf("normal command disabled auto updates: %v", args)
		}
	}
}

func TestClientUpdateRelaunchGuardPreventsActivationLoop(t *testing.T) {
	// A guarded process must not even read staged state. A nil manager makes
	// an unexpected second activation fail immediately during the test.
	u := &clientUpdater{}
	err := activateClientUpdate(context.Background(), u, []string{"mcp"}, []string{clientUpdateReexecKey + "=" + tunnel.Version}, func(string, []string, []string) error {
		t.Fatal("relaunch loop")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestClientUpdateStatusAndCheckHaveNoActivationSideEffects(t *testing.T) {
	u, requests, original := clientUpdateTestInstallation(t, buildClientUpdateFixture(t, "9.0.1"))
	factory := func(string) (*clientUpdater, error) { return u, nil }
	var out, errOut bytes.Buffer
	if code := executeClientUpdate(context.Background(), []string{"--status"}, &out, &errOut, factory); code != 0 {
		t.Fatalf("status exited %d: %s", code, &errOut)
	}
	if requests.Load() != 0 || !strings.Contains(out.String(), tunnel.Version) {
		t.Fatalf("status used network or omitted version: requests=%d out=%s", requests.Load(), &out)
	}
	out.Reset()
	if code := executeClientUpdate(context.Background(), []string{"--check"}, &out, &errOut, factory); code != 0 {
		t.Fatalf("check exited %d: %s", code, &errOut)
	}
	if requests.Load() != 1 || !strings.Contains(out.String(), "9.0.1") {
		t.Fatalf("check downloaded a payload or omitted release: requests=%d out=%s", requests.Load(), &out)
	}
	got, _ := os.ReadFile(u.target)
	if !bytes.Equal(got, original) {
		t.Fatal("status/check changed the executable")
	}
}

func TestClientBackgroundUpdateStagesWithoutReplacingRunningBinary(t *testing.T) {
	u, requests, original := clientUpdateTestInstallation(t, buildClientUpdateFixture(t, "9.0.1"))
	// Keep an actual process and a byte stream alive while the background
	// downloader runs; the update path must not replace, restart or signal it.
	live := exec.Command(u.target, "echo")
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
	t.Cleanup(func() { _ = input.Close(); _ = live.Wait() })
	reader := bufio.NewReader(output)
	echo := func(payload string) {
		t.Helper()
		if _, err := io.WriteString(input, payload+"\n"); err != nil {
			t.Fatal(err)
		}
		got, err := reader.ReadString('\n')
		if err != nil || got != payload+"\n" {
			t.Fatalf("live byte stream interrupted: got=%q err=%v", got, err)
		}
	}
	echo("before update")
	stageClientUpdateOnce(context.Background(), u, io.Discard)
	echo("after update")
	if pending, err := u.manager.Status(); err != nil || pending == nil {
		t.Fatalf("background updater did not stage candidate: pending=%v err=%v", pending, err)
	}
	got, _ := os.ReadFile(u.target)
	if !bytes.Equal(got, original) {
		t.Fatal("background updater replaced the executable")
	}
	count := requests.Load()
	// Another short invocation shares the persisted cadence, so it must not
	// contact the source again even though its own ticker has just started.
	stageClientUpdateOnce(context.Background(), u, io.Discard)
	if requests.Load() != count {
		t.Fatalf("repeated invocation bypassed check cadence: %d → %d", count, requests.Load())
	}
}

func TestClientUpdateFlagValidation(t *testing.T) {
	for _, args := range [][]string{{"--check", "--rollback"}, {"extra"}} {
		factory := func(string) (*clientUpdater, error) {
			t.Fatal("invalid command initialized the updater")
			return nil, fmt.Errorf("unexpected")
		}
		if code := executeClientUpdate(context.Background(), args, io.Discard, io.Discard, factory); code != 2 {
			t.Fatalf("invalid flags returned %d", code)
		}
	}
}

func TestPackageManagedInstallNeverReplacesItself(t *testing.T) {
	u, requests, original := clientUpdateTestInstallation(t, buildClientUpdateFixture(t, "9.0.1"))
	u.managedBy = "deb"
	factory := func(string) (*clientUpdater, error) { return u, nil }
	for _, args := range [][]string{nil, {"--status"}} {
		var out, errOut bytes.Buffer
		if code := executeClientUpdate(context.Background(), args, &out, &errOut, factory); code != 0 {
			t.Fatalf("%v exited %d: %s", args, code, &errOut)
		}
		if !strings.Contains(out.String(), "apt install --only-upgrade proxvn") {
			t.Fatalf("%v did not point to apt: %s", args, &out)
		}
	}
	var out, errOut bytes.Buffer
	if code := executeClientUpdate(context.Background(), []string{"--rollback"}, &out, &errOut, factory); code != 1 {
		t.Fatalf("rollback of a packaged binary exited %d", code)
	}
	if requests.Load() != 0 {
		t.Fatalf("package-managed update used the network %d times", requests.Load())
	}
	out.Reset()
	if code := executeClientUpdate(context.Background(), []string{"--check"}, &out, &errOut, factory); code != 0 {
		t.Fatalf("check exited %d: %s", code, &errOut)
	}
	if !strings.Contains(out.String(), "9.0.1") || !strings.Contains(out.String(), "apt") {
		t.Fatalf("check should report the release and the apt command: %s", &out)
	}
	if got, _ := os.ReadFile(u.target); !bytes.Equal(got, original) {
		t.Fatal("package-managed executable was modified")
	}
	if _, err := os.Stat(u.stateDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("package-managed install staged state: %v", err)
	}
}

func TestPackageManagedByRequiresMarkerAndSystemPath(t *testing.T) {
	dir := t.TempDir()
	oldMarker, oldBin := packageMarkerPath, packageBinaryDir
	t.Cleanup(func() { packageMarkerPath, packageBinaryDir = oldMarker, oldBin })
	packageMarkerPath = filepath.Join(dir, "package-managed")
	packageBinaryDir = filepath.Join(dir, "usr-bin")
	target := filepath.Join(packageBinaryDir, "proxvn")
	if got := packageManagedBy(target); got != "" {
		t.Fatalf("missing marker reported %q", got)
	}
	for content, want := range map[string]string{"deb\n": "deb", "rpm": "rpm", "other": ""} {
		if err := os.WriteFile(packageMarkerPath, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		got := packageManagedBy(target)
		if runtime.GOOS != "linux" {
			want = ""
		}
		if got != want {
			t.Fatalf("marker %q: got %q want %q", content, got, want)
		}
	}
	if got := packageManagedBy(filepath.Join(dir, "home", "proxvn")); got != "" {
		t.Fatalf("user-installed copy reported %q", got)
	}
}
