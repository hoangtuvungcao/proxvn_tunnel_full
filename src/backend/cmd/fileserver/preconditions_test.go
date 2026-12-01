package fileserver

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func conditionalRequest(t *testing.T, server *WebDAVServer, method, path, body, header, value string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, "http://share.example/webdav/"+path, strings.NewReader(body))
	r.SetBasicAuth("owner", "secret")
	if header != "" {
		r.Header.Set(header, value)
	}
	w := httptest.NewRecorder()
	server.ServeHTTP(w, r)
	return w
}

func TestConditionalPutProtectsExistingContent(t *testing.T) {
	root := t.TempDir()
	server, err := NewWebDAVServer(root, "/webdav", "owner", "secret", PermReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	const original = "original content"
	for _, tc := range []struct {
		name, header, value string
		status              int
	}{
		{"create existing", "If-None-Match", "*", http.StatusPreconditionFailed},
		{"stale editor", "If-Match", `"stale"`, http.StatusPreconditionFailed},
		{"weak editor", "If-Match", "W/@current", http.StatusPreconditionFailed},
		{"weak exclusion", "If-None-Match", "W/@current", http.StatusPreconditionFailed},
		{"strong exclusion", "If-None-Match", "@current", http.StatusPreconditionFailed},
		{"current editor", "If-Match", "@current", http.StatusCreated},
		{"match list", "If-Match", `"other", @current`, http.StatusCreated},
		{"match existing", "If-Match", "*", http.StatusCreated},
		{"different exclusion", "If-None-Match", `"other"`, http.StatusCreated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte(original), 0600); err != nil {
				t.Fatal(err)
			}
			get := conditionalRequest(t, server, http.MethodGet, "file.txt", "", "", "")
			etag := get.Header().Get("ETag")
			if get.Code != http.StatusOK || etag == "" {
				t.Fatalf("GET status=%d tag=%q", get.Code, etag)
			}
			value := strings.ReplaceAll(tc.value, "@current", etag)
			put := conditionalRequest(t, server, http.MethodPut, "file.txt", "replacement text of a different length", tc.header, value)
			if put.Code != tc.status {
				t.Fatalf("status=%d want=%d response=%s", put.Code, tc.status, put.Body.String())
			}
			data, err := os.ReadFile(filepath.Join(root, "file.txt"))
			if err != nil {
				t.Fatal(err)
			}
			if tc.status == http.StatusPreconditionFailed && string(data) != original {
				t.Fatalf("failed conditional PUT changed content to %q", data)
			}
			if tc.status == http.StatusCreated {
				current := conditionalRequest(t, server, http.MethodGet, "file.txt", "", "", "")
				if put.Header().Get("ETag") == "" || put.Header().Get("ETag") != current.Header().Get("ETag") {
					t.Fatal("successful PUT did not return the current GET validator")
				}
				stale := conditionalRequest(t, server, http.MethodPut, "file.txt", "lost update", "If-Match", etag)
				if stale.Code != http.StatusPreconditionFailed {
					t.Fatalf("previous editor validator accepted after save: %d", stale.Code)
				}
			}
		})
	}
	missing := conditionalRequest(t, server, http.MethodPut, "missing.txt", "must not create", "If-Match", "*")
	if missing.Code != http.StatusPreconditionFailed {
		t.Fatalf("If-Match:* created missing file: %d", missing.Code)
	}
	if _, err := os.Stat(filepath.Join(root, "missing.txt")); !os.IsNotExist(err) {
		t.Fatalf("failed precondition created missing file: %v", err)
	}
	created := conditionalRequest(t, server, http.MethodPut, "new.txt", "new file", "If-None-Match", "*")
	if created.Code != http.StatusCreated {
		t.Fatalf("create-only PUT failed for a missing file: %d", created.Code)
	}
	unauthenticated := httptest.NewRequest(http.MethodPut, "http://share.example/webdav/new.txt", strings.NewReader("overwrite"))
	unauthenticated.Header.Set("If-None-Match", "*")
	w := httptest.NewRecorder()
	server.ServeHTTP(w, unauthenticated)
	if w.Code != http.StatusUnauthorized || w.Header().Get("ETag") != "" {
		t.Fatalf("precondition check ran before authentication: status=%d tag=%q", w.Code, w.Header().Get("ETag"))
	}
}

func TestConcurrentConditionalPutsAllowOnlyOneWriter(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(fmt.Sprintf("existing=%v", existing), func(t *testing.T) {
			root := t.TempDir()
			server, err := NewWebDAVServer(root, "/webdav", "owner", "secret", PermReadWrite)
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			header, value := "If-None-Match", "*"
			paths := []string{"file.txt"}
			if existing {
				if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("before"), 0600); err != nil {
					t.Fatal(err)
				}
				get := conditionalRequest(t, server, http.MethodGet, "file.txt", "", "", "")
				header, value = "If-Match", get.Header().Get("ETag")
				if err := os.Symlink("file.txt", filepath.Join(root, "alias.txt")); err == nil {
					paths = append(paths, "alias.txt")
				} else if symlinkPrivilegeUnavailable(err) {
					t.Logf("alias check unavailable without Windows symlink privilege: %v", err)
				} else {
					t.Fatal(err)
				}
			}
			httpServer := httptest.NewServer(server)
			defer httpServer.Close()
			const clients = 16
			start := make(chan struct{})
			results := make(chan int, clients)
			var writers sync.WaitGroup
			for i := 0; i < clients; i++ {
				writers.Add(1)
				go func(i int) {
					defer writers.Done()
					<-start
					r, err := http.NewRequest(http.MethodPut, httpServer.URL+"/webdav/"+paths[i%len(paths)], strings.NewReader(fmt.Sprintf("new content from writer %d", i)))
					if err != nil {
						t.Error(err)
						return
					}
					r.SetBasicAuth("owner", "secret")
					r.Header.Set(header, value)
					response, err := http.DefaultClient.Do(r)
					if err != nil {
						t.Error(err)
						return
					}
					_, _ = io.Copy(io.Discard, response.Body)
					_ = response.Body.Close()
					results <- response.StatusCode
				}(i)
			}
			close(start)
			writers.Wait()
			close(results)
			created, conflicts := 0, 0
			for status := range results {
				switch status {
				case http.StatusCreated:
					created++
				case http.StatusPreconditionFailed:
					conflicts++
				default:
					t.Errorf("unexpected concurrent PUT status=%d", status)
				}
			}
			if created != 1 || conflicts != clients-1 {
				t.Fatalf("successful writes=%d conflicts=%d want=1,%d", created, conflicts, clients-1)
			}
		})
	}
}

func TestCanceledPutDoesNotTruncateFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("preserved"), 0600); err != nil {
		t.Fatal(err)
	}
	server, err := NewWebDAVServer(root, "/webdav", "owner", "secret", PermReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequest(http.MethodPut, "http://share.example/webdav/file.txt", strings.NewReader("replacement")).WithContext(ctx)
	r.SetBasicAuth("owner", "secret")
	w := httptest.NewRecorder()
	server.ServeHTTP(w, r)
	if w.Code != http.StatusRequestTimeout {
		t.Fatalf("canceled PUT status=%d", w.Code)
	}
	data, err := os.ReadFile(filepath.Join(root, "file.txt"))
	if err != nil || string(data) != "preserved" {
		t.Fatalf("canceled PUT truncated file: %q, %v", data, err)
	}
}

func TestMatchesETagList(t *testing.T) {
	for _, tc := range []struct {
		header, current string
		weak, want      bool
	}{
		{`"current"`, `"current"`, false, true},
		{`W/"current"`, `"current"`, false, false},
		{`W/"current"`, `"current"`, true, true},
		{`"other", "current"`, `"current"`, false, true},
		{`"has,comma"`, `"has,comma"`, false, true},
		{" * ", `"current"`, false, true},
		{"*", "", false, false},
		{"current", `"current"`, false, false},
		{`"current"garbage`, `"current"`, false, false},
	} {
		if got := matchesETagList(tc.header, tc.current, tc.weak); got != tc.want {
			t.Errorf("matchesETagList(%q, %q, %v)=%v want=%v", tc.header, tc.current, tc.weak, got, tc.want)
		}
	}
}
