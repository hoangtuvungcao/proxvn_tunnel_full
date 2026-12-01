package main

// Web inspector for SSH tunnels: `ssh -L4300:localhost:4300 -R0:... host`
// then open http://localhost:4300. The "local forward" never reaches the
// network: the channel is served by an in-process HTTP server that only
// knows this tunnel's own request log.

import (
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"
)

const maxInspectorConns = 16

type sshInspector struct {
	srv    *http.Server
	ln     *chanListener
	active atomic.Int32
}

// chanListener turns accepted SSH channels into net.Listener connections.
type chanListener struct {
	conns chan net.Conn
	done  chan struct{}
	once  sync.Once
}

func newChanListener() *chanListener {
	return &chanListener{conns: make(chan net.Conn, maxInspectorConns), done: make(chan struct{})}
}

func (l *chanListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *chanListener) Close() error {
	l.once.Do(func() { close(l.done) })
	return nil
}

func (l *chanListener) Addr() net.Addr { return inspectorAddr }

func (l *chanListener) push(c net.Conn) bool {
	select {
	case l.conns <- c:
		return true
	case <-l.done:
		return false
	default:
		return false
	}
}

var inspectorAddr = &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: sshInspectorPort}

func (t *sshTunnel) serveInspector(ch ssh.Channel) {
	t.inspM.Lock()
	if t.insp == nil {
		insp := &sshInspector{ln: newChanListener()}
		insp.srv = &http.Server{
			Handler:           t.inspectorHandler(),
			ReadHeaderTimeout: 10 * time.Second,
			MaxHeaderBytes:    16 << 10,
			ConnState: func(_ net.Conn, st http.ConnState) {
				switch st {
				case http.StateNew:
					insp.active.Add(1)
				case http.StateClosed, http.StateHijacked:
					insp.active.Add(-1)
				}
			},
		}
		t.insp = insp
		go func() { _ = insp.srv.Serve(insp.ln) }()
	}
	insp := t.insp
	t.inspM.Unlock()
	if insp.active.Load() >= maxInspectorConns || !insp.ln.push(&sshChannelConn{Channel: ch, local: inspectorAddr, remote: inspectorAddr}) {
		_ = ch.Close()
	}
}

func (t *sshTunnel) closeInspector() {
	t.inspM.Lock()
	insp := t.insp
	t.insp = nil
	t.inspM.Unlock()
	if insp != nil {
		_ = insp.srv.Close()
		_ = insp.ln.Close()
	}
}

// localHostHeader defeats DNS rebinding: a web page in the owner's browser
// must not be able to read the log through a hostname it controls.
func localHostHeader(host string) bool {
	h := host
	if hh, _, err := net.SplitHostPort(host); err == nil {
		h = hh
	}
	h = strings.Trim(strings.ToLower(h), "[]")
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

func (t *sshTunnel) inspectorHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/requests", func(w http.ResponseWriter, r *http.Request) {
		after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
		t.mu.Lock()
		var protocol string
		var expires int64
		if t.session != nil {
			protocol = t.session.protocol
			if !t.session.expiresAt.IsZero() {
				expires = t.session.expiresAt.Unix()
			}
		}
		t.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"url": t.publicURL(), "protocol": protocol, "anonymous": t.anonymous(),
			"expires_at": expires, "items": t.reqs.since(after),
		})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(inspectorPage))
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !localHostHeader(r.Host) {
			http.Error(w, "open this page as http://localhost:4300", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; frame-ancestors 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		mux.ServeHTTP(w, r)
	})
}

const inspectorPage = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>ProxVN Inspector</title>
<style>
:root{--bg:#f6f7fb;--card:#fff;--fg:#0d1424;--mut:#5d6679;--bd:#e2e6ef;--ac:#4f46e5;--ok:#15803d;--warn:#b45309;--bad:#b91c1c;--code:#f3f5fa}
@media (prefers-color-scheme:dark){:root{--bg:#080c16;--card:#0f1626;--fg:#e9edf6;--mut:#8d97ad;--bd:#1c2538;--ac:#8b8cff;--ok:#4ade80;--warn:#fbbf24;--bad:#f87171;--code:#141c2f}}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--fg);font:14px/1.5 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
header{padding:14px 16px;border-bottom:1px solid var(--bd);background:var(--card);display:flex;gap:12px;align-items:center;flex-wrap:wrap}
header b{font-size:16px}header a{color:var(--ac);word-break:break-all}.mut{color:var(--mut)}
main{padding:12px 16px;max-width:1200px;margin:0 auto}
table{width:100%;border-collapse:collapse;background:var(--card);border:1px solid var(--bd);border-radius:10px;overflow:hidden}
th,td{text-align:left;padding:7px 10px;border-bottom:1px solid var(--bd);vertical-align:top}th{color:var(--mut);font-weight:600;font-size:12px}
tr.r{cursor:pointer}tr.r:hover{background:var(--code)}td.u{font-family:ui-monospace,Menlo,monospace;word-break:break-all}
.s2{color:var(--ok)}.s3{color:var(--ac)}.s4{color:var(--warn)}.s5{color:var(--bad)}
pre{margin:0;white-space:pre-wrap;word-break:break-all;font:12px/1.5 ui-monospace,Menlo,monospace;background:var(--code);padding:10px;border-radius:8px}
.d{display:grid;grid-template-columns:1fr 1fr;gap:10px}@media (max-width:700px){.d{grid-template-columns:1fr}.hide{display:none}}
button{font:inherit;background:transparent;color:var(--ac);border:1px solid var(--bd);border-radius:8px;padding:4px 10px;cursor:pointer;transition:background .15s}button:hover{background:var(--code)}
tr.new td{animation:flash 1.6s ease-out}@keyframes flash{from{background:color-mix(in srgb,var(--ac) 18%,transparent)}}
.live{display:inline-flex;align-items:center;gap:6px;font-size:12px;color:var(--ok)}.live:before{content:"";width:8px;height:8px;border-radius:50%;background:currentColor;animation:pulse 2s infinite}
.live.off{color:var(--mut)}.live.off:before{animation:none}@keyframes pulse{50%{opacity:.35}}
@media (prefers-reduced-motion:reduce){tr.new td,.live:before{animation:none}}
</style></head><body>
<header><b>ProxVN Inspector</b><a id="url" target="_blank" rel="noopener"></a><span class="mut" id="meta"></span><span class="live" id="live">live</span><span style="flex:1"></span><button id="clr">Clear</button></header>
<main><table><thead><tr><th>Time</th><th>Method</th><th>Status</th><th>Path</th><th class="hide">Duration</th><th class="hide">Size</th><th class="hide">Client</th></tr></thead><tbody id="rows"></tbody></table>
<p class="mut" id="empty">Waiting for requests… Open the public URL to see traffic here.</p></main>
<script>
var after=0,items=[],open={},fresh={},booted=false;
function esc(s){return String(s==null?"":s).replace(/[&<>"']/g,function(c){return{"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]})}
function size(n){return n<1024?n+" B":n<1048576?(n/1024).toFixed(1)+" KB":(n/1048576).toFixed(1)+" MB"}
function hdrs(h){if(!h)return"";return Object.keys(h).sort().map(function(k){return k+": "+h[k].join(", ")}).join("\n")}
function render(){var b=document.getElementById("rows"),out="";
for(var i=items.length-1;i>=0;i--){var it=items[i],st=it.status||"",cls="s"+String(st).charAt(0);
out+='<tr class="r'+(fresh[it.seq]?' new':'')+'" data-s="'+it.seq+'"><td>'+esc(new Date(it.time).toLocaleTimeString())+'</td><td>'+esc(it.method)+'</td><td class="'+cls+'">'+esc(st)+'</td><td class="u">'+esc(it.uri)+(it.note?' <span class="mut">('+esc(it.note)+')</span>':'')+'</td><td class="hide">'+esc(it.duration_ms)+' ms</td><td class="hide">'+size(it.bytes||0)+'</td><td class="hide">'+esc(it.client_ip)+'</td></tr>';
if(open[it.seq])out+='<tr><td colspan="7"><div class="d"><div><div class="mut">Request headers</div><pre>'+esc(hdrs(it.request_headers))+'</pre></div><div><div class="mut">Response headers</div><pre>'+esc(hdrs(it.response_headers))+'</pre></div></div></td></tr>';}
b.innerHTML=out;fresh={};document.getElementById("empty").style.display=items.length?"none":"";}
document.getElementById("rows").addEventListener("click",function(e){var tr=e.target.closest("tr.r");if(!tr)return;var s=tr.getAttribute("data-s");open[s]=!open[s];render();});
document.getElementById("clr").onclick=function(){items=[];open={};render();};
function poll(){fetch("/api/requests?after="+after).then(function(r){return r.json()}).then(function(d){
var u=document.getElementById("url");u.textContent=d.url;if(/^https:/.test(d.url))u.href=d.url;
var m=d.protocol+(d.anonymous?" · anonymous":"");if(d.expires_at){m+=" · expires in "+Math.max(0,Math.round((d.expires_at*1000-Date.now())/60000))+" min"}
document.getElementById("meta").textContent=m;
(d.items||[]).forEach(function(it){items.push(it);if(booted)fresh[it.seq]=1;after=Math.max(after,it.seq)});booted=true;if(items.length>500)items=items.slice(-500);
var lv=document.getElementById("live");lv.className="live";lv.textContent="live";if((d.items||[]).length||!items.length)render();
}).catch(function(){var lv=document.getElementById("live");lv.className="live off";lv.textContent="tunnel closed"}).finally(function(){setTimeout(poll,1000)});}
poll();
</script></body></html>`
