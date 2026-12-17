package http

import (
	"fmt"
	"html"
	"net/http"
	"strings"
)

// Msg is a bilingual string (English default, Vietnamese when the visitor
// prefers it).
type Msg struct{ EN, VI string }

func prefersVI(r *http.Request) bool {
	al := strings.ToLower(r.Header.Get("Accept-Language"))
	return strings.HasPrefix(al, "vi")
}

// WriteErrorPageL renders the error page in the visitor's language.
func WriteErrorPageL(w http.ResponseWriter, r *http.Request, status int, title, msgHTML Msg, siteDomain string) {
	if fromEdge(r) {
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, title.EN, status)
		return
	}
	if prefersVI(r) {
		writeErrorPage(w, status, title.VI, msgHTML.VI, siteDomain, "vi", "Vận hành bởi", "Báo cáo lạm dụng", "/vi")
		return
	}
	writeErrorPage(w, status, title.EN, msgHTML.EN, siteDomain, "en", "Powered by", "Report abuse", "")
}

type edgeKey struct{}

// fromEdge: a WAF edge asked on behalf of its own visitor. It shows its own
// page, so ours stays a bare line.
func fromEdge(r *http.Request) bool {
	return r != nil && r.Context().Value(edgeKey{}) != nil
}

// WriteErrorPage renders a small branded error page (English).
// msgHTML must already be escaped by the caller (it may contain <code>).
func WriteErrorPage(w http.ResponseWriter, status int, title, msgHTML, siteDomain string) {
	writeErrorPage(w, status, title, msgHTML, siteDomain, "en", "Powered by", "Report abuse", "")
}

func writeErrorPage(w http.ResponseWriter, status int, title, msgHTML, siteDomain, lang, powered, abuse, prefix string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(status)
	site := "https://" + html.EscapeString(siteDomain)
	// #nosec G705 -- title and siteDomain are escaped with html.EscapeString; msgHTML is caller-escaped; lang and prefix are constant.
	fmt.Fprintf(w, errorPageTpl, lang, status, html.EscapeString(title), status, html.EscapeString(title), msgHTML, site+prefix, powered, site, site+prefix, abuse)
}

const errorPageTpl = `<!doctype html><html lang="%s"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex">
<title>%d · %s · ProxVN</title>
<style>
:root{color-scheme:light;--bg:#f7f7f7;--card:#ffffff;--fg:#171717;--mut:#666666;--bd:#dedede;--soft:#f3f3f3;--accent:#171717;--sh:0 1px 2px rgba(0,0,0,.06),0 12px 28px -18px rgba(0,0,0,.22)}
*{box-sizing:border-box}body{margin:0;min-height:100vh;display:grid;place-items:center;background:var(--bg);color:var(--fg);font:16px/1.65 system-ui,-apple-system,"Segoe UI",sans-serif;padding:24px;-webkit-font-smoothing:antialiased}
.c{max-width:560px;width:100%%;background:var(--card);border:1px solid var(--bd);border-radius:20px;padding:32px;box-shadow:var(--sh)}
.top{display:flex;align-items:center;justify-content:space-between;gap:16px;padding-bottom:24px;border-bottom:1px solid var(--bd)}.b{display:flex;align-items:center;gap:11px;font-weight:750;letter-spacing:-.025em}.b svg{width:34px;height:34px;flex:none}
.kind{font-size:11px;line-height:1.2;font-weight:700;letter-spacing:.12em;color:var(--mut);text-align:right}
.content{padding:28px 0 25px}.s{display:inline-flex;align-items:center;gap:8px;font:700 12px/1 ui-monospace,SFMono-Regular,Menlo,monospace;letter-spacing:.055em;color:var(--mut);background:var(--soft);border:1px solid var(--bd);padding:8px 10px;border-radius:999px}
.s:before{content:"";width:7px;height:7px;border-radius:50%%;background:#737373}h1{margin:18px 0 8px;font-size:clamp(23px,5vw,30px);line-height:1.25;letter-spacing:-.035em}p{margin:0;color:var(--mut);word-break:break-word}code{font:14px ui-monospace,Menlo,monospace;background:var(--soft);border:1px solid var(--bd);padding:1px 6px;border-radius:6px;color:var(--fg)}
.actions{display:flex;gap:10px;flex-wrap:wrap;margin-top:24px}.home{display:inline-flex;align-items:center;justify-content:center;min-height:44px;padding:0 16px;border-radius:10px;background:var(--accent);color:var(--card);text-decoration:none;font-weight:650}.home:hover{opacity:.86}.home:focus-visible,a:focus-visible{outline:3px solid #777;outline-offset:3px}.f{border-top:1px solid var(--bd);padding-top:18px;font-size:13px;color:var(--mut);display:flex;justify-content:space-between;gap:12px;flex-wrap:wrap}
a{color:inherit;text-decoration:none;font-weight:600}a:hover{text-decoration:underline}
@media (max-width:460px){body{padding:16px}.c{padding:22px 20px;border-radius:16px}.top{padding-bottom:18px}.kind{max-width:105px}.content{padding:22px 0}.f{flex-direction:column;gap:8px}}
</style></head><body><main class="c"><div class="top"><div class="b"><svg viewBox="0 0 64 64" aria-hidden="true"><rect width="64" height="64" rx="16" fill="#141414"/><rect x=".5" y=".5" width="63" height="63" rx="15.5" fill="none" stroke="#fff" stroke-opacity=".16"/><path d="M17 49V15h16a13 13 0 0 1 0 26h-7v8h-9Zm9-17h7a4 4 0 0 0 0-8h-7v8Z" fill="#fff" fill-rule="evenodd"/><path d="M33 46h16m-6-6 6 6-6 6" fill="none" stroke="#fff" stroke-width="5" stroke-linecap="round" stroke-linejoin="round"/></svg><span>ProxVN</span></div><div class="kind">TUNNEL<br>GATEWAY</div></div><section class="content"><span class="s">HTTP %d</span><h1>%s</h1><p>%s</p><div class="actions"><a class="home" href="%s">ProxVN Tunnel</a></div></section>
<div class="f"><span>%s <a href="%s">ProxVN Tunnel</a></span><a href="%s/about#abuse">%s</a></div></main></body></html>`
