package http

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

type warnTestSession struct {
	localTestSession
	key  string
	warn bool
}

func (s *warnTestSession) GetKey() string     { return s.key }
func (s *warnTestSession) AbuseWarning() bool { return s.warn }

// warnFront serves one tunnel at https://<sub>.example.test backed by an
// upstream that echoes the Cookie header it received.
func warnFront(t *testing.T, sub string, warn bool, key string) (*HTTPProxyServer, *warnTestSession) {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "APP cookie="+r.Header.Get("Cookie")+" skip="+r.Header.Get(skipHeader))
	}))
	t.Cleanup(upstream.Close)
	p := NewHTTPProxyServer(nil, "example.test", "example.test", 443, nil, nil)
	sess := &warnTestSession{localTestSession: localTestSession{target: upstream.Listener.Addr().String()}, key: key, warn: warn}
	if err := p.RegisterClient(sub, sess); err != nil {
		t.Fatal(err)
	}
	return p, sess
}

func browserGet(target string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	r.RemoteAddr = "203.0.113.7:5555"
	r.Header.Set("Accept", "text/html,application/xhtml+xml")
	r.Header.Set("Sec-Fetch-Mode", "navigate")
	return r
}

func serve(p *HTTPProxyServer, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	p.handleRequest(w, r)
	return w
}

func TestAccountTunnelNeverShowsWarning(t *testing.T) {
	p, _ := warnFront(t, "acct01", false, "k1")
	w := serve(p, browserGet("https://acct01.example.test/"))
	if !strings.HasPrefix(w.Body.String(), "APP") {
		t.Fatalf("account tunnel got interstitial: %d %q", w.Code, w.Body.String())
	}
	if w.Header().Get("X-Robots-Tag") != "" {
		t.Fatal("account tunnel must not be forced noindex")
	}
}

func TestAnonymousTunnelWarnsBrowsersOnly(t *testing.T) {
	p, _ := warnFront(t, "anon01", true, "k1")

	w := serve(p, browserGet("https://anon01.example.test/login?x=1"))
	if strings.HasPrefix(w.Body.String(), "APP") || !strings.Contains(w.Body.String(), "ANONYMOUS TUNNEL") {
		t.Fatalf("browser navigation was not warned: %q", w.Body.String())
	}
	if !strings.Contains(w.Header().Get("X-Robots-Tag"), "noindex") || w.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatal("interstitial must be noindex and unframeable")
	}

	// curl / webhooks / API clients pass straight through.
	api := httptest.NewRequest(http.MethodPost, "https://anon01.example.test/hook", strings.NewReader("{}"))
	api.RemoteAddr = "203.0.113.7:5555"
	if w := serve(p, api); !strings.HasPrefix(w.Body.String(), "APP") {
		t.Fatalf("API request was blocked: %q", w.Body.String())
	}
	// Sub-resource fetches from a browser pass too.
	img := browserGet("https://anon01.example.test/logo.png")
	img.Header.Set("Sec-Fetch-Mode", "no-cors")
	if w := serve(p, img); !strings.HasPrefix(w.Body.String(), "APP") {
		t.Fatal("sub-resource was blocked")
	}
	// The developer bypass header works and is not leaked to the app.
	dev := browserGet("https://anon01.example.test/")
	dev.Header.Set(skipHeader, "1")
	w = serve(p, dev)
	if !strings.HasPrefix(w.Body.String(), "APP") || strings.Contains(w.Body.String(), "skip=1") {
		t.Fatalf("skip header: %q", w.Body.String())
	}
	// Anonymous responses are never indexable.
	if !strings.Contains(w.Header().Get("X-Robots-Tag"), "noindex") {
		t.Fatal("anonymous tunnel response lacks noindex")
	}
}

var tokenRe = regexp.MustCompile(`name="t" value="([0-9a-f]+)"`)

func TestAnonymousWarningContinueFlow(t *testing.T) {
	p, sess := warnFront(t, "anon02", true, "session-A")
	page := serve(p, browserGet("https://anon02.example.test/a?b=1"))
	m := tokenRe.FindStringSubmatch(page.Body.String())
	if m == nil {
		t.Fatal("no form token on the page")
	}

	post := func(token, next, ip string) *httptest.ResponseRecorder {
		form := url.Values{"t": {token}, "next": {next}}
		r := httptest.NewRequest(http.MethodPost, "https://anon02.example.test"+ackPath, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.RemoteAddr = ip + ":1"
		return serve(p, r)
	}

	// A token minted for another visitor (cross-site auto-submit) is refused.
	if w := post(m[1], "/", "198.51.100.9"); w.Code != http.StatusForbidden {
		t.Fatalf("foreign-IP token accepted: %d", w.Code)
	}
	if w := post("deadbeef", "/", "203.0.113.7"); w.Code != http.StatusForbidden {
		t.Fatalf("forged token accepted: %d", w.Code)
	}
	// Open redirect attempts are pinned to the same host.
	w := post(m[1], "//evil.example/x", "203.0.113.7")
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" {
		t.Fatalf("redirect: %d %q", w.Code, w.Header().Get("Location"))
	}
	w = post(m[1], "/a?b=1", "203.0.113.7")
	if w.Header().Get("Location") != "/a?b=1" {
		t.Fatalf("next lost: %q", w.Header().Get("Location"))
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != ackCookieName || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].Domain != "" {
		t.Fatalf("bad ack cookie: %+v", cookies)
	}

	// With the cookie the app is reached and never sees the proxy cookie.
	r := browserGet("https://anon02.example.test/a")
	r.Header.Set("Cookie", "app=1; "+ackCookieName+"="+cookies[0].Value+"; other=2")
	got := serve(p, r).Body.String()
	if !strings.HasPrefix(got, "APP") || strings.Contains(got, ackCookieName) || !strings.Contains(got, "app=1") || !strings.Contains(got, "other=2") {
		t.Fatalf("ack cookie handling: %q", got)
	}

	// A new owner of the same random subdomain (new session key) warns again.
	p.UnregisterClient("anon02", sess)
	if err := p.RegisterClient("anon02", &warnTestSession{localTestSession: sess.localTestSession, key: "session-B", warn: true}); err != nil {
		t.Fatal(err)
	}
	r = browserGet("https://anon02.example.test/a")
	r.Header.Set("Cookie", ackCookieName+"="+cookies[0].Value)
	if strings.HasPrefix(serve(p, r).Body.String(), "APP") {
		t.Fatal("acknowledgement carried over to a different tunnel session")
	}
}

func TestStripAckCookie(t *testing.T) {
	h := http.Header{}
	h.Add("Cookie", ackCookieName+"=x")
	h.Add("Cookie", "a=1;"+ackCookieName+"=y; b=2")
	stripAckCookie(h)
	if got := h.Values("Cookie"); len(got) != 1 || got[0] != "a=1; b=2" {
		t.Fatalf("got %q", got)
	}
}
