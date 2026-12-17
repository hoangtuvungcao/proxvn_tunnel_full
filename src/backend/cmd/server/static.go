package main

import (
	"bytes"
	"compress/gzip"
	"container/list"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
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

// generationSince records when this process first served a site generation.
// Settings changes and server restarts can change templated output without
// touching the file on disk, so Last-Modified must never predate them.
var generationSince struct {
	sync.Mutex
	gen uint64
	at  time.Time
}

func siteGenerationTime(gen uint64) time.Time {
	generationSince.Lock()
	defer generationSince.Unlock()
	if generationSince.at.IsZero() || generationSince.gen != gen {
		generationSince.gen = gen
		generationSince.at = time.Now().UTC().Truncate(time.Second)
	}
	return generationSince.at
}

// staticSite serves the landing page, docs, admin SPA and downloads.
// Text assets are templated (domain placeholders), pre-gzipped and cached in
// memory, so serving the site costs almost no CPU.
type staticSite struct {
	s          *server
	root       string
	binDir     string
	mu         sync.RWMutex
	loadMu     sync.Mutex
	cache      map[string]*cachedFile
	genMu      sync.Mutex
	genBuildMu sync.Mutex
	genVer     blogCacheVersion
	genCache   map[string]*list.Element
	genOrder   *list.List
	pageList   []string
}

type genCacheItem struct {
	key string
	cf  *cachedFile
}

type blogCacheVersion struct {
	siteGen uint64
	blogRev uint64
	rootMod int64
	enMod   int64
	viMod   int64
}

const maxGeneratedCacheEntries = 512

type cachedFile struct {
	mod          time.Time
	gen          uint64
	ctype        string
	raw          []byte
	gz           []byte
	etag         string
	lastModified time.Time // zero: send no Last-Modified
	dynamic      bool
	chromeParsed bool
	chromeOK     bool
	chromeHeader string
	chromeFooter string
}

func firstExistingDir(cands ...string) string {
	for _, c := range cands {
		if c == "" {
			continue
		}
		if st, err := os.Stat(c); err == nil && st.IsDir() { // #nosec G703 -- candidates are operator-configured paths and fixed startup fallbacks, never HTTP parameters or archive entries.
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

const consoleCSP = "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src https://fonts.gstatic.com; script-src 'self' https://static.cloudflareinsights.com; connect-src 'self' wss: ws: https://cloudflareinsights.com; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"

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
		"__TUNNEL_PORT__", strconv.Itoa(st.s.configuredTunnelPort()),
		"__PUBLIC_IP__", st.s.advertisedPublicHost(),
		"__VERSION__", tunnel.Version,
		"__YEAR__", strconv.Itoa(time.Now().Year()),
		"__CERT_PIN__", st.s.configuredCurrentCertPin(),
		"__SSH_P__", st.s.sshPortFlag(),
		"__SSH_FINGERPRINT__", sshFingerprintText(st.s.sshFingerprint()),
		"__SSH_STATE__", sshStateText(st.s.sshFingerprint()),
	)
}

func sshFingerprintText(fp string) string {
	if fp == "" {
		return "n/a"
	}
	return fp
}

// sshStateText drives the "SSH is not enabled on this server" notice on the
// SSH docs page ([data-ssh-state="off"] is shown, "on" is hidden by CSS).
func sshStateText(fp string) string {
	if fp == "" {
		return "off"
	}
	return "on"
}

func (st *staticSite) headInjection(set siteSettings) string {
	var b strings.Builder
	if v := strings.TrimSpace(set.GoogleVerification); v != "" {
		fmt.Fprintf(&b, `<meta name="google-site-verification" content="%s">`, htmlAttr(v))
	}
	if v := strings.TrimSpace(set.BingVerification); v != "" {
		fmt.Fprintf(&b, `<meta name="msvalidate.01" content="%s">`, htmlAttr(v))
	}
	if set.AdsEnabled && adsenseClientRE.MatchString(set.AdsenseClient) {
		fmt.Fprintf(&b, `<meta name="google-adsense-account" content="%s">`, htmlAttr(set.AdsenseClient))
	}
	// JSON encoding escapes HTML delimiters. This data block avoids an extra
	// request on every page and contains the same public fields as /api/public/site.
	if data, err := json.Marshal(publicSiteConfig(set)); err == nil {
		fmt.Fprintf(&b, `<script type="application/json" id="pv-site-config">%s</script>`, data)
	}
	return b.String()
}

var adPlaceholderRE = regexp.MustCompile(`<div class="ad-slot" data-ad="([a-z_]+)"></div>`)

// Reserve configured inventory in the initial HTML, before the async ad script
// runs. A delayed config request must not push article content down the page.
func reserveAdSlots(raw []byte, set siteSettings) []byte {
	if !set.AdsEnabled || !adsenseClientRE.MatchString(set.AdsenseClient) {
		return raw
	}
	return adPlaceholderRE.ReplaceAllFunc(raw, func(slot []byte) []byte {
		name := string(adPlaceholderRE.FindSubmatch(slot)[1])
		id := set.AdSlots[name]
		if !adSlotRE.MatchString(id) {
			return slot
		}
		return []byte(fmt.Sprintf(`<div class="ad-slot on" data-ad="%s" data-ad-slot-id="%s"></div>`, name, id))
	})
}

func htmlAttr(s string) string {
	return html.EscapeString(s)
}

func (st *staticSite) load(file string, info os.FileInfo) (*cachedFile, error) {
	ext := strings.ToLower(filepath.Ext(file))
	gen := uint64(0)
	if templExt[ext] {
		gen = siteGeneration.Load()
	}
	st.mu.RLock()
	cf := st.cache[file]
	st.mu.RUnlock()
	if cf != nil && cf.mod.Equal(info.ModTime()) && cf.gen == gen {
		return cf, nil
	}
	// Only cache misses need this lock. A burst of cold requests must not all
	// read, template and compress the same asset at the same time.
	st.loadMu.Lock()
	defer st.loadMu.Unlock()
	st.mu.RLock()
	cf = st.cache[file]
	st.mu.RUnlock()
	if cf != nil && cf.mod.Equal(info.ModTime()) && cf.gen == gen {
		return cf, nil
	}
	raw, err := os.ReadFile(file) // #nosec G304 -- path is cleaned and rooted
	if err != nil {
		return nil, err
	}
	dynamic := templExt[ext] && bytes.Contains(raw, []byte("__"))
	if templExt[ext] {
		raw = []byte(st.replacements().Replace(string(raw)))
	}
	rel, _ := filepath.Rel(st.root, file)
	if ext == ".html" && !strings.HasPrefix(filepath.ToSlash(rel), "console/") && filepath.Base(file) != "404.html" {
		set := serviceSettings()
		raw = reserveAdSlots(raw, set)
		if inj := st.headInjection(set) + st.discoveryHead(rel); inj != "" {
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
	cf = prepareCachedFile(info.ModTime(), gen, ctype, raw, true, dynamic)
	cf.lastModified = info.ModTime().UTC().Truncate(time.Second)
	if templExt[ext] {
		if since := siteGenerationTime(gen); since.After(cf.lastModified) {
			cf.lastModified = since
		}
	}
	st.mu.Lock()
	if st.cache == nil {
		st.cache = make(map[string]*cachedFile)
	}
	st.cache[file] = cf
	st.mu.Unlock()
	return cf, nil
}

func prepareCachedFile(mod time.Time, gen uint64, ctype string, raw []byte, weakETag, dynamic bool) *cachedFile {
	sum := sha256.Sum256(raw)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	if weakETag {
		etag = `W/` + etag
	}
	cf := &cachedFile{mod: mod, gen: gen, ctype: ctype, raw: raw, etag: etag, dynamic: dynamic}
	if len(raw) > 512 {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		_, _ = zw.Write(raw)
		_ = zw.Close()
		cf.gz = buf.Bytes()
	}
	return cf
}

func servePreparedFile(w http.ResponseWriter, r *http.Request, cf *cachedFile, cacheCtl string, status int) {
	h := w.Header()
	h.Set("Content-Type", cf.ctype)
	h.Set("Cache-Control", cacheCtl)
	h.Set("ETag", cf.etag)
	addVaryHeader(h, "Accept-Encoding")
	if strings.HasPrefix(cf.ctype, "text/markdown") {
		h.Set("X-Markdown-Tokens", strconv.Itoa(approxMarkdownTokens(len(cf.raw))))
	}
	if !cf.lastModified.IsZero() {
		h.Set("Last-Modified", cf.lastModified.Format(http.TimeFormat))
	}
	if status == http.StatusOK && notModified(r, cf) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	body := cf.raw
	if cf.gz != nil && acceptsGzip(r.Header.Get("Accept-Encoding")) {
		h.Set("Content-Encoding", "gzip")
		body = cf.gz
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

func fileModUnixNano(p string) int64 {
	if info, err := os.Stat(p); err == nil { // #nosec G703 -- paths are derived from static root directories.
		return info.ModTime().UnixNano()
	}
	return 0
}

func (st *staticSite) currentBlogCacheVersion() blogCacheVersion {
	var blogRev uint64
	if st.s != nil && st.s.db != nil {
		blogRev = st.s.db.BlogRevision()
	}
	return blogCacheVersion{
		siteGen: siteGeneration.Load(),
		blogRev: blogRev,
		rootMod: fileModUnixNano(st.root),
		enMod:   fileModUnixNano(filepath.Join(st.root, "blog")),
		viMod:   fileModUnixNano(filepath.Join(st.root, "vi", "blog")),
	}
}

func (st *staticSite) getGeneratedCache(key string, ver blogCacheVersion) *cachedFile {
	st.genMu.Lock()
	defer st.genMu.Unlock()
	if st.genVer != ver || st.genCache == nil || st.genOrder == nil {
		return nil
	}
	elem := st.genCache[key]
	if elem == nil {
		return nil
	}
	st.genOrder.MoveToFront(elem)
	return elem.Value.(*genCacheItem).cf
}

func (st *staticSite) putGeneratedCache(key string, ver blogCacheVersion, cf *cachedFile) {
	st.genMu.Lock()
	defer st.genMu.Unlock()
	if st.genVer != ver || st.genCache == nil || st.genOrder == nil {
		st.genCache = make(map[string]*list.Element)
		st.genOrder = list.New()
		st.genVer = ver
	}
	if elem := st.genCache[key]; elem != nil {
		elem.Value.(*genCacheItem).cf = cf
		st.genOrder.MoveToFront(elem)
		return
	}
	elem := st.genOrder.PushFront(&genCacheItem{key: key, cf: cf})
	st.genCache[key] = elem
	for st.genOrder.Len() > maxGeneratedCacheEntries {
		oldest := st.genOrder.Back()
		if oldest == nil {
			break
		}
		st.genOrder.Remove(oldest)
		delete(st.genCache, oldest.Value.(*genCacheItem).key)
	}
}

// serveCachedGenerated serves cached pre-gzipped dynamic output, rebuilding only
// on a cache miss or when blog data, settings or template directories change.
func (st *staticSite) serveCachedGenerated(w http.ResponseWriter, r *http.Request, key, ctype, cacheCtl string, build func() (string, int, string, error)) {
	ver := st.currentBlogCacheVersion()
	if cf := st.getGeneratedCache(key, ver); cf != nil {
		servePreparedFile(w, r, cf, cacheCtl, http.StatusOK)
		return
	}
	st.genBuildMu.Lock()
	defer st.genBuildMu.Unlock()
	ver = st.currentBlogCacheVersion()
	if cf := st.getGeneratedCache(key, ver); cf != nil {
		servePreparedFile(w, r, cf, cacheCtl, http.StatusOK)
		return
	}
	body, status, errMsg, err := build()
	if err != nil {
		if status == 0 {
			status = http.StatusInternalServerError
		}
		if status == http.StatusServiceUnavailable {
			w.Header().Set("Cache-Control", "no-store")
		}
		http.Error(w, errMsg, status)
		return
	}
	cf := prepareCachedFile(time.Time{}, ver.blogRev, ctype, []byte(body), false, true)
	st.putGeneratedCache(key, ver, cf)
	servePreparedFile(w, r, cf, cacheCtl, http.StatusOK)
}

func (st *staticSite) serveText(w http.ResponseWriter, r *http.Request, file string, info os.FileInfo, cacheCtl string, status int) {
	cf, err := st.load(file, info)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if cf.dynamic && filepath.Ext(file) != ".html" {
		// Versioned JS/installers still contain live host/pin placeholders. Their
		// URLs do not change when an administrator moves the relay to a new VPS.
		cacheCtl = "public, no-cache"
	}
	servePreparedFile(w, r, cf, cacheCtl, status)
}

// notModified lets crawlers and browsers revalidate cheaply. If-None-Match wins
// when present (RFC 9110 13.2.2); If-Modified-Since is the fallback that
// survives a CDN which strips ETags from rewritten HTML.
func notModified(r *http.Request, cf *cachedFile) bool {
	if inm := r.Header.Get("If-None-Match"); inm != "" {
		return matchesETag(inm, cf.etag)
	}
	if cf.lastModified.IsZero() {
		return false
	}
	ims, err := http.ParseTime(r.Header.Get("If-Modified-Since"))
	return err == nil && !cf.lastModified.After(ims)
}

func matchesETag(header, tag string) bool {
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" || strings.TrimPrefix(candidate, "W/") == strings.TrimPrefix(tag, "W/") {
			return true
		}
	}
	return false
}

func acceptsGzip(header string) bool {
	wildcard := false
	for _, part := range strings.Split(header, ",") {
		fields := strings.Split(part, ";")
		coding := strings.ToLower(strings.TrimSpace(fields[0]))
		if coding != "gzip" && coding != "*" {
			continue
		}
		quality := 1.0
		for _, parameter := range fields[1:] {
			key, value, ok := strings.Cut(strings.TrimSpace(parameter), "=")
			if !ok || !strings.EqualFold(key, "q") {
				continue
			}
			q, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil || q < 0 || q > 1 {
				quality = 0
			} else {
				quality = q
			}
		}
		if coding == "gzip" {
			return quality > 0
		}
		wildcard = quality > 0
	}
	return wildcard
}

func (st *staticSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// MCP has its own HTTP methods and bounded JSON-RPC handling; the other
	// discovery documents and static pages remain GET/HEAD resources.
	if r.URL.Path == publicMCPEndpoint {
		st.servePublicMCP(w, r)
		return
	}
	if st.serveMCPDiscovery(w, r) {
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	p := r.URL.Path
	if st.serveDiscovery(w, r) || st.serveBlog(w, r) {
		return
	}

	switch p {
	case "/robots.txt":
		st.robots(w, r)
		return
	case "/sitemap.xml":
		st.sitemap(w, r)
		return
	case "/ads.txt":
		st.adsTxt(w, r)
		return
	}
	if k := serviceSettings().IndexNowKey; indexNowKeyRE.MatchString(k) && p == "/"+k+".txt" {
		serveGenerated(w, r, "text/plain; charset=utf-8", "public, max-age=300", k)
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
	// Console SPA: strict CSP. The only third-party script allowed is the
	// Cloudflare Web Analytics beacon that the CDN in front of the official
	// site injects into every HTML response; blocking it only produced a CSP
	// violation in the browser console on every visit.
	if strings.HasPrefix(p, "/console/") {
		w.Header().Set("Content-Security-Policy", consoleCSP)
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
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
	publicHTML := ext == ".html" && !strings.HasPrefix(r.URL.Path, "/console/") && filepath.Base(file) != "404.html"
	if publicHTML {
		rel, _ := filepath.Rel(st.root, file)
		canonical := canonicalHTMLPath(filepath.ToSlash(rel))
		if r.URL.Path != canonical {
			if r.URL.RawQuery != "" {
				canonical += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, canonical, http.StatusMovedPermanently) // #nosec G710 -- canonical is a rooted path derived from a resolved file inside the trusted static root.
			return
		}
		if acceptsMarkdown(r) && st.serveStaticPublicMarkdown(w, r, canonical, file, info, false) {
			return
		}
		w.Header().Set("Vary", "Accept")
		setAgentLinkHeaders(w, canonical)
	}
	cacheCtl := "public, max-age=86400"
	switch {
	case ext == ".html":
		cacheCtl = htmlCacheControl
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
	if ext == ".ico" {
		w.Header().Set("Content-Type", "image/x-icon")
	}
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
		// "/about/" falls back to about.html; ServeHTTP then 301s it to the
		// canonical "/about" instead of answering 404 to a common typo.
		cands = []string{filepath.Join(base, "index.html")}
		if clean != "/" {
			cands = append(cands, base+".html")
		}
	} else if filepath.Ext(base) == "" {
		cands = append(cands, base+".html", filepath.Join(base, "index.html"))
	}
	for _, c := range cands {
		if info, ok := regularFileWithin(st.root, c); ok {
			return c, info, true
		}
	}
	return "", nil, false
}

func (st *staticSite) notFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	f := filepath.Join(st.root, "404.html")
	if info, ok := regularFileWithin(st.root, f); ok {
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
	_, ok := regularFileWithin(st.binDir, file)
	if !ok || strings.Contains(filepath.Base(file), ".env") {
		st.notFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", downloadCacheControl(clean))
	w.Header().Set("X-Robots-Tag", "noindex")
	if !strings.HasSuffix(file, ".txt") && !strings.HasSuffix(file, ".json") && !strings.HasSuffix(file, ".example") {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(file)))
	}
	http.ServeFile(w, r, file)
}

// downloadCacheControl separates content-addressed or versioned files, which
// never change once published, from names whose content changes with every
// release. A CDN copy of a mutable name that outlives a release serves stale
// repository indexes, or an installer binary that no longer matches the
// SHA256SUMS published beside it, so those are revalidated on every request
// (Cloudflare does not store no-cache responses; clients get cheap 304s).
func downloadCacheControl(clean string) string {
	base := path.Base(clean)
	switch {
	case clean == "/releases/stable.json" || strings.HasPrefix(base, "SHA256SUMS-"):
		return "no-store"
	case strings.HasPrefix(clean, "/releases/"),
		strings.HasPrefix(clean, "/apt/pool/"),
		strings.HasPrefix(clean, "/apt/dists/") && strings.Contains(clean, "/by-hash/"),
		strings.HasPrefix(clean, "/rpm/") && strings.Contains(clean, "/repodata/") && !strings.HasPrefix(base, "repomd.xml"),
		strings.HasPrefix(clean, "/rpm/") && strings.HasSuffix(base, ".rpm") && !strings.HasPrefix(base, "proxvn-latest."):
		return "public, max-age=31536000, immutable"
	default:
		return "no-cache"
	}
}

// regularFileWithin checks the resolved path as well as the lexical path, so
// symlinks under the public directories cannot expose files outside them.
func regularFileWithin(root, file string) (os.FileInfo, bool) {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, false
	}
	realFile, err := filepath.EvalSymlinks(file)
	if err != nil {
		return nil, false
	}
	rel, err := filepath.Rel(realRoot, realFile)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, false
	}
	info, err := os.Stat(realFile)
	return info, err == nil && info.Mode().IsRegular()
}

func canonicalHTMLPath(rel string) string {
	if rel == "index.html" {
		return "/"
	}
	if strings.HasSuffix(rel, "/index.html") {
		return "/" + strings.TrimSuffix(rel, "index.html")
	}
	return "/" + strings.TrimSuffix(rel, ".html")
}

// htmlCacheControl keeps pages fresh within a minute, while letting the CDN
// answer from its copy during a refresh or an origin outage: crawlers slow
// down on 5xx and timeouts, so an outage must not look like one to them.
const htmlCacheControl = "public, max-age=60, stale-while-revalidate=300, stale-if-error=86400"

func serveGenerated(w http.ResponseWriter, r *http.Request, ctype, cache, body string) {
	cf := prepareCachedFile(time.Time{}, 0, ctype, []byte(body), false, true)
	servePreparedFile(w, r, cf, cache, http.StatusOK)
}

// discoveryCacheControl is used for robots.txt and ads.txt. Crawlers and
// auditors (Googlebot, AdSense, PageSpeed/Lighthouse) fetch them from data
// centres all over the world and give up after ~2 s, so every Cloudflare edge
// keeps a copy for a day (s-maxage) and may serve it stale while refreshing
// or if the origin is unreachable. Browsers still revalidate hourly.
const discoveryCacheControl = "public, max-age=3600, s-maxage=86400, stale-while-revalidate=86400, stale-if-error=604800"

func (st *staticSite) robots(w http.ResponseWriter, r *http.Request) {
	site := st.s.siteDomain()
	body := "User-agent: *\nAllow: /\nContent-Signal: ai-train=yes, search=yes, ai-input=yes\nDisallow: /api/\nDisallow: /bin/\nDisallow: /downloads/\n\n"
	// Allow the console to be fetched so crawlers can see its noindex header.
	// robots.txt is not an access control mechanism.
	if site != "" {
		body += "Sitemap: https://" + site + "/sitemap.xml\n"
		body += "Agentmap: https://" + site + "/.well-known/ai-catalog.json\n"
	}
	serveGenerated(w, r, "text/plain; charset=utf-8", discoveryCacheControl, body)
}

var lastModifiedMetaRE = regexp.MustCompile(`<meta name="last-modified" content="(\d{4}-\d{2}-\d{2})">`)

// pageContentDate returns the date the page's content last changed, as
// stamped by scripts/build-site.py, so <lastmod> does not jump on every
// deploy. Files without the stamp fall back to their modification time.
func pageContentDate(file string, fallback time.Time) time.Time {
	f, err := os.Open(file) // #nosec G304 -- file comes from walking the trusted static root.
	if err != nil {
		return fallback
	}
	defer f.Close()
	head := make([]byte, 4096)
	n, _ := io.ReadFull(f, head)
	if m := lastModifiedMetaRE.FindSubmatch(head[:n]); m != nil {
		if t, err := time.Parse("2006-01-02", string(m[1])); err == nil {
			return t
		}
	}
	return fallback
}

type sitemapPage struct {
	loc string
	mod time.Time
	pri string
}

// sitemapPages lists every public HTML page with its clean URL.
func (st *staticSite) sitemapPages() []sitemapPage {
	var pages []sitemapPage
	_ = filepath.Walk(st.root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(st.root, p)
		rel = filepath.ToSlash(rel)
		if info.IsDir() {
			if rel != "." && (rel == "console" || rel == "assets" || strings.HasPrefix(filepath.Base(rel), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !info.Mode().IsRegular() || !strings.HasSuffix(rel, ".html") || filepath.Base(rel) == "404.html" || strings.HasPrefix(filepath.Base(rel), ".") {
			return nil
		}
		loc := canonicalHTMLPath(rel)
		pri := "0.7"
		switch {
		case rel == "index.html":
			pri = "1.0"
		case strings.HasSuffix(rel, "/index.html"):
			pri = "0.9"
		case strings.Contains(rel, "docs/") || strings.Contains(rel, "blog/"):
			pri = "0.8"
		case strings.HasSuffix(rel, "privacy.html") || strings.HasSuffix(rel, "terms.html"):
			pri = "0.3"
		}
		pages = append(pages, sitemapPage{loc, pageContentDate(p, info.ModTime()), pri})
		return nil
	})
	pages = st.appendBlogSitemap(pages)
	sort.Slice(pages, func(i, j int) bool { return pages[i].loc < pages[j].loc })
	return pages
}

func (st *staticSite) sitemap(w http.ResponseWriter, r *http.Request) {
	st.serveCachedGenerated(w, r, "discovery:sitemap", "application/xml; charset=utf-8", "public, max-age=60, must-revalidate", func() (string, int, string, error) {
		site := st.s.siteDomain()
		pages := st.sitemapPages()
		available := make(map[string]bool, len(pages))
		for _, pg := range pages {
			available[pg.loc] = true
		}
		pageURL := func(p string) string {
			u := (&url.URL{Scheme: "https", Host: site, Path: p}).String()
			var escaped strings.Builder
			_ = xml.EscapeText(&escaped, []byte(u))
			return escaped.String()
		}
		var b strings.Builder
		b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">` + "\n")
		for _, pg := range pages {
			en := pg.loc
			if strings.HasPrefix(en, "/vi/") {
				en = strings.TrimPrefix(en, "/vi")
			}
			vi := "/vi" + en
			fmt.Fprintf(&b, "  <url><loc>%s</loc>", pageURL(pg.loc))
			if !pg.mod.IsZero() {
				fmt.Fprintf(&b, "<lastmod>%s</lastmod>", pg.mod.UTC().Format("2006-01-02"))
			}
			fmt.Fprintf(&b, "<priority>%s</priority>", pg.pri)
			for _, alt := range []struct{ lang, loc string }{{"en", en}, {"vi", vi}, {"x-default", en}} {
				if available[alt.loc] {
					fmt.Fprintf(&b, `<xhtml:link rel="alternate" hreflang="%s" href="%s"/>`, alt.lang, pageURL(alt.loc))
				}
			}
			b.WriteString("</url>\n")
		}
		b.WriteString("</urlset>\n")
		return b.String(), http.StatusOK, "", nil
	})
}

func (st *staticSite) adsTxt(w http.ResponseWriter, r *http.Request) {
	set := serviceSettings()
	var lines []string
	if c := strings.TrimPrefix(set.AdsenseClient, "ca-"); adsenseClientRE.MatchString(set.AdsenseClient) {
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
	seen := make(map[string]bool, len(lines))
	unique := lines[:0]
	for _, line := range lines {
		if !seen[line] {
			seen[line] = true
			unique = append(unique, line)
		}
	}
	serveGenerated(w, r, "text/plain; charset=utf-8", discoveryCacheControl, strings.Join(unique, "\n")+"\n")
}

// certPinFromFile returns the SHA-256 fingerprint of the first PEM cert.
func certPinFromFile(file string) string {
	b, err := os.ReadFile(file) // #nosec G304 -- operator-provided path
	if err != nil {
		return ""
	}
	blk, _ := pem.Decode(b)
	if blk == nil || blk.Type != "CERTIFICATE" {
		return ""
	}
	if _, err := x509.ParseCertificate(blk.Bytes); err != nil {
		return ""
	}
	sum := sha256.Sum256(blk.Bytes)
	return hex.EncodeToString(sum[:])
}
