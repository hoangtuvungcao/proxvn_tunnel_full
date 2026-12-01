package http

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Anonymous tunnels need no download and no account, which makes them
// attractive for phishing. Browser visitors of such tunnels first see a
// click-through warning (like ngrok's free tier). The page is served by the
// proxy itself, so the tunnel owner can neither remove nor restyle it.
//
// Bypass rules (none of them help a phishing link):
//   - non-navigation requests (curl, webhooks, fetch/XHR, images) pass,
//   - the ProxVN-Skip-Warning request header passes (links cannot set headers),
//   - a signed __Host- cookie set after clicking "Continue" passes.
//
// The cookie is HMAC-bound to the subdomain and the tunnel session key, so an
// acknowledgement never carries over to the next owner of a recycled random
// subdomain. The __Host- prefix stops sibling subdomains from planting it.
// The "Continue" form carries a token bound to subdomain + visitor IP + time,
// so a third-party page cannot auto-submit it on a victim's behalf.

// AbuseWarner is implemented by sessions whose visitors must see the warning.
type AbuseWarner interface {
	AbuseWarning() bool
}

const (
	ackCookieName   = "__Host-proxvn-ack"
	ackPath         = "/.proxvn/continue"
	skipHeader      = "ProxVN-Skip-Warning"
	ackFormBucket   = 10 * time.Minute
	ackCookieMaxAge = 24 * time.Hour
)

func (p *HTTPProxyServer) mac(parts ...string) string {
	m := hmac.New(sha256.New, p.warnKey)
	for _, part := range parts {
		m.Write([]byte(part))
		m.Write([]byte{0})
	}
	return hex.EncodeToString(m.Sum(nil))
}

func (p *HTTPProxyServer) ackCookieValue(sub string, route *tunnelRoute) string {
	return p.mac("ack", sub, route.client.GetKey())
}

func (p *HTTPProxyServer) formToken(sub, ip string, bucket int64) string {
	return p.mac("form", sub, ip, strconv.FormatInt(bucket, 10))
}

func (p *HTTPProxyServer) validFormToken(sub, ip, token string) bool {
	now := time.Now().Unix() / int64(ackFormBucket/time.Second)
	for _, b := range []int64{now, now - 1} {
		if hmac.Equal([]byte(token), []byte(p.formToken(sub, ip, b))) {
			return true
		}
	}
	return false
}

// isNavigation reports whether a request is a top-level page load by a browser.
func isNavigation(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	if mode := r.Header.Get("Sec-Fetch-Mode"); mode != "" {
		return mode == "navigate"
	}
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

// safeNext keeps the post-acknowledgement redirect on the same host.
func safeNext(next string) string {
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") || strings.ContainsAny(next, "\r\n") {
		return "/"
	}
	return next
}

// serveInterstitial handles the warning flow. It returns true when it wrote
// the response and the request must not reach the tunnel.
func (p *HTTPProxyServer) serveInterstitial(w http.ResponseWriter, r *http.Request, sub, ip string, route *tunnelRoute) bool {
	if r.URL.Path == ackPath {
		if r.Method != http.MethodPost {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return true
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if err := r.ParseForm(); err != nil || !p.validFormToken(sub, ip, r.PostForm.Get("t")) {
			WriteErrorPageL(w, r, http.StatusForbidden, Msg{"Link expired", "Liên kết đã hết hạn"}, Msg{
				`The confirmation expired. <a href="/">Open the page again</a>.`,
				`Xác nhận đã hết hạn. <a href="/">Mở lại trang</a>.`,
			}, p.siteDomain)
			return true
		}
		http.SetCookie(w, &http.Cookie{
			Name: ackCookieName, Value: p.ackCookieValue(sub, route), Path: "/",
			MaxAge: int(ackCookieMaxAge / time.Second), Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
		})
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, safeNext(r.PostForm.Get("next")), http.StatusSeeOther) // #nosec G710 -- safeNext only allows same-host paths.
		return true
	}
	if r.Header.Get(skipHeader) != "" || !isNavigation(r) {
		return false
	}
	if c, err := r.Cookie(ackCookieName); err == nil && hmac.Equal([]byte(c.Value), []byte(p.ackCookieValue(sub, route))) {
		return false
	}
	p.writeInterstitial(w, r, sub, ip)
	return true
}

// stripAckCookie removes the proxy's own cookie before the request reaches
// the user's app.
func stripAckCookie(h http.Header) {
	lines := h.Values("Cookie")
	if len(lines) == 0 {
		return
	}
	h.Del("Cookie")
	for _, line := range lines {
		parts := strings.Split(line, ";")
		kept := parts[:0]
		for _, part := range parts {
			if strings.HasPrefix(strings.TrimSpace(part), ackCookieName+"=") {
				continue
			}
			kept = append(kept, part)
		}
		if joined := strings.TrimSpace(strings.Join(kept, ";")); joined != "" {
			h.Add("Cookie", joined)
		}
	}
}

func (p *HTTPProxyServer) writeInterstitial(w http.ResponseWriter, r *http.Request, sub, ip string) {
	vi := prefersVI(r)
	host := html.EscapeString(sub + "." + p.baseDomain)
	token := p.formToken(sub, ip, time.Now().Unix()/int64(ackFormBucket/time.Second))
	next := html.EscapeString(safeNext(r.URL.RequestURI()))
	site := "https://" + p.siteDomain

	t := struct{ lang, title, lead, b1, b2, b3, cont, report, dev, siteLink string }{
		"en", "You are about to visit a site shared through an anonymous tunnel",
		"<code>" + host + "</code> is served from someone's own computer through an anonymous ProxVN tunnel. ProxVN does not check what it shows.",
		"Do not enter passwords, bank details or one-time codes unless you know and trust the person who sent you this link.",
		"Be careful with downloads and with pages that imitate banks, wallets, social networks or government services.",
		"Anonymous tunnels expire automatically and are not affiliated with ProxVN.",
		"I understand, continue", "Report abuse",
		"Developer? Send the <code>" + skipHeader + ": 1</code> header, or connect with an API key to remove this page.",
		site,
	}
	if vi {
		t = struct{ lang, title, lead, b1, b2, b3, cont, report, dev, siteLink string }{
			"vi", "Bạn sắp mở một trang được chia sẻ qua tunnel ẩn danh",
			"<code>" + host + "</code> chạy trên máy tính cá nhân của ai đó thông qua tunnel ẩn danh của ProxVN. ProxVN không kiểm duyệt nội dung trang này.",
			"Không nhập mật khẩu, thông tin ngân hàng hay mã OTP nếu bạn không biết và tin tưởng người đã gửi đường link.",
			"Cẩn thận với file tải về và các trang giả mạo ngân hàng, ví điện tử, mạng xã hội hay cơ quan nhà nước.",
			"Tunnel ẩn danh tự hết hạn và không thuộc về ProxVN.",
			"Tôi đã hiểu, tiếp tục", "Báo cáo lạm dụng",
			"Bạn là developer? Gửi header <code>" + skipHeader + ": 1</code>, hoặc kết nối bằng API key để bỏ trang này.",
			site + "/vi",
		}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	fmt.Fprintf(w, interstitialTpl, t.lang, html.EscapeString(t.title), html.EscapeString(t.title), t.lead, t.b1, t.b2, t.b3,
		ackPath, html.EscapeString(token), next, html.EscapeString(t.cont), html.EscapeString(t.siteLink+"/about?report="+url.QueryEscape(sub+"."+p.baseDomain)+"#abuse"), html.EscapeString(t.report), t.dev)
}

const interstitialTpl = `<!doctype html><html lang="%s"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex,nofollow">
<title>%s</title>
<style>
:root{--bg:#f6f7fb;--card:#fff;--fg:#0d1424;--mut:#5d6679;--bd:#e2e6ef;--ac:#4f46e5;--warn:#b45309;--wbg:#fff7ed;--code:#f3f5fa}
@media (prefers-color-scheme:dark){:root{--bg:#080c16;--card:#0f1626;--fg:#e9edf6;--mut:#8d97ad;--bd:#1c2538;--ac:#8b8cff;--warn:#fbbf24;--wbg:#2a1d0a;--code:#141c2f}}
*{box-sizing:border-box}body{margin:0;min-height:100vh;display:grid;place-items:center;background:var(--bg);color:var(--fg);font:16px/1.6 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;padding:16px}
.c{max-width:560px;width:100%%;background:var(--card);border:1px solid var(--bd);border-radius:18px;padding:28px;box-shadow:0 1px 2px rgba(15,23,42,.05),0 12px 32px -16px rgba(15,23,42,.18);animation:in .35s ease-out both}
@keyframes in{from{opacity:0;transform:translateY(8px)}}
.b{display:flex;align-items:center;gap:10px;font-weight:800;letter-spacing:-.02em;margin-bottom:18px}.b svg{width:28px;height:28px;flex:none}
.w{display:inline-block;font:700 12px/1 ui-monospace,Menlo,monospace;color:var(--warn);background:var(--wbg);padding:6px 9px;border-radius:6px;letter-spacing:.06em}
h1{margin:12px 0 10px;font-size:22px;line-height:1.3}p{margin:0 0 14px;color:var(--mut);word-break:break-word}ul{margin:0 0 20px;padding-left:20px;color:var(--fg)}li{margin:6px 0}
code{font:14px ui-monospace,Menlo,monospace;background:var(--code);border:1px solid var(--bd);padding:1px 6px;border-radius:6px;color:var(--fg)}
button{font:600 16px system-ui,sans-serif;background:var(--ac);color:#fff;border:0;border-radius:10px;padding:12px 18px;cursor:pointer;width:100%%;transition:transform .12s ease,filter .12s ease,box-shadow .12s ease}
button:hover{filter:brightness(1.08);box-shadow:0 6px 18px -8px var(--ac)}button:active{transform:translateY(1px)}button:focus-visible{outline:3px solid color-mix(in srgb,var(--ac) 45%%,transparent);outline-offset:2px}
@media (prefers-reduced-motion:reduce){.c{animation:none}button{transition:none}}
a{color:var(--ac);font-weight:600;text-decoration:none}.f{margin-top:16px;font-size:14px;color:var(--mut);display:flex;justify-content:space-between;gap:12px;flex-wrap:wrap}
</style></head><body><main class="c"><div class="b"><svg viewBox="0 0 64 64" aria-hidden="true"><defs><linearGradient id="g" x1="8" y1="4" x2="58" y2="62" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#5b4cf5"/><stop offset=".55" stop-color="#3b6cf6"/><stop offset="1" stop-color="#06c4d4"/></linearGradient></defs><rect width="64" height="64" rx="15" fill="url(#g)"/><path d="M20 49V15h12.5a10.5 10.5 0 0 1 0 21H27" fill="none" stroke="#fff" stroke-width="7" stroke-linecap="round" stroke-linejoin="round"/><path d="M33 46h13m-5-5 5 5-5 5" fill="none" stroke="#fff" stroke-width="5" stroke-linecap="round" stroke-linejoin="round"/></svg>ProxVN</div><span class="w">⚠ ANONYMOUS TUNNEL</span><h1>%s</h1><p>%s</p>
<ul><li>%s</li><li>%s</li><li>%s</li></ul>
<form method="post" action="%s"><input type="hidden" name="t" value="%s"><input type="hidden" name="next" value="%s"><button type="submit">%s</button></form>
<div class="f"><a href="%s" rel="noopener">%s</a></div><p style="margin:14px 0 0;font-size:13px">%s</p></main></body></html>`
