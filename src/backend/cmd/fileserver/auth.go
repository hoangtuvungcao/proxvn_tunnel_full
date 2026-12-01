package fileserver

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxSessionCount = 256
	maxLoginBody    = 16 << 10
	maxAuthPeers    = 1024
	maxAuthFailures = 5
	authFailWindow  = 5 * time.Minute
	authRetryDelay  = time.Minute
)

type authFailure struct {
	failures     int
	firstFailure time.Time
	lastSeen     time.Time
	blockedUntil time.Time
}

// Session quản lý phiên đăng nhập
type Session struct {
	Token     string
	CreatedAt time.Time
	ExpiresAt time.Time
}

// SessionManager quản lý các session
type SessionManager struct {
	mu       sync.RWMutex
	sessions map[string]*Session
	username string
	password string
	authMu   sync.Mutex
	// Login and WebDAV Basic authentication share one bounded failure budget.
	authFailures map[string]*authFailure
}

// NewSessionManager tạo session manager mới
func NewSessionManager(username, password string) *SessionManager {
	sm := &SessionManager{
		sessions:     make(map[string]*Session),
		username:     username,
		password:     password,
		authFailures: make(map[string]*authFailure),
	}

	return sm
}

// CreateSession tạo session mới
func (sm *SessionManager) CreateSession() (string, error) {
	// Generate random token
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.URLEncoding.EncodeToString(b)

	now := time.Now()
	session := &Session{
		Token:     token,
		CreatedAt: now,
		ExpiresAt: now.Add(24 * time.Hour), // 24 hours
	}

	sm.mu.Lock()
	var oldestToken string
	var oldestCreated time.Time
	for existingToken, existing := range sm.sessions {
		if !now.Before(existing.ExpiresAt) {
			delete(sm.sessions, existingToken)
			continue
		}
		if oldestToken == "" || existing.CreatedAt.Before(oldestCreated) {
			oldestToken, oldestCreated = existingToken, existing.CreatedAt
		}
	}
	if len(sm.sessions) >= maxSessionCount {
		delete(sm.sessions, oldestToken)
	}
	sm.sessions[token] = session
	sm.mu.Unlock()

	return token, nil
}

// ValidateSession kiểm tra session có hợp lệ không
func (sm *SessionManager) ValidateSession(token string) bool {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	session, exists := sm.sessions[token]
	if !exists {
		return false
	}

	// Check if expired
	if !time.Now().Before(session.ExpiresAt) {
		return false
	}

	return true
}

// DeleteSession xóa session
func (sm *SessionManager) DeleteSession(token string) {
	sm.mu.Lock()
	delete(sm.sessions, token)
	sm.mu.Unlock()
}

// ValidatePassword kiểm tra password (constant-time comparison)
func (sm *SessionManager) ValidatePassword(password string) bool {
	return subtle.ConstantTimeCompare([]byte(sm.password), []byte(password)) == 1
}

// ValidateCredentials kiểm tra cả username và password (constant-time comparison)
func (sm *SessionManager) ValidateCredentials(username, password string) bool {
	usernameMatch := subtle.ConstantTimeCompare([]byte(sm.username), []byte(username)) == 1
	passwordMatch := subtle.ConstantTimeCompare([]byte(sm.password), []byte(password)) == 1
	return usernameMatch && passwordMatch
}

// authPeerKey only accepts the visitor identity written by our loopback tunnel
// hop. The HTTPS proxy strips incoming aliases and writes both headers itself.
// Remote peers cannot select their throttle bucket with forwarding headers.
func authPeerKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer := net.ParseIP(strings.TrimSpace(host))
	if peer == nil {
		return "unknown"
	}
	if peer.IsLoopback() {
		real, forwarded := r.Header.Values("X-Real-IP"), r.Header.Values("X-Forwarded-For")
		if len(real) == 1 && len(forwarded) == 1 {
			realIP := net.ParseIP(strings.TrimSpace(real[0]))
			forwardedIP := net.ParseIP(strings.TrimSpace(forwarded[0]))
			if realIP != nil && forwardedIP != nil && realIP.Equal(forwardedIP) {
				return realIP.String()
			}
		}
	}
	return peer.String()
}

func (sm *SessionManager) authRetryAfterLocked(key string, now time.Time) time.Duration {
	failure := sm.authFailures[key]
	if failure == nil {
		return 0
	}
	if !failure.blockedUntil.IsZero() {
		if now.Before(failure.blockedUntil) {
			failure.lastSeen = now
			return failure.blockedUntil.Sub(now)
		}
		delete(sm.authFailures, key)
		return 0
	}
	if !now.Before(failure.firstFailure.Add(authFailWindow)) {
		delete(sm.authFailures, key)
	}
	return 0
}

func (sm *SessionManager) authRetryAfter(r *http.Request) time.Duration {
	sm.authMu.Lock()
	defer sm.authMu.Unlock()
	return sm.authRetryAfterLocked(authPeerKey(r), time.Now())
}

func (sm *SessionManager) authenticatePassword(r *http.Request, username, password string) (bool, time.Duration) {
	key := authPeerKey(r)
	sm.authMu.Lock()
	defer sm.authMu.Unlock()
	now := time.Now()
	if retry := sm.authRetryAfterLocked(key, now); retry > 0 {
		return false, retry
	}
	if sm.ValidateCredentials(username, password) {
		delete(sm.authFailures, key)
		return true, 0
	}

	failure := sm.authFailures[key]
	if failure == nil {
		if len(sm.authFailures) >= maxAuthPeers {
			// Expire old entries and otherwise evict the least recently used peer.
			var oldestKey string
			var oldest time.Time
			for peer, entry := range sm.authFailures {
				if (!entry.blockedUntil.IsZero() && !now.Before(entry.blockedUntil)) ||
					(entry.blockedUntil.IsZero() && !now.Before(entry.firstFailure.Add(authFailWindow))) {
					delete(sm.authFailures, peer)
					continue
				}
				if oldestKey == "" || entry.lastSeen.Before(oldest) {
					oldestKey, oldest = peer, entry.lastSeen
				}
			}
			if len(sm.authFailures) >= maxAuthPeers {
				delete(sm.authFailures, oldestKey)
			}
		}
		failure = &authFailure{firstFailure: now}
		sm.authFailures[key] = failure
	}
	failure.failures++
	failure.lastSeen = now
	if failure.failures >= maxAuthFailures {
		failure.blockedUntil = now.Add(authRetryDelay)
		return false, authRetryDelay
	}
	return false, 0
}

func writeAuthThrottle(w http.ResponseWriter, retry time.Duration) {
	seconds := (retry + time.Second - 1) / time.Second
	if seconds < 1 {
		seconds = 1
	}
	w.Header().Set("Retry-After", strconv.FormatInt(int64(seconds), 10))
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, "Too many authentication attempts. Try again later.", http.StatusTooManyRequests)
}

// PasswordAuthMiddleware middleware xác thực password
func PasswordAuthMiddleware(sessionMgr *SessionManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !safeRequestOrigin(r) {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}

			// Check session cookie first
			if cookie, err := r.Cookie("proxvn_session"); err == nil {
				if sessionMgr.ValidateSession(cookie.Value) {
					next.ServeHTTP(w, r)
					return
				}
			}

			// Existing bearer sessions remain usable during a password cooldown.
			if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
				if sessionMgr.ValidateSession(strings.TrimPrefix(auth, "Bearer ")) {
					next.ServeHTTP(w, r)
					return
				}
			}

			// Allow OPTIONS requests to pass through - required for some WebDAV clients
			// to discover server capabilities (DAV header) before authenticating.
			if r.Method == "OPTIONS" {
				next.ServeHTTP(w, r)
				return
			}

			// Check HTTP Basic Auth
			username, password, ok := r.BasicAuth()
			if ok {
				valid, retry := sessionMgr.authenticatePassword(r, username, password)
				if retry > 0 {
					writeAuthThrottle(w, retry)
					return
				}
				if valid {
					next.ServeHTTP(w, r)
					return
				}
			}

			// No valid authentication found
			w.Header().Set("WWW-Authenticate", `Basic realm="ProxVN File Share"`)
			// Add DAV header to 401 response to help clients identify this as a WebDAV share
			w.Header().Set("Dav", "1, 2")
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
		})
	}
}

// Browsers attach session cookies automatically. Reject cross-origin state
// changes while preserving non-browser WebDAV clients without Origin headers.
func safeRequestOrigin(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions || r.Method == "PROPFIND" {
		return true
	}
	if strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	host := r.Host
	// The tunnel rewrites Host for the local service but overwrites
	// X-Forwarded-Host with the public authority. Trust that header only on
	// the loopback hop used by the local fileserver, never from remote peers.
	peer, _, peerErr := net.SplitHostPort(r.RemoteAddr)
	if peerErr == nil {
		ip := net.ParseIP(peer)
		if ip != nil && ip.IsLoopback() {
			if forwarded := r.Header.Get("X-Forwarded-Host"); forwarded != "" {
				host = forwarded
			}
		}
	}
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") &&
		u.User == nil && u.RawQuery == "" && u.Fragment == "" && u.Path == "" &&
		strings.EqualFold(u.Host, host)
}

// SetSessionCookie sets session cookie
func SetSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	// Detect if on HTTPS
	secure := r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"

	// #nosec G124
	http.SetCookie(w, &http.Cookie{
		Name:     "proxvn_session",
		Value:    token,
		Path:     "/",
		MaxAge:   86400, // 24 hours
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearSessionCookie clears session cookie
func ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	// Detect if on HTTPS
	secure := r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"

	// #nosec G124
	http.SetCookie(w, &http.Cookie{
		Name:     "proxvn_session",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// HandleLogin xử lý đăng nhập
func HandleLogin(sessionMgr *SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !safeRequestOrigin(r) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if retry := sessionMgr.authRetryAfter(r); retry > 0 {
			writeAuthThrottle(w, retry)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxLoginBody)
		contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil {
			http.Error(w, "Bad request", http.StatusBadRequest)
			return
		}

		var username, password string
		switch contentType {
		case "application/x-www-form-urlencoded":
			err = r.ParseForm()
			username, password = r.PostForm.Get("username"), r.PostForm.Get("password")
		case "application/json":
			var jsonData struct {
				Username string `json:"username"`
				Password string `json:"password"`
			}
			decoder := json.NewDecoder(r.Body)
			err = decoder.Decode(&jsonData)
			if err == nil {
				var extra any
				if trailingErr := decoder.Decode(&extra); trailingErr != io.EOF {
					err = trailingErr
					if err == nil {
						err = errors.New("multiple JSON values")
					}
				}
			}
			username, password = jsonData.Username, jsonData.Password
		default:
			http.Error(w, "Unsupported content type", http.StatusUnsupportedMediaType)
			return
		}
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				http.Error(w, "Request body too large", http.StatusRequestEntityTooLarge)
			} else {
				http.Error(w, "Bad request", http.StatusBadRequest)
			}
			return
		}

		// Validate both username and password
		valid, retry := sessionMgr.authenticatePassword(r, username, password)
		if retry > 0 {
			writeAuthThrottle(w, retry)
			return
		}
		if !valid {
			http.Error(w, "Invalid credentials", http.StatusUnauthorized)
			return
		}

		// Create session
		token, err := sessionMgr.CreateSession()
		if err != nil {
			http.Error(w, "Failed to create session", http.StatusInternalServerError)
			return
		}

		// Set cookie
		SetSessionCookie(w, r, token)

		// Return success
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"success": true, "token": "%s"}`, token)
	}
}

// HandleLogout xử lý đăng xuất
func HandleLogout(sessionMgr *SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !safeRequestOrigin(r) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		// Get session cookie
		if cookie, err := r.Cookie("proxvn_session"); err == nil {
			sessionMgr.DeleteSession(cookie.Value)
		}

		// Clear cookie
		ClearSessionCookie(w, r)

		// Return success
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"success": true}`)
	}
}
