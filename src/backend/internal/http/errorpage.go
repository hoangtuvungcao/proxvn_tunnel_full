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
	if prefersVI(r) {
		writeErrorPage(w, status, title.VI, msgHTML.VI, siteDomain, "vi", "Vận hành bởi", "Báo cáo lạm dụng", "/vi")
		return
	}
	writeErrorPage(w, status, title.EN, msgHTML.EN, siteDomain, "en", "Powered by", "Report abuse", "")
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
	w.WriteHeader(status)
	site := "https://" + html.EscapeString(siteDomain)
	fmt.Fprintf(w, errorPageTpl, lang, status, html.EscapeString(title), status, html.EscapeString(title), msgHTML, powered, site, site+prefix, abuse)
}

const errorPageTpl = `<!doctype html><html lang="%s"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex">
<title>%d · %s · ProxVN</title>
<style>
:root{--bg:#f6f7fb;--card:#fff;--fg:#0d1424;--mut:#5d6679;--bd:#e2e6ef;--ac:#4f46e5;--code:#f3f5fa;--sh:0 1px 2px rgba(15,23,42,.05),0 8px 24px -12px rgba(15,23,42,.12)}
@media (prefers-color-scheme:dark){:root{--bg:#080c16;--card:#0f1626;--fg:#e9edf6;--mut:#8d97ad;--bd:#1c2538;--ac:#8b8cff;--code:#141c2f;--sh:0 1px 2px rgba(0,0,0,.4),0 12px 32px -16px rgba(0,0,0,.6)}}
*{box-sizing:border-box}body{margin:0;min-height:100vh;display:grid;place-items:center;background:var(--bg);color:var(--fg);font:16px/1.6 "Be Vietnam Pro",system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;padding:16px;-webkit-font-smoothing:antialiased}
.c{max-width:520px;width:100%%;background:var(--card);border:1px solid var(--bd);border-radius:18px;padding:28px;box-shadow:var(--sh)}
.b{display:flex;align-items:center;gap:10px;font-weight:800;letter-spacing:-.02em;margin-bottom:20px}.b svg{width:30px;height:30px;flex:none}
.s{display:inline-block;font:700 12px/1 ui-monospace,SFMono-Regular,Menlo,monospace;color:var(--ac);letter-spacing:.08em;background:color-mix(in srgb,var(--ac) 12%%,transparent);padding:5px 8px;border-radius:6px}
h1{margin:12px 0 8px;font-size:24px;line-height:1.25;letter-spacing:-.015em}p{margin:0 0 20px;color:var(--mut);word-break:break-word}code{font:14px ui-monospace,Menlo,monospace;background:var(--code);border:1px solid var(--bd);padding:1px 6px;border-radius:6px;color:var(--fg)}
a{color:var(--ac);text-decoration:none;font-weight:600}a:hover{text-decoration:underline}.f{border-top:1px solid var(--bd);padding-top:14px;font-size:14px;color:var(--mut);display:flex;justify-content:space-between;gap:12px;flex-wrap:wrap}
@media (max-width:420px){.c{padding:22px 18px}h1{font-size:21px}}
</style></head><body><main class="c"><div class="b"><svg viewBox="0 0 64 64" aria-hidden="true"><defs><linearGradient id="g" x1="8" y1="4" x2="58" y2="62" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#5b4cf5"/><stop offset=".55" stop-color="#3b6cf6"/><stop offset="1" stop-color="#06c4d4"/></linearGradient></defs><rect width="64" height="64" rx="15" fill="url(#g)"/><path d="M20 49V15h12.5a10.5 10.5 0 0 1 0 21H27" fill="none" stroke="#fff" stroke-width="7" stroke-linecap="round" stroke-linejoin="round"/><path d="M33 46h13m-5-5 5 5-5 5" fill="none" stroke="#fff" stroke-width="5" stroke-linecap="round" stroke-linejoin="round"/></svg>ProxVN</div><span class="s">HTTP %d</span><h1>%s</h1><p>%s</p>
<div class="f"><span>%s <a href="%s">ProxVN Tunnel</a></span><a href="%s/about#abuse">%s</a></div></main></body></html>`
