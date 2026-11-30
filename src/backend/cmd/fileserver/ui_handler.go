package fileserver

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"
)

// static holds the web UI (login + browser) and its shared assets. The pages
// use the same design tokens as the public ProxVN site but are fully
// self-contained, because a file share runs on the user's machine.
//
//go:embed static
var staticFS embed.FS

var (
	loginHTML  = mustRead("static/login.html")
	browseHTML = mustRead("static/browse.html")
	assetFS    = mustSub("static")
)

func mustRead(name string) []byte {
	b, err := staticFS.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return b
}

func mustSub(dir string) http.Handler {
	sub, err := fs.Sub(staticFS, dir)
	if err != nil {
		panic(err)
	}
	return http.StripPrefix("/assets/", http.FileServer(http.FS(sub)))
}

// pageCSP only allows our own scripts; fonts come from Google Fonts like the
// public site. Media/PDF previews load from /webdav on the same origin.
const pageCSP = "default-src 'self'; script-src 'self'; style-src 'self' https://fonts.googleapis.com; " +
	"font-src 'self' https://fonts.gstatic.com; img-src 'self' data: blob:; media-src 'self' blob:; " +
	"frame-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// UIHandler quản lý các trang web UI
type UIHandler struct {
	sessionMgr *SessionManager
	// Perms is reported to the browser so read-only shares hide write actions.
	// The WebDAV layer enforces it regardless.
	Perms Permissions
}

// NewUIHandler tạo UI handler mới
func NewUIHandler(sessionMgr *SessionManager) *UIHandler {
	return &UIHandler{sessionMgr: sessionMgr, Perms: PermReadWrite}
}

// ServeHTTP handles UI requests
func (h *UIHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")

	if strings.HasPrefix(path, "/assets/") {
		if strings.HasSuffix(path, "/") || strings.HasSuffix(path, ".html") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		assetFS.ServeHTTP(w, r)
		return
	}

	switch path {
	case "/", "/login":
		h.serveLogin(w, r)
	case "/browse":
		h.serveBrowse(w, r)
	case "/favicon.ico":
		http.Redirect(w, r, "/assets/logo.svg", http.StatusMovedPermanently)
	case "/api/login":
		HandleLogin(h.sessionMgr)(w, r)
	case "/api/logout":
		HandleLogout(h.sessionMgr)(w, r)
	case "/api/info":
		h.serveInfo(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (h *UIHandler) loggedIn(r *http.Request) bool {
	cookie, err := r.Cookie("proxvn_session")
	return err == nil && h.sessionMgr.ValidateSession(cookie.Value)
}

func writePage(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", pageCSP)
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	_, _ = w.Write(body)
}

// serveLogin serves the login page
func (h *UIHandler) serveLogin(w http.ResponseWriter, r *http.Request) {
	if h.loggedIn(r) {
		http.Redirect(w, r, "/browse", http.StatusSeeOther)
		return
	}
	writePage(w, loginHTML)
}

// serveBrowse serves the file browser page (requires authentication)
func (h *UIHandler) serveBrowse(w http.ResponseWriter, r *http.Request) {
	if !h.loggedIn(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	writePage(w, browseHTML)
}

// serveInfo tells the browser UI what the share allows.
func (h *UIHandler) serveInfo(w http.ResponseWriter, r *http.Request) {
	if !h.loggedIn(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"perms": h.Perms.String(),
		"read":  h.Perms.HasRead(),
		"write": h.Perms.HasWrite(),
	})
}
