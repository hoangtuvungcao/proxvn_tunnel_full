#!/usr/bin/env python3
"""Build the static ProxVN website (landing, docs, blog, legal pages).

Shared header/footer/SEO live here so every page stays consistent.
Placeholders such as __SITE_DOMAIN__ are filled in by the Go server at
request time, so the same files work for proxvn.io.vn and self-hosted
servers.

Usage:  python3 scripts/build-site.py      (writes into src/frontend/)
"""
import html
import json
import os
import pathlib
import re

ROOT = pathlib.Path(__file__).resolve().parent.parent / "src" / "frontend"
V = "__VERSION__"
SITE = "https://__SITE_DOMAIN__"
LANG = "en"  # current build language: "en" (root) or "vi" (/vi/)


def L(en, vi):
    """Pick a string for the language being built."""
    return vi if LANG == "vi" else en


def pfx():
    return "/vi" if LANG == "vi" else ""


def icon(name, cls=""):
    c = f' class="{cls}"' if cls else ""
    return f'<svg{c} aria-hidden="true"><use href="/assets/img/icons.svg?v={V}#{name}"/></svg>'


def nav_items():
    return [
        (pfx() + "/", L("Home", "Trang chủ")),
        (pfx() + "/docs/", L("Docs", "Tài liệu")),
        (pfx() + "/download", L("Download", "Tải về")),
        (pfx() + "/blog/", "Blog"),
        (pfx() + "/docs/self-host", L("Self-host", "Tự host")),
    ]


def header(active, alt_url):
    items = nav_items()
    links = "".join(
        f'<a href="{h}"{" aria-current=\"page\"" if h == active else ""}>{t}</a>' for h, t in items
    )
    other = "Tiếng Việt" if LANG == "en" else "English"
    other_short = "VI" if LANG == "en" else "EN"
    mlinks = "".join(f'<a href="{h}">{t}</a>' for h, t in items) + f'<a href="/console/">Console</a><a href="{alt_url}" hreflang="{"vi" if LANG == "en" else "en"}">{other}</a>'
    return f"""<a class="skip" href="#main">{L("Skip to content", "Bỏ qua tới nội dung")}</a>
<div class="announce" role="status"></div>
<header class="site-header">
  <div class="container nav">
    <a class="brand" href="{pfx()}/" aria-label="ProxVN">
      <img class="brand-mark" src="/assets/img/logo.svg?v={V}" width="30" height="30" alt="">
      ProxVN
    </a>
    <nav class="nav-links" aria-label="Main">{links}</nav>
    <div class="nav-right">
      <a class="icon-btn lang-btn" href="{alt_url}" hreflang="{"vi" if LANG == "en" else "en"}" title="{other}" data-lang-switch>{other_short}</a>
      <button class="icon-btn" type="button" data-theme-toggle aria-label="{L("Toggle dark mode", "Đổi giao diện sáng/tối")}">{icon("moon")}</button>
      <a class="btn btn-ghost btn-sm desk" href="/console/">Console</a>
      <a class="btn btn-primary btn-sm" href="{pfx()}/download">{icon("download")}<span>{L("Get ProxVN", "Tải ProxVN")}</span></a>
      <button class="icon-btn menu-btn" type="button" data-menu aria-expanded="false" aria-label="Menu">{icon("menu")}</button>
    </div>
  </div>
  <nav class="mobile-nav" aria-label="Mobile">{mlinks}</nav>
</header>"""


def footer():
    P = pfx()
    return f"""<footer class="site-footer">
  <div class="container">
    <div class="foot">
      <div>
        <a class="brand" href="{P}/"><img class="brand-mark" src="/assets/img/logo.svg?v={V}" width="28" height="28" alt=""> ProxVN</a>
        <p style="margin-top:12px;max-width:22rem">{L("The free, stable ngrok alternative. HTTPS, TCP, UDP and file sharing in a single binary.", "Giải pháp thay thế ngrok miễn phí và ổn định. HTTPS, TCP, UDP và chia sẻ file trong một file chạy duy nhất.")}</p>
        <p><span class="dot" style="display:inline-block;margin-right:8px"></span><span data-status>{L("Checking server status…", "Đang kiểm tra trạng thái…")}</span></p>
      </div>
      <div><h4>{L("Product", "Sản phẩm")}</h4><a href="{P}/download">{L("Download", "Tải về")}</a><a href="{P}/docs/">{L("Quick start", "Bắt đầu nhanh")}</a><a href="{P}/docs/mcp">{L("MCP for AI agents", "MCP cho AI agent")}</a><a href="{P}/docs/self-host">{L("Self-host", "Tự dựng server")}</a><a href="/console/">Console</a></div>
      <div><h4>{L("Guides", "Hướng dẫn")}</h4><a href="{P}/docs/webhook">{L("Test webhooks locally", "Test webhook thanh toán")}</a><a href="{P}/docs/game-server">{L("Host a game server", "Mở server game")}</a><a href="{P}/docs/file-sharing">{L("Share a folder", "Chia sẻ thư mục")}</a><a href="{P}/docs/troubleshooting">{L("Troubleshooting", "Xử lý sự cố")}</a><a href="{P}/blog/proxvn-vs-ngrok">ProxVN vs ngrok</a></div>
      <div><h4>{L("Company", "Thông tin")}</h4><a href="{P}/about">{L("About", "Giới thiệu")}</a><a href="{P}/about#abuse">{L("Report abuse", "Báo cáo lạm dụng")}</a><a href="{P}/privacy">{L("Privacy", "Chính sách bảo mật")}</a><a href="{P}/terms">{L("Terms", "Điều khoản sử dụng")}</a><a href="https://github.com/hoangtuvungcao/proxvn_tunnel_full" rel="noopener">GitHub</a><a href="#" data-donate hidden>{L("Support the project", "Ủng hộ dự án")}</a></div>
    </div>
    <div class="foot-bottom"><span>© <span data-year>__YEAR__</span> ProxVN · __SITE_DOMAIN__</span><span>v{V}</span></div>
  </div>
</footer>
<script src="/assets/js/site.js?v={V}" defer></script>"""


INTERNAL = re.compile(r'href="/(?!vi/|vi"|assets/|bin/|console|api/|install|favicon|site\.webmanifest|#)')


def page(path, title, desc, body, active="", jsonld=None, og_type="website", noindex=False):
    rel = path.removesuffix(".html")
    if rel == "index":
        rel = ""
    elif rel.endswith("/index"):
        rel = rel[: -len("index")]
    url_en = SITE + "/" + rel
    url_vi = SITE + "/vi/" + rel
    url = url_vi if LANG == "vi" else url_en
    alt = ("/" + rel) if LANG == "vi" else ("/vi/" + rel)
    if LANG == "vi":
        body = INTERNAL.sub('href="/vi/', body)
    ld = ""
    for obj in jsonld or []:
        ld += f'<script type="application/ld+json">{json.dumps(obj, ensure_ascii=False)}</script>\n'
    robots = '<meta name="robots" content="noindex">' if noindex else '<meta name="robots" content="index,follow,max-image-preview:large">'
    t = html.escape(title)
    d = html.escape(desc)
    doc = f"""<!doctype html>
<html lang="{LANG}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{t}</title>
<meta name="description" content="{d}">
{robots}
<link rel="canonical" href="{url}">
<link rel="alternate" hreflang="en" href="{url_en}">
<link rel="alternate" hreflang="vi" href="{url_vi}">
<link rel="alternate" hreflang="x-default" href="{url_en}">
<meta name="theme-color" content="#4f46e5">
<link rel="icon" href="/favicon.svg" type="image/svg+xml">
<link rel="apple-touch-icon" href="/assets/img/icon-192.png">
<link rel="manifest" href="/site.webmanifest">
<meta property="og:type" content="{og_type}">
<meta property="og:site_name" content="ProxVN">
<meta property="og:locale" content="{"vi_VN" if LANG == "vi" else "en_US"}">
<meta property="og:locale:alternate" content="{"en_US" if LANG == "vi" else "vi_VN"}">
<meta property="og:title" content="{t}">
<meta property="og:description" content="{d}">
<meta property="og:url" content="{url}">
<meta property="og:image" content="{SITE}/assets/img/og.png">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta name="twitter:card" content="summary_large_image">
<meta name="twitter:title" content="{t}">
<meta name="twitter:description" content="{d}">
<meta name="twitter:image" content="{SITE}/assets/img/og.png">
<link rel="preconnect" href="https://fonts.googleapis.com">
<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Be+Vietnam+Pro:wght@400;500;600;700;800&family=JetBrains+Mono:wght@400;500;700&display=swap">
<link rel="stylesheet" href="/assets/css/site.css?v={V}">
{ld}</head>
<body>
{header(pfx() + active if active else "", alt)}
<main id="main">
{body}
</main>
{footer()}
</body>
</html>
"""
    out = ROOT / ("vi/" + path if LANG == "vi" else path)
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(doc, encoding="utf-8")


def cmd(text, prompt="$"):
    return f'<div class="cmd"><span class="p">{prompt}</span><code>{html.escape(text)}</code><button class="copy" type="button" data-copy>{icon("copy")}Copy</button></div>'


def pre(text):
    lines = []
    for ln in text.strip("\n").split("\n"):
        e = html.escape(ln)
        if ln.lstrip().startswith("#"):
            e = f'<span class="cm">{e}</span>'
        lines.append(e)
    return "<pre><code>" + "\n".join(lines) + "</code></pre>"


def breadcrumb(items):
    home = L("Home", "Trang chủ")
    parts = [f'<a href="/">{home}</a>']
    ld_items = [{"@type": "ListItem", "position": 1, "name": home, "item": SITE + pfx() + "/"}]
    for i, (name, href) in enumerate(items, start=2):
        parts.append(f'<a href="{href}">{html.escape(name)}</a>' if href else html.escape(name))
        it = {"@type": "ListItem", "position": i, "name": name}
        if href:
            it["item"] = SITE + pfx() + href
        ld_items.append(it)
    return '<nav class="breadcrumb" aria-label="breadcrumb">' + " / ".join(parts) + "</nav>", {
        "@context": "https://schema.org", "@type": "BreadcrumbList", "itemListElement": ld_items}


# ---------------------------------------------------------------------------
# Docs
# ---------------------------------------------------------------------------
def docs_nav():
    return [
        (L("Getting started", "Bắt đầu"), [("index", L("Quick start", "Bắt đầu nhanh")), ("cli", L("CLI reference", "Lệnh & tùy chọn CLI")), ("account", L("Accounts & reserved names", "Tài khoản & tên miền cố định")), ("console", L("Console (web dashboard)", "Console (trang quản lý)")), ("addresses", L("Addresses & reconnects", "Địa chỉ & kết nối lại"))]),
        (L("Guides", "Hướng dẫn"), [("webhook", L("Test webhooks locally", "Test webhook thanh toán")), ("game-server", L("Game servers (UDP)", "Mở server game (UDP)")), ("file-sharing", L("Share a folder", "Chia sẻ thư mục")), ("mcp", L("MCP for AI agents", "MCP cho AI agent"))]),
        (L("Operations", "Vận hành"), [("self-host", L("Self-host a server", "Tự dựng server")), ("troubleshooting", L("Troubleshooting", "Xử lý sự cố"))]),
    ]


def docs_page(slug, title, desc, content):
    DOCS = docs_nav()
    FLAT = [(sl, ti) for _, items in DOCS for sl, ti in items]
    nav = ""
    for group, items in DOCS:
        nav += f"<h4>{group}</h4>"
        for s, t in items:
            href = "/docs/" if s == "index" else f"/docs/{s}"
            cur = ' aria-current="page"' if s == slug else ""
            nav += f'<a href="{href}"{cur}>{t}</a>'
    idx = [s for s, _ in FLAT].index(slug)
    pager = '<div class="pager">'
    if idx > 0:
        ps, pt = FLAT[idx - 1]
        pager += f'<a href="{"/docs/" if ps == "index" else "/docs/" + ps}">← {pt}</a>'
    else:
        pager += "<span></span>"
    if idx < len(FLAT) - 1:
        ns, nt = FLAT[idx + 1]
        pager += f'<a href="/docs/{ns}">{nt} →</a>'
    pager += "</div>"
    docs_label = L("Docs", "Tài liệu")
    bc, bc_ld = breadcrumb([(docs_label, "/docs/"), (title, None)] if slug != "index" else [(docs_label, None)])
    article = {
        "@context": "https://schema.org", "@type": "TechArticle", "headline": title, "description": desc,
        "inLanguage": LANG, "author": {"@type": "Organization", "name": "ProxVN"},
        "publisher": {"@type": "Organization", "name": "ProxVN", "logo": {"@type": "ImageObject", "url": SITE + "/assets/img/icon-512.png"}},
        "mainEntityOfPage": SITE + pfx() + ("/docs/" if slug == "index" else "/docs/" + slug),
    }
    body = f"""<div class="container docs">
<aside class="docs-nav" aria-label="Docs">{nav}</aside>
<article class="prose">
{bc}
{content}
<div class="ad-slot" data-ad="docs_bottom"></div>
<div class="sponsor" style="margin-top:24px"></div>
{pager}
</article>
</div>"""
    path = "docs/index.html" if slug == "index" else f"docs/{slug}.html"
    page(path, f"{title} – " + L("ProxVN Docs", "Tài liệu ProxVN"), desc, body, active="/docs/", jsonld=[bc_ld, article], og_type="article")


def build_docs_vi():
    docs_page("index", "Bắt đầu nhanh", "Cài ProxVN và đưa localhost ra Internet trong 1 phút: HTTP, TCP, UDP và chia sẻ thư mục, không cần đăng ký.", f"""
<h1>Bắt đầu nhanh</h1>
<p class="lead">ProxVN đưa một dịch vụ đang chạy trên máy bạn (web, API, SSH, game server…) ra Internet qua một đường hầm mã hóa. Không cần mở port modem, không cần IP tĩnh, không cần đăng ký.</p>
<h2 id="cai-dat">1. Cài đặt</h2>
<p><b>Linux / macOS</b>, chạy một lệnh:</p>
{cmd("curl -fsSL https://__SITE_DOMAIN__/install.sh | sh")}
<p><b>Windows</b>, mở PowerShell rồi chạy:</p>
{cmd("irm https://__SITE_DOMAIN__/install.ps1 | iex", "PS>")}
<p>Hoặc tải file chạy trực tiếp ở trang <a href="/download">Tải về</a>. ProxVN chỉ là <b>một file duy nhất</b>, không cần cài thêm gì.</p>
<h2 id="chay">2. Chạy tunnel đầu tiên</h2>
<p>Giả sử ứng dụng web của bạn đang chạy ở <code>localhost:3000</code>:</p>
{cmd("proxvn http 3000")}
<p>Kết quả trả về là một link HTTPS dạng <code>https://abc123.__HTTP_DOMAIN__</code>. Gửi link này cho bất kỳ ai, ở đâu cũng truy cập được.</p>
<div class="callout ok"><p><b>Không nhớ lệnh?</b> Chạy <code>proxvn</code> không kèm tham số (hoặc nhấp đúp file trên Windows), chương trình sẽ hỏi từng bước bạn muốn chia sẻ gì.</p></div>
<h2 id="che-do">3. Các chế độ</h2>
<div class="table-wrap"><table>
<tr><th>Bạn muốn</th><th>Lệnh</th><th>Kết quả</th></tr>
<tr><td>Chia sẻ web / API / webhook</td><td><code>proxvn http 3000</code></td><td><code>https://xxx.__HTTP_DOMAIN__</code></td></tr>
<tr><td>Tên miền con dễ nhớ</td><td><code>proxvn http 3000 --subdomain myshop</code></td><td><code>https://myshop.__HTTP_DOMAIN__</code></td></tr>
<tr><td>SSH, Remote Desktop, database</td><td><code>proxvn tcp 22</code></td><td><code>__TUNNEL_HOST__:PORT</code></td></tr>
<tr><td>Server game (Minecraft, Palworld)</td><td><code>proxvn udp 19132</code></td><td><code>__TUNNEL_HOST__:PORT</code> (UDP)</td></tr>
<tr><td>Chia sẻ thư mục</td><td><code>proxvn share ./tai-lieu</code></td><td>Link web + WebDAV có mật khẩu</td></tr>
</table></div>
<h2 id="tiep">4. Tiếp theo</h2>
<ul>
<li><a href="/docs/account">Tạo tài khoản miễn phí</a> để giữ tên miền con cố định và chạy nhiều tunnel hơn.</li>
<li><a href="/docs/webhook">Test webhook payOS, VNPay, MoMo, Stripe</a> ngay trên máy local.</li>
<li><a href="/docs/mcp">Dùng ProxVN trong Claude Code, Cursor</a> qua MCP.</li>
<li><a href="/docs/self-host">Tự dựng server riêng</a> trên VPS của bạn bằng một lệnh.</li>
</ul>""")

    docs_page("cli", "Lệnh & tùy chọn CLI", "Toàn bộ lệnh, tham số và file cấu hình của ProxVN client: http, tcp, udp, share, login, mcp, chạy nền và tự khởi động.", f"""
<h1>Lệnh &amp; tùy chọn CLI</h1>
<p class="lead">Mọi thứ đều có giá trị mặc định hợp lý, nên phần lớn thời gian bạn chỉ cần <code>proxvn http &lt;port&gt;</code>.</p>
<h2 id="lenh">Lệnh</h2>
<div class="table-wrap"><table>
<tr><th>Lệnh</th><th>Mô tả</th></tr>
<tr><td><code>proxvn</code></td><td>Trình hướng dẫn từng bước (dành cho người mới)</td></tr>
<tr><td><code>proxvn http &lt;port&gt;</code></td><td>Tunnel HTTP/HTTPS, hỗ trợ WebSocket, SSE, upload lớn</td></tr>
<tr><td><code>proxvn tcp &lt;port&gt;</code></td><td>Tunnel TCP thuần (SSH, RDP, MySQL, PostgreSQL, Redis…)</td></tr>
<tr><td><code>proxvn udp &lt;port&gt;</code></td><td>Tunnel UDP mã hóa AES-GCM cho game và ứng dụng realtime</td></tr>
<tr><td><code>proxvn share &lt;thư-mục&gt;</code></td><td>Chia sẻ thư mục qua web và WebDAV, tự tạo mật khẩu</td></tr>
<tr><td><code>proxvn login &lt;api-key&gt;</code></td><td>Gắn tunnel với tài khoản (lấy key trong Console)</td></tr>
<tr><td><code>proxvn logout</code></td><td>Xóa API key khỏi máy</td></tr>
<tr><td><code>proxvn mcp</code></td><td>Chạy MCP server cho AI agent</td></tr>
<tr><td><code>proxvn version</code></td><td>Xem phiên bản</td></tr>
</table></div>
<h2 id="tuy-chon">Tùy chọn</h2>
<div class="table-wrap"><table>
<tr><th>Tùy chọn</th><th>Mặc định</th><th>Ý nghĩa</th></tr>
<tr><td><code>--subdomain</code></td><td>ngẫu nhiên</td><td>Tên miền con mong muốn cho HTTP (3–32 ký tự a-z, 0-9, -)</td></tr>
<tr><td><code>--host</code></td><td><code>localhost</code></td><td>Chuyển tới máy khác trong mạng LAN, ví dụ <code>192.168.1.10</code></td></tr>
<tr><td><code>--server</code></td><td><code>__TUNNEL_HOST__:__TUNNEL_PORT__</code></td><td>Địa chỉ server tunnel (khi tự host)</td></tr>
<tr><td><code>--cert-pin</code></td><td>tự động</td><td>Ghi đè pin chứng chỉ server. Thường không cần: server chính thức đã được ghim sẵn trong client, server tự host được ghi nhớ ở lần kết nối đầu</td></tr>
<tr><td><code>--id</code></td><td>tên máy</td><td>Tên hiển thị trong Console</td></tr>
<tr><td><code>--ui=false</code></td><td><code>true</code></td><td>Tắt giao diện terminal, chỉ in log (dùng khi chạy nền)</td></tr>
<tr><td><code>--permissions</code></td><td><code>rw</code></td><td>Quyền chia sẻ thư mục: <code>r</code>, <code>rw</code>, <code>rwx</code></td></tr>
<tr><td><code>--user</code>, <code>--pass</code></td><td><code>proxvn</code>, tự tạo</td><td>Tài khoản truy cập thư mục chia sẻ</td></tr>
</table></div>
<h2 id="config">File cấu hình</h2>
<p>ProxVN đọc <code>~/.proxvn/config.json</code> hoặc <code>proxvn.json</code> đặt cạnh file chạy. Thứ tự ưu tiên: <b>tham số dòng lệnh &gt; file cấu hình &gt; mặc định</b>.</p>
{pre('''{
  "server": "__TUNNEL_HOST__:__TUNNEL_PORT__",
  "proto": "http",
  "port": 3000,
  "subdomain": "myshop",
  "token": "pvn_xxx (do proxvn login ghi vào)"
}''')}
<h2 id="chay-nen">Chạy nền &amp; tự khởi động</h2>
<h3>Linux (systemd)</h3>
{pre('''# /etc/systemd/system/proxvn-myapp.service
[Unit]
Description=ProxVN tunnel for myapp
After=network-online.target

[Service]
ExecStart=/usr/local/bin/proxvn http 3000 --subdomain myapp --ui=false
Restart=always
RestartSec=3
User=youruser

[Install]
WantedBy=multi-user.target''')}
{cmd("sudo systemctl enable --now proxvn-myapp")}
<h3>Windows</h3>
<p>Tạo shortcut tới <code>proxvn.exe http 3000 --ui=false</code> trong thư mục <code>shell:startup</code>, hoặc dùng Task Scheduler với trigger "At log on".</p>
<h3>Docker Compose</h3>
{pre('''services:
  tunnel:
    image: alpine:3.20
    command: sh -c "wget -qO /proxvn https://__SITE_DOMAIN__/bin/client/proxvn-linux-amd64 && chmod +x /proxvn && /proxvn http web:80 --ui=false"
    restart: unless-stopped''')}
<h2 id="tu-ket-noi">Tự kết nối lại</h2>
<p>Khi mất mạng, client tự kết nối lại theo backoff (2s → 30s) và <b>giữ nguyên tên miền con / port</b> trong 10 phút, nên link bạn đã gửi đi vẫn dùng được.</p>""")

    docs_page("account", "Tài khoản & tên miền cố định", "Tạo tài khoản ProxVN miễn phí để giữ tên miền con cố định, theo dõi tunnel trong Console và tăng giới hạn.", f"""
<h1>Tài khoản &amp; tên miền cố định</h1>
<p class="lead">Bạn dùng ProxVN được mà không cần tài khoản. Tài khoản miễn phí giúp bạn <b>giữ tên miền con cố định</b>, xem và tắt tunnel từ trình duyệt, và được giới hạn cao hơn.</p>
<h2 id="tao">1. Tạo tài khoản</h2>
<p>Mở <a href="/console/">Console</a>, chọn <b>Đăng ký</b>, nhập tên đăng nhập, email và mật khẩu.</p>
<h2 id="login">2. Đăng nhập trên máy</h2>
<p>Trong Console, vào mục <b>Tài khoản → API key</b>, sao chép lệnh rồi chạy một lần:</p>
{cmd("proxvn login pvn_xxxxxxxxxxxxxxxx")}
<p>Key được lưu ở <code>~/.proxvn/config.json</code> (quyền 600). Từ lần chạy sau, mọi tunnel sẽ tự gắn với tài khoản của bạn.</p>
<h2 id="subdomain">3. Đăng ký tên miền con cố định</h2>
<p>Trong Console, vào <b>Tên miền</b> và đăng ký ví dụ <code>myshop</code>. Từ đó chỉ tài khoản của bạn mới dùng được <code>https://myshop.__HTTP_DOMAIN__</code>:</p>
{cmd("proxvn http 3000 --subdomain myshop")}
<div class="callout"><p>Mỗi tài khoản có số lượng tên miền và tunnel đồng thời giới hạn (hiển thị trong Console). Các tên như <code>www</code>, <code>api</code>, <code>admin</code> được hệ thống giữ lại.</p></div>
<h2 id="console">4. Quản lý trong Console</h2>
<ul><li>Xem các tunnel đang chạy, băng thông và số kết nối theo thời gian thực.</li><li>Tắt tunnel từ xa.</li><li>Tạo lại API key nếu bị lộ (key cũ mất hiệu lực ngay).</li><li>Đổi mật khẩu.</li></ul>""")

    docs_page("console", "Console – trang quản lý tunnel", "Console của ProxVN: xem tunnel realtime, đăng ký tên miền cố định, quản lý API key; dành cho admin: số liệu hệ thống, người dùng, chặn IP, port, quảng cáo và SEO.", f"""
<h1>Console</h1>
<p class="lead">Console tại <a href="/console/">/console/</a> là trang quản lý trên trình duyệt, dùng tốt trên cả điện thoại. Giao diện đổi theo quyền: người dùng thấy không gian của mình, admin thấy thêm phần quản trị hệ thống. Hỗ trợ tiếng Anh/tiếng Việt và giao diện sáng/tối.</p>
<figure class="shot"><img src="/assets/img/screens/console-system.webp?v={V}" alt="Console – tổng quan hệ thống" loading="lazy" width="1440" height="900"><figcaption>Tổng quan hệ thống: tunnel, kết nối, CPU, RAM, băng thông theo thời gian thực.</figcaption></figure>
<h2 id="nguoi-dung">Dành cho người dùng</h2>
<div class="table-wrap"><table>
<tr><th>Mục</th><th>Chức năng</th></tr>
<tr><td><b>Tunnel của tôi</b></td><td>Danh sách tunnel đang chạy bằng API key của bạn: địa chỉ công khai (bấm để sao chép), lưu lượng, số kết nối, thời gian online. Nút <b>Dừng</b> để tắt từ xa.</td></tr>
<tr><td><b>Tên miền</b></td><td>Đăng ký / thu hồi tên miền con cố định, kèm lệnh sử dụng sẵn để sao chép.</td></tr>
<tr><td><b>Tài khoản &amp; API key</b></td><td>Lệnh <code>proxvn login</code> có sẵn key, nút tạo key mới (key cũ mất hiệu lực ngay), lệnh nhanh cho từng chế độ, đổi mật khẩu.</td></tr>
</table></div>
<figure class="shot"><img src="/assets/img/screens/console-mine.webp?v={V}" alt="Console – tunnel của tôi" loading="lazy" width="1440" height="900"></figure>
<h2 id="admin">Dành cho quản trị viên</h2>
<div class="table-wrap"><table>
<tr><th>Mục</th><th>Chức năng</th></tr>
<tr><td><b>Tổng quan hệ thống</b></td><td>Số tunnel theo giao thức, kết nối đang mở, CPU/RAM máy chủ và tiến trình, goroutine, file descriptor, dung lượng đĩa, port còn trống, biểu đồ băng thông và số tunnel trong 6 giờ. Cập nhật mỗi 2 giây qua WebSocket.</td></tr>
<tr><td><b>Tất cả tunnel</b></td><td>Tìm kiếm, lọc theo HTTP/TCP/UDP, xem chủ sở hữu, IP, phiên bản client. <b>Ngắt kết nối</b> và tùy chọn <b>chặn IP</b> 1 giờ – 30 ngày.</td></tr>
<tr><td><b>Người dùng</b></td><td>Tạo, xóa, cấp/hạ quyền admin, tạo lại API key, xem số tunnel đang chạy của từng người.</td></tr>
<tr><td><b>Bảo mật &amp; port</b></td><td>Danh sách IP bị chặn (thêm/bỏ), tên miền cố định của mọi người dùng (thu hồi), dải port: số đang dùng, loại trừ, port bận trên máy.</td></tr>
<tr><td><b>Quảng cáo, SEO &amp; chính sách</b></td><td>Bật Google AdSense (tự sinh <code>ads.txt</code>), slot quảng cáo, Google Analytics, mã xác minh Search Console/Bing, ô tài trợ (hiện trên web và CLI), thanh thông báo, email liên hệ/báo lạm dụng, link ủng hộ; bật/tắt đăng ký, giới hạn tunnel và tên miền mỗi tài khoản, số ngày tự thu hồi tên miền không dùng. Áp dụng ngay, không cần khởi động lại.</td></tr>
</table></div>
<figure class="shot"><img src="/assets/img/screens/console-tunnels.webp?v={V}" alt="Console – tất cả tunnel" loading="lazy" width="1440" height="900"></figure>
<div class="callout"><p>Console dùng chính sách bảo mật nội dung (CSP) nghiêm ngặt, không tải script bên thứ ba, không có quảng cáo hay theo dõi. Phiên đăng nhập hết hạn sau 24 giờ.</p></div>""")

    docs_page("addresses", "Địa chỉ, port & kết nối lại", "Cách ProxVN cấp tên miền con và port, giữ địa chỉ khi mất mạng hoặc server khởi động lại, và giải phóng địa chỉ khi không còn dùng.", f"""
<h1>Địa chỉ, port &amp; kết nối lại</h1>
<p class="lead">Trang này giải thích chính xác ProxVN cấp và giữ địa chỉ như thế nào, để link bạn gửi đi luôn ổn định.</p>
<h2 id="cap">Cách cấp địa chỉ</h2>
<div class="table-wrap"><table>
<tr><th>Loại</th><th>Cách cấp</th></tr>
<tr><td>HTTP</td><td>Tên miền con bạn yêu cầu (<code>--subdomain</code>) nếu còn trống; nếu không thì tên ngẫu nhiên 6 ký tự. Tên đã được tài khoản khác đăng ký cố định, tên hệ thống (<code>www</code>, <code>api</code>, <code>admin</code>…) hoặc tên ngắn hơn 3 ký tự sẽ không được cấp.</td></tr>
<tr><td>TCP / UDP</td><td>Port <b>ngẫu nhiên</b> trong dải công khai (mặc định 10000–20000). Server luôn bỏ qua port đang bị dịch vụ khác trên máy dùng và các port quản trị viên đã loại trừ.</td></tr>
</table></div>
<h2 id="giu">Giữ địa chỉ khi mất kết nối</h2>
<ul>
<li>Khi client mất mạng, server <b>giữ</b> tên miền con/port cho phiên đó: <b>10 phút</b> với khách, <b>24 giờ</b> với tài khoản đã đăng nhập.</li>
<li>Client tự kết nối lại (2 giây → 30 giây) và nhận lại <b>đúng</b> địa chỉ cũ.</li>
<li>Client lưu khóa phiên ở <code>~/.proxvn/sessions.json</code>, nên tắt rồi chạy lại lệnh giống hệt (cùng server, giao thức, port local) cũng nhận lại địa chỉ cũ trong thời gian giữ chỗ.</li>
<li>Tên miền con <b>đăng ký cố định</b> trong Console thì luôn là của bạn, không phụ thuộc thời gian giữ chỗ.</li>
</ul>
<h2 id="server-restart">Khi server khởi động lại hoặc gặp sự cố</h2>
<ul>
<li>Server ghi lại địa chỉ của mọi tunnel đang chạy <b>2 phút một lần</b>. Nếu server bị khởi động lại, kể cả khi sập đột ngột, các client tự kết nối lại và được cấp lại đúng địa chỉ.</li>
<li>Khi tắt có kiểm soát (cập nhật phiên bản), server ngừng nhận kết nối mới, lưu trạng thái rồi mới thoát. systemd tự khởi động lại sau 2 giây.</li>
<li>Trong lúc server khởi động lại, người truy cập link HTTP sẽ thấy trang "Tunnel không hoạt động" trong vài giây, rồi mọi thứ tự hoạt động trở lại.</li>
</ul>
<h2 id="giai-phong">Giải phóng địa chỉ cho người khác</h2>
<ul>
<li>Hết thời gian giữ chỗ, port được trả về dải chung và tên miền con ngẫu nhiên có thể được cấp cho người khác. Việc dọn dẹp chạy mỗi phút.</li>
<li>Tên miền cố định không được dùng trong <b>90 ngày</b> (quản trị viên chỉnh được) sẽ tự thu hồi. Bạn cũng có thể tự thu hồi trong Console.</li>
<li>Thoát client bằng Ctrl+C sẽ đóng tunnel ngay; địa chỉ chỉ còn được giữ theo quy tắc trên.</li>
</ul>
<h2 id="gioi-han">Giới hạn mặc định trên server công cộng</h2>
<div class="table-wrap"><table>
<tr><th></th><th>Khách</th><th>Tài khoản</th></tr>
<tr><td>Tunnel đồng thời</td><td>20 / IP</td><td>10 / tài khoản (admin chỉnh được)</td></tr>
<tr><td>Tên miền cố định</td><td>—</td><td>3</td></tr>
<tr><td>Giữ địa chỉ khi mất kết nối</td><td>10 phút</td><td>24 giờ</td></tr>
<tr><td>Tốc độ truy cập vào tunnel HTTP</td><td colspan="2">100 request/giây cho mỗi IP người xem (chống flood)</td></tr>
</table></div>""")

    docs_page("webhook", "Test webhook payOS, VNPay, MoMo, Stripe trên localhost", "Cách nhận webhook/IPN từ payOS, VNPay, MoMo, ZaloPay, Stripe, Telegram về máy local bằng ProxVN: URL HTTPS cố định, không cần deploy.", f"""
<h1>Test webhook thanh toán trên localhost</h1>
<p class="lead">Cổng thanh toán (payOS, VNPay, MoMo, ZaloPay, Stripe…) và bot (Telegram, Zalo OA, Facebook) cần một URL <b>HTTPS công khai</b> để gửi webhook/IPN. ProxVN cho bạn URL đó ngay trên máy dev, không cần deploy.</p>
<h2 id="buoc">Các bước</h2>
<ol>
<li>Chạy backend local, ví dụ cổng <code>8000</code>, với route <code>POST /webhook</code>.</li>
<li>Mở tunnel với tên miền cố định để không phải cập nhật URL mỗi lần chạy lại:
{cmd("proxvn http 8000 --subdomain shop-dev")}</li>
<li>Khai báo URL webhook trong trang quản trị của cổng thanh toán:<br><code>https://shop-dev.__HTTP_DOMAIN__/webhook</code></li>
<li>Tạo giao dịch test, request sẽ tới thẳng máy bạn kèm header <code>X-Forwarded-For</code> là IP thật của bên gửi.</li>
</ol>
<h2 id="vi-du">Ví dụ Express (Node.js)</h2>
{pre('''import express from "express";
const app = express();
app.use(express.json());

app.post("/webhook", (req, res) => {
  console.log("payload:", req.body);
  // TODO: kiểm tra chữ ký (checksum) theo tài liệu của cổng thanh toán
  res.json({ ok: true });
});

app.listen(8000);''')}
<h2 id="luu-y">Lưu ý quan trọng</h2>
<ul>
<li><b>Luôn kiểm tra chữ ký</b> (HMAC/checksum) của webhook, vì URL tunnel là URL công khai.</li>
<li>Với VNPay, <code>vnp_ReturnUrl</code> và IPN URL nên dùng cùng một tên miền con cố định.</li>
<li>ProxVN không chèn trang cảnh báo hay quảng cáo vào traffic của bạn, nên webhook nhận đúng nguyên văn.</li>
<li>Telegram yêu cầu HTTPS hợp lệ: <code>setWebhook?url=https://bot-dev.__HTTP_DOMAIN__/tg</code> dùng được ngay.</li>
</ul>""")

    docs_page("game-server", "Mở server game Minecraft, Palworld không cần mở port", "Chơi Minecraft, Palworld, Terraria, CS với bạn bè mà không cần mở port modem bằng ProxVN tunnel TCP/UDP.", f"""
<h1>Mở server game không cần mở port</h1>
<p class="lead">Nhà mạng thường chặn mở port hoặc dùng CGNAT. ProxVN cho bạn một địa chỉ công khai để bạn bè vào server game đang chạy trên máy bạn.</p>
<div class="table-wrap"><table>
<tr><th>Game</th><th>Giao thức</th><th>Lệnh</th></tr>
<tr><td>Minecraft Java</td><td>TCP</td><td><code>proxvn tcp 25565</code></td></tr>
<tr><td>Minecraft Bedrock / PE</td><td>UDP</td><td><code>proxvn udp 19132</code></td></tr>
<tr><td>Palworld</td><td>UDP</td><td><code>proxvn udp 8211</code></td></tr>
<tr><td>Terraria</td><td>TCP</td><td><code>proxvn tcp 7777</code></td></tr>
<tr><td>Counter-Strike / Source</td><td>UDP</td><td><code>proxvn udp 27015</code></td></tr>
<tr><td>Valheim</td><td>UDP</td><td><code>proxvn udp 2456</code></td></tr>
</table></div>
<h2 id="cach">Cách làm</h2>
<ol><li>Bật server game trên máy như bình thường.</li><li>Chạy lệnh tương ứng ở bảng trên.</li><li>Gửi địa chỉ hiển thị (ví dụ <code>__TUNNEL_HOST__:17021</code>) cho bạn bè để họ nhập vào mục Add Server / Direct Connect.</li></ol>
<div class="callout"><p>Port công khai được giữ lại 10 phút khi mất kết nối. Đăng nhập tài khoản để có địa chỉ ổn định hơn qua các lần chạy.</p></div>
<h2 id="hieu-nang">Mẹo giảm lag</h2>
<ul><li>Dùng mạng dây cho máy chủ game.</li><li>UDP được mã hóa AES-GCM và gửi thẳng, không đi vòng qua TCP.</li><li>Nếu chơi qua LAN ở nơi khác, dùng <code>--host 192.168.x.x</code> để trỏ tới máy chủ game trong mạng.</li></ul>""")

    docs_page("file-sharing", "Chia sẻ thư mục qua link (WebDAV)", "Chia sẻ thư mục trên máy qua một link HTTPS có mật khẩu, xem và tải file trên trình duyệt hoặc gắn thành ổ đĩa mạng WebDAV.", f"""
<h1>Chia sẻ thư mục qua link</h1>
<p class="lead">Biến một thư mục trên máy thành "ổ đĩa online" tạm thời: người nhận mở link trên trình duyệt, hoặc gắn thành ổ đĩa mạng trên Windows, macOS, Linux.</p>
{cmd("proxvn share ./tai-lieu")}
<p>ProxVN tự tạo mật khẩu ngẫu nhiên và in ra link. Muốn chỉ cho xem và tải về:</p>
{cmd("proxvn share ./tai-lieu --permissions r")}
<h2 id="mount">Gắn thành ổ đĩa mạng</h2>
{pre('''# Windows
net use Z: https://xxxx.__HTTP_DOMAIN__/webdav /user:proxvn MAT_KHAU

# macOS: Finder → Go → Connect to Server
https://xxxx.__HTTP_DOMAIN__/webdav

# Linux
sudo apt install davfs2
sudo mount -t davfs https://xxxx.__HTTP_DOMAIN__/webdav /mnt/proxvn''')}
<h2 id="bao-mat">Bảo mật</h2>
<ul><li>Truy cập luôn đi qua HTTPS và yêu cầu mật khẩu.</li><li>Đường dẫn bị giới hạn trong thư mục được chia sẻ (chống path traversal).</li><li>Tắt cửa sổ là chia sẻ dừng ngay lập tức.</li></ul>""")

    docs_page("mcp", "MCP server cho AI agent (Claude Code, Cursor)", "Kết nối ProxVN với Claude Code, Cursor, Codex qua Model Context Protocol để AI tự mở tunnel, nhận webhook và kiểm thử ứng dụng local.", f"""
<h1>MCP cho AI agent</h1>
<p class="lead"><code>proxvn mcp</code> chạy một <a href="https://modelcontextprotocol.io" rel="noopener">Model Context Protocol</a> server qua stdio. AI coding agent gọi được các tool để tự mở tunnel, ví dụ khi cần URL công khai để test webhook.</p>
<h2 id="tools">Tool có sẵn</h2>
<div class="table-wrap"><table>
<tr><th>Tool</th><th>Chức năng</th></tr>
<tr><td><code>start_tunnel</code></td><td>Mở tunnel <code>http</code>/<code>tcp</code>/<code>udp</code> cho một port, trả về URL công khai</td></tr>
<tr><td><code>list_tunnels</code></td><td>Liệt kê tunnel đang mở</td></tr>
<tr><td><code>stop_tunnel</code></td><td>Đóng tunnel theo id</td></tr>
<tr><td><code>check_local_port</code></td><td>Kiểm tra ứng dụng local đã chạy chưa</td></tr>
<tr><td><code>server_status</code></td><td>Trạng thái server ProxVN</td></tr>
</table></div>
<h2 id="claude-code">Claude Code</h2>
{cmd("claude mcp add proxvn -- proxvn mcp")}
<h2 id="json">Cursor / Claude Desktop / client khác</h2>
{pre('''{
  "mcpServers": {
    "proxvn": { "command": "proxvn", "args": ["mcp"] }
  }
}''')}
<p>Nếu đã chạy <code>proxvn login</code>, các tunnel do agent mở cũng gắn với tài khoản của bạn. Khi dùng server riêng, thêm <code>"--server", "tunnel.domain-cua-ban:8882"</code> vào <code>args</code>.</p>
<div class="callout warn"><p>Tunnel mở ra là công khai. Chỉ cho agent mở tunnel tới ứng dụng dev, không mở dịch vụ chứa dữ liệu thật.</p></div>""")

    docs_page("self-host", "Tự dựng server ProxVN trên VPS", "Cài ProxVN Server trên VPS Ubuntu/Debian bằng một lệnh: HTTPS wildcard qua Cloudflare, systemd, tối ưu kernel, tự bỏ qua port đang dùng.", f"""
<h1>Tự dựng server trên VPS</h1>
<p class="lead">Chạy ProxVN cho riêng công ty hoặc cộng đồng của bạn. Yêu cầu tối thiểu: VPS 1 vCPU / 1 GB RAM, Ubuntu 22.04+ hoặc Debian 12+, và một tên miền quản lý trên Cloudflare.</p>
<h2 id="dns">1. DNS trên Cloudflare</h2>
<div class="table-wrap"><table>
<tr><th>Loại</th><th>Tên</th><th>Giá trị</th><th>Proxy</th><th>Dùng cho</th></tr>
<tr><td>A</td><td><code>@</code></td><td>IP VPS</td><td>Bật (mây cam)</td><td>Website, Console</td></tr>
<tr><td>A</td><td><code>*</code></td><td>IP VPS</td><td>Bật (mây cam)</td><td>Tunnel HTTP <code>*.domain</code></td></tr>
<tr><td>A</td><td><code>tunnel</code></td><td>IP VPS</td><td><b>Tắt</b> (mây xám)</td><td>Client kết nối :8882 + TCP/UDP</td></tr>
</table></div>
<p>Trong <b>SSL/TLS → Overview</b>, chọn chế độ <b>Full</b>. Server tự tạo chứng chỉ origin, bạn không cần tạo chứng chỉ thủ công.</p>
<h2 id="cai">2. Cài server bằng một lệnh</h2>
{cmd("curl -fsSL https://__SITE_DOMAIN__/install-server.sh | sudo bash -s -- --domain example.com")}
<p>Script sẽ:</p>
<ul>
<li>Tạo user hệ thống <code>proxvn</code> và thư mục <code>/opt/proxvn</code>.</li>
<li>Tạo cấu hình <code>/etc/proxvn/proxvn.env</code> với JWT secret và mật khẩu admin ngẫu nhiên.</li>
<li><b>Tự liệt kê các port đang được dịch vụ khác dùng</b> và ghi vào <code>PORT_EXCLUDE</code>. Ngoài ra lúc chạy, server luôn kiểm tra và bỏ qua port bận.</li>
<li>Cài service systemd có giới hạn RAM/CPU, tự khởi động lại và sandbox bảo mật.</li>
<li>Tinh chỉnh kernel (BBR, backlog, buffer UDP, file descriptors) mà không đụng tới cấu hình của dịch vụ khác.</li>
</ul>
<h2 id="mo-port">3. Mở firewall (nếu có)</h2>
{pre('''sudo ufw allow 443/tcp
sudo ufw allow 8882/tcp
sudo ufw allow 8882/udp
sudo ufw allow 10000:20000/tcp
sudo ufw allow 10000:20000/udp''')}
<h2 id="cau-hinh">4. Cấu hình chính</h2>
<div class="table-wrap"><table>
<tr><th>Biến</th><th>Ví dụ</th><th>Ý nghĩa</th></tr>
<tr><td><code>HTTP_DOMAIN</code></td><td><code>example.com</code></td><td>Tunnel HTTP có dạng <code>https://id.example.com</code></td></tr>
<tr><td><code>PUBLIC_HOST</code></td><td><code>tunnel.example.com</code></td><td>Địa chỉ hiển thị cho tunnel TCP/UDP</td></tr>
<tr><td><code>PUBLIC_PORT_START/END</code></td><td><code>10000</code> / <code>20000</code></td><td>Dải port công khai</td></tr>
<tr><td><code>PORT_EXCLUDE</code></td><td><code>3000,18787</code></td><td>Port không bao giờ cấp cho tunnel</td></tr>
<tr><td><code>MAX_TUNNELS_PER_IP</code></td><td><code>20</code></td><td>Giới hạn tunnel cho khách chưa đăng nhập</td></tr>
<tr><td><code>DASHBOARD_BIND</code></td><td><code>127.0.0.1</code></td><td>Không mở cổng 8881 ra ngoài</td></tr>
</table></div>
<p>Sau khi sửa file cấu hình: <code>sudo systemctl restart proxvn</code>. Xem log: <code>journalctl -u proxvn -f</code>.</p>
<h2 id="console">5. Đăng nhập Console</h2>
<p>Client tự tin cậy server của bạn ở lần kết nối đầu và từ chối kết nối nếu chứng chỉ thay đổi, nên không cần phát mã pin cho người dùng. Mở <code>https://example.com/console/</code>. Mật khẩu admin ban đầu được lưu ở <code>/var/lib/proxvn/admin-password.txt</code>; hãy đổi mật khẩu ngay sau lần đăng nhập đầu tiên.</p>""")

    docs_page("troubleshooting", "Xử lý sự cố", "Cách xử lý các lỗi thường gặp với ProxVN: không kết nối được server, 502 local service, subdomain bị đổi, game lag, rate limit.", f"""
<h1>Xử lý sự cố</h1>
<h2 id="502">Trang báo "Dịch vụ local không phản hồi" (502)</h2>
<p>Tunnel vẫn kết nối nhưng ứng dụng trên máy bạn chưa chạy hoặc chạy ở port khác. Kiểm tra bằng <code>curl http://localhost:3000</code>. Nếu ứng dụng chỉ nghe trên <code>127.0.0.1</code> hoặc trên IP LAN, dùng <code>--host</code> cho đúng.</p>
<h2 id="404">"Tunnel không hoạt động" (404)</h2>
<p>Không có client nào đang giữ tên miền con đó: cửa sổ ProxVN đã bị đóng, hoặc máy đang kết nối lại. Chạy lại lệnh là xong.</p>
<h2 id="connect">Không kết nối được server</h2>
<ul><li>Kiểm tra mạng có chặn cổng <code>__TUNNEL_PORT__</code>/TCP ra ngoài không (một số mạng công ty chặn).</li><li>Chạy <code>proxvn version</code> và cập nhật lên bản mới nhất từ trang <a href="/download">Tải về</a>.</li><li>Báo "chứng chỉ server đã thay đổi": server vừa được cài lại hoặc có người chặn kết nối. Nếu bạn tin tưởng thay đổi đó, xóa dòng của server trong <code>~/.proxvn/known_servers.json</code>.</li></ul>
<h2 id="subdomain">Tên miền con bị đổi sang tên ngẫu nhiên</h2>
<p>Tên bạn yêu cầu đang được người khác dùng, đã được một tài khoản đăng ký cố định, thuộc danh sách hệ thống giữ lại, hoặc ngắn hơn 3 ký tự. <a href="/docs/account">Đăng ký tên miền cố định</a> để giữ tên lâu dài.</p>
<h2 id="limit">"Quá số tunnel cho phép" hoặc "rate limit"</h2>
<p>Để bảo vệ hệ thống, mỗi IP chỉ mở được một số tunnel nhất định và không đăng ký lại quá nhanh. Đăng nhập tài khoản để có giới hạn cao hơn.</p>
<h2 id="vite">Vite / Next.js báo "Invalid Host header"</h2>
<p>ProxVN gửi <code>Host: localhost:PORT</code> tới ứng dụng của bạn, nên đa số dev server chạy ngay. Nếu vẫn bị chặn, thêm <code>server.allowedHosts: true</code> (Vite) hoặc dùng <code>X-Forwarded-Host</code> để lấy tên miền công khai.</p>""")


# ---------------------------------------------------------------------------
# Landing
# ---------------------------------------------------------------------------
def build_home_vi():
    faq = [
        ("ProxVN có miễn phí không?", "Có. Server công cộng miễn phí cho cá nhân và học tập, không giới hạn thời gian phiên và không chèn trang cảnh báo vào tunnel. Chi phí vận hành được hỗ trợ bằng quảng cáo trên website và tài trợ."),
        ("ProxVN khác ngrok thế nào?", "Hỗ trợ cả TCP, UDP và chia sẻ thư mục ngay ở bản miễn phí, không có trang cảnh báo, có tên miền con cố định khi đăng nhập, và bạn có thể tự host toàn bộ hệ thống."),
        ("Có an toàn không?", "Kết nối giữa máy bạn và server được mã hóa TLS và chứng chỉ server được ghim tự động nên không ai giả mạo được server; UDP được mã hóa AES-GCM. ProxVN không lưu nội dung traffic của bạn."),
        ("Có hỗ trợ WebSocket, upload file lớn không?", "Có. HTTP tunnel truyền dạng stream nên hỗ trợ WebSocket, Server-Sent Events, long polling và upload/download file lớn mà không bị giới hạn bởi RAM server."),
        ("Dùng được trên Windows, macOS, Android không?", "Có bản cho Windows, macOS (Intel và Apple Silicon), Linux (x86-64, ARM64) và Android (Termux). Mỗi bản là một file chạy duy nhất."),
        ("Tôi có thể tự dựng server riêng không?", "Có. Một lệnh cài đặt trên VPS Ubuntu/Debian, kèm Console quản trị, tài khoản người dùng, chặn IP và thống kê realtime."),
    ]
    faq_ld = {"@context": "https://schema.org", "@type": "FAQPage", "mainEntity": [
        {"@type": "Question", "name": q, "acceptedAnswer": {"@type": "Answer", "text": a}} for q, a in faq]}
    app_ld = {
        "@context": "https://schema.org", "@type": "SoftwareApplication", "name": "ProxVN Tunnel",
        "applicationCategory": "DeveloperApplication", "operatingSystem": "Windows, macOS, Linux, Android",
        "offers": {"@type": "Offer", "price": "0", "priceCurrency": "VND"},
        "description": "Công cụ tunnel miễn phí, ổn định thay thế ngrok: đưa localhost ra Internet qua HTTPS, TCP, UDP.",
        "url": SITE + "/vi/", "downloadUrl": SITE + "/vi/download", "softwareVersion": V,
    }
    org_ld = {"@context": "https://schema.org", "@type": "Organization", "name": "ProxVN", "url": SITE + "/",
              "logo": SITE + "/assets/img/icon-512.png", "sameAs": ["https://github.com/hoangtuvungcao/proxvn_tunnel_full"]}
    site_ld = {"@context": "https://schema.org", "@type": "WebSite", "name": "ProxVN", "url": SITE + "/vi/", "inLanguage": "vi"}

    features = [
        ("globe", "HTTPS tức thì", "Mỗi tunnel có link <code>https://ten.__HTTP_DOMAIN__</code> với chứng chỉ hợp lệ. Hỗ trợ WebSocket, SSE, HTTP/1.1 keep-alive."),
        ("terminal", "TCP cho mọi dịch vụ", "SSH, Remote Desktop, MySQL, PostgreSQL, Redis… Port công khai được cấp ngẫu nhiên và tự bỏ qua port đang bận."),
        ("game", "UDP cho game", "Minecraft Bedrock, Palworld, CS. UDP được mã hóa AES-GCM và chuyển tiếp trực tiếp, không bọc qua TCP."),
        ("folder", "Chia sẻ thư mục", "Gửi một link để người khác xem, tải hoặc tải lên file. Gắn thành ổ đĩa mạng qua WebDAV."),
        ("bot", "MCP cho AI agent", "<code>proxvn mcp</code> cho phép Claude Code, Cursor tự mở tunnel để test webhook và demo."),
        ("shield", "Bảo mật mặc định", "TLS 1.2+ với ghim chứng chỉ tự động, giới hạn tốc độ, chặn IP lạm dụng. Không chèn script hay trang cảnh báo vào traffic."),
    ]
    feat_html = "".join(f'<div class="card"><div class="ic">{icon(i)}</div><h3>{t}</h3><p>{d}</p></div>' for i, t, d in features)

    use_cases = [
        ("/docs/webhook", "webhook", "Test webhook thanh toán", "payOS, VNPay, MoMo, Stripe, Telegram bot ngay trên máy dev."),
        ("/docs/game-server", "game", "Mở server game", "Chơi cùng bạn bè, không cần mở port modem."),
        ("/docs/file-sharing", "folder", "Gửi file dung lượng lớn", "Chia sẻ thư mục qua link có mật khẩu."),
        ("/docs/mcp", "bot", "AI agent tự test", "Agent tự mở URL công khai cho ứng dụng đang code."),
    ]
    uc_html = "".join(f'<a class="card" href="{h}"><div class="ic">{icon(i)}</div><h3>{t}</h3><p>{d}</p></a>' for h, i, t, d in use_cases)

    faq_html = "".join(f"<details><summary>{html.escape(q)}</summary><p>{html.escape(a)}</p></details>" for q, a in faq)

    body = f"""
<section class="hero">
  <div class="container hero-grid">
    <div>
      <span class="eyebrow"><span class="dot"></span><span data-status>Đang kiểm tra trạng thái server…</span></span>
      <h1>Đưa localhost ra Internet <span class="hl">trong 1 lệnh</span></h1>
      <p class="lead">ProxVN là giải pháp thay thế ngrok <b>miễn phí và ổn định</b>. HTTPS, TCP, UDP và chia sẻ thư mục trong một file chạy duy nhất. Không cần đăng ký, không có trang cảnh báo, không giới hạn thời gian phiên.</p>
      <div class="install" data-tabs data-os>
        <div class="tabs" role="tablist">
          <button class="tab" role="tab" data-tab="linux">Linux</button>
          <button class="tab" role="tab" data-tab="mac">macOS</button>
          <button class="tab" role="tab" data-tab="win">Windows</button>
          <button class="tab" role="tab" data-tab="android">Android</button>
        </div>
        <div data-panel="linux">{cmd("curl -fsSL https://__SITE_DOMAIN__/install.sh | sh")}</div>
        <div data-panel="mac" hidden>{cmd("curl -fsSL https://__SITE_DOMAIN__/install.sh | sh")}</div>
        <div data-panel="win" hidden>{cmd("irm https://__SITE_DOMAIN__/install.ps1 | iex", "PS>")}</div>
        <div data-panel="android" hidden>{cmd("pkg install curl && curl -fsSL https://__SITE_DOMAIN__/install.sh | sh")}</div>
        <p class="install-note">Sau đó chạy <code>proxvn http 3000</code>, hoặc chỉ <code>proxvn</code> để được hướng dẫn từng bước.</p>
      </div>
      <div class="hero-cta">
        <a class="btn btn-primary" href="/docs/">Bắt đầu nhanh {icon("arrow")}</a>
        <a class="btn btn-ghost" href="/download">{icon("download")} Tải file chạy</a>
      </div>
      <div class="trust">
        <span>{icon("check")} Miễn phí, không giới hạn thời gian</span>
        <span>{icon("check")} Windows · macOS · Linux · Android</span>
        <span>{icon("check")} Mã nguồn mở, tự host được</span>
      </div>
    </div>
    <div class="term" data-term>
      <div class="term-bar"><i></i><i></i><i></i><span class="tt">terminal</span>
        <div class="term-tabs" role="tablist">
          <button data-scene="http" aria-selected="true">Web</button><button data-scene="ssh">SSH</button><button data-scene="game">Game</button><button data-scene="share">File</button>
        </div>
      </div>
      <pre aria-live="polite"></pre>
    </div>
  </div>
</section>

<section class="band" aria-label="Số liệu">
  <div class="container">
    <div class="stats">
      <div class="stat"><b data-stat="tunnels">–</b><span>Tunnel đang chạy</span></div>
      <div class="stat"><b data-stat="by_protocol.http">–</b><span>Tunnel HTTP</span></div>
      <div class="stat"><b data-stat="by_protocol.tcp">–</b><span>Tunnel TCP</span></div>
      <div class="stat"><b data-stat="uptime_seconds">–</b><span>Thời gian hoạt động</span></div>
    </div>
  </div>
</section>

<section id="tinh-nang">
  <div class="container">
    <div class="section-head"><span class="kicker">Tính năng</span><h2>Mọi thứ bạn cần để chia sẻ dịch vụ local</h2><p>Một công cụ duy nhất thay cho ngrok, frp và port forwarding. Đơn giản cho người mới, đủ mạnh cho đội kỹ thuật.</p></div>
    <div class="grid grid-3">{feat_html}</div>
  </div>
</section>

<div class="container"><div class="ad-slot" data-ad="home_mid"></div></div>

<section class="band">
  <div class="container">
    <div class="section-head"><span class="kicker">3 bước</span><h2>Từ máy bạn ra Internet trong 1 phút</h2></div>
    <div class="steps">
      <div class="step"><h3>Cài đặt</h3><p>Một lệnh trên Linux/macOS/Windows, hoặc tải file chạy.</p>{cmd("curl -fsSL https://__SITE_DOMAIN__/install.sh | sh")}</div>
      <div class="step"><h3>Chạy tunnel</h3><p>Chỉ định port ứng dụng đang chạy.</p>{cmd("proxvn http 3000")}</div>
      <div class="step"><h3>Chia sẻ link</h3><p>Gửi link HTTPS cho bất kỳ ai. Đăng nhập để giữ tên miền cố định.</p>{cmd("proxvn http 3000 --subdomain myapp")}</div>
    </div>
  </div>
</section>

<section>
  <div class="container">
    <div class="section-head"><span class="kicker">Ứng dụng</span><h2>Dùng ProxVN để làm gì?</h2></div>
    <div class="grid grid-4">{uc_html}</div>
  </div>
</section>

<section>
  <div class="container">
    <div class="section-head"><span class="kicker">Console</span><h2>Mọi thứ hiển thị theo thời gian thực</h2><p>Trang quản lý tunnel của bạn và, với người vận hành, toàn bộ server: số liệu realtime, người dùng, chặn IP, quảng cáo và SEO. <a href="/docs/console">Xem Console →</a></p></div>
    <div class="showcase">
      <figure class="shot"><img src="/assets/img/screens/console-system.webp?v={V}" alt="Tổng quan hệ thống theo thời gian thực" loading="lazy" width="1440" height="900"><figcaption>Tổng quan hệ thống theo thời gian thực</figcaption></figure>
      <div class="stack-shots">
        <figure class="shot"><img src="/assets/img/screens/console-tunnels.webp?v={V}" alt="Mọi tunnel, tìm kiếm nhanh, ngắt bằng một cú bấm" loading="lazy" width="1440" height="900"><figcaption>Mọi tunnel, tìm kiếm nhanh, ngắt bằng một cú bấm</figcaption></figure>
        <figure class="shot"><img src="/assets/img/screens/console-mobile.webp?v={V}" alt="Dùng tốt trên điện thoại" loading="lazy" width="390" height="844" style="max-width:220px;margin:0 auto"><figcaption>Dùng tốt trên điện thoại</figcaption></figure>
      </div>
    </div>
  </div>
</section>

<section class="band">
  <div class="container">
    <div class="section-head"><span class="kicker">So sánh</span><h2>ProxVN và ngrok (bản miễn phí)</h2><p>Chi tiết hơn tại bài viết <a href="/blog/proxvn-vs-ngrok">ProxVN vs ngrok</a>.</p></div>
    <div class="table-wrap"><table>
      <tr><th></th><th>ProxVN</th><th>ngrok Free</th></tr>
      <tr><td>Trang cảnh báo trước khi vào link</td><td class="yes">Không có</td><td class="no">Có</td></tr>
      <tr><td>Tên miền con cố định</td><td class="yes">Có (khi đăng nhập)</td><td class="no">1 domain ngẫu nhiên cố định</td></tr>
      <tr><td>Tunnel TCP / UDP</td><td class="yes">Có / Có</td><td class="no">Cần thẻ / Không</td></tr>
      <tr><td>Chia sẻ thư mục (WebDAV)</td><td class="yes">Có</td><td class="no">Không</td></tr>
      <tr><td>MCP cho AI agent</td><td class="yes">Có sẵn</td><td class="no">Không</td></tr>
      <tr><td>Tự host toàn bộ</td><td class="yes">Có, mã nguồn mở</td><td class="no">Không</td></tr>
    </table></div>
  </div>
</section>

<section id="faq">
  <div class="container">
    <div class="section-head"><span class="kicker">FAQ</span><h2>Câu hỏi thường gặp</h2></div>
    <div class="faq">{faq_html}</div>
    <div class="sponsor" style="margin-top:28px;max-width:52rem"></div>
  </div>
</section>
"""
    page("index.html", "ProxVN – Giải pháp thay thế ngrok miễn phí: tunnel HTTPS, TCP, UDP",
         "Đưa localhost ra Internet trong 1 lệnh. ProxVN là giải pháp thay thế ngrok miễn phí và ổn định, hỗ trợ HTTPS, TCP, UDP, WebSocket và chia sẻ file. Không cần đăng ký.",
         body, active="/", jsonld=[app_ld, faq_ld, org_ld, site_ld])


def build_download_vi():
    rows = [
        ("Windows", "x86-64", "client/proxvn-windows-amd64.exe"),
        ("macOS", "Apple Silicon (M1–M4)", "client/proxvn-darwin-arm64"),
        ("macOS", "Intel", "client/proxvn-darwin-amd64"),
        ("Linux", "x86-64", "client/proxvn-linux-amd64"),
        ("Linux", "ARM64 (Raspberry Pi 4/5, Oracle ARM)", "client/proxvn-linux-arm64"),
        ("Android", "ARM64 (Termux)", "client/proxvn-android-arm64"),
    ]
    srows = [
        ("Linux", "x86-64", "server/proxvn-server-linux-amd64"),
        ("Linux", "ARM64", "server/proxvn-server-linux-arm64"),
        ("Windows", "x86-64", "server/proxvn-server-windows-amd64.exe"),
    ]
    tr = lambda rs: "".join(f'<tr><td>{o}</td><td>{a}</td><td><a class="btn btn-ghost btn-sm" href="/bin/{f}" rel="nofollow">{icon("download")} Tải về</a></td></tr>' for o, a, f in rs)
    bc, bc_ld = breadcrumb([("Tải về", None)])
    body = f"""<div class="container" style="padding:40px 16px 64px;max-width:900px">
{bc}
<h1>Tải ProxVN</h1>
<p class="lead">Mỗi bản là một file chạy duy nhất, không cần cài đặt thêm. Cách nhanh nhất là dùng lệnh cài tự động:</p>
<div class="install" data-tabs data-os style="margin-bottom:28px">
  <div class="tabs" role="tablist"><button class="tab" data-tab="linux">Linux / macOS</button><button class="tab" data-tab="win">Windows</button></div>
  <div data-panel="linux">{cmd("curl -fsSL https://__SITE_DOMAIN__/install.sh | sh")}</div>
  <div data-panel="win" hidden>{cmd("irm https://__SITE_DOMAIN__/install.ps1 | iex", "PS>")}</div>
</div>
<h2>Client</h2>
<div class="table-wrap"><table><tr><th>Hệ điều hành</th><th>Kiến trúc</th><th></th></tr>{tr(rows)}</table></div>
<p class="muted" style="margin-top:12px">Kiểm tra toàn vẹn file: <a href="/bin/SHA256SUMS-client.txt" rel="nofollow">SHA256SUMS-client.txt</a>. Trên Linux/macOS, nhớ chạy <code>chmod +x</code> cho file vừa tải.</p>
<div class="ad-slot" data-ad="docs_bottom"></div>
<h2 style="margin-top:40px">Server (tự host)</h2>
<p>Khuyến nghị dùng <a href="/docs/self-host">script cài đặt tự động</a>. Nếu muốn tải thủ công:</p>
<div class="table-wrap"><table><tr><th>Hệ điều hành</th><th>Kiến trúc</th><th></th></tr>{tr(srows)}</table></div>
<p class="muted" style="margin-top:12px"><a href="/bin/SHA256SUMS-server.txt" rel="nofollow">SHA256SUMS-server.txt</a></p>
</div>"""
    page("download.html", "Tải ProxVN – Windows, macOS, Linux, Android", "Tải ProxVN Tunnel client và server cho Windows, macOS, Linux, Android. Một file chạy duy nhất, cài bằng 1 lệnh.", body, active="/download", jsonld=[bc_ld])


def build_blog_vi():
    posts = [
        ("proxvn-vs-ngrok", "ProxVN vs ngrok: nên chọn tunnel miễn phí nào?", "So sánh chi tiết ProxVN và ngrok bản miễn phí: trang cảnh báo, TCP/UDP, tên miền cố định, giới hạn và khả năng tự host.", "2026-11-30"),
        ("public-localhost-ra-internet", "5 cách public localhost ra Internet (và nên chọn cách nào)", "Port forwarding, VPS reverse proxy, Cloudflare Tunnel, ngrok và ProxVN: ưu nhược điểm từng cách để đưa ứng dụng local ra Internet.", "2026-11-30"),
    ]
    cards = "".join(f'<a class="card" href="/blog/{s}"><span class="pill">{d}</span><h3 style="margin-top:10px">{html.escape(t)}</h3><p>{html.escape(ds)}</p></a>' for s, t, ds, d in posts)
    bc, bc_ld = breadcrumb([("Blog", None)])
    page("blog/index.html", "Blog ProxVN – Kinh nghiệm tunnel, webhook, self-host", "Bài viết về tunnel, test webhook, mở server game, self-host và mẹo phát triển web từ đội ngũ ProxVN.",
         f'<div class="container" style="padding:40px 16px 64px">{bc}<h1>Blog</h1><p class="lead">Kinh nghiệm thực tế về tunnel, webhook, self-host và phát triển ứng dụng.</p><div class="grid grid-2">{cards}</div><div class="ad-slot" data-ad="docs_bottom"></div></div>',
         active="/blog/", jsonld=[bc_ld])

    def post(slug, title, desc, date, content):
        bc, bc_ld = breadcrumb([("Blog", "/blog/"), (title, None)])
        ld = {"@context": "https://schema.org", "@type": "BlogPosting", "headline": title, "description": desc, "datePublished": date,
              "dateModified": date, "inLanguage": "vi", "author": {"@type": "Organization", "name": "ProxVN"},
              "image": SITE + "/assets/img/og.png", "mainEntityOfPage": SITE + pfx() + "/blog/" + slug}
        page(f"blog/{slug}.html", title, desc,
             f'<div class="container" style="padding:40px 16px 64px"><article class="prose" style="margin:0 auto">{bc}<h1>{html.escape(title)}</h1><p class="meta">Đăng ngày {date} · ProxVN</p>{content}<div class="ad-slot" data-ad="docs_bottom"></div><div class="sponsor"></div></article></div>',
             active="/blog/", jsonld=[bc_ld, ld], og_type="article")

    post(*posts[0][:2], posts[0][2], posts[0][3], f"""
<p class="lead">ngrok là cái tên quen thuộc nhất khi cần đưa localhost ra Internet. Tuy vậy bản miễn phí của ngrok có vài điểm bất tiện. Bài này so sánh trực tiếp với ProxVN.</p>
<h2>Trang cảnh báo</h2>
<p>ngrok Free hiển thị trang cảnh báo trước khi người dùng vào link HTML lần đầu. Khi demo cho khách hàng hay nhận webhook dạng redirect, điều này khá phiền. ProxVN không chèn bất kỳ trang trung gian, script hay quảng cáo nào vào traffic của bạn.</p>
<h2>Giao thức</h2>
<div class="table-wrap"><table><tr><th></th><th>ProxVN</th><th>ngrok Free</th></tr>
<tr><td>HTTP/HTTPS, WebSocket</td><td class="yes">Có</td><td class="yes">Có</td></tr>
<tr><td>TCP</td><td class="yes">Có</td><td class="no">Cần xác minh thẻ</td></tr>
<tr><td>UDP</td><td class="yes">Có</td><td class="no">Không</td></tr>
<tr><td>Chia sẻ thư mục / WebDAV</td><td class="yes">Có</td><td class="no">Không</td></tr>
<tr><td>MCP cho AI agent</td><td class="yes">Có</td><td class="no">Không chính thức</td></tr></table></div>
<h2>Tên miền cố định</h2>
<p>Với ProxVN, chỉ cần đăng nhập tài khoản miễn phí là đăng ký được tên miền con dạng <code>ten-ban.__HTTP_DOMAIN__</code>. Webhook của cổng thanh toán vì vậy không phải cấu hình lại mỗi lần chạy.</p>
<h2>Tự host</h2>
<p>Cả server và client của ProxVN đều mở mã nguồn. Doanh nghiệp có thể dựng server riêng trên VPS nội bộ bằng một lệnh, có Console quản trị, tài khoản người dùng và chặn IP.</p>
<h2>Khi nào nên dùng ngrok?</h2>
<p>Nếu bạn cần các tính năng doanh nghiệp đặc thù của ngrok (OAuth edge, policy engine, nhiều region toàn cầu) và sẵn sàng trả phí, ngrok vẫn là lựa chọn tốt. Với nhu cầu phát triển hằng ngày, ProxVN đơn giản hơn và miễn phí.</p>
{cmd("proxvn http 3000")}""")

    post(*posts[1][:2], posts[1][2], posts[1][3], f"""
<p class="lead">Bạn vừa viết xong một ứng dụng web và muốn người khác truy cập vào? Có 5 cách phổ biến, mỗi cách hợp với một hoàn cảnh khác nhau.</p>
<h2>1. Mở port trên modem (port forwarding)</h2>
<p>Ưu điểm là miễn phí và không cần trung gian. Nhược điểm là nhiều nhà mạng ở Việt Nam dùng CGNAT nên không mở được, IP thay đổi liên tục, không có HTTPS, và để lộ IP nhà bạn.</p>
<h2>2. Thuê VPS và reverse proxy</h2>
<p>Ổn định, toàn quyền kiểm soát. Đổi lại bạn phải deploy mỗi lần sửa code, tốn chi phí, và không phù hợp với việc test nhanh.</p>
<h2>3. Cloudflare Tunnel</h2>
<p>Miễn phí, mạnh, nhưng phải có tên miền riêng trên Cloudflare, cấu hình tương đối phức tạp và không hỗ trợ UDP cho người dùng cuối.</p>
<h2>4. ngrok</h2>
<p>Dễ dùng, nhưng bản miễn phí có trang cảnh báo và hạn chế TCP/UDP. Xem thêm <a href="/blog/proxvn-vs-ngrok">so sánh ProxVN vs ngrok</a>.</p>
<h2>5. ProxVN</h2>
<p>Một lệnh, có HTTPS ngay, hỗ trợ TCP/UDP/chia sẻ file và không cần đăng ký:</p>
{cmd("proxvn http 3000")}
<h2>Nên chọn cách nào?</h2>
<ul><li><b>Demo, test webhook, làm việc nhóm:</b> ProxVN hoặc ngrok.</li><li><b>Chạy lâu dài, có tên miền riêng:</b> Cloudflare Tunnel hoặc <a href="/docs/self-host">tự host ProxVN</a>.</li><li><b>Sản phẩm thật cho người dùng cuối:</b> deploy lên VPS/cloud.</li></ul>""")


def build_legal_vi():
    bc, bc_ld = breadcrumb([("Giới thiệu", None)])
    wrap = lambda bc, inner: f'<div class="container" style="padding:40px 16px 64px"><article class="prose" style="margin:0 auto">{bc}{inner}</article></div>'
    page("about.html", "Giới thiệu ProxVN Tunnel", "ProxVN là dự án tunnel mã nguồn mở giúp đưa ứng dụng local ra Internet ổn định, miễn phí và an toàn.", wrap(bc, """
<h1>Giới thiệu</h1>
<p class="lead">ProxVN là dự án tunnel mã nguồn mở giúp lập trình viên, sinh viên và game thủ đưa dịch vụ trên máy cá nhân ra Internet một cách ổn định, miễn phí và an toàn.</p>
<h2>Sứ mệnh</h2>
<p>Chúng tôi muốn việc demo sản phẩm, test webhook hay chơi game cùng bạn bè chỉ cần một lệnh, không còn phải loay hoay với modem, IP động hay cấu hình server.</p>
<h2>Mô hình vận hành</h2>
<p>Server công cộng được duy trì bằng quảng cáo hiển thị trên website (không bao giờ chèn vào tunnel của bạn), tài trợ và đóng góp của cộng đồng.</p>
<h2 id="abuse">Báo cáo lạm dụng</h2>
<p>ProxVN nghiêm cấm lừa đảo (phishing), phát tán mã độc, nội dung vi phạm pháp luật Việt Nam và tấn công hệ thống khác. Nếu phát hiện một link <code>*.__HTTP_DOMAIN__</code> vi phạm, vui lòng gửi link kèm mô tả tới <a data-abuse-email href="mailto:abuse@__SITE_DOMAIN__">abuse@__SITE_DOMAIN__</a>. Chúng tôi xử lý trong vòng 24 giờ: tunnel vi phạm bị chặn và IP nguồn bị khóa.</p>
<h2>Liên hệ</h2>
<p>Email: <a data-contact-email href="mailto:contact@__SITE_DOMAIN__">contact@__SITE_DOMAIN__</a> · Mã nguồn: <a href="https://github.com/hoangtuvungcao/proxvn_tunnel_full" rel="noopener">GitHub</a></p>"""), jsonld=[bc_ld])

    bc, bc_ld = breadcrumb([("Chính sách bảo mật", None)])
    page("privacy.html", "Chính sách bảo mật – ProxVN", "Chính sách bảo mật của ProxVN Tunnel: dữ liệu được thu thập, cookie, quảng cáo và quyền của người dùng.", wrap(bc, """
<h1>Chính sách bảo mật</h1>
<p class="meta">Cập nhật: 30/11/2026</p>
<h2>1. Dữ liệu chúng tôi thu thập</h2>
<ul><li><b>Khi dùng tunnel:</b> địa chỉ IP kết nối, thời điểm kết nối, giao thức, tên miền con/port được cấp và tổng lưu lượng. Dữ liệu này được dùng để vận hành, chống lạm dụng và thống kê, và không bao gồm <b>nội dung</b> traffic.</li>
<li><b>Khi tạo tài khoản:</b> tên đăng nhập, email và mật khẩu (lưu dưới dạng băm bcrypt).</li>
<li><b>Khi truy cập website:</b> nhật ký truy cập máy chủ tiêu chuẩn.</li></ul>
<h2>2. Cookie và quảng cáo</h2>
<p>Website có thể hiển thị quảng cáo của Google AdSense và dùng Google Analytics. Các bên thứ ba này, bao gồm Google, dùng cookie để phân phát quảng cáo dựa trên các lần truy cập trước của bạn tới website này hoặc website khác. Bạn có thể tắt quảng cáo cá nhân hóa tại <a href="https://adssettings.google.com" rel="noopener">Cài đặt quảng cáo của Google</a> hoặc <a href="https://www.aboutads.info" rel="noopener">aboutads.info</a>.</p>
<p>Console quản trị chỉ dùng bộ nhớ cục bộ của trình duyệt để lưu phiên đăng nhập; không có quảng cáo hay theo dõi bên thứ ba trong Console.</p>
<h2>3. Lưu trữ và chia sẻ</h2>
<p>Nhật ký kết nối được giữ tối đa 30 ngày. Chúng tôi không bán dữ liệu cá nhân. Dữ liệu chỉ được cung cấp cho cơ quan nhà nước có thẩm quyền theo quy định của pháp luật Việt Nam.</p>
<h2>4. Quyền của bạn</h2>
<p>Bạn có thể yêu cầu xem, sửa hoặc xóa tài khoản và dữ liệu liên quan bằng cách liên hệ <a data-contact-email href="mailto:contact@__SITE_DOMAIN__">contact@__SITE_DOMAIN__</a>.</p>"""), jsonld=[bc_ld])

    bc, bc_ld = breadcrumb([("Điều khoản sử dụng", None)])
    page("terms.html", "Điều khoản sử dụng – ProxVN", "Điều khoản sử dụng dịch vụ ProxVN Tunnel và chính sách chống lạm dụng.", wrap(bc, """
<h1>Điều khoản sử dụng</h1>
<p class="meta">Cập nhật: 30/11/2026</p>
<h2>1. Dịch vụ</h2>
<p>ProxVN cung cấp server tunnel công cộng miễn phí ở mức "nguyên trạng" (as is), không cam kết thời gian hoạt động. Chúng tôi có thể thay đổi giới hạn sử dụng để bảo đảm công bằng cho mọi người.</p>
<h2>2. Hành vi bị cấm</h2>
<ul><li>Lừa đảo, giả mạo ngân hàng/thương hiệu (phishing), thu thập thông tin đăng nhập trái phép.</li><li>Phát tán mã độc, botnet, máy chủ điều khiển (C2).</li><li>Nội dung vi phạm pháp luật Việt Nam, vi phạm bản quyền, nội dung xâm hại trẻ em.</li><li>Tấn công, quét hoặc gây quá tải hệ thống khác; vượt giới hạn bằng cách giả mạo.</li><li>Chạy dịch vụ thương mại quy mô lớn trên server công cộng (hãy <a href="/docs/self-host">tự host</a>).</li></ul>
<h2>3. Xử lý vi phạm</h2>
<p>Chúng tôi có quyền ngắt tunnel, khóa tài khoản và chặn IP vi phạm mà không cần báo trước, đồng thời hợp tác với cơ quan chức năng khi cần.</p>
<h2>4. Giới hạn trách nhiệm</h2>
<p>Bạn chịu trách nhiệm hoàn toàn về nội dung và dịch vụ mà bạn chia sẻ qua tunnel. ProxVN không chịu trách nhiệm cho thiệt hại phát sinh từ việc sử dụng dịch vụ.</p>
<h2>5. Giấy phép phần mềm</h2>
<p>Phần mềm ProxVN được phát hành theo giấy phép ghi trong kho mã nguồn: miễn phí cho mục đích phi thương mại.</p>"""), jsonld=[bc_ld])

    page("404.html", "Không tìm thấy trang – ProxVN", "Trang bạn tìm không tồn tại.", f"""<div class="container center" style="padding:96px 16px">
<span class="kicker">404</span><h1>Không tìm thấy trang</h1><p class="lead" style="margin:0 auto 24px">Đường dẫn có thể đã thay đổi hoặc không tồn tại.</p>
<div class="hero-cta" style="justify-content:center"><a class="btn btn-primary" href="/">Về trang chủ</a><a class="btn btn-ghost" href="/docs/">Xem tài liệu</a></div></div>""", noindex=True)


def build_manifest():
    (ROOT / "site.webmanifest").write_text(json.dumps({
        "name": "ProxVN Tunnel", "short_name": "ProxVN", "start_url": "/", "display": "standalone",
        "background_color": "#080c16", "theme_color": "#4f46e5", "lang": "vi",
        "icons": [{"src": "/assets/img/icon-192.png", "sizes": "192x192", "type": "image/png"},
                  {"src": "/assets/img/icon-512.png", "sizes": "512x512", "type": "image/png"},
                  {"src": "/favicon.svg", "sizes": "any", "type": "image/svg+xml"}]}, ensure_ascii=False, indent=2), encoding="utf-8")


from site_en import build_en  # noqa: E402  (English content lives in site_en.py)

if __name__ == "__main__":
    os.chdir(ROOT)
    import sys
    sys.modules["build_site"] = sys.modules[__name__]
    LANG = "en"
    build_en(sys.modules[__name__])
    LANG = "vi"
    build_home_vi()
    build_docs_vi()
    build_download_vi()
    build_blog_vi()
    build_legal_vi()
    build_manifest()
    print("site built: EN at /, VI at /vi/")
