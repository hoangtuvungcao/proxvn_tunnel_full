package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"proxvn/backend/internal/tunnel"
)

// siteGeneration bumps whenever site settings change so cached HTML (which
// embeds verification tags) is rebuilt.
var siteGeneration atomic.Uint64

// staticSite serves the landing page, docs, admin SPA and downloads.
// Text assets are templated (domain placeholders), pre-gzipped and cached in
// memory, so serving the site costs almost no CPU.
type staticSite struct {
	s        *server
	root     string
	binDir   string
	mu       sync.RWMutex
	cache    map[string]*cachedFile
	pageList []string
}

type cachedFile struct {
	mod   time.Time
	gen   uint64
	ctype string
	raw   []byte
	gz    []byte
	etag  string
}

func firstExistingDir(cands ...string) string {
	for _, c := range cands {
		if c == "" {
			continue
		}
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			abs, _ := filepath.Abs(c)
			return abs
		}
	}
	return ""
}

func newStaticSite(s *server) *staticSite {
	root := firstExistingDir(s.cfg.Server.FrontendDir, "frontend", "../frontend", "src/frontend", "../../frontend")
	bin := firstExistingDir(s.cfg.Server.BinDir, "bin", "../bin", "../../bin", "../../../bin")
	if root == "" {
		root = "frontend"
	}
	st := &staticSite{s: s, root: root, binDir: bin, cache: make(map[string]*cachedFile)}
	log.Printf("[site] frontend: %s, downloads: %s", root, bin)
	return st
}

var textExt = map[string]bool{
	".html": true, ".css": true, ".js": true, ".json": true, ".svg": true, ".txt": true,
	".xml": true, ".sh": true, ".ps1": true, ".webmanifest": true, ".md": true,
}

var templExt = map[string]bool{".html": true, ".sh": true, ".ps1": true, ".js": true, ".json": true, ".txt": true, ".webmanifest": true, ".xml": true}

func (st *staticSite) replacements() *strings.Replacer {
	site := st.s.siteDomain()
	if site == "" {
		site = "localhost"
	}
	httpDomain := st.s.httpBaseDomain()
	if httpDomain == "" {
		httpDomain = site
	}
	return strings.NewReplacer(
		"__SITE_DOMAIN__", site,
		"__HTTP_DOMAIN__", httpDomain,
		"__TUNNEL_HOST__", st.s.tunnelHost(),
		"__TUNNEL_PORT__", strconv.Itoa(st.s.listenPort+1),
		"__PUBLIC_IP__", st.s.publicHost,
		"__VERSION__", tunnel.Version,
		"__YEAR__", strconv.Itoa(time.Now().Year()),
		"__CERT_PIN__", st.s.controlCertPin(),
	)
}

func (st *staticSite) headInjection() string {
	set := siteStore.get()
	var b strings.Builder
	if v := strings.TrimSpace(set.GoogleVerification); v != "" {
		fmt.Fprintf(&b, `<meta name="google-site-verification" content="%s">`, htmlAttr(v))
	}
	if v := strings.TrimSpace(set.BingVerification); v != "" {
		fmt.Fprintf(&b, `<meta name="msvalidate.01" content="%s">`, htmlAttr(v))
	}
	if set.AdsEnabled && set.AdsenseClient != "" {
		fmt.Fprintf(&b, `<meta name="google-adsense-account" content="%s">`, htmlAttr(set.AdsenseClient))
	}
	return b.String()
}

func htmlAttr(s string) string {
	return strings.NewReplacer(`"`, "", "<", "", ">", "", "&", "").Replace(s)
}

func (st *staticSite) load(file string, info os.FileInfo) (*cachedFile, error) {
	gen := siteGeneration.Load()
	st.mu.RLock()
	cf := st.cache[file]
	st.mu.RUnlock()
	if cf != nil && cf.mod.Equal(info.ModTime()) && cf.gen == gen {
		return cf, nil
	}
	raw, err := os.ReadFile(file) // #nosec G304 -- path is cleaned and rooted
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(file))
	if templExt[ext] {
		raw = []byte(st.replacements().Replace(string(raw)))
	}
	if ext == ".html" {
		if inj := st.headInjection(); inj != "" {
			raw = bytes.Replace(raw, []byte("</head>"), []byte(inj+"</head>"), 1)
		}
	}
	ctype := mime.TypeByExtension(ext)
	switch ext {
	case ".sh", ".ps1", ".md", ".txt":
		ctype = "text/plain; charset=utf-8"
	case ".webmanifest":
		ctype = "application/manifest+json"
	case ".js":
		ctype = "text/javascript; charset=utf-8"
	case ".html":
		ctype = "text/html; charset=utf-8"
	}
	sum := sha256.Sum256(raw)
	cf = &cachedFile{mod: info.ModTime(), gen: gen, ctype: ctype, raw: raw, etag: `"` + hex.EncodeToString(sum[:8]) + `"`}
	if len(raw) > 512 {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		_, _ = zw.Write(raw)
		_ = zw.Close()
		cf.gz = buf.Bytes()
	}
	st.mu.Lock()
	st.cache[file] = cf
	st.mu.Unlock()
	return cf, nil
}

func (st *staticSite) serveText(w http.ResponseWriter, r *http.Request, file string, info os.FileInfo, cacheCtl string, status int) {
	cf, err := st.load(file, info)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", cf.ctype)
	h.Set("Cache-Control", cacheCtl)
	h.Set("ETag", cf.etag)
	h.Set("Vary", "Accept-Encoding")
	if status == http.StatusOK && r.Header.Get("If-None-Match") == cf.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	body := cf.raw
	if cf.gz != nil && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		body = cf.gz
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

func (st *staticSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	p := r.URL.Path

	switch p {
	case "/robots.txt":
		st.robots(w)
		return
	case "/sitemap.xml":
		st.sitemap(w)
		return
	case "/ads.txt":
		st.adsTxt(w)
		return
	}

	if strings.HasPrefix(p, "/bin/") || strings.HasPrefix(p, "/downloads/") {
		st.download(w, r, strings.TrimPrefix(strings.TrimPrefix(p, "/bin/"), "/downloads/"))
		return
	}

	// Legacy / friendly aliases for the console.
	switch p {
	case "/admin", "/admin/", "/account", "/account/", "/dashboard", "/dashboard/", "/login", "/console":
		http.Redirect(w, r, "/console/", http.StatusMovedPermanently)
		return
	}
	// Console SPA: strict CSP (no third-party scripts at all).
	if strings.HasPrefix(p, "/console/") {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src https://fonts.gstatic.com; script-src 'self'; connect-src 'self' wss: ws:; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.Header().Set("X-Frame-Options", "DENY")
		if p != "/console/" && !strings.Contains(path.Base(p), ".") {
			p = "/console/" // SPA fallback
		}
	}

	file, info, ok := st.resolve(p)
	if !ok {
		st.notFound(w, r)
		return
	}
	ext := strings.ToLower(filepath.Ext(file))
	cacheCtl := "public, max-age=86400"
	switch {
	case ext == ".html":
		cacheCtl = "public, max-age=300, stale-while-revalidate=3600"
	case strings.HasPrefix(p, "/assets/") && r.URL.Query().Get("v") != "":
		cacheCtl = "public, max-age=31536000, immutable"
	case ext == ".sh" || ext == ".ps1":
		cacheCtl = "public, max-age=300"
	}
	if strings.HasPrefix(p, "/console/") {
		cacheCtl = "no-cache"
	}
	if textExt[ext] {
		st.serveText(w, r, file, info, cacheCtl, http.StatusOK)
		return
	}
	w.Header().Set("Cache-Control", cacheCtl)
	http.ServeFile(w, r, file)
}

// resolve maps a URL path to a file under root (clean URLs supported).
func (st *staticSite) resolve(p string) (string, os.FileInfo, bool) {
	clean := path.Clean("/" + p)
	if strings.Contains(clean, "/.") { // hidden files
		return "", nil, false
	}
	base := filepath.Join(st.root, filepath.FromSlash(clean))
	if !strings.HasPrefix(base, st.root) {
		return "", nil, false
	}
	cands := []string{base}
	if strings.HasSuffix(p, "/") || clean == "/" {
		cands = []string{filepath.Join(base, "index.html")}
	} else if filepath.Ext(base) == "" {
		cands = append(cands, base+".html", filepath.Join(base, "index.html"))
	}
	for _, c := range cands {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c, info, true
		}
	}
	return "", nil, false
}

func (st *staticSite) notFound(w http.ResponseWriter, r *http.Request) {
	f := filepath.Join(st.root, "404.html")
	if info, err := os.Stat(f); err == nil {
		st.serveText(w, r, f, info, "no-cache", http.StatusNotFound)
		return
	}
	http.NotFound(w, r)
}

func (st *staticSite) download(w http.ResponseWriter, r *http.Request, rel string) {
	if st.binDir == "" {
		st.notFound(w, r)
		return
	}
	clean := path.Clean("/" + rel)
	file := filepath.Join(st.binDir, filepath.FromSlash(clean))
	if !strings.HasPrefix(file, st.binDir) || strings.Contains(clean, "/.") {
		st.notFound(w, r)
		return
	}
	info, err := os.Stat(file)
	if err != nil || info.IsDir() || strings.HasSuffix(file, ".env") || strings.Contains(filepath.Base(file), ".env") {
		st.notFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("X-Robots-Tag", "noindex")
	if !strings.HasSuffix(file, ".txt") && !strings.HasSuffix(file, ".json") && !strings.HasSuffix(file, ".example") {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(file)))
	}
	http.ServeFile(w, r, file)
}

func (st *staticSite) robots(w http.ResponseWriter) {
	site := st.s.siteDomain()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	fmt.Fprintf(w, "User-agent: *\nAllow: /\nDisallow: /console/\nDisallow: /api/\nDisallow: /bin/\n\nSitemap: https://%s/sitemap.xml\n", site)
}

func (st *staticSite) sitemap(w http.ResponseWriter) {
	site := st.s.siteDomain()
	var pages []struct {
		loc string
		mod time.Time
		pri string
	}
	_ = filepath.Walk(st.root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(st.root, p)
		rel = filepath.ToSlash(rel)
		if info.IsDir() {
			if rel != "." && (rel == "console" || rel == "assets" || strings.HasPrefix(rel, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".html") || rel == "404.html" {
			return nil
		}
		loc := "/" + strings.TrimSuffix(rel, ".html")
		pri := "0.7"
		switch {
		case rel == "index.html":
			loc, pri = "/", "1.0"
		case strings.HasSuffix(rel, "/index.html"):
			loc, pri = "/"+strings.TrimSuffix(rel, "index.html"), "0.9"
		case strings.HasPrefix(rel, "docs/") || strings.HasPrefix(rel, "blog/"):
			pri = "0.8"
		case rel == "privacy.html" || rel == "terms.html":
			pri = "0.3"
		}
		pages = append(pages, struct {
			loc string
			mod time.Time
			pri string
		}{loc, info.ModTime(), pri})
		return nil
	})
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">` + "\n")
	for _, pg := range pages {
		en := strings.TrimPrefix(pg.loc, "/vi")
		if en == "" {
			en = "/"
		}
		vi := "/vi" + en
		fmt.Fprintf(&b, "  <url><loc>https://%[1]s%[2]s</loc><lastmod>%[3]s</lastmod><priority>%[4]s</priority>"+
			`<xhtml:link rel="alternate" hreflang="en" href="https://%[1]s%[5]s"/><xhtml:link rel="alternate" hreflang="vi" href="https://%[1]s%[6]s"/></url>`+"\n",
			site, pg.loc, pg.mod.Format("2006-01-02"), pg.pri, en, vi)
	}
	b.WriteString("</urlset>\n")
	_, _ = w.Write([]byte(b.String()))
}

func (st *staticSite) adsTxt(w http.ResponseWriter) {
	set := siteStore.get()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	var lines []string
	if c := strings.TrimPrefix(set.AdsenseClient, "ca-"); c != "" {
		lines = append(lines, fmt.Sprintf("google.com, %s, DIRECT, f08c47fec0942fa0", c))
	}
	for _, l := range strings.Split(set.AdsTxt, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		lines = []string{"# ads.txt — chưa cấu hình (Admin → Quảng cáo)"}
	}
	_, _ = w.Write([]byte(strings.Join(lines, "\n") + "\n"))
}

// certPinFromFile returns the SHA-256 fingerprint of the first PEM cert.
func certPinFromFile(file string) string {
	b, err := os.ReadFile(file) // #nosec G304 -- operator-provided path
	if err != nil {
		return ""
	}
	blk, _ := pem.Decode(b)
	if blk == nil {
		return ""
	}
	sum := sha256.Sum256(blk.Bytes)
	return hex.EncodeToString(sum[:])
}
