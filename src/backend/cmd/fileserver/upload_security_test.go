package fileserver

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestWebDAVConstructorRejectsBlankCredentials(t *testing.T) {
	for _, credentials := range [][2]string{{"", "secret"}, {"owner", ""}, {" \t", "secret"}, {"owner", " \n\t"}} {
		server, err := NewWebDAVServer(t.TempDir(), "/webdav", credentials[0], credentials[1], PermReadWrite)
		if err == nil {
			_ = server.Close()
			t.Fatal("blank share credentials accepted")
		}
	}
}

type interruptedUploadReader struct {
	read bool
}

func (r *interruptedUploadReader) Read(buffer []byte) (int, error) {
	if r.read {
		return 0, io.ErrUnexpectedEOF
	}
	r.read = true
	return copy(buffer, "partial upload"), nil
}

func TestInterruptedPutPreservesOriginalAndRemovesStaging(t *testing.T) {
	for _, existing := range []bool{false, true} {
		name := "new file"
		if existing {
			name = "overwrite"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			const original = "the complete original must survive"
			path := filepath.Join(root, "file.txt")
			if existing {
				if err := os.WriteFile(path, []byte(original), 0o640); err != nil {
					t.Fatal(err)
				}
			}
			server, err := NewWebDAVServer(root, "/webdav", "owner", "secret", PermReadWrite)
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			r := httptest.NewRequest(http.MethodPut, "http://share.example/webdav/file.txt", &interruptedUploadReader{})
			r.SetBasicAuth("owner", "secret")
			w := httptest.NewRecorder()
			server.ServeHTTP(w, r)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("interrupted upload status=%d body=%s", w.Code, w.Body)
			}
			data, err := os.ReadFile(path)
			if existing && (err != nil || string(data) != original) {
				t.Fatalf("interrupted upload corrupted original: %q %v", data, err)
			}
			if !existing && !os.IsNotExist(err) {
				t.Fatalf("interrupted upload created target: %q %v", data, err)
			}
			entries, err := os.ReadDir(root)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if strings.HasPrefix(entry.Name(), uploadTempPrefix) {
					t.Fatalf("failed upload left temporary data: %s", entry.Name())
				}
			}
		})
	}
}

type pausedUploadReader struct {
	started chan struct{}
	resume  chan struct{}
	once    sync.Once
	data    *strings.Reader
}

func (r *pausedUploadReader) Read(buffer []byte) (int, error) {
	r.once.Do(func() { close(r.started) })
	<-r.resume
	return r.data.Read(buffer)
}

func TestSlowPutDoesNotBlockOtherMutationsAndRechecksPreconditions(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	server, err := NewWebDAVServer(root, "/webdav", "owner", "secret", PermReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	etag := conditionalRequest(t, server, http.MethodGet, "file.txt", "", "", "").Header().Get("ETag")
	body := &pausedUploadReader{started: make(chan struct{}), resume: make(chan struct{}), data: strings.NewReader("stale slow replacement")}
	var release sync.Once
	unblock := func() { release.Do(func() { close(body.resume) }) }
	defer unblock()
	request := httptest.NewRequest(http.MethodPut, "http://share.example/webdav/file.txt", body)
	request.SetBasicAuth("owner", "secret")
	request.Header.Set("If-Match", etag)
	response := httptest.NewRecorder()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		server.ServeHTTP(response, request)
	}()
	select {
	case <-body.started:
	case <-time.After(2 * time.Second):
		t.Fatal("slow upload did not start")
	}

	// The staging file cannot be downloaded or listed even by an authenticated
	// visitor while it contains a partial body.
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	temporary := ""
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), uploadTempPrefix) {
			temporary = entry.Name()
		}
	}
	if temporary == "" {
		t.Fatal("upload was not staged beside its target")
	}
	get := conditionalRequest(t, server, http.MethodGet, temporary, "", "", "")
	if get.Code == http.StatusOK {
		t.Fatal("in-flight upload is downloadable")
	}
	listing := conditionalRequest(t, server, "PROPFIND", "", "", "Depth", "1")
	if listing.Code != http.StatusMultiStatus || bytes.Contains(listing.Body.Bytes(), []byte(uploadTempPrefix)) {
		t.Fatalf("in-flight upload exposed in directory listing: %d %s", listing.Code, listing.Body)
	}

	otherFinished := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		otherFinished <- conditionalRequest(t, server, http.MethodPut, "file.txt", "concurrent completed save", "", "")
	}()
	select {
	case other := <-otherFinished:
		if other.Code != http.StatusCreated {
			t.Fatalf("unrelated completed write failed: %d %s", other.Code, other.Body)
		}
	case <-time.After(2 * time.Second):
		unblock()
		<-finished
		t.Fatal("slow upload blocked another mutation")
	}
	unblock()
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("released upload did not finish")
	}
	if response.Code != http.StatusPreconditionFailed {
		t.Fatalf("stale streamed write ignored changed ETag: %d %s", response.Code, response.Body)
	}
	data, err := os.ReadFile(filepath.Join(root, "file.txt"))
	if err != nil || string(data) != "concurrent completed save" {
		t.Fatalf("stale upload overwrote concurrent save: %q %v", data, err)
	}
}

func TestPutPreservesModeAndHonorsWebDAVLocks(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "file.txt")
	if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	server, err := NewWebDAVServer(root, "/webdav", "owner", "secret", PermReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	lock := conditionalRequest(t, server, "LOCK", "file.txt", `<?xml version="1.0" encoding="utf-8"?><D:lockinfo xmlns:D="DAV:"><D:lockscope><D:exclusive/></D:lockscope><D:locktype><D:write/></D:locktype></D:lockinfo>`, "Content-Type", "application/xml")
	if lock.Code != http.StatusOK || lock.Header().Get("Lock-Token") == "" {
		t.Fatalf("lock failed: %d %s", lock.Code, lock.Body)
	}
	blocked := conditionalRequest(t, server, http.MethodPut, "file.txt", "blocked", "", "")
	if blocked.Code != 423 {
		t.Fatalf("PUT bypassed WebDAV lock: %d %s", blocked.Code, blocked.Body)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "original" {
		t.Fatalf("locked PUT changed file: %q %v", data, err)
	}
	allowed := conditionalRequest(t, server, http.MethodPut, "file.txt", "allowed", "If", "("+lock.Header().Get("Lock-Token")+")")
	if allowed.Code != http.StatusCreated {
		t.Fatalf("PUT with lock token failed: %d %s", allowed.Code, allowed.Body)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("atomic replacement lost permissions: info=%v err=%v", info, err)
	}
}

func TestPutRejectsShortBodyAndBoundsConcurrentUploads(t *testing.T) {
	root := t.TempDir()
	server, err := NewWebDAVServer(root, "/webdav", "owner", "secret", PermReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	r := httptest.NewRequest(http.MethodPut, "http://share.example/webdav/file.txt", strings.NewReader("short"))
	r.ContentLength = 100
	r.SetBasicAuth("owner", "secret")
	w := httptest.NewRecorder()
	server.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("short request body committed: %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(root, "file.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("short body created target: %v", err)
	}
	for i := 0; i < maxConcurrentUploads; i++ {
		server.uploads <- struct{}{}
	}
	w = conditionalRequest(t, server, http.MethodPut, "file.txt", "not received", "", "")
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") == "" {
		t.Fatalf("upload concurrency not bounded: %d %s", w.Code, w.Body)
	}
}
