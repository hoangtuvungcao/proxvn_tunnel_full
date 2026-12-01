package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"proxvn/backend/internal/config"
	"proxvn/backend/internal/update"
)

func buildVersionProbeBinary(t *testing.T, destination, version string) {
	t.Helper()
	source := filepath.Join(t.TempDir(), "main.go")
	program := fmt.Sprintf("package main\nimport (\"fmt\"; \"os\")\nfunc main(){if len(os.Args)!=2 || os.Args[1]!=\"version\" { os.Exit(2) }; fmt.Println(%q)}\n", version)
	if err := os.WriteFile(source, []byte(program), 0o600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "build", "-o", destination, source)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build version probe %s: %v (%s)", version, err, output)
	}
}

type fakeServerUpdateManager struct {
	pending  *update.Pending
	target   string
	previous []byte
}

func (m *fakeServerUpdateManager) Check(context.Context) (*update.Release, error) { return nil, nil }
func (m *fakeServerUpdateManager) Stage(context.Context) (*update.Release, error) { return nil, nil }
func (m *fakeServerUpdateManager) StageAsset(context.Context, *update.Release, string) (string, error) {
	return "", fmt.Errorf("not used")
}
func (m *fakeServerUpdateManager) Status() (*update.Pending, error) { return m.pending, nil }
func (m *fakeServerUpdateManager) Activate(ctx context.Context, probe func(context.Context, string, string) error) (bool, error) {
	if err := probe(ctx, m.pending.PayloadPath, m.pending.Release.Version); err != nil {
		return false, err
	}
	var err error
	m.previous, err = os.ReadFile(m.target)
	if err != nil {
		return false, err
	}
	return true, os.Rename(m.pending.PayloadPath, m.target)
}
func (m *fakeServerUpdateManager) Rollback() error {
	tmp := m.target + ".rollback-test"
	if err := os.WriteFile(tmp, m.previous, 0o700); err != nil {
		return err
	}
	return os.Rename(tmp, m.target)
}

func newUpdateFlowFixture(t *testing.T) (*serverUpdateController, *fakeServerUpdateManager, string, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("candidate probe uses a small POSIX executable")
	}
	root := t.TempDir()
	stateDir := filepath.Join(root, "update-state")
	if err := os.Mkdir(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(root, "data")
	if err := os.Mkdir(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	databasePath := filepath.Join(dataDir, "proxvn.db")
	if err := os.WriteFile(databasePath, []byte("database-before"), 0o640); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DB_PATH", databasePath)
	target := filepath.Join(root, "proxvn-server")
	if runtime.GOOS == "windows" {
		target += ".exe"
	}
	if err := os.WriteFile(target, []byte("old-server"), 0o755); err != nil {
		t.Fatal(err)
	}
	frontend := filepath.Join(root, "frontend")
	for name, content := range map[string]string{
		"index.html":         "old-home",
		"download.html":      "old-download",
		"console/index.html": "old-console",
	} {
		path := filepath.Join(frontend, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	archive := filepath.Join(stateDir, "asset-2.0.0-proxvn-web.tar.gz")
	writeTestWebArchive(t, archive, map[string]string{
		"index.html":         "new-home",
		"download.html":      "new-download",
		"console/index.html": "new-console",
	})
	archiveHash, archiveSize := hashAndSize(t, archive)
	payload := filepath.Join(stateDir, "candidate")
	if err := os.WriteFile(payload, []byte("#!/bin/sh\nprintf '2.0.0\\n'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	payloadHash, payloadSize := hashAndSize(t, payload)
	asset := update.Asset{SHA256: payloadHash, Size: payloadSize}
	webAsset := update.Asset{SHA256: archiveHash, Size: archiveSize}
	release := &update.Release{Version: "2.0.0", Asset: asset, Assets: map[string]update.Asset{"proxvn-web.tar.gz": webAsset}}
	manager := &fakeServerUpdateManager{target: target, pending: &update.Pending{Release: *release, PayloadPath: payload}}
	web := serverWebStage{Version: release.Version, Path: archive, Asset: webAsset}
	c := &serverUpdateController{
		cfg:     &config.Config{Server: config.ServerConfig{DataDir: dataDir, FrontendDir: frontend}},
		manager: manager, stateDir: stateDir, targetPath: target, out: &strings.Builder{},
	}
	if err := c.writeState(serverWebFile, &web); err != nil {
		t.Fatal(err)
	}
	return c, manager, target, databasePath
}

func hashAndSize(t *testing.T, name string) (string, int64) {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), int64(len(data))
}

func writeTestWebArchive(t *testing.T, name string, files map[string]string) {
	t.Helper()
	file, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	compressed := gzip.NewWriter(file)
	archive := tar.NewWriter(compressed)
	for path, content := range files {
		if err := archive.WriteHeader(&tar.Header{Name: path, Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestServerUpdateApplyAndRecoverRestoresBinaryWebsiteAndDatabase(t *testing.T) {
	c, _, target, databasePath := newUpdateFlowFixture(t)
	if err := c.apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(target); err != nil || !strings.Contains(string(data), "2.0.0") {
		t.Fatalf("new server was not activated: %q, %v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(c.cfg.Server.FrontendDir, "index.html")); err != nil || string(data) != "new-home" {
		t.Fatalf("new website was not activated: %q, %v", data, err)
	}
	if err := os.WriteFile(databasePath, []byte("database-after-migration"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := c.recover(); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "old-server" {
		t.Fatalf("recovery did not restore old server: %q, %v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(c.cfg.Server.FrontendDir, "index.html")); err != nil || string(data) != "old-home" {
		t.Fatalf("recovery did not restore old website: %q, %v", data, err)
	}
	if data, err := os.ReadFile(databasePath); err != nil || string(data) != "database-before" {
		t.Fatalf("recovery did not restore matching database: %q, %v", data, err)
	}
	var failed struct {
		Version string `json:"version"`
	}
	if err := c.readState(serverFailedFile, &failed); err != nil || failed.Version != "2.0.0" {
		t.Fatalf("failed release was not quarantined: %+v, %v", failed, err)
	}
}

func TestServerUpdateConfirmRequiresExactHealthyVersion(t *testing.T) {
	c, _, _, _ := newUpdateFlowFixture(t)
	if err := c.apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	var reported atomic.Value
	reported.Store("2.0.1")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"status":"ok","version":%q}`, reported.Load().(string))
	}))
	defer server.Close()
	c.healthURL, c.client = server.URL, server.Client()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	if err := c.confirm(ctx); err == nil {
		t.Fatal("confirmation accepted a different server version")
	}
	cancel()
	var activation serverActivation
	if err := c.readState(serverActivationFile, &activation); err != nil || activation.Confirmed {
		t.Fatalf("wrong version changed confirmation journal: %+v, %v", activation, err)
	}
	reported.Store("2.0.0")
	ctx, cancel = context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := c.confirm(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.readState(serverPreviousFile, &activation); err != nil || !activation.Confirmed {
		t.Fatalf("healthy release was not retained for manual rollback: %+v, %v", activation, err)
	}
	if err := c.readState(serverActivationFile, &serverActivation{}); !os.IsNotExist(err) {
		t.Fatalf("confirmed activation journal remains: %v", err)
	}
}

func TestServerUpdateApplyRejectsBadCandidateWithoutChangingTarget(t *testing.T) {
	c, manager, target, _ := newUpdateFlowFixture(t)
	manager.pending.Release.Asset.SHA256 = strings.Repeat("0", 64)
	if err := c.apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "old-server" {
		t.Fatalf("bad candidate changed installed server: %q", data)
	}
}

func TestServerUpdateOfflineGatePreservesActiveTunnel(t *testing.T) {
	c, _, target, _ := newUpdateFlowFixture(t)
	lock, err := acquireServerUpdateLock(c.cfg.Server.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	client, peer := net.Pipe()
	defer client.Close()
	defer peer.Close()
	called := false
	if err := c.offline(func() error {
		called = true
		return c.apply(context.Background())
	}); err == nil {
		t.Fatal("offline update accepted an active server")
	}
	if called {
		t.Fatal("offline update reached binary activation while server held its runtime lock")
	}
	go func() { _, _ = io.WriteString(peer, "tunnel-still-open") }()
	if err := client.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, len("tunnel-still-open"))
	if _, err := io.ReadFull(client, buffer); err != nil || string(buffer) != "tunnel-still-open" {
		t.Fatalf("active tunnel was interrupted by blocked activation: %q, %v", buffer, err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "old-server" {
		t.Fatalf("blocked update changed target: %q, %v", data, err)
	}
}

func TestServerUpdateRecoverNeverRollsBackConfirmedRelease(t *testing.T) {
	c, _, target, _ := newUpdateFlowFixture(t)
	if err := c.apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	var activation serverActivation
	if err := c.readState(serverActivationFile, &activation); err != nil {
		t.Fatal(err)
	}
	activation.Confirmed = true
	if err := c.writeState(serverActivationFile, &activation); err != nil {
		t.Fatal(err)
	}
	if err := c.recover(); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(target); err != nil || !strings.Contains(string(data), "2.0.0") {
		t.Fatalf("recovery rolled back a durably confirmed release: %q, %v", data, err)
	}
}

func TestServerUpdateRejectsUnsafeWebsiteArchive(t *testing.T) {
	root := t.TempDir()
	archive := filepath.Join(root, "archive.tar.gz")
	writeTestWebArchive(t, archive, map[string]string{"../outside.html": "must-not-escape"})
	destination := filepath.Join(root, "candidate")
	if err := os.Mkdir(destination, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := extractUpdateWeb(archive, destination); err == nil {
		t.Fatal("website extraction accepted a traversal path")
	}
	if _, err := os.Stat(filepath.Join(root, "outside.html")); !os.IsNotExist(err) {
		t.Fatalf("unsafe website wrote outside destination: %v", err)
	}
}

func TestServerUpdateRealManagerStagesAndRecovers(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "updates")
	dataDir := filepath.Join(root, "data")
	frontend := filepath.Join(root, "frontend")
	for _, dir := range []string{stateDir, dataDir, frontend} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	databasePath := filepath.Join(dataDir, "proxvn.db")
	if err := os.WriteFile(databasePath, []byte("db-before"), 0o640); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DB_PATH", databasePath)
	for name, content := range map[string]string{"index.html": "old", "download.html": "old-download", "console/index.html": "old-console"} {
		path := filepath.Join(frontend, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(root, "proxvn-server")
	buildVersionProbeBinary(t, target, "1.0.0")
	candidate := filepath.Join(root, "candidate")
	buildVersionProbeBinary(t, candidate, "1.1.0")
	candidateHash, candidateSize := hashAndSize(t, candidate)
	archive := filepath.Join(root, "web.tar.gz")
	writeTestWebArchive(t, archive, map[string]string{"index.html": "new", "download.html": "new-download", "console/index.html": "new-console"})
	archiveHash, archiveSize := hashAndSize(t, archive)
	serverAssetName := "proxvn-server-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		serverAssetName += ".exe"
	}
	manifest := map[string]any{
		"schema": 1, "version": "1.1.0", "protocol_major": 1,
		"published_at": time.Now().UTC(),
		"assets": map[string]any{
			serverAssetName:     map[string]any{"url": "releases/1.1.0/server/" + serverAssetName, "sha256": candidateHash, "size": candidateSize},
			"proxvn-web.tar.gz": map[string]any{"url": "releases/1.1.0/server/proxvn-web.tar.gz", "sha256": archiveHash, "size": archiveSize},
		},
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bin/releases/stable.json":
			_ = json.NewEncoder(w).Encode(manifest)
		case "/bin/releases/1.1.0/server/" + serverAssetName:
			data, _ := os.ReadFile(candidate)
			_, _ = w.Write(data)
		case "/bin/releases/1.1.0/server/proxvn-web.tar.gz":
			data, _ := os.ReadFile(archive)
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	manager, err := update.New(update.Options{SourceURL: server.URL + "/bin", CurrentVersion: "1.0.0", Component: "server", TargetPath: target, StateDir: stateDir, GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Server: config.ServerConfig{DataDir: dataDir, FrontendDir: frontend}}
	c := &serverUpdateController{cfg: cfg, manager: manager, stateDir: stateDir, targetPath: target, out: &strings.Builder{}}
	if err := c.stage(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := c.offline(func() error { return c.apply(context.Background()) }); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(target, "version").Output(); err != nil || strings.TrimSpace(string(output)) != "1.1.0" {
		t.Fatalf("real manager did not install candidate: %q (%v)", output, err)
	}
	if err := os.WriteFile(databasePath, []byte("db-after-migration"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := c.offline(c.recover); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(target, "version").Output(); err != nil || strings.TrimSpace(string(output)) != "1.0.0" {
		t.Fatalf("real manager did not roll back candidate: %q (%v)", output, err)
	}
	if data, err := os.ReadFile(databasePath); err != nil || string(data) != "db-before" {
		t.Fatalf("database snapshot was not restored: %q (%v)", data, err)
	}
}
