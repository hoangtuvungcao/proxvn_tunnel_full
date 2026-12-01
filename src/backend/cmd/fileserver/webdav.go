package fileserver

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/webdav"
)

const (
	maxConcurrentUploads = 32
	maxUploadDuration    = 15 * time.Minute
)

// WebDAVServer quản lý WebDAV file server
type WebDAVServer struct {
	handler    *webdav.Handler
	root       string
	username   string
	password   string
	perms      Permissions
	sessionMgr *SessionManager
	filesystem *rootedFS
	wrapped    http.Handler
	mutationMu sync.Mutex
	uploads    chan struct{}
}

// NewWebDAVServer tạo WebDAV server mới
func NewWebDAVServer(root, prefix, username, password string, perms Permissions) (*WebDAVServer, error) {
	if strings.TrimSpace(username) == "" || strings.TrimSpace(password) == "" {
		return nil, errors.New("tên đăng nhập và mật khẩu chia sẻ không được để trống")
	}
	// Validate root path
	root = NormalizePath(root)
	if !PathExists(root) {
		return nil, fmt.Errorf("đường dẫn không tồn tại: %s", root)
	}

	if !IsDirectory(root) {
		return nil, fmt.Errorf("đường dẫn không phải là thư mục: %s", root)
	}

	// Open the root once so operations cannot escape through symbolic links or
	// a concurrent rename of a parent directory.
	rootHandle, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("không thể mở thư mục chia sẻ: %w", err)
	}
	filesystem := &rootedFS{root: rootHandle}

	// Create WebDAV handler
	handler := &webdav.Handler{
		Prefix:     prefix,
		FileSystem: filesystem,
		LockSystem: webdav.NewMemLS(),
		// Logger disabled to prevent spam for normal "file not found" errors
		// (e.g. .hidden, autocomplete paths checked by file managers)
		Logger: func(r *http.Request, err error) {
			// Only log critical errors, not "file not found" which is normal
			// if err != nil && !os.IsNotExist(err) {
			if err != nil && r.Method != "PROPFIND" { // PROPFIND often "fails" naturally on hidden files
				// #nosec G706
				log.Printf("[WebDAV] %s %q - Error: %q", r.Method, r.URL.Path, err.Error())
			}
		},
	}

	// Create session manager with username and password
	sessionMgr := NewSessionManager(username, password)

	server := &WebDAVServer{
		handler:    handler,
		root:       root,
		username:   username,
		password:   password,
		perms:      perms,
		sessionMgr: sessionMgr,
		filesystem: filesystem,
		uploads:    make(chan struct{}, maxConcurrentUploads),
	}
	server.wrapped = PasswordAuthMiddleware(sessionMgr)(PermissionMiddleware(perms)(http.HandlerFunc(server.serveWebDAV)))
	return server, nil
}

func (s *WebDAVServer) serveWebDAV(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPut {
		s.servePut(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, "PROPFIND":
		// Downloads and directory listings do not serialize behind uploads.
	default:
		// Keep namespace changes in one critical section.
		// A single namespace lock also covers symlink aliases and directory
		// DELETE/MOVE/COPY operations that cannot be guarded by a lexical path.
		s.mutationMu.Lock()
		defer s.mutationMu.Unlock()
	}
	if r.Context().Err() != nil {
		http.Error(w, "Request canceled", http.StatusRequestTimeout)
		return
	}
	s.handler.ServeHTTP(w, r)
}

func (s *WebDAVServer) servePut(w http.ResponseWriter, r *http.Request) {
	if r.Context().Err() != nil {
		http.Error(w, "Request canceled", http.StatusRequestTimeout)
		return
	}
	if !strings.HasPrefix(r.URL.Path, s.handler.Prefix) {
		http.NotFound(w, r)
		return
	}
	if !s.checkPutConditions(w, r) {
		return
	}
	select {
	case s.uploads <- struct{}{}:
		defer func() { <-s.uploads }()
	default:
		w.Header().Set("Retry-After", "5")
		http.Error(w, "Too many uploads in progress", http.StatusServiceUnavailable)
		return
	}
	// Receive bytes without holding the namespace lock. A stalled sender must
	// not stop DELETE/MOVE/MKCOL or completed uploads from making progress.
	deadline := http.NewResponseController(w)
	if err := deadline.SetReadDeadline(time.Now().Add(maxUploadDuration)); err == nil {
		defer func() { _ = deadline.SetReadDeadline(time.Time{}) }()
	}
	upload, err := s.filesystem.stageUpload(strings.TrimPrefix(r.URL.Path, s.handler.Prefix))
	if err != nil {
		status := http.StatusForbidden
		if os.IsNotExist(err) {
			status = http.StatusConflict
		}
		http.Error(w, "Cannot create upload", status)
		return
	}
	defer upload.cleanup()
	written, err := io.Copy(upload.file, r.Body)
	if err == nil && r.ContentLength >= 0 && written != r.ContentLength {
		err = io.ErrUnexpectedEOF
	}
	if err != nil || r.Context().Err() != nil {
		status := http.StatusBadRequest
		var timeout net.Error
		if r.Context().Err() != nil || (errors.As(err, &timeout) && timeout.Timeout()) {
			status = http.StatusRequestTimeout
		}
		http.Error(w, "Upload interrupted; original file preserved", status)
		return
	}
	if err := upload.file.Sync(); err != nil {
		http.Error(w, "Cannot save upload", http.StatusInsufficientStorage)
		return
	}

	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	if r.Context().Err() != nil {
		http.Error(w, "Request canceled", http.StatusRequestTimeout)
		return
	}
	// Recheck after receiving the whole body: another writer may have committed
	// while it streamed. The upstream handler still validates WebDAV lock tokens.
	if !s.checkPutConditions(w, r) {
		return
	}
	handler := *s.handler
	handler.FileSystem = &atomicPutFS{rootedFS: s.filesystem, upload: upload}
	request := r.Clone(r.Context())
	request.Body, request.ContentLength, request.GetBody = http.NoBody, 0, nil
	handler.ServeHTTP(w, request)
}

func (s *WebDAVServer) checkPutConditions(w http.ResponseWriter, r *http.Request) bool {
	ifMatch := strings.Join(r.Header.Values("If-Match"), ",")
	ifNoneMatch := strings.Join(r.Header.Values("If-None-Match"), ",")
	if ifMatch == "" && ifNoneMatch == "" {
		return true
	}
	if !strings.HasPrefix(r.URL.Path, s.handler.Prefix) {
		http.NotFound(w, r)
		return false
	}
	name := strings.TrimPrefix(r.URL.Path, s.handler.Prefix)
	info, err := s.filesystem.Stat(r.Context(), name)
	if err != nil && !os.IsNotExist(err) {
		http.Error(w, "Cannot access file", http.StatusForbidden)
		return false
	}
	etag := ""
	if err == nil {
		// Keep this identical to x/net/webdav's default findETag so GET,
		// PROPFIND, successful PUT and conditional PUT share one validator.
		etag = fmt.Sprintf(`"%x%x"`, info.ModTime().UnixNano(), info.Size())
	}
	if (ifMatch != "" && !matchesETagList(ifMatch, etag, false)) ||
		(ifNoneMatch != "" && matchesETagList(ifNoneMatch, etag, true)) {
		if etag != "" {
			w.Header().Set("ETag", etag)
		}
		http.Error(w, "File changed or already exists", http.StatusPreconditionFailed)
		return false
	}
	return true
}

// If-Match uses strong comparison; If-None-Match also matches weak validators.
// Parse quoted tags instead of splitting on commas, which are valid in a tag.
func matchesETagList(header, current string, weak bool) bool {
	for {
		header = strings.TrimSpace(header)
		if header == "*" {
			return current != ""
		}
		candidate := header
		if strings.HasPrefix(candidate, "W/") {
			candidate = candidate[2:]
		}
		if len(candidate) < 2 || candidate[0] != '"' {
			return false
		}
		end := strings.IndexByte(candidate[1:], '"')
		if end < 0 {
			return false
		}
		end += 2
		for _, b := range []byte(candidate[1 : end-1]) {
			if b != 0x21 && (b < 0x23 || b == 0x7f) {
				return false
			}
		}
		tag := candidate[:end]
		remaining := strings.TrimSpace(candidate[end:])
		if remaining != "" && remaining[0] != ',' {
			return false
		}
		if current != "" && tag == strings.TrimPrefix(current, "W/") &&
			(weak || (header[0] == '"' && current[0] == '"')) {
			return true
		}
		if remaining == "" {
			return false
		}
		header = remaining[1:]
	}
}

// ServeHTTP handles WebDAV requests with authentication and permissions
func (s *WebDAVServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A shared HTML/SVG file must not execute with the browser UI's origin or
	// session privileges when it is opened directly or previewed in a frame.
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; base-uri 'none'; form-action 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	s.wrapped.ServeHTTP(w, r)
}

// Close releases the shared directory handle after the HTTP server stops.
func (s *WebDAVServer) Close() error {
	return s.filesystem.Close()
}

// GetRoot returns the root directory being shared
func (s *WebDAVServer) GetRoot() string {
	return s.root
}

// GetPermissions returns the permissions
func (s *WebDAVServer) GetPermissions() Permissions {
	return s.perms
}

// GetSessionManager returns the session manager
func (s *WebDAVServer) GetSessionManager() *SessionManager {
	return s.sessionMgr
}
