package fileserver

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func symlinkPrivilegeUnavailable(err error) bool {
	// ERROR_PRIVILEGE_NOT_HELD (1314) is not os.ErrPermission in Go.
	return runtime.GOOS == "windows" && (os.IsPermission(err) || errors.Is(err, syscall.Errno(1314)))
}

func TestRootedFSConfinesSymlinks(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secret, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "outside")); err != nil {
		if symlinkPrivilegeUnavailable(err) {
			t.Skipf("creating symlinks requires Windows developer mode or privilege: %v", err)
		}
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "public.txt"), []byte("public"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("public.txt", filepath.Join(root, "inside")); err != nil {
		t.Fatal(err)
	}
	handle, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	fs := &rootedFS{root: handle}
	t.Cleanup(func() { _ = fs.Close() })
	ctx := context.Background()
	if _, err := fs.Stat(ctx, "/"); err != nil {
		t.Fatalf("shared root is inaccessible: %v", err)
	}
	if _, err := fs.OpenFile(ctx, "/outside/secret.txt", os.O_RDONLY, 0); err == nil {
		t.Fatal("read followed a symlink outside the share")
	}
	if _, err := fs.OpenFile(ctx, "/outside/new.txt", os.O_WRONLY|os.O_CREATE, 0600); err == nil {
		t.Fatal("write followed a symlink outside the share")
	}
	if err := fs.Mkdir(ctx, "/outside/new-dir", 0700); err == nil {
		t.Fatal("mkdir followed a symlink outside the share")
	}
	if err := fs.Rename(ctx, "/public.txt", "/outside/moved.txt"); err == nil {
		t.Fatal("rename followed a symlink outside the share")
	}
	if err := fs.RemoveAll(ctx, "/outside/secret.txt"); err == nil {
		t.Fatal("delete followed a symlink outside the share")
	}
	if data, err := os.ReadFile(secret); err != nil || string(data) != "private" {
		t.Fatalf("outside file was modified: %q, %v", data, err)
	}
	file, err := fs.OpenFile(ctx, "/inside", os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("safe relative symlink was rejected: %v", err)
	}
	defer file.Close()
	if data, err := io.ReadAll(file); err != nil || string(data) != "public" {
		t.Fatalf("unexpected file content: %q, %v", data, err)
	}
	if err := fs.RemoveAll(ctx, "/"); err == nil {
		t.Fatal("allowed deleting shared root")
	}
	if err := fs.Rename(ctx, "/", "/moved"); err == nil {
		t.Fatal("allowed renaming shared root")
	}
}

func TestReadOnlyRejectsLocks(t *testing.T) {
	for _, method := range []string{"LOCK", "UNLOCK", "PUT", "DELETE", "MOVE"} {
		t.Run(method, func(t *testing.T) {
			called := false
			handler := PermissionMiddleware(PermRead)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(method, "/file", nil))
			if called || w.Code != http.StatusForbidden {
				t.Fatalf("read-only method passed: called=%v status=%d", called, w.Code)
			}
			if err := CheckMethodPermission(method, PermRead); err == nil {
				t.Fatal("permission helper allowed write operation")
			}
		})
	}
}

func TestInvalidPermissionsFailClosed(t *testing.T) {
	for _, input := range []string{"", "write", "rww", "none"} {
		if ParsePermissions(input).HasWrite() {
			t.Fatalf("invalid permission %q grants write access", input)
		}
	}
}

func TestWebDAVIntegration(t *testing.T) {
	root := t.TempDir()
	server, err := NewWebDAVServer(root, "/webdav", "owner", "secret", PermReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"PROPFIND", "/webdav/", "", http.StatusMultiStatus},
		{http.MethodPut, "/webdav/test.html", "<script>alert(1)</script>", http.StatusCreated},
		{http.MethodGet, "/webdav/test.html", "", http.StatusOK},
		{http.MethodDelete, "/webdav/test.html", "", http.StatusNoContent},
	} {
		r := httptest.NewRequest(tc.method, "http://share.example"+tc.path, bytes.NewBufferString(tc.body))
		r.SetBasicAuth("owner", "secret")
		if tc.method == "PROPFIND" {
			r.Header.Set("Depth", "1")
		}
		w := httptest.NewRecorder()
		server.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("%s status=%d want=%d body=%s", tc.method, w.Code, tc.status, w.Body.String())
		}
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox") {
			t.Fatal("raw shared file content is not sandboxed")
		}
		if w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("private shared file response may be cached")
		}
	}
}

func TestLoginValidatesBoundedBody(t *testing.T) {
	for _, tc := range []struct {
		name, contentType, body, query string
		status                         int
	}{
		{"form", "application/x-www-form-urlencoded", "username=owner&password=secret", "", http.StatusOK},
		{"json", "application/json", `{"username":"owner","password":"secret"}`, "", http.StatusOK},
		{"query credentials", "application/x-www-form-urlencoded", "", "?username=owner&password=secret", http.StatusUnauthorized},
		{"multiple json", "application/json", `{"username":"owner","password":"secret"} {}`, "", http.StatusBadRequest},
		{"oversized form", "application/x-www-form-urlencoded", "username=owner&password=" + strings.Repeat("x", maxLoginBody), "", http.StatusRequestEntityTooLarge},
		{"oversized json", "application/json", `{"username":"owner","password":"` + strings.Repeat("x", maxLoginBody) + `"}`, "", http.StatusRequestEntityTooLarge},
		{"unsupported", "text/plain", "username=owner&password=secret", "", http.StatusUnsupportedMediaType},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manager := NewSessionManager("owner", "secret")
			r := httptest.NewRequest(http.MethodPost, "http://share.example/api/login"+tc.query, strings.NewReader(tc.body))
			r.Header.Set("Content-Type", tc.contentType)
			w := httptest.NewRecorder()
			HandleLogin(manager)(w, r)
			if w.Code != tc.status {
				t.Fatalf("status=%d want=%d body=%s", w.Code, tc.status, w.Body.String())
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("authentication response may be cached")
			}
		})
	}
}

func TestCrossOriginMutationsRejected(t *testing.T) {
	manager := NewSessionManager("owner", "secret")
	token, err := manager.CreateSession()
	if err != nil {
		t.Fatal(err)
	}
	for _, origin := range []string{"https://evil.example", "null", "https://share.example.evil.example"} {
		t.Run(origin, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "http://share.example/api/logout", nil)
			r.Header.Set("Origin", origin)
			r.AddCookie(&http.Cookie{Name: "proxvn_session", Value: token})
			w := httptest.NewRecorder()
			HandleLogout(manager)(w, r)
			if w.Code != http.StatusForbidden || !manager.ValidateSession(token) {
				t.Fatalf("cross-origin logout was accepted: %d", w.Code)
			}
		})
	}
	for _, tc := range []struct{ method, origin, site string }{
		{http.MethodPut, "https://evil.example", ""},
		{"LOCK", "", "cross-site"},
	} {
		r := httptest.NewRequest(tc.method, "http://share.example/webdav/file", nil)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Sec-Fetch-Site", tc.site)
		r.AddCookie(&http.Cookie{Name: "proxvn_session", Value: token})
		w := httptest.NewRecorder()
		PasswordAuthMiddleware(manager)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("cross-origin write reached WebDAV") })).ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Fatalf("cross-origin write status=%d", w.Code)
		}
	}
	r := httptest.NewRequest(http.MethodPost, "http://share.example/api/logout", nil)
	r.Header.Set("Origin", "https://share.example")
	r.AddCookie(&http.Cookie{Name: "proxvn_session", Value: token})
	w := httptest.NewRecorder()
	HandleLogout(manager)(w, r)
	if w.Code != http.StatusOK || manager.ValidateSession(token) {
		t.Fatalf("same-origin logout failed: %d", w.Code)
	}
}

func TestSessionStorageBoundedAndExpiredSessionsRemoved(t *testing.T) {
	manager := NewSessionManager("owner", "secret")
	manager.sessions["expired"] = &Session{ExpiresAt: time.Now().Add(-time.Hour)}
	manager.sessions["oldest"] = &Session{CreatedAt: time.Now().Add(-time.Hour), ExpiresAt: time.Now().Add(time.Hour)}
	for i := 0; i < maxSessionCount; i++ {
		if _, err := manager.CreateSession(); err != nil {
			t.Fatal(err)
		}
	}
	if len(manager.sessions) != maxSessionCount {
		t.Fatalf("session count=%d want=%d", len(manager.sessions), maxSessionCount)
	}
	if manager.ValidateSession("expired") || manager.ValidateSession("oldest") {
		t.Fatal("expired or oldest session was retained")
	}
	if _, exists := manager.sessions["expired"]; exists {
		t.Fatal("expired session remains in storage")
	}
}

func TestTunnelForwardedOriginOnlyTrustedFromLoopback(t *testing.T) {
	for _, tc := range []struct {
		name, peer, origin string
		want               int
	}{
		{"browser through local tunnel", "127.0.0.1:1234", "https://share.example", http.StatusOK},
		{"browser through IPv6 loopback", "[::1]:1234", "https://share.example", http.StatusOK},
		{"direct remote forwarded spoof", "203.0.113.10:1234", "https://share.example", http.StatusForbidden},
		{"cross origin through tunnel", "127.0.0.1:1234", "https://evil.example", http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manager := NewSessionManager("owner", "secret")
			r := httptest.NewRequest(http.MethodPost, "http://localhost:12345/api/login", strings.NewReader(`{"username":"owner","password":"secret"}`))
			r.RemoteAddr = tc.peer
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("X-Forwarded-Host", "share.example")
			w := httptest.NewRecorder()
			HandleLogin(manager)(w, r)
			if w.Code != tc.want {
				t.Fatalf("status=%d want=%d body=%s", w.Code, tc.want, w.Body.String())
			}
		})
	}
}

func TestValidatePathAllowsDotDotPrefixButNotTraversal(t *testing.T) {
	root := t.TempDir()
	if _, err := ValidatePath(root, "..notes"); err != nil {
		t.Fatalf("valid filename beginning with two dots was rejected: %v", err)
	}
	if _, err := ValidatePath(root, "../secret"); err == nil {
		t.Fatal("directory traversal was allowed")
	}
}
