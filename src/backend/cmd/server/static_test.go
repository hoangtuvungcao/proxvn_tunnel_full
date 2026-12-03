package main

import (
	"compress/gzip"
	"encoding/json"
	"encoding/xml"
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

	"proxvn/backend/internal/config"
)

func newTestStaticSite(t *testing.T) *staticSite {
	t.Helper()
	previous := siteStore
	siteStore = newSiteSettingsStore(nil)
	t.Cleanup(func() { siteStore = previous })
	root := t.TempDir()
	s := &server{cfg: &config.Config{Server: config.ServerConfig{SiteDomain: "example.com"}}}
	st := &staticSite{s: s, root: root, binDir: t.TempDir(), cache: map[string]*cachedFile{}}
	s.static = st
	return st
}

func TestPublicHTMLBootstrapsOnlySafeConfigAndReservesConfiguredAds(t *testing.T) {
	st := newTestStaticSite(t)
	writeStaticFixture(t, st, "index.html", `<html><head></head><body><div class="ad-slot" data-ad="home_mid"></div><div class="ad-slot" data-ad="docs_bottom"></div></body></html>`)
	v := siteStore.get()
	v.AdsEnabled, v.AdsenseClient = true, "ca-pub-1234567890123456"
	v.AdSlots["home_mid"] = "1234567890"
	v.IndexNowLast = "private-fingerprint"
	v.Sponsor.Text = `</script><script>alert(1)</script>`
	if err := siteStore.set(v); err != nil {
		t.Fatal(err)
	}
	w := serveStatic(st, http.MethodGet, "/")
	body := w.Body.String()
	if !strings.Contains(body, `class="ad-slot on" data-ad="home_mid" data-ad-slot-id="1234567890"`) || strings.Contains(body, `class="ad-slot on" data-ad="docs_bottom"`) {
		t.Fatalf("configured slots were not reserved selectively: %s", body)
	}
	if strings.Contains(body, "private-fingerprint") || strings.Contains(body, `</script><script>alert`) {
		t.Fatalf("inline config leaked private values or executable markup: %s", body)
	}
	const start = `<script type="application/json" id="pv-site-config">`
	_, script, ok := strings.Cut(body, start)
	if !ok {
		t.Fatal("missing initial public configuration")
	}
	script, _, _ = strings.Cut(script, "</script>")
	var config map[string]any
	if err := json.Unmarshal([]byte(script), &config); err != nil {
		t.Fatal(err)
	}
	if config["sponsor"].(map[string]any)["text"] != v.Sponsor.Text {
		t.Fatal("JSON escaping changed user content")
	}
	v.AdsEnabled = false
	if err := siteStore.set(v); err != nil {
		t.Fatal(err)
	}
	if next := serveStatic(st, http.MethodGet, "/"); strings.Contains(next.Body.String(), `class="ad-slot on"`) || next.Header().Get("ETag") == w.Header().Get("ETag") {
		t.Fatal("saved configuration did not invalidate HTML")
	}
}

func TestStaticNegotiatesCompressionAndWeakValidators(t *testing.T) {
	st := newTestStaticSite(t)
	writeStaticFixture(t, st, "assets/test.js", strings.Repeat("const repeated = true;\n", 100))
	var plain string
	for _, header := range []string{"gzip;q=0", "gzip;q=0, *;q=1", "br", "gzip;q=invalid"} {
		r := httptest.NewRequest(http.MethodGet, "/assets/test.js?v=one", nil)
		r.Header.Set("Accept-Encoding", header)
		w := httptest.NewRecorder()
		st.ServeHTTP(w, r)
		if w.Header().Get("Content-Encoding") != "" {
			t.Fatalf("sent gzip against Accept-Encoding %q", header)
		}
		plain = w.Body.String()
	}
	r := httptest.NewRequest(http.MethodGet, "/assets/test.js?v=one", nil)
	r.Header.Set("Accept-Encoding", "br, GZIP;q=0.5")
	w := httptest.NewRecorder()
	st.ServeHTTP(w, r)
	if w.Header().Get("Content-Encoding") != "gzip" || !strings.HasPrefix(w.Header().Get("ETag"), `W/"`) {
		t.Fatalf("missing gzip/weak validator: %v", w.Header())
	}
	zr, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	uncompressed, err := io.ReadAll(zr)
	if err != nil || string(uncompressed) != plain {
		t.Fatalf("gzip representation mismatch: %v", err)
	}
	_ = zr.Close()
	conditional := httptest.NewRequest(http.MethodGet, "/assets/test.js?v=one", nil)
	conditional.Header.Set("If-None-Match", `"another", `+strings.TrimPrefix(w.Header().Get("ETag"), "W/"))
	next := httptest.NewRecorder()
	st.ServeHTTP(next, conditional)
	if next.Code != http.StatusNotModified || next.Body.Len() != 0 {
		t.Fatalf("list/weak comparison returned %d", next.Code)
	}
}

func TestTemplatedVersionedAssetsRevalidateRuntimeSettings(t *testing.T) {
	st := newTestStaticSite(t)
	st.s.publicHost = "198.51.100.4"
	st.s.listenPort = 4000
	writeStaticFixture(t, st, "assets/js/dynamic.js", `window.edge="__TUNNEL_HOST__:__TUNNEL_PORT__";`)
	st.s.initConnectionSettings(nil)
	first := serveStatic(st, http.MethodGet, "/assets/js/dynamic.js?v=unchanged")
	if strings.Contains(first.Header().Get("Cache-Control"), "immutable") || !strings.Contains(first.Header().Get("Cache-Control"), "no-cache") {
		t.Fatalf("runtime configuration was cached immutably: %v", first.Header())
	}
	st.s.connectionSettings.mu.Lock()
	st.s.connectionSettings.cur.TunnelHost = "new.example.com"
	st.s.connectionSettings.cur.TunnelPort = 8443
	st.s.connectionSettings.mu.Unlock()
	siteGeneration.Add(1)
	next := serveStatic(st, http.MethodGet, "/assets/js/dynamic.js?v=unchanged")
	if !strings.Contains(next.Body.String(), "new.example.com:8443") || next.Header().Get("ETag") == first.Header().Get("ETag") {
		t.Fatalf("runtime change did not update versioned JS: %s", next.Body.String())
	}
}

func writeStaticFixture(t *testing.T, st *staticSite, rel, content string) {
	t.Helper()
	f := filepath.Join(st.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(f), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func serveStatic(st *staticSite, method, target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	st.ServeHTTP(w, httptest.NewRequest(method, target, nil))
	return w
}

func TestStaticCanonicalRedirects(t *testing.T) {
	st := newTestStaticSite(t)
	for _, rel := range []string{"index.html", "docs/index.html", "docs/cli.html", "vi/index.html", "vi/docs/index.html"} {
		writeStaticFixture(t, st, rel, "<html><head></head><body>Page</body></html>")
	}
	for _, tt := range []struct{ target, location string }{
		{"/index.html", "/"}, {"/docs", "/docs/"}, {"/docs/index.html", "/docs/"}, {"/docs/cli.html?ref=test", "/docs/cli?ref=test"}, {"/vi", "/vi/"}, {"/vi/index.html", "/vi/"}, {"/vi/docs", "/vi/docs/"}, {"/docs/cli/", "/docs/cli"}, {"/docs/cli/?ref=x", "/docs/cli?ref=x"},
	} {
		t.Run(tt.target, func(t *testing.T) {
			w := serveStatic(st, http.MethodGet, tt.target)
			if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != tt.location {
				t.Fatalf("canonical response: %d %q, want 301 %q", w.Code, w.Header().Get("Location"), tt.location)
			}
		})
	}
	for _, target := range []string{"/", "/docs/", "/docs/cli", "/vi/", "/vi/docs/"} {
		if w := serveStatic(st, http.MethodGet, target); w.Code != http.StatusOK {
			t.Fatalf("canonical URL %s returned %d", target, w.Code)
		}
	}
}

func TestGeneratedSEORoutesRespectHEAD(t *testing.T) {
	st := newTestStaticSite(t)
	writeStaticFixture(t, st, "index.html", "<html><head></head></html>")
	v := siteStore.get()
	v.IndexNowKey = "1234567890abcdef"
	if err := siteStore.set(v); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/robots.txt", "/sitemap.xml", "/ads.txt", "/1234567890abcdef.txt"} {
		t.Run(target, func(t *testing.T) {
			get := serveStatic(st, http.MethodGet, target)
			head := serveStatic(st, http.MethodHead, target)
			if get.Code != http.StatusOK || head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Length") != get.Header().Get("Content-Length") || head.Header().Get("Content-Type") != get.Header().Get("Content-Type") {
				t.Fatalf("GET/HEAD mismatch: get=%d %v head=%d %v body=%q", get.Code, get.Header(), head.Code, head.Header(), head.Body.String())
			}
		})
	}
}

func TestSitemapOnlyPublishesExistingCanonicalPagesAndAlternates(t *testing.T) {
	st := newTestStaticSite(t)
	for _, rel := range []string{"index.html", "vi/index.html", "privacy.html", "terms.html", "about.html", "video.html", "docs/a&b.html", "console/index.html", "404.html", "vi/404.html", ".secret.html", "docs/.hidden/private.html"} {
		writeStaticFixture(t, st, rel, "<html><head></head></html>")
	}
	w := serveStatic(st, http.MethodGet, "/sitemap.xml")
	var doc struct {
		URLs []struct {
			Loc   string `xml:"loc"`
			Links []struct {
				Lang string `xml:"hreflang,attr"`
				Href string `xml:"href,attr"`
			} `xml:"link"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatalf("invalid sitemap XML: %v\n%s", err, w.Body.String())
	}
	if len(doc.URLs) != 7 {
		t.Fatalf("sitemap has %d pages, want 7: %s", len(doc.URLs), w.Body.String())
	}
	for _, pg := range doc.URLs {
		if strings.Contains(pg.Loc, ".html") || strings.Contains(pg.Loc, "console") || strings.Contains(pg.Loc, "404") || strings.Contains(pg.Loc, "hidden") || strings.Contains(pg.Loc, "secret") {
			t.Fatalf("nonpublic/duplicate URL %q", pg.Loc)
		}
		for _, alt := range pg.Links {
			if alt.Lang == "vi" && pg.Loc != "https://example.com/" && pg.Loc != "https://example.com/vi/" {
				t.Fatalf("invented Vietnamese alternate for %s: %+v", pg.Loc, alt)
			}
			if pg.Loc == "https://example.com/video" && alt.Lang == "en" && alt.Href != pg.Loc {
				t.Fatalf("incorrect /vi prefix removal: %+v", alt)
			}
		}
	}
}

func TestAdsTxtUsesValidatedPublisherAndDeduplicates(t *testing.T) {
	st := newTestStaticSite(t)
	v := siteStore.get()
	v.AdsenseClient = "ca-pub-1234567890123456"
	v.AdsTxt = "google.com, pub-1234567890123456, DIRECT, f08c47fec0942fa0\nexample.com, seller-1, RESELLER\nexample.com, seller-1, RESELLER"
	if err := siteStore.set(v); err != nil {
		t.Fatal(err)
	}
	body := serveStatic(st, http.MethodGet, "/ads.txt").Body.String()
	if strings.Contains(body, "ca-pub-") || strings.Count(body, "pub-1234567890123456") != 1 || strings.Count(body, "seller-1") != 1 {
		t.Fatalf("invalid ads.txt: %s", body)
	}
	// Defensive serving of old settings must not publish malformed sellers.
	siteStore.mu.Lock()
	siteStore.cur.AdsenseClient = "ca-pub-invalid"
	siteStore.cur.AdsTxt = ""
	siteStore.mu.Unlock()
	if got := serveStatic(st, http.MethodGet, "/ads.txt").Body.String(); strings.Contains(got, "google.com") {
		t.Fatalf("invalid legacy publisher leaked: %s", got)
	}
}

func TestPrivateAndErrorPagesHaveNoAdMetadata(t *testing.T) {
	st := newTestStaticSite(t)
	for _, rel := range []string{"index.html", "console/index.html", "404.html"} {
		writeStaticFixture(t, st, rel, "<html><head></head><body>Page</body></html>")
	}
	v := siteStore.get()
	v.AdsEnabled = true
	v.AdsenseClient = "ca-pub-1234567890123456"
	v.GoogleVerification = "verify-token"
	if err := siteStore.set(v); err != nil {
		t.Fatal(err)
	}
	if w := serveStatic(st, http.MethodGet, "/"); !strings.Contains(w.Body.String(), "google-adsense-account") || !strings.Contains(w.Body.String(), "google-site-verification") {
		t.Fatal("public verification metadata missing")
	}
	for _, target := range []string{"/console/", "/console/settings", "/missing-page"} {
		w := serveStatic(st, http.MethodGet, target)
		if strings.Contains(w.Body.String(), "google-adsense-account") || strings.Contains(w.Body.String(), "google-site-verification") || !strings.Contains(w.Header().Get("X-Robots-Tag"), "noindex") {
			t.Fatalf("private/error response leaks indexing or ads: %s %v %s", target, w.Header(), w.Body.String())
		}
	}
}

func TestStaticFilesAndDownloadsCannotEscapeViaSymlink(t *testing.T) {
	st := newTestStaticSite(t)
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("private contents"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{filepath.Join(st.root, "leaked.txt"), filepath.Join(st.binDir, "leaked.txt")} {
		if err := os.Symlink(outside, rel); err != nil {
			// ERROR_PRIVILEGE_NOT_HELD (1314) is not os.ErrPermission in Go.
			if runtime.GOOS == "windows" && (os.IsPermission(err) || errors.Is(err, syscall.Errno(1314))) {
				t.Skip("creating symlinks requires special privileges on Windows")
			}
			t.Fatal(err)
		}
	}
	for _, target := range []string{"/leaked.txt", "/bin/leaked.txt", "/downloads/leaked.txt"} {
		w := serveStatic(st, http.MethodGet, target)
		if w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "private contents") {
			t.Fatalf("symlink escaped static root: %s %d %s", target, w.Code, w.Body.String())
		}
	}
}

func TestReadinessDoesNotClaimAdApproval(t *testing.T) {
	st := newTestStaticSite(t)
	for _, rel := range []string{"index.html", "privacy.html", "terms.html", "about.html"} {
		writeStaticFixture(t, st, rel, "<html><head></head></html>")
	}
	v := siteStore.get()
	v.AdsEnabled = true
	v.AdsenseClient = "ca-pub-1234567890123456"
	v.AdSlots["home_mid"] = "1234567890"
	v.ContactEmail, v.AbuseEmail = "contact@example.com", "abuse@example.com"
	if err := siteStore.set(v); err != nil {
		t.Fatal(err)
	}
	r := st.s.siteReadiness()
	if r.PublicPages != 4 || r.AdPlacements != 1 || r.CanonicalBase != "https://example.com" {
		t.Fatalf("incorrect local readiness: %+v", r)
	}
	for _, check := range r.Checks {
		if check.ID == "consent_requirements" {
			if check.Status != "warn" || !strings.Contains(check.Message, "CMP") {
				t.Fatalf("approval/consent must remain external: %+v", check)
			}
			return
		}
	}
	t.Fatal("missing external consent requirement")
}

func TestConsoleCSPAllowsOnlyTheCDNBeaconAsThirdPartyScript(t *testing.T) {
	st := newTestStaticSite(t)
	writeStaticFixture(t, st, "console/index.html", "<html><head></head><body>Console</body></html>")
	csp := serveStatic(st, http.MethodGet, "/console/").Header().Get("Content-Security-Policy")
	scripts := ""
	for _, directive := range strings.Split(csp, ";") {
		if fields := strings.Fields(directive); len(fields) > 0 && fields[0] == "script-src" {
			scripts = strings.Join(fields[1:], " ")
		}
	}
	if scripts != "'self' https://static.cloudflareinsights.com" {
		t.Fatalf("console script-src = %q", scripts)
	}
	for _, forbidden := range []string{"'unsafe-inline' https://static", "'unsafe-eval'", "googletagmanager", "googlesyndication", "frame-ancestors *"} {
		if strings.Contains(csp, forbidden) {
			t.Fatalf("console CSP must not contain %q: %s", forbidden, csp)
		}
	}
}

func TestDownloadCacheControlNeverLetsACDNKeepMutableNames(t *testing.T) {
	immutable := "public, max-age=31536000, immutable"
	for clean, want := range map[string]string{
		"/releases/stable.json":                                                         "no-store",
		"/SHA256SUMS-client.txt":                                                        "no-store",
		"/releases/9.1.4/client/proxvn-linux-amd64":                                     immutable,
		"/releases/9.1.4/manifest.json":                                                 immutable,
		"/apt/pool/main/p/proxvn/proxvn_9.1.4_amd64.deb":                                immutable,
		"/apt/dists/stable/main/binary-amd64/by-hash/SHA256/" + strings.Repeat("a", 64): immutable,
		"/rpm/x86_64/proxvn-9.1.4-1.x86_64.rpm":                                         immutable,
		"/rpm/x86_64/repodata/" + strings.Repeat("b", 64) + "-primary.xml.gz":           immutable,
		// Names whose content changes with each release.
		"/client/proxvn-linux-amd64":                      "no-cache",
		"/server/proxvn-web.tar.gz":                       "no-cache",
		"/apt/dists/stable/InRelease":                     "no-cache",
		"/apt/dists/stable/main/binary-amd64/Packages.gz": "no-cache",
		"/apt/proxvn_latest_amd64.deb":                    "no-cache",
		"/apt/proxvn-archive-keyring.gpg":                 "no-cache",
		"/rpm/x86_64/repodata/repomd.xml":                 "no-cache",
		"/rpm/x86_64/repodata/repomd.xml.asc":             "no-cache",
		"/rpm/proxvn-latest.x86_64.rpm":                   "no-cache",
		"/rpm/proxvn.repo":                                "no-cache",
	} {
		if got := downloadCacheControl(clean); got != want {
			t.Errorf("%s: Cache-Control %q, want %q", clean, got, want)
		}
	}
}

func TestHTMLRevalidatesWithLastModifiedWhenCDNStripsETag(t *testing.T) {
	st := newTestStaticSite(t)
	writeStaticFixture(t, st, "about.html", "<html><head></head><body>About</body></html>")
	first := serveStatic(st, http.MethodGet, "/about")
	lm := first.Header().Get("Last-Modified")
	if first.Code != http.StatusOK || lm == "" {
		t.Fatalf("missing Last-Modified: %d %v", first.Code, first.Header())
	}
	if cc := first.Header().Get("Cache-Control"); !strings.Contains(cc, "stale-if-error") || strings.Contains(cc, "must-revalidate") {
		t.Fatalf("HTML cache policy does not allow serving stale on origin errors: %q", cc)
	}
	revalidate := func(header, value string) int {
		r := httptest.NewRequest(http.MethodGet, "/about", nil)
		r.Header.Set(header, value)
		w := httptest.NewRecorder()
		st.ServeHTTP(w, r)
		return w.Code
	}
	if code := revalidate("If-Modified-Since", lm); code != http.StatusNotModified {
		t.Fatalf("If-Modified-Since with current date returned %d", code)
	}
	if code := revalidate("If-Modified-Since", "Mon, 02 Jan 2006 15:04:05 GMT"); code != http.StatusOK {
		t.Fatalf("stale If-Modified-Since returned %d", code)
	}
	r := httptest.NewRequest(http.MethodGet, "/about", nil)
	r.Header.Set("If-Modified-Since", lm)
	r.Header.Set("If-None-Match", `"other"`)
	w := httptest.NewRecorder()
	st.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("If-None-Match must take precedence over If-Modified-Since, got %d", w.Code)
	}
}

func TestSitemapLastmodUsesContentDateNotFileTime(t *testing.T) {
	st := newTestStaticSite(t)
	writeStaticFixture(t, st, "index.html", `<html><head><meta name="last-modified" content="2026-11-30"></head></html>`)
	writeStaticFixture(t, st, "about.html", "<html><head></head></html>")
	body := serveStatic(st, http.MethodGet, "/sitemap.xml").Body.String()
	if !strings.Contains(body, "<loc>https://example.com/</loc><lastmod>2026-11-30</lastmod>") {
		t.Fatalf("content date not used for lastmod: %s", body)
	}
	if !strings.Contains(body, "<loc>https://example.com/about</loc><lastmod>") {
		t.Fatalf("unstamped page lost its file-time lastmod: %s", body)
	}
}
