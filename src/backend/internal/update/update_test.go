package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

type testRelease struct {
	Schema        int              `json:"schema"`
	Version       string           `json:"version"`
	ProtocolMajor int              `json:"protocol_major"`
	PublishedAt   time.Time        `json:"published_at"`
	Assets        map[string]Asset `json:"assets"`
}

type updateFixture struct {
	t       *testing.T
	server  *httptest.Server
	manager *Manager
	opts    Options
	mu      sync.Mutex
	data    testRelease
	payload map[string][]byte
	hits    map[string]int
	route   func(http.ResponseWriter, *http.Request) bool
}

func digest(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func newFixture(t *testing.T, component string) *updateFixture {
	t.Helper()
	dir := t.TempDir()
	target := filepath.Join(dir, "proxvn")
	if err := os.WriteFile(target, []byte("original binary"), 0700); err != nil {
		t.Fatal(err)
	}
	f := &updateFixture{t: t, payload: make(map[string][]byte), hits: make(map[string]int)}
	f.data = testRelease{Schema: 1, Version: "9.1.0", ProtocolMajor: 9, PublishedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Assets: make(map[string]Asset)}
	f.setAsset("proxvn-linux-amd64", "client", []byte("new client binary"))
	f.setAsset("proxvn-server-linux-amd64", "server", []byte("new server binary"))
	f.setAsset("proxvn-web.tar.gz", "server", []byte("matching frontend archive"))
	f.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.hits[r.URL.Path]++
		if f.route != nil && f.route(w, r) {
			return
		}
		if r.URL.Path == "/bin/releases/stable.json" {
			if err := json.NewEncoder(w).Encode(f.data); err != nil {
				t.Errorf("write test manifest: %v", err)
			}
			return
		}
		if data, ok := f.payload[r.URL.Path]; ok {
			if _, err := w.Write(data); err != nil {
				t.Errorf("write test asset: %v", err)
			}
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(f.server.Close)
	f.opts = Options{SourceURL: f.server.URL + "/bin", CurrentVersion: "9.0.0", Component: component, TargetPath: target, StateDir: filepath.Join(dir, "update"), GOOS: "linux", GOARCH: "amd64", HTTPClient: f.server.Client()}
	var err error
	f.manager, err = New(f.opts)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// Call before serving requests or while holding f.mu.
func (f *updateFixture) setAsset(name, component string, data []byte) {
	relative := "releases/" + f.data.Version + "/" + component + "/" + name
	f.data.Assets[name] = Asset{URL: relative, SHA256: digest(data), Size: int64(len(data))}
	f.payload["/bin/"+relative] = data
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func assertOriginal(t *testing.T, f *updateFixture) {
	t.Helper()
	if actual := readFile(t, f.opts.TargetPath); actual != "original binary" {
		t.Fatalf("installed binary changed: %q", actual)
	}
}

func successfulProbe(ctx context.Context, candidate, expected string) error {
	if expected != "9.0.0" && expected != "9.1.0" && expected != "9.2.0" {
		return fmt.Errorf("unexpected version %s", expected)
	}
	return ctx.Err()
}

func TestCheckCompatibleStableRelease(t *testing.T) {
	f := newFixture(t, "client")
	release, err := f.manager.Check(context.Background())
	if err != nil || release == nil {
		t.Fatalf("Check: release=%+v error=%v", release, err)
	}
	if release.Version != "9.1.0" || release.Asset.Name != "proxvn-linux-amd64" || release.Asset.URL != f.server.URL+"/bin/releases/9.1.0/client/proxvn-linux-amd64" {
		t.Fatalf("unexpected selected release: %+v", release)
	}
	assertOriginal(t, f)
	if _, err := os.Stat(f.opts.StateDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Check unexpectedly created state: %v", err)
	}
}

func TestCheckNoNewRelease(t *testing.T) {
	for _, version := range []string{"9.0.0", "9.0.1"} {
		t.Run(version, func(t *testing.T) {
			f := newFixture(t, "client")
			opts := f.opts
			opts.CurrentVersion = "9.2.0"
			manager, err := New(opts)
			if err != nil {
				t.Fatal(err)
			}
			f.mu.Lock()
			f.data.Version = version
			f.setAsset("proxvn-linux-amd64", "client", []byte("older binary"))
			f.mu.Unlock()
			if release, err := manager.Check(context.Background()); release != nil || err != nil {
				t.Fatalf("expected no update, got %+v %v", release, err)
			}
		})
	}
}

func TestRejectInvalidManifest(t *testing.T) {
	tests := map[string]func(*testRelease){
		"schema":           func(m *testRelease) { m.Schema = 2 },
		"major":            func(m *testRelease) { m.Version = "10.0.0" },
		"protocol":         func(m *testRelease) { m.ProtocolMajor = 8 },
		"prerelease":       func(m *testRelease) { m.Version = "9.1.0-rc.1" },
		"leading zero":     func(m *testRelease) { m.Version = "9.01.0" },
		"version overflow": func(m *testRelease) { m.Version = "9.999999999999999999999999999999.0" },
		"no platform":      func(m *testRelease) { delete(m.Assets, "proxvn-linux-amd64") },
		"no date":          func(m *testRelease) { m.PublishedAt = time.Time{} },
		"http": func(m *testRelease) {
			a := m.Assets["proxvn-linux-amd64"]
			a.URL = "http://example.com/binary"
			m.Assets["proxvn-linux-amd64"] = a
		},
		"foreign origin": func(m *testRelease) {
			a := m.Assets["proxvn-linux-amd64"]
			a.URL = "https://example.com/releases/9.1.0/client/proxvn-linux-amd64"
			m.Assets["proxvn-linux-amd64"] = a
		},
		"mutable path": func(m *testRelease) {
			a := m.Assets["proxvn-linux-amd64"]
			a.URL = "client/proxvn-linux-amd64"
			m.Assets["proxvn-linux-amd64"] = a
		},
		"query": func(m *testRelease) {
			a := m.Assets["proxvn-linux-amd64"]
			a.URL += "?other=1"
			m.Assets["proxvn-linux-amd64"] = a
		},
		"short digest": func(m *testRelease) {
			a := m.Assets["proxvn-linux-amd64"]
			a.SHA256 = "abcd"
			m.Assets["proxvn-linux-amd64"] = a
		},
		"negative size": func(m *testRelease) {
			a := m.Assets["proxvn-linux-amd64"]
			a.Size = -1
			m.Assets["proxvn-linux-amd64"] = a
		},
		"excess size": func(m *testRelease) {
			a := m.Assets["proxvn-linux-amd64"]
			a.Size = maxBinarySize + 1
			m.Assets["proxvn-linux-amd64"] = a
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, "client")
			f.mu.Lock()
			mutate(&f.data)
			f.mu.Unlock()
			if release, err := f.manager.Check(context.Background()); err == nil || release != nil {
				t.Fatalf("invalid manifest accepted: release=%+v err=%v", release, err)
			}
			assertOriginal(t, f)
		})
	}
}

func TestManifestTransportBounds(t *testing.T) {
	for _, name := range []string{"oversize", "trailing JSON", "unknown field", "non-200", "cancelled"} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, "client")
			f.mu.Lock()
			f.route = func(w http.ResponseWriter, r *http.Request) bool {
				switch name {
				case "oversize":
					_, _ = w.Write([]byte(strings.Repeat(" ", maxManifestSize+1)))
				case "trailing JSON":
					_ = json.NewEncoder(w).Encode(f.data)
					_, _ = w.Write([]byte("{}"))
				case "unknown field":
					_, _ = w.Write([]byte(`{"schema":1,"unexpected":true}`))
				case "non-200":
					http.Error(w, "unavailable", http.StatusServiceUnavailable)
				default:
					return false
				}
				return true
			}
			f.mu.Unlock()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if name == "cancelled" {
				cancel()
			}
			if _, err := f.manager.Check(ctx); err == nil {
				t.Fatal("invalid transport response accepted")
			}
		})
	}
}

func TestRedirectOriginBoundary(t *testing.T) {
	for _, kind := range []string{"foreign", "downgrade", "loop"} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t, "client")
			other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("foreign origin was contacted") }))
			defer other.Close()
			f.mu.Lock()
			f.route = func(w http.ResponseWriter, r *http.Request) bool {
				location := other.URL
				if kind == "downgrade" {
					location = strings.Replace(f.server.URL, "https:", "http:", 1)
				} else if kind == "loop" {
					location = f.server.URL + "/bin/releases/stable.json"
				}
				http.Redirect(w, r, location, http.StatusFound)
				return true
			}
			f.mu.Unlock()
			if _, err := f.manager.Check(context.Background()); err == nil {
				t.Fatal("unsafe redirect accepted")
			}
		})
	}
}

func TestStageIsDurableIdempotentAndDoesNotReplaceBinary(t *testing.T) {
	f := newFixture(t, "client")
	for i := 0; i < 2; i++ {
		if _, err := f.manager.Stage(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	assertOriginal(t, f)
	f.mu.Lock()
	hits := f.hits["/bin/releases/9.1.0/client/proxvn-linux-amd64"]
	f.mu.Unlock()
	if hits != 1 {
		t.Fatalf("already verified payload downloaded %d times", hits)
	}
	manager, err := New(f.opts)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := manager.Status()
	if err != nil || pending == nil || pending.Release.Version != "9.1.0" {
		t.Fatalf("durable Status: %+v %v", pending, err)
	}
	if actual := readFile(t, pending.PayloadPath); actual != "new client binary" {
		t.Fatalf("wrong staged binary %q", actual)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(f.opts.StateDir)
		if err != nil || info.Mode().Perm() != 0700 {
			t.Fatalf("state not private: %+v %v", info, err)
		}
	}
}

func TestStageRejectsCorruptDownload(t *testing.T) {
	for _, kind := range []string{"digest", "short", "long"} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t, "client")
			f.mu.Lock()
			key := "/bin/releases/9.1.0/client/proxvn-linux-amd64"
			switch kind {
			case "digest":
				f.payload[key] = []byte("bad client binary")
			case "short":
				f.payload[key] = []byte("short")
			case "long":
				f.payload[key] = []byte(strings.Repeat("x", 100))
			}
			f.mu.Unlock()
			if _, err := f.manager.Stage(context.Background()); !errors.Is(err, ErrIntegrity) {
				t.Fatalf("expected integrity error: %v", err)
			}
			if pending, err := f.manager.Status(); pending != nil || err != nil {
				t.Fatalf("failed download created pending update %+v %v", pending, err)
			}
			assertOriginal(t, f)
			entries, err := os.ReadDir(f.opts.StateDir)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if strings.HasPrefix(entry.Name(), ".download-") {
					t.Fatalf("temporary download leaked: %s", entry.Name())
				}
			}
		})
	}
}

func TestStagedVersionCannotBeDowngradedOrMutated(t *testing.T) {
	for _, kind := range []string{"downgrade", "same-version mutation"} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t, "client")
			if _, err := f.manager.Stage(context.Background()); err != nil {
				t.Fatal(err)
			}
			f.mu.Lock()
			if kind == "downgrade" {
				f.data.Version = "9.0.1"
			}
			f.setAsset("proxvn-linux-amd64", "client", []byte("different binary"))
			f.mu.Unlock()
			if _, err := f.manager.Stage(context.Background()); err == nil {
				t.Fatal("unsafe replacement of staged release accepted")
			}
			pending, err := f.manager.Status()
			if err != nil || pending == nil || readFile(t, pending.PayloadPath) != "new client binary" {
				t.Fatalf("existing stage lost: %+v %v", pending, err)
			}
		})
	}
}

func TestStageMatchingServerFrontend(t *testing.T) {
	f := newFixture(t, "server")
	release, err := f.manager.Stage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	archive, err := f.manager.StageAsset(context.Background(), release, "proxvn-web.tar.gz")
	if err != nil || readFile(t, archive) != "matching frontend archive" {
		t.Fatalf("stage frontend %s %v", archive, err)
	}
	if _, err := f.manager.StageAsset(context.Background(), release, "../../outside"); err == nil {
		t.Fatal("arbitrary extra asset accepted")
	}
	asset := release.Assets["proxvn-web.tar.gz"]
	asset.URL = "https://example.com/archive"
	release.Assets["proxvn-web.tar.gz"] = asset
	if _, err := f.manager.StageAsset(context.Background(), release, "proxvn-web.tar.gz"); err == nil {
		t.Fatal("foreign frontend origin accepted")
	}
	assertOriginal(t, f)
}

func TestFileLocksReleaseWithoutDeletingLockFile(t *testing.T) {
	f := newFixture(t, "client")
	_, unlock, err := f.manager.lockState()
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []func() error{
		func() error { _, err := f.manager.Status(); return err },
		func() error { _, err := f.manager.Stage(context.Background()); return err },
		func() error { _, err := f.manager.Activate(context.Background(), successfulProbe); return err },
	} {
		if err := check(); !errors.Is(err, ErrBusy) {
			t.Errorf("expected held lock error, got %v", err)
		}
	}
	unlock()
	if _, err := os.Stat(filepath.Join(f.opts.StateDir, ".update.lock")); err != nil {
		t.Fatalf("persistent lock file lost: %v", err)
	}
	if _, err := f.manager.Stage(context.Background()); err != nil {
		t.Fatalf("released lock could not be reacquired: %v", err)
	}
}

func TestRejectSymlinksAndSharedStateDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation depends on administrator/developer permissions")
	}
	for _, kind := range []string{"target", "state", "payload", "metadata", "shared state"} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t, "client")
			external := filepath.Join(t.TempDir(), "external")
			if err := os.WriteFile(external, []byte("do not modify"), 0600); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "target":
				if err := os.Remove(f.opts.TargetPath); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(external, f.opts.TargetPath); err != nil {
					t.Fatal(err)
				}
				if _, err := New(f.opts); err == nil {
					t.Fatal("target symlink accepted")
				}
			case "state":
				if err := os.Symlink(filepath.Dir(external), f.opts.StateDir); err != nil {
					t.Fatal(err)
				}
				if _, err := f.manager.Status(); err == nil {
					t.Fatal("state symlink accepted")
				}
			case "shared state":
				if err := os.Mkdir(f.opts.StateDir, 0777); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(f.opts.StateDir, 0777); err != nil {
					t.Fatal(err)
				}
				if _, err := f.manager.Status(); err == nil {
					t.Fatal("shared state directory accepted")
				}
			default:
				if _, err := f.manager.Stage(context.Background()); err != nil {
					t.Fatal(err)
				}
				name := filepath.Join(f.opts.StateDir, pendingName)
				if kind == "payload" {
					name = filepath.Join(f.opts.StateDir, candidateName("9.1.0"))
				}
				if err := os.Remove(name); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(external, name); err != nil {
					t.Fatal(err)
				}
				if changed, err := f.manager.Activate(context.Background(), successfulProbe); changed || err == nil {
					t.Fatalf("symlink accepted: changed=%t err=%v", changed, err)
				}
			}
			if actual := readFile(t, external); actual != "do not modify" {
				t.Fatalf("outside file modified: %s", actual)
			}
		})
	}
}

func TestNewRejectsUnsafeConfiguration(t *testing.T) {
	f := newFixture(t, "client")
	for _, source := range []string{"http://example.com/bin", "https://user:secret@example.com/bin", "https://example.com/bin?auth=x", "https://example.com/bin#other", "https://example.com/bin/../mutable", "https://example.com/%2fbin"} {
		opts := f.opts
		opts.SourceURL = source
		if _, err := New(opts); err == nil {
			t.Errorf("unsafe source accepted %s", source)
		}
	}
	for _, current := range []string{"", "v9.0.0", "9.0.0-rc.1", "9.0", "9.00.0", "-9.0.0"} {
		opts := f.opts
		opts.CurrentVersion = current
		if _, err := New(opts); err == nil {
			t.Errorf("invalid current version accepted %q", current)
		}
	}
}
