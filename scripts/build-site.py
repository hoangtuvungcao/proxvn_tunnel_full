#!/usr/bin/env python3
"""Build the static ProxVN website (landing, docs, blog, legal pages).

Shared header/footer/SEO live here so every page stays consistent.
Placeholders such as __SITE_DOMAIN__ are filled in by the Go server at
request time, so the same files work for proxvn.io.vn and self-hosted
servers.

Usage:  python3 scripts/build-site.py      (writes into src/frontend/)
"""
import datetime
import hashlib
import html
import json
import os
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent / "src" / "frontend"
V = "__VERSION__"
ASSET_REV = "mono20261208-agent1"  # keep in sync with siteAssetRev in src/backend/cmd/server/blog.go
ASSET_V = V + "-" + ASSET_REV
SITE = "https://__SITE_DOMAIN__"
# Per-page "content last changed" dates. A page's date moves only when its
# title, description or main content changes, not when the shared chrome or an
# asset version does, so sitemap <lastmod> stays a signal crawlers can trust.
DATES_FILE = pathlib.Path(__file__).resolve().parent / "page-dates.json"
_DATES = None
_DATES_DIRTY = False
LANG = "en"  # current build language: "en" (root) or "vi" (/vi/)


CSS_FILE = ROOT / "assets" / "css" / "site.css"


def inline_site_css():
    css = CSS_FILE.read_text(encoding="utf-8")
    css = re.sub(r"/\*.*?\*/", "", css, flags=re.S)
    return re.sub(r"\s+", " ", css).strip()


def L(en, vi):
    """Pick a string for the language being built."""
    return vi if LANG == "vi" else en


def pfx():
    return "/vi" if LANG == "vi" else ""


def icon(name, cls=""):
    c = f' class="{cls}"' if cls else ""
    return f'<svg{c} aria-hidden="true"><use href="/assets/img/icons.svg?v={ASSET_V}#{name}"/></svg>'


def nav_items():
    return [
        (pfx() + "/", L("Home", "Trang chủ")),
        (pfx() + "/docs/", L("Docs", "Tài liệu")),
        (pfx() + "/download", L("Install", "Cài đặt")),
        (pfx() + "/blog/", "Blog"),
        (pfx() + "/docs/self-host", L("Own server", "Máy chủ riêng")),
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
      <img class="brand-mark" src="/assets/img/logo.svg?v={ASSET_V}" width="30" height="30" alt="">
      ProxVN
    </a>
    <nav class="nav-links" aria-label="Main">{links}</nav>
    <div class="nav-right">
      <a class="icon-btn lang-btn" href="{alt_url}" hreflang="{"vi" if LANG == "en" else "en"}" title="{other}" data-lang-switch>{other_short}</a>
      <button class="icon-btn" type="button" data-theme-toggle aria-label="{L("Toggle dark mode", "Đổi giao diện sáng/tối")}">{icon("moon")}</button>
      <a class="btn btn-ghost btn-sm desk" href="/console/">Console</a>
      <a class="btn btn-primary btn-sm" href="{pfx()}/download" aria-label="{L("Install ProxVN", "Cài ProxVN")}">{icon("download")}<span>{L("Install ProxVN", "Cài ProxVN")}</span></a>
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
        <a class="brand" href="{P}/"><img class="brand-mark" src="/assets/img/logo.svg?v={ASSET_V}" width="28" height="28" alt=""> ProxVN</a>
        <p style="margin-top:12px;max-width:22rem">{L("Share a web app, game or selected folder from your own computer. Start with the installation guide and keep your computer connected.", "Chia sẻ ứng dụng web, game hoặc thư mục bạn chọn từ máy tính của mình. Bắt đầu bằng hướng dẫn cài đặt và giữ máy kết nối Internet.")}</p>
        <p><span class="dot" style="display:inline-block;margin-right:8px"></span><span data-status>{L("Checking server status…", "Đang kiểm tra trạng thái…")}</span></p>
      </div>
      <div><p class="foot-h">{L("Product", "Sản phẩm")}</p><a href="{P}/download">{L("Install", "Cài đặt")}</a><a href="{P}/docs/">{L("Quick start", "Bắt đầu nhanh")}</a><a href="{P}/docs/glossary">{L("Plain-language glossary", "Giải thích thuật ngữ")}</a><a href="{P}/docs/self-host">{L("Run your own server", "Tự vận hành máy chủ")}</a><a href="/console/">{L("Account dashboard", "Trang quản lý tài khoản")}</a></div>
      <div><p class="foot-h">{L("Guides", "Hướng dẫn")}</p><a href="{P}/docs/client">{L("Client handbook", "Hướng dẫn client đầy đủ")}</a><a href="{P}/blog/self-host-server">{L("VPS installation walkthrough", "Cài server từng bước trên VPS")}</a><a href="{P}/docs/webhook">{L("Test webhooks locally", "Test webhook thanh toán")}</a><a href="{P}/docs/game-server">{L("Host a game server", "Mở server game")}</a><a href="{P}/docs/file-sharing">{L("Share a folder", "Chia sẻ thư mục")}</a><a href="{P}/docs/troubleshooting">{L("Troubleshooting", "Xử lý sự cố")}</a></div>
      <div><p class="foot-h">{L("Company", "Thông tin")}</p><a href="{P}/about">{L("About", "Giới thiệu")}</a><a href="{P}/about#abuse">{L("Report abuse", "Báo cáo lạm dụng")}</a><a href="{P}/privacy">{L("Privacy", "Chính sách bảo mật")}</a><a href="{P}/terms">{L("Terms", "Điều khoản sử dụng")}</a><a href="https://github.com/hoangtuvungcao/proxvn_tunnel_full" rel="noopener">GitHub</a><a href="#" data-donate hidden>{L("Support the project", "Ủng hộ dự án")}</a></div>
    </div>
    <div class="foot-bottom"><span>© <span data-year>__YEAR__</span> ProxVN · __SITE_DOMAIN__</span><span>{L("Open-source software", "Phần mềm mã nguồn mở")}</span></div>
  </div>
</footer>
<script src="/assets/js/site.js?v={ASSET_V}" defer></script>"""


INTERNAL = re.compile(r'href="/(?!vi/|vi"|assets/|bin/|console|api/|install|favicon|site\.webmanifest|#)')


def content_date(key, title, desc, body):
    """Return the YYYY-MM-DD on which this page's content last changed."""
    global _DATES, _DATES_DIRTY
    if _DATES is None:
        _DATES = json.loads(DATES_FILE.read_text(encoding="utf-8")) if DATES_FILE.exists() else {}
    norm = re.sub(r"\?v=[^\"'#\s>]*", "", "\0".join((title, desc, body)))
    digest = hashlib.sha256(norm.encode("utf-8")).hexdigest()[:20]
    entry = _DATES.get(key) or {}
    if entry.get("hash") == digest and entry.get("date"):
        return entry["date"]
    if entry.get("date") and not entry.get("hash"):
        date = entry["date"]  # seeded from git history; adopt the current hash
    else:
        date = datetime.datetime.now(datetime.timezone.utc).date().isoformat()
    _DATES[key] = {"date": date, "hash": digest}
    _DATES_DIRTY = True
    return date


def save_content_dates():
    if _DATES_DIRTY and _DATES is not None:
        DATES_FILE.write_text(json.dumps(dict(sorted(_DATES.items())), indent=1) + "\n", encoding="utf-8")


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
    updated = content_date(("vi/" if LANG == "vi" else "") + path, title, desc, body)
    doc = f"""<!doctype html>
<html lang="{LANG}" data-http-domain="__HTTP_DOMAIN__" data-tunnel-host="__TUNNEL_HOST__">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{t}</title>
<meta name="description" content="{d}">
<meta name="last-modified" content="{updated}">
{robots}
<link rel="canonical" href="{url}">
<link rel="alternate" hreflang="en" href="{url_en}">
<link rel="alternate" hreflang="vi" href="{url_vi}">
<link rel="alternate" hreflang="x-default" href="{url_en}">
<meta name="theme-color" content="#f7f7f7">
<link rel="icon" href="/favicon.ico" sizes="48x48">
<link rel="icon" href="/favicon.svg" type="image/svg+xml">
<link rel="icon" href="/assets/img/icon-192.png" sizes="192x192" type="image/png">
<link rel="apple-touch-icon" href="/assets/img/icon-192.png">
<link rel="manifest" href="/site.webmanifest">
<meta property="og:type" content="{og_type}">
<meta property="og:site_name" content="ProxVN">
<meta property="og:locale" content="{"vi_VN" if LANG == "vi" else "en_US"}">
<meta property="og:locale:alternate" content="{"en_US" if LANG == "vi" else "vi_VN"}">
<meta property="og:title" content="{t}">
<meta property="og:description" content="{d}">
<meta property="og:url" content="{url}">
<meta property="og:image" content="{SITE}/assets/img/og.png?v={ASSET_REV}">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta property="og:image:type" content="image/png">
<meta property="og:image:alt" content="{L('ProxVN — connect localhost to the world', 'ProxVN — kết nối localhost với thế giới')}">
<meta name="twitter:card" content="summary_large_image">
<meta name="twitter:title" content="{t}">
<meta name="twitter:description" content="{d}">
<meta name="twitter:image" content="{SITE}/assets/img/og.png?v={ASSET_REV}">
<meta name="twitter:image:alt" content="{L('ProxVN — connect localhost to the world', 'ProxVN — kết nối localhost với thế giới')}">
<script>try{{var pvTheme=localStorage.getItem('pv-theme');if(pvTheme==='light'||pvTheme==='dark')document.documentElement.setAttribute('data-theme',pvTheme);}}catch(e){{}}</script>
<style>{inline_site_css()}</style>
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
    write_if_changed(out, doc)


def write_if_changed(path, content, encoding="utf-8"):
    """Avoid touching generated pages when their rendered contents are unchanged."""
    if path.exists() and path.read_text(encoding=encoding) == content:
        return
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding=encoding)


def cmd(text, prompt="$"):
    return f'<div class="cmd"><span class="p">{prompt}</span><code>{html.escape(text)}</code><button class="copy" type="button" data-copy>{icon("copy")}{L("Copy", "Sao chép")}</button></div>'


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
        (L("Getting started", "Bắt đầu"), [("index", L("Quick start", "Bắt đầu nhanh")), ("glossary", L("Terms explained simply", "Giải thích từ ngữ dễ hiểu")), ("client", L("Complete client guide", "Hướng dẫn client đầy đủ")), ("cli", L("Commands & options", "Lệnh & tùy chọn")), ("account", L("Accounts & reserved names", "Tài khoản & tên miền cố định")), ("console", L("Account dashboard", "Trang quản lý tài khoản")), ("addresses", L("Addresses & reconnects", "Địa chỉ & kết nối lại"))]),
        (L("Guides", "Hướng dẫn"), [("ssh", L("SSH tunnels (no install)", "Tunnel bằng SSH (không cần cài)")), ("webhook", L("Test webhooks locally", "Test webhook thanh toán")), ("game-server", L("Game servers (UDP)", "Mở server game (UDP)")), ("file-sharing", L("Share a folder", "Chia sẻ thư mục")), ("mcp", L("MCP for AI agents", "MCP cho AI agent"))]),
        (L("Operations", "Vận hành"), [("self-host", L("Self-host a server", "Tự dựng server")), ("troubleshooting", L("Troubleshooting", "Xử lý sự cố"))]),
    ]


def doc_meta():
    """The summary card every docs page starts with: (use it when, you need, you get)."""
    return {
        "index": (L("You are new to ProxVN and want a public link quickly.", "Bạn mới dùng ProxVN và muốn có link công khai thật nhanh."),
                  L("A computer with Internet access and an app that already runs, for example on localhost:3000.", "Một máy có Internet và một ứng dụng đang chạy, ví dụ ở localhost:3000."),
                  L("A public HTTPS link to your app in about a minute.", "Link HTTPS công khai tới ứng dụng của bạn trong khoảng một phút.")),
        "glossary": (L("A word such as localhost, port, tunnel or API key is unclear.", "Bạn gặp từ lạ như localhost, port, tunnel hay API key."),
                     L("Nothing; no installation is needed.", "Không cần gì, chưa cần cài đặt."),
                     L("Enough background to follow every other guide.", "Đủ kiến thức nền để làm theo mọi trang hướng dẫn khác.")),
        "client": (L("You want to install, run, update or remove the client step by step on any system.", "Bạn muốn cài, chạy, cập nhật hoặc gỡ client từng bước trên mọi hệ điều hành."),
                   L("A terminal on the machine that runs your app; curl on Linux/macOS, PowerShell on Windows.", "Cửa sổ lệnh trên máy chạy ứng dụng; Linux/macOS cần curl, Windows dùng PowerShell."),
                   L("A verified, self-updating client, a working tunnel and a plan for running it in the background.", "Client đã kiểm tra, tự cập nhật, tunnel chạy được và cách giữ nó chạy nền.")),
        "cli": (L("You need to look up a command, flag, environment variable or config key.", "Bạn cần tra một lệnh, tham số, biến môi trường hoặc khóa cấu hình."),
                L("The ProxVN client installed.", "Đã cài ProxVN client."),
                L("The exact command line for your case.", "Đúng dòng lệnh bạn cần.")),
        "account": (L("You want a stable web name and tunnels tied to your account.", "Bạn muốn giữ tên web cố định và quản lý tunnel theo tài khoản."),
                    L("An email address and the client installed.", "Một địa chỉ email và client đã cài."),
                    L("A signed-in client that can request your reserved names.", "Client đã đăng nhập và dùng được tên đã giữ chỗ.")),
        "console": (L("You want to see and manage your tunnels in a browser.", "Bạn muốn xem và quản lý kết nối của mình trên trình duyệt."),
                    L("A ProxVN account.", "Một tài khoản ProxVN."),
                    L("Knowing what each Console page does and how to protect your API key.", "Biết từng trang trong Console làm gì và cách giữ an toàn API key.")),
        "addresses": (L("Your address changed, or you want to keep the same one.", "Địa chỉ của bạn bị đổi, hoặc bạn muốn giữ nguyên địa chỉ."),
                      L("At least one tunnel you have already run.", "Đã chạy thử ít nhất một tunnel."),
                      L("How names and ports are assigned, kept and released.", "Hiểu cách tên và port được cấp, giữ và giải phóng.")),
        "ssh": (L("You cannot or do not want to install anything.", "Bạn không thể hoặc không muốn cài thêm chương trình."),
                L("The ssh command (Linux, macOS, Windows 10 and later).", "Lệnh ssh có sẵn (Linux, macOS, Windows 10 trở lên)."),
                L("An HTTP or TCP tunnel from a single ssh command.", "Tunnel HTTP hoặc TCP chỉ bằng một lệnh ssh.")),
        "webhook": (L("A payment gateway or online service must call an app on your machine.", "Cổng thanh toán hoặc dịch vụ bên ngoài cần gọi tới ứng dụng trên máy bạn."),
                    L("A local webhook endpoint that runs; an account keeps the URL stable.", "Endpoint nhận webhook đang chạy local; nên có tài khoản để giữ URL cố định."),
                    L("A stable HTTPS URL to paste into the provider's webhook settings.", "URL HTTPS cố định để dán vào phần cấu hình webhook của nhà cung cấp.")),
        "game-server": (L("You want friends to join a game server on your machine without router setup.", "Bạn muốn bạn bè vào server game trên máy mình mà không cần mở port modem."),
                        L("A game server running on your machine (TCP or UDP).", "Server game đang chạy trên máy bạn (TCP hoặc UDP)."),
                        L("A host:port address your friends can connect to.", "Địa chỉ host:port để bạn bè kết nối.")),
        "file-sharing": (L("You want someone to browse, download or edit files in a folder.", "Bạn muốn người khác xem, tải hoặc sửa file trong một thư mục."),
                         L("A dedicated folder that contains only what you intend to share.", "Một thư mục riêng chỉ chứa file định chia sẻ."),
                         L("A password-protected HTTPS link, also mountable as a WebDAV drive.", "Link HTTPS có mật khẩu, gắn được thành ổ đĩa WebDAV.")),
        "mcp": (L("You want an AI agent such as Claude Code or Cursor to open tunnels for you.", "Bạn muốn AI agent như Claude Code hay Cursor tự mở tunnel."),
                L("The ProxVN client and an AI agent that supports MCP.", "ProxVN client và một AI agent hỗ trợ MCP."),
                L("ProxVN tools available inside your agent.", "Agent dùng được các công cụ của ProxVN.")),
        "self-host": (L("You want to run your own ProxVN server with your domain and limits.", "Bạn muốn tự vận hành server ProxVN với tên miền và giới hạn riêng."),
                      L("A Linux VPS (Ubuntu recommended), a domain name and root access.", "Một VPS Linux (khuyên dùng Ubuntu), tên miền và quyền root."),
                      L("A systemd-managed server with HTTPS, backups and automatic updates.", "Server chạy bằng systemd, có HTTPS, sao lưu và tự cập nhật.")),
        "troubleshooting": (L("ProxVN shows an error or your link does not open.", "ProxVN báo lỗi hoặc link không mở được."),
                            L("The exact error message and the command you ran.", "Nội dung lỗi chính xác và lệnh bạn đã chạy."),
                            L("The usual cause and the fix for each error.", "Nguyên nhân thường gặp và cách khắc phục từng lỗi.")),
    }


def _anchor(text, used):
    import unicodedata
    base = unicodedata.normalize("NFKD", text.replace("đ", "d").replace("Đ", "D"))
    base = re.sub(r"[^a-z0-9]+", "-", base.encode("ascii", "ignore").decode().lower()).strip("-") or "section"
    anchor, n = base, 2
    while anchor in used:
        anchor, n = f"{base}-{n}", n + 1
    used.add(anchor)
    return anchor


def standardize_doc(slug, content):
    """Give every docs page the same frame: title, lead, summary card, contents,
    numbered sections and a help box. Fails the build when a page breaks it."""
    meta = doc_meta().get(slug)
    if meta is None:
        sys.exit(f"build-site: docs page {slug!r} has no doc_meta() summary")
    content = re.sub(r'<nav aria-label="(?:On this page|Trong trang này)">.*?</nav>\s*', "", content, flags=re.S)
    h1 = re.search(r"<h1[^>]*>.*?</h1>\s*", content, re.S)
    if not h1 or content.count("<h1") != 1:
        sys.exit(f"build-site: docs page {slug!r} needs exactly one <h1>")
    lead = re.compile(r'<p class="lead">.*?</p>\s*', re.S).match(content, h1.end())
    if not lead:
        sys.exit(f"build-site: docs page {slug!r} needs a <p class=\"lead\"> right after its <h1>")
    used = set(re.findall(r'id="([^"]+)"', content))
    toc = []

    def number(m):
        attrs, text = m.group(1), re.sub(r"^\s*\d+\.\s*", "", m.group(2).strip())
        found = re.search(r'id="([^"]+)"', attrs)
        anchor = found.group(1) if found else _anchor(html.unescape(re.sub(r"<[^>]+>", "", text)), used)
        if not found:
            attrs = f' id="{anchor}"' + attrs
        toc.append((anchor, re.sub(r"<[^>]+>", "", text)))
        return f"<h2{attrs}>{len(toc)}. {text}</h2>"

    body = re.sub(r"<h2([^>]*)>(.*?)</h2>", number, content[lead.end():], flags=re.S)
    if len(toc) < 2:
        sys.exit(f"build-site: docs page {slug!r} needs at least two <h2> sections")
    use, need, get = meta
    summary = (f'<div class="doc-summary"><dl>'
               f'<div><dt>{L("Use it when", "Dùng khi")}</dt><dd>{use}</dd></div>'
               f'<div><dt>{L("You need", "Cần chuẩn bị")}</dt><dd>{need}</dd></div>'
               f'<div><dt>{L("You get", "Kết quả")}</dt><dd>{get}</dd></div></dl></div>\n')
    items = "".join(f'<li><a href="#{a}">{t}</a></li>' for a, t in toc)
    contents = (f'<nav class="doc-toc" aria-label="{L("On this page", "Trong trang này")}">'
                f'<p>{L("On this page", "Trong trang này")}</p><ol>{items}</ol></nav>\n')
    links = [("/docs/troubleshooting", L("Troubleshooting", "Xử lý sự cố")),
             ("/docs/glossary", L("Terms explained simply", "Giải thích từ ngữ")),
             ("/docs/client", L("Complete client guide", "Hướng dẫn client đầy đủ"))]
    links = " · ".join(f'<a href="{h}">{t}</a>' for h, t in links if h != f"/docs/{slug}")
    help_box = (f'\n<div class="callout doc-help"><p><b>{L("Need more help?", "Cần thêm trợ giúp?")}</b> {links}. '
                f'{L("Still stuck? <a href=\"/about\">Contact us</a> with the command you ran and the exact error.", "Vẫn chưa được? <a href=\"/about\">Liên hệ</a> kèm lệnh đã chạy và nội dung lỗi.")}</p></div>\n')
    return content[:lead.end()] + summary + contents + body + help_box


def docs_page(slug, title, desc, content):
    content = standardize_doc(slug, content)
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
<div class="sponsor" style="margin-top:20px"></div>
<div class="callout" data-donate-box hidden style="margin-top:20px"><strong>{L("ProxVN is free to use.", "ProxVN miễn phí cho cộng đồng.")}</strong> {L("If it saves you time, you can", "Nếu công cụ giúp ích cho bạn, có thể")} <a href="#" data-donate rel="noopener noreferrer" target="_blank">{L("support server hosting costs →", "ủng hộ chi phí duy trì server →")}</a></div>
{pager}
</article>
</div>"""
    path = "docs/index.html" if slug == "index" else f"docs/{slug}.html"
    page(path, f"{title} – " + L("ProxVN Docs", "Tài liệu ProxVN"), desc, body, active="/docs/", jsonld=[bc_ld, article], og_type="article")


def build_docs_vi():
    build_client_guide(sys.modules[__name__])
    docs_page("index", "Bắt đầu nhanh", "Cài ProxVN và đưa localhost ra Internet trong 1 phút: HTTP, TCP, UDP và chia sẻ thư mục, không cần đăng ký.", f"""
<h1>Bắt đầu nhanh</h1>
<p class="lead">ProxVN đưa một dịch vụ đang chạy trên máy bạn (web, API, SSH, game server…) ra Internet qua một đường hầm mã hóa. Không cần mở port modem, không cần IP tĩnh, không cần đăng ký.</p>
<h2 id="cai-dat">1. Cài đặt</h2>
<p><b>Linux / macOS</b>, chạy một lệnh:</p>
{cmd("curl -fsSL https://__SITE_DOMAIN__/install.sh | sh")}
<p><b>Windows</b>, mở PowerShell rồi chạy:</p>
{cmd("irm https://__SITE_DOMAIN__/install.ps1 | iex", "PS>")}
<p>Muốn dùng trình quản lý gói trên Linux (apt, dnf, zypper)? Xem <a href="/docs/client#linux-packages">gói Linux</a>. Client tự cập nhật sau khi cài, mọi cách cài đều vậy. Xem <a href="/download">lệnh cài theo hệ điều hành</a> để chuẩn bị công cụ cần thiết, cài trên Android/Termux, kiểm tra phiên bản và xử lý khi chưa tìm thấy lệnh.</p>
<h2 id="chay">2. Chạy tunnel đầu tiên</h2>
<p>Giả sử ứng dụng web của bạn đang chạy ở <code>localhost:3000</code>:</p>
{cmd("proxvn http 3000")}
<p>Kết quả trả về là một link HTTPS dạng <code>https://abc123.__HTTP_DOMAIN__</code>. Gửi link này cho bất kỳ ai, ở đâu cũng truy cập được.</p>
<div class="callout ok"><p><b>Không nhớ lệnh?</b> Chạy <code>proxvn</code> trong terminal, không kèm tham số. Nếu chưa có file cấu hình, chương trình sẽ hỏi từng bước; nếu đã có thì dùng cấu hình đã lưu.</p></div>
<h2 id="che-do">3. Các chế độ</h2>
<div class="table-wrap"><table>
<tr><th>Bạn muốn</th><th>Lệnh</th><th>Kết quả</th></tr>
<tr><td>Chia sẻ web / API / webhook</td><td><code>proxvn http 3000</code></td><td><code>https://xxx.__HTTP_DOMAIN__</code></td></tr>
<tr><td>Tên miền con dễ nhớ</td><td><code>proxvn http 3000 --subdomain myshop</code></td><td><code>https://myshop.__HTTP_DOMAIN__</code></td></tr>
<tr><td>SSH, Remote Desktop, database</td><td><code>proxvn tcp 22</code></td><td><code>__TUNNEL_HOST__:PORT</code></td></tr>
<tr><td>Server game (Minecraft, Palworld)</td><td><code>proxvn udp 19132</code></td><td><code>__TUNNEL_HOST__:PORT</code> (UDP)</td></tr>
<tr><td>Chia sẻ thư mục</td><td><code>proxvn share ./tai-lieu</code></td><td>Link web + WebDAV có mật khẩu</td></tr>
<tr><td>Không cài gì, chỉ dùng <code>ssh</code></td><td><code>ssh __SSH_P__-R0:localhost:3000 __TUNNEL_HOST__</code></td><td><code>https://xxx.__HTTP_DOMAIN__</code> · <a href="/docs/ssh">xem thêm</a></td></tr>
</table></div>
<h2 id="tiep">4. Tiếp theo</h2>
<p>Cần từng bước kèm kiểm tra kết quả? Đọc <a href="/docs/client">hướng dẫn client đầy đủ</a>, <a href="/blog/run-client">bài thực hành chạy client</a> hoặc <a href="/blog/self-host-server">bài thực hành tự host server trên VPS</a>. Mỗi trang có nút EN/VI để chuyển sang đúng bản dịch tương ứng.</p>
<ul>
<li><a href="/docs/account">Tạo tài khoản miễn phí</a> để giữ tên miền con cố định và quản lý tunnel theo giới hạn tài khoản.</li>
<li><a href="/docs/webhook">Test webhook payOS, VNPay, MoMo, Stripe</a> ngay trên máy local.</li>
<li><a href="/docs/mcp">Dùng ProxVN trong Claude Code, Cursor</a> qua MCP.</li>
<li><a href="/docs/self-host">Tự dựng server riêng</a>: DNS, cổng mạng, cài đặt, chứng chỉ, client, sao lưu và nâng cấp.</li>
</ul>""")

    docs_page("cli", "Lệnh & tùy chọn CLI", "Toàn bộ lệnh, tham số và file cấu hình của ProxVN client: http, tcp, udp, share, login, mcp, chạy nền và tự khởi động.", f"""
<h1>Lệnh &amp; tùy chọn CLI</h1>
<p class="lead">Mọi thứ đều có giá trị mặc định hợp lý, nên phần lớn thời gian bạn chỉ cần <code>proxvn http &lt;port&gt;</code>.</p>
<p>Trang này là bảng tham chiếu. Xem <a href="/docs/client">hướng dẫn client đầy đủ</a> để cài đặt, kiểm tra localhost, đăng nhập, chạy nền và gỡ cài đặt từng bước.</p>
<div class="callout warn"><p><b>Nâng cấp từ 8.x lên 9.x:</b> nâng cấp server và mọi client cùng đợt. Toàn bộ client TCP, HTTP và UDP bản 8.x không tương thích với bản này. Phiên Console cũ cần đăng nhập lại; đổi mật khẩu cũng vô hiệu hóa các phiên của tài khoản đó.</p></div>
<h2 id="lenh">Lệnh</h2>
<div class="table-wrap"><table>
<tr><th>Lệnh</th><th>Mô tả</th></tr>
<tr><td><code>proxvn</code></td><td>Hướng dẫn từng bước khi chạy trong terminal và chưa có file cấu hình; nếu đã có thì dùng cấu hình đó</td></tr>
<tr><td><code>proxvn http &lt;port&gt;</code></td><td>Tunnel HTTP/HTTPS, hỗ trợ WebSocket, SSE, upload lớn</td></tr>
<tr><td><code>proxvn tcp &lt;port&gt;</code></td><td>Tunnel TCP thuần (SSH, RDP, MySQL, PostgreSQL, Redis…)</td></tr>
<tr><td><code>proxvn udp &lt;port&gt;</code></td><td>Tunnel UDP mã hóa AES-GCM cho game và ứng dụng realtime</td></tr>
<tr><td><code>proxvn share &lt;thư-mục&gt;</code></td><td>Chia sẻ thư mục qua web và WebDAV, tự tạo mật khẩu</td></tr>
<tr><td><code>proxvn login &lt;api-key&gt;</code></td><td>Gắn tunnel với tài khoản (lấy key trong Console)</td></tr>
<tr><td><code>proxvn logout</code></td><td>Xóa API key trong <code>~/.proxvn/config.json</code>; không xóa key trong biến môi trường hoặc file khác</td></tr>
<tr><td><code>proxvn lang en|vi</code></td><td>Đổi ngôn ngữ CLI</td></tr>
<tr><td><code>proxvn mcp</code></td><td>Chạy MCP server cho AI agent</td></tr>
<tr><td><code>proxvn update</code></td><td>Tải, kiểm tra và cài ngay bản tương thích mới nhất. <code>--check</code> chỉ so sánh, <code>--status</code> xem bản đã tải sẵn mà không dùng mạng, <code>--rollback</code> quay lại client trước. Client cài bằng gói Linux sẽ hướng dẫn dùng apt, dnf hoặc zypper</td></tr>
<tr><td><code>proxvn version</code></td><td>Xem phiên bản</td></tr>
</table></div>
<h2 id="tuy-chon">Tùy chọn</h2>
<div class="table-wrap"><table>
<tr><th>Tùy chọn</th><th>Mặc định</th><th>Ý nghĩa</th></tr>
<tr><td><code>--config</code></td><td>tự tìm</td><td>Đọc giá trị mặc định từ file JSON chỉ định</td></tr>
<tr><td><code>--proto</code></td><td><code>tcp</code></td><td><code>http</code>, <code>tcp</code> hoặc <code>udp</code>; thường do lệnh con chọn</td></tr>
<tr><td><code>--port</code></td><td><code>80</code></td><td>Port local; cũng có thể truyền bằng tham số vị trí</td></tr>
<tr><td><code>--token</code></td><td>biến môi trường/cấu hình</td><td>API key tài khoản; không có key thì chạy ẩn danh</td></tr>
<tr><td><code>--subdomain</code></td><td>ngẫu nhiên</td><td>Tên miền con mong muốn cho HTTP (3–32 ký tự a-z, 0-9, -)</td></tr>
<tr><td><code>--host</code></td><td><code>localhost</code></td><td>Chuyển tới máy khác trong mạng LAN, ví dụ <code>192.168.1.10</code></td></tr>
<tr><td><code>--server</code></td><td><code>tunnel.proxvn.io.vn:8882</code></td><td>Địa chỉ server tunnel; cần đặt khi tự host</td></tr>
<tr><td><code>--cert-pin</code></td><td>tự động</td><td>Ghi đè pin chứng chỉ server. Thường không cần: client lấy pin hiện hành từ địa chỉ discovery HTTPS của server và ghi nhớ server tự host trong <code>~/.proxvn/known_servers.json</code></td></tr>
<tr><td><code>--discovery-url</code></td><td>tự động</td><td>URL HTTPS của <code>/api/public/connection</code> cung cấp địa chỉ tunnel và pin chứng chỉ, giúp client tự theo khi server chuyển máy; cũng đặt được bằng <code>discovery_url</code> trong file cấu hình hoặc <code>PROXVN_DISCOVERY_URL</code></td></tr>
<tr><td><code>--insecure</code></td><td><code>false</code></td><td>Tắt xác minh chứng chỉ, kể cả ghim pin; chỉ dùng để thử nghiệm</td></tr>
<tr><td><code>--id</code></td><td>tên máy</td><td>Tên hiển thị trong Console</td></tr>
<tr><td><code>--ui=false</code></td><td><code>true</code></td><td>Tắt giao diện terminal, chỉ in log (dùng khi chạy nền)</td></tr>
<tr><td><code>--lang</code></td><td>tự nhận</td><td><code>en</code> hoặc <code>vi</code>; cũng hỗ trợ <code>PROXVN_LANG</code></td></tr>
<tr><td><code>--file</code></td><td>tắt</td><td>Chia sẻ thư mục, tương đương <code>proxvn share &lt;thư-mục&gt;</code></td></tr>
<tr><td><code>--permissions</code></td><td><code>rw</code></td><td><code>r</code> chỉ đọc; <code>rw</code> có ghi/xóa; <code>rwx</code> hiện có cùng thao tác file và không chạy chương trình</td></tr>
<tr><td><code>--user</code>, <code>--pass</code></td><td><code>proxvn</code>, tự tạo</td><td>Tài khoản truy cập thư mục chia sẻ</td></tr>
</table></div>
<h2 id="bien-moi-truong">Biến môi trường</h2>
<div class="table-wrap"><table>
<tr><th>Biến</th><th>Ý nghĩa</th></tr>
<tr><td><code>PROXVN_TOKEN</code></td><td>API key tài khoản, dùng khi không truyền <code>--token</code></td></tr>
<tr><td><code>PROXVN_CONFIG</code></td><td>Đường dẫn file cấu hình JSON cần đọc</td></tr>
<tr><td><code>PROXVN_LANG</code></td><td><code>en</code> hoặc <code>vi</code> cho thông báo CLI</td></tr>
<tr><td><code>PROXVN_AUTO_UPDATE</code></td><td><code>false</code> tắt tự cập nhật nền (đặt trong <code>/etc/default/proxvn</code> thì tắt cả timer của gói Linux)</td></tr>
<tr><td><code>PROXVN_UPDATE_SOURCE</code></td><td>Nguồn phát hành HTTPS tin cậy; mặc định <code>https://proxvn.io.vn/bin</code></td></tr>
<tr><td><code>PROXVN_DISCOVERY_URL</code></td><td>Địa chỉ discovery, giống <code>--discovery-url</code></td></tr>
</table></div>
<h2 id="config">File cấu hình</h2>
<p>ProxVN dùng file JSON đầu tiên đọc được và hợp lệ: đường dẫn <code>--config</code> chỉ định; nếu không có thì lần lượt thử <code>PROXVN_CONFIG</code>, <code>proxvn.json</code> cạnh file chạy, <code>proxvn.json</code> trong thư mục làm việc, rồi <code>~/.proxvn/config.json</code>. Các file không được gộp. Khi chỉ định <code>--config</code>, chương trình không tìm tiếp ở vị trí khác.</p>
<p>Tham số dòng lệnh ghi đè file cấu hình, file cấu hình ghi đè mặc định. API key có thứ tự <code>--token</code> → <code>PROXVN_TOKEN</code> → <code>token</code> trong file. Ngôn ngữ có thứ tự <code>--lang</code> → <code>PROXVN_LANG</code> → <code>lang</code> trong file → <code>LC_ALL</code>/<code>LC_MESSAGES</code>/<code>LANG</code>, cuối cùng là tiếng Anh. Mặc định chuyển tiếp tới <code>localhost:80</code>, giao thức TCP, bật giao diện terminal.</p>
{pre('''{
  "server": "__TUNNEL_HOST__:__TUNNEL_PORT__",
  "proto": "http",
  "port": 3000,
  "subdomain": "myshop",
  "lang": "vi",
  "token": "pvn_xxx (do proxvn login ghi vào)"
}''')}
<p>Thứ tự chọn pin là <code>cert_pin</code> chỉ định qua tham số/cấu hình, pin do địa chỉ discovery HTTPS công bố (server chính thức tự dùng <code>https://proxvn.io.vn/api/public/connection</code>), rồi mục host:port trong <code>~/.proxvn/known_servers.json</code>. Server tự host mới được tin cậy ở lần đầu; hãy đối chiếu fingerprint SHA-256 ban đầu qua kênh đáng tin cậy khi cần xác thực độc lập.</p>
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
<p>Thay <code>youruser</code> bằng tài khoản Linux đã cài và đăng nhập ProxVN. Dùng <code>command -v proxvn</code> để điền đúng đường dẫn tuyệt đối ở <code>ExecStart</code>; installer có thể cài vào <code>~/.local/bin</code>. Nếu cần API key, chỉ định file cấu hình tuyệt đối của đúng tài khoản qua <code>--config</code>. Xem <a href="/docs/client#background">ví dụ chạy nền đầy đủ</a>.</p>
{pre('''sudo systemctl daemon-reload
sudo systemctl enable --now proxvn-myapp
sudo systemctl status proxvn-myapp --no-pager
sudo journalctl -u proxvn-myapp -n 50 --no-pager''')}
<h3>Windows</h3>
<p>Tạo shortcut tới <code>proxvn.exe http 3000 --ui=false</code> trong thư mục <code>shell:startup</code>, hoặc dùng Task Scheduler với trigger "At log on".</p>
<h3>Docker Compose</h3>
<p>Chuẩn bị trên máy Linux hoặc môi trường Linux/WSL2 có cùng kiến trúc với container. Chạy các lệnh sau trong thư mục dự án Compose; trình cài tự chọn bản Linux phù hợp và kiểm tra SHA-256 trước khi chép chương trình vào file được mount. Không dùng file chạy Windows/macOS cho container Linux.</p>
{pre('''curl -fsSL https://__SITE_DOMAIN__/install.sh | sh
export PATH="$HOME/.local/bin:$PATH"
install -m 0755 "$(command -v proxvn)" ./proxvn-linux
./proxvn-linux version''')}
<p>Ghép service dưới đây vào Compose đã có service <code>web</code> nghe cổng 80 trên cùng network:</p>
{pre('''services:
  tunnel:
    image: alpine:3.20
    volumes:
      - ./proxvn-linux:/usr/local/bin/proxvn:ro
    command: ["/usr/local/bin/proxvn", "http", "80", "--host", "web", "--ui=false"]
    restart: unless-stopped''')}
<p>File <code>./proxvn-linux</code> phải giữ cùng kiến trúc với container. Port và <code>--host</code> là hai tham số riêng. Container kết nối ra server; không cần publish cổng của client. Xem <a href="/docs/client#install">hướng dẫn cài và kiểm tra</a> nếu bước chuẩn bị chưa thành công.</p>
<h2 id="tu-ket-noi">Tự kết nối lại</h2>
<p>Khi mất mạng, client thử lại từ 2 đến 30 giây kèm độ trễ ngẫu nhiên; chế độ chia sẻ thư mục dùng 3 đến 30 giây. Địa chỉ được giữ 10 phút cho khách hoặc 24 giờ cho tunnel gắn tài khoản. Xem <a href="/docs/addresses">quy tắc địa chỉ và kết nối lại</a>.</p>""")

    docs_page("account", "Tài khoản & tên miền cố định", "Tạo tài khoản ProxVN miễn phí để giữ tên miền con, quản lý tunnel, xác thực email và khôi phục mật khẩu.", f"""
<h1>Tài khoản &amp; tên miền cố định</h1>
<p class="lead">Bạn dùng ProxVN được mà không cần tài khoản. Tài khoản miễn phí giúp bạn <b>giữ tên miền con cố định</b>, xem và tắt tunnel từ trình duyệt, với giới hạn riêng hiển thị trong Console.</p>
<h2 id="tao">1. Tạo tài khoản</h2>
<p>Mở <a href="/console/">Console</a>, chọn <b>Đăng ký</b>, nhập tên đăng nhập, email và mật khẩu.</p>
<p>Quản trị viên có thể tắt đăng ký. Khi SMTP hoạt động, server gửi liên kết xác thực có hiệu lực 24 giờ. Nếu chính sách bắt buộc xác thực email đang bật, tài khoản thường chưa xác thực chưa thể đăng nhập hoặc dùng các tính năng tài khoản; quản trị viên vẫn có thể đăng nhập. Khi chính sách tắt, bạn vẫn có thể dùng tài khoản chưa xác thực. Nếu chưa nhận được thư, tại màn hình đăng nhập nhập tên đăng nhập hoặc email rồi chọn <b>Gửi lại email xác thực</b>. Nút chờ 60 giây giữa các lần gửi; nếu dịch vụ mail đang tắt hoặc chưa sẵn sàng, thư mới không thể gửi. Bạn vẫn có thể mở liên kết đã nhận trước đó rồi làm mới trạng thái trong Console.</p>
<h2 id="login">2. Đăng nhập trên máy</h2>
<p>Trong Console, vào mục <b>Tài khoản → API key</b>, sao chép lệnh rồi chạy một lần:</p>
{cmd("proxvn login pvn_xxxxxxxxxxxxxxxx")}
<p>Key được lưu ở <code>~/.proxvn/config.json</code> (quyền 600) và được dùng khi đây là file cấu hình đang có hiệu lực. File <code>proxvn.json</code> cạnh binary/trong thư mục chạy hoặc <code>PROXVN_CONFIG</code> có thể được ưu tiên; các file không được gộp. <code>PROXVN_TOKEN</code> và <code>--token</code> cũng có thể ghi đè key. Xem <a href="/docs/client#config">cách chọn cấu hình rõ ràng</a>. <code>proxvn logout</code> chỉ xóa key trong file người dùng, không xóa biến môi trường hoặc key ở file khác.</p>
<h2 id="subdomain">3. Đăng ký tên miền con cố định</h2>
<p>Trong Console, vào <b>Tên miền</b> và đăng ký ví dụ <code>myshop</code>. Từ đó chỉ tài khoản của bạn mới dùng được <code>https://myshop.__HTTP_DOMAIN__</code>:</p>
{cmd("proxvn http 3000 --subdomain myshop")}
<div class="callout"><p>Mỗi tài khoản có số lượng tên miền và tunnel đồng thời giới hạn (hiển thị trong Console). Các tên như <code>www</code>, <code>api</code>, <code>admin</code> được hệ thống giữ lại.</p></div>
<h2 id="console">4. Quản lý trong Console</h2>
<ul><li>Xem các tunnel đang chạy, băng thông và số kết nối theo thời gian thực.</li><li>Tắt tunnel từ xa.</li><li>Tạo lại API key nếu bị lộ (key cũ mất hiệu lực ngay).</li><li>Xem email và trạng thái xác thực, gửi lại email xác thực khi mail sẵn sàng, làm mới trạng thái sau khi mở liên kết; xem hồ sơ và đổi mật khẩu. Đổi mật khẩu vô hiệu hóa các phiên Console/API đang có.</li></ul>
<h2 id="khoi-phuc">5. Email và khôi phục mật khẩu</h2>
<p>Chọn <a href="/console/#/forgot">Quên mật khẩu?</a> tại màn hình đăng nhập. Khi SMTP hoạt động, server gửi liên kết dùng một lần có hiệu lực 30 phút. Phản hồi không tiết lộ tài khoản có tồn tại hay không. Nếu SMTP chưa được cấu hình hoặc mail tạm thời không khả dụng, yêu cầu gửi/reset sẽ báo mail chưa sẵn sàng; hãy liên hệ quản trị viên.</p>
<p>Khi bật SMTP, hộp thư đã xác thực có thể nhận cảnh báo đăng nhập từ IP lạ, đổi/đặt lại mật khẩu, đổi email và đổi API key, theo cài đặt cảnh báo của quản trị viên. Thư thông báo chỉ gửi tới email đã xác thực và đồng ý nhận tin; liên kết hủy đăng ký trong thư tắt thông báo nhưng không tắt email bảo mật.</p>
<h3 id="profile-api">Email và hồ sơ qua API</h3>
<p>Console hiện cho xem email/trạng thái xác thực, yêu cầu gửi lại liên kết khi dịch vụ mail sẵn sàng, làm mới trạng thái sau khi xác thực và đổi mật khẩu. Các endpoint hồ sơ dưới đây cần Bearer token Console. <code>GET /api/profile</code> trả trạng thái xác thực và địa chỉ email đang chờ (nếu có). <code>PUT /api/profile/email</code> nhận <code>email</code> cùng <code>password</code> hiện tại; server cần SMTP hoạt động để gửi liên kết xác nhận 24 giờ. Trước khi xác nhận, email hiện tại vẫn là email của tài khoản. Người dùng mở liên kết xác nhận để áp dụng email mới; liên kết dùng một lần và hết hạn sau 24 giờ. Có thể hủy yêu cầu đang chờ bằng <code>DELETE /api/profile/email</code>. Máy chủ giới hạn gửi lại trong 60 giây; khi SMTP tắt hoặc không khả dụng, yêu cầu đổi email/gửi xác thực trả lỗi và email hiện tại không đổi. <code>POST /api/profile/resend-verification</code> gửi lại thư cho tài khoản chưa xác thực; <code>PUT /api/profile/prefs</code> nhận <code>lang</code> (<code>en</code>/<code>vi</code>) và <code>marketing_opt_in</code>. <code>GET /api/profile/export</code> tải JSON gồm hồ sơ, tunnel và tên miền đã giữ, không chứa mật khẩu hay API key. Hiện không có thao tác tự xóa tài khoản dành cho người dùng trong trang hoặc API hồ sơ.</p>""")

    docs_page("console", "Trang quản lý tài khoản", "Cách đăng nhập, xem kết nối của mình, giữ tên dễ nhớ, xác thực email và bảo vệ khóa kết nối ProxVN.", f"""
<h1>Trang quản lý tài khoản</h1>
<p class="lead">Console là tên trang quản lý tại <a href="/console/">/console/</a>, mở bằng trình duyệt trên máy tính hoặc điện thoại. Nó khác với cửa sổ gõ lệnh. Đăng nhập cùng tài khoản có khóa kết nối đang dùng trên client để quản lý phần việc của mình.</p>
<p>Chọn EN/VI để đổi ngôn ngữ. Nếu được yêu cầu xác thực email, mở thư gửi tới hộp thư đã đăng ký và làm theo hướng dẫn. Không gửi mật khẩu hoặc API key (khóa nhận diện tài khoản cho chương trình client) cho người khác. <a href="/docs/glossary">Giải thích các từ ngữ</a>.</p>
<h2 id="nguoi-dung">Dành cho người dùng</h2>
<div class="table-wrap"><table>
<tr><th>Mục</th><th>Chức năng</th></tr>
<tr><td><b>Tunnel của tôi</b></td><td>Danh sách tunnel đang chạy bằng API key của bạn: địa chỉ công khai (bấm để sao chép), lưu lượng, số kết nối, thời gian online. Nút <b>Dừng</b> để tắt từ xa.</td></tr>
<tr><td><b>Tên miền</b></td><td>Đăng ký / thu hồi tên miền con cố định, kèm lệnh sử dụng sẵn để sao chép.</td></tr>
<tr><td><b>Tài khoản &amp; API key</b></td><td>Lệnh <code>proxvn login</code> có sẵn key, nút tạo key mới (key cũ mất hiệu lực ngay), lệnh nhanh cho từng chế độ, đổi mật khẩu.</td></tr>
</table></div>
<h2 id="admin">Dành cho quản trị viên</h2>
<p>Quản trị viên là người vận hành máy chủ, có quyền xử lý lạm dụng, quản lý tài khoản và thay chính sách sử dụng. Những chức năng này yêu cầu quyền quản trị ở máy chủ; tài khoản thông thường chỉ quản lý kết nối và thông tin của mình.</p>
<p>Nếu chỉ dùng dịch vụ công cộng, bạn không cần thiết lập hệ thống, email hay quảng cáo. Nếu tự vận hành, dùng <a href="/docs/self-host">tài liệu máy chủ riêng</a> để chuẩn bị quyền truy cập và dữ liệu sao lưu.</p>
<h3 id="san-sang">Kiểm tra cấu hình và gửi trang tìm kiếm</h3>
<p>Người vận hành kiểm tra website, thông tin liên hệ và chính sách tại phần cài đặt sau khi đăng nhập bằng quyền quản trị. Việc lưu quảng cáo hoặc gửi trang tới công cụ tìm kiếm không bảo đảm được phê duyệt, xuất hiện trên kết quả tìm kiếm hay có doanh thu.</p>
<div class="callout"><p>Luôn giữ riêng mật khẩu và khóa kết nối. Khi dùng máy công cộng, đăng xuất sau khi xong; nếu khóa bị lộ, tạo khóa mới và cập nhật client. Đổi mật khẩu sẽ vô hiệu hóa các phiên đăng nhập đang có của tài khoản.</p></div>""")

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
<tr><td>Tốc độ yêu cầu HTTP</td><td colspan="2">Giới hạn theo từng IP người xem và theo đợt truy cập ngắn, do người vận hành đặt</td></tr>
</table></div>
<p>Đây là mặc định của phần mềm; người vận hành có thể thay đổi. Xem giới hạn tài khoản hiện tại trong trang quản lý. Giới hạn request giảm một phần lạm dụng ở ứng dụng, không ngăn được DDoS làm nghẽn đường truyền Internet. Khi tự vận hành server, xem <a href="/docs/self-host#ports">phạm vi mở cổng và bảo vệ mạng</a>.</p>""")

    docs_page("webhook", "Test webhook trên localhost", "Cách nhận webhook/IPN từ payOS, VNPay, MoMo, ZaloPay, Stripe, Telegram về máy local bằng ProxVN: URL HTTPS cố định, không cần deploy.", f"""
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
<h2 id="quyen">Quyền truy cập</h2>
<p>Mặc định <code>rw</code> cho phép duyệt, tải xuống, tải lên, tạo thư mục, xóa, sao chép và di chuyển file. Chọn <code>r</code> nếu người nhận chỉ được xem và tải xuống. <code>rwx</code> hiện cho phép cùng thao tác file như <code>rw</code>, không thực thi file hay lệnh shell.</p>
<h2 id="mount">Gắn thành ổ đĩa mạng</h2>
{pre('''# Windows
net use Z: https://xxxx.__HTTP_DOMAIN__/webdav /user:proxvn *

# macOS: Finder → Go → Connect to Server
https://xxxx.__HTTP_DOMAIN__/webdav

# Linux
sudo apt install davfs2
sudo mkdir -p /mnt/proxvn
sudo mount -t davfs https://xxxx.__HTTP_DOMAIN__/webdav /mnt/proxvn''')}
<p>Thay <code>xxxx</code> bằng tên thực tế được client in ra. Trên Windows, dấu <code>*</code> yêu cầu nhập mật khẩu khi được hỏi; trên Linux, nhập tài khoản/mật khẩu chia sẻ khi mount yêu cầu.</p>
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
<tr><td><code>check_local_port</code></td><td>Kiểm tra kết nối TCP tới ứng dụng local; không chứng minh dịch vụ UDP đang hoạt động</td></tr>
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
<p>Ở bản 9.x, tunnel tạo bằng MCP chạy ẩn danh; MCP chưa chuyển tiếp API key từ <code>proxvn login</code>. Dùng CLI thông thường nếu cần tunnel gắn tài khoản/tên miền đã giữ. Khi dùng server riêng, thêm <code>"--server", "tunnel.example.com:8882", "--cert-pin", "PIN_SHA256_DA_XAC_MINH"</code> sau <code>"mcp"</code> trong <code>args</code>; xem <a href="/docs/self-host#client">cách lấy pin server riêng</a>.</p>
<div class="callout warn"><p>Tunnel mở ra là công khai. Chỉ cho agent mở tunnel tới ứng dụng dev, không mở dịch vụ chứa dữ liệu thật.</p></div>""")

    build_server_guide(sys.modules[__name__])

    docs_page("troubleshooting", "Xử lý sự cố", "Cách xử lý các lỗi thường gặp với ProxVN: không kết nối được server, 502 local service, subdomain bị đổi, game lag, rate limit.", f"""
<h1>Xử lý sự cố</h1>
<p class="lead">Tìm đúng thông báo lỗi bạn gặp bên dưới và làm theo cách khắc phục. Kiểm tra theo thứ tự: ứng dụng trên máy, client ProxVN, rồi mới tới mạng và server.</p>
<h2 id="install">Cài đặt hoặc cập nhật bị lỗi</h2>
<ul><li><b>Gõ <code>proxvn</code> báo không tìm thấy lệnh:</b> mở cửa sổ lệnh mới. Linux/macOS chạy <code>export PATH="$HOME/.local/bin:$PATH"</code>; Windows mở PowerShell mới. Nếu cài bằng gói Linux, chương trình nằm ở <code>/usr/bin/proxvn</code>.</li><li><b>Máy chạy nhầm bản cũ:</b> <code>command -v proxvn</code> (Linux/macOS) hoặc <code>Get-Command proxvn -All</code> (Windows) cho biết bản nào đang được dùng. Chỉ giữ một cách cài trên mỗi máy.</li><li><b>Kiểm tra bản mới:</b> <code>proxvn update --check</code>; cài ngay bằng <code>proxvn update</code>. Bản cài bằng gói Linux thì dùng <code>sudo apt update &amp;&amp; sudo apt install --only-upgrade proxvn</code> hoặc <code>sudo dnf upgrade --refresh proxvn</code>.</li><li><b>apt báo lỗi chữ ký (NO_PUBKEY):</b> tải lại khóa theo <a href="/docs/client#linux-packages">hướng dẫn gói Linux</a>.</li></ul>
<h2 id="502">Trang báo "Dịch vụ local không phản hồi" (502)</h2>
<p>Tunnel vẫn kết nối nhưng ứng dụng trên máy bạn chưa chạy hoặc chạy ở port khác. Kiểm tra bằng <code>curl http://localhost:3000</code>. Nếu ứng dụng chỉ nghe trên <code>127.0.0.1</code> hoặc trên IP LAN, dùng <code>--host</code> cho đúng.</p>
<h2 id="404">"Tunnel không hoạt động" (404)</h2>
<p>Không có client nào đang giữ tên miền con đó: cửa sổ ProxVN đã bị đóng, hoặc máy đang kết nối lại. Chạy lại lệnh là xong.</p>
<h2 id="connect">Không kết nối được server</h2>
<ul><li>Kiểm tra mạng có chặn cổng <code>__TUNNEL_PORT__</code>/TCP ra ngoài không (một số mạng công ty chặn).</li><li>Chạy <code>proxvn version</code> và cập nhật từ trang <a href="/download">Tải về</a>; bản 9.x yêu cầu nâng cấp client và server tương ứng.</li><li>Báo "chứng chỉ server đã thay đổi": dừng lại và đối chiếu fingerprint SHA-256 mới với quản trị viên qua kênh đáng tin cậy. Nếu đã xác nhận server tự host đổi chứng chỉ, cập nhật pin chỉ định/cấu hình hoặc xóa đúng mục host:port trong <code>~/.proxvn/known_servers.json</code>. Với dịch vụ chính thức, client tự tải lại pin đã công bố tại <code>/api/public/connection</code> một lần trước khi báo lỗi; nếu vẫn cảnh báo, hãy <a href="/about">liên hệ</a> thay vì ghi đè. Không bỏ qua cảnh báo bằng <code>--insecure</code>.</li></ul>
<h2 id="subdomain">Tên miền con bị đổi sang tên ngẫu nhiên</h2>
<p>Tên bạn yêu cầu đang được người khác dùng, đã được một tài khoản đăng ký cố định, thuộc danh sách hệ thống giữ lại, hoặc ngắn hơn 3 ký tự. <a href="/docs/account">Đăng ký tên miền cố định</a> để giữ tên lâu dài.</p>
<h2 id="limit">"Quá số tunnel cho phép" hoặc "rate limit"</h2>
<p>Tunnel khách bị giới hạn theo IP (mặc định 20); tunnel đăng nhập có giới hạn riêng theo tài khoản (mặc định 10). Console hiển thị giới hạn tài khoản hiện tại, không nhất thiết cao hơn khách. Giới hạn đăng ký và tốc độ người truy cập là các biện pháp chống lạm dụng riêng.</p>
<h2 id="vite">Vite / Next.js báo "Invalid Host header"</h2>
<p>ProxVN gửi <code>Host: localhost:PORT</code> tới ứng dụng của bạn, nên đa số dev server chạy ngay. Nếu vẫn bị chặn, thêm <code>server.allowedHosts: true</code> (Vite) hoặc dùng <code>X-Forwarded-Host</code> để lấy tên miền công khai.</p>""")


# ---------------------------------------------------------------------------
# Landing
# ---------------------------------------------------------------------------
def build_home_vi():
    faq = [
        ("ProxVN dùng để làm gì?", "Cho người khác truy cập một ứng dụng, game hoặc thư mục bạn chọn đang chạy trên máy của mình. Với ứng dụng web, họ mở link HTTPS trong trình duyệt; bạn không cần tải cả dự án lên website này."),
        ("Tôi phải cài ở máy nào?", "Cài chương trình ProxVN client trên máy chạy ứng dụng, hoặc máy có thể kết nối tới ứng dụng đó. Người xem web chỉ cần trình duyệt. Dùng dịch vụ công cộng thì không cần tự thuê hay cài máy chủ."),
        ("Tắt máy rồi link còn hoạt động không?", "Không. Ứng dụng, ProxVN và kết nối Internet đều phải hoạt động; máy không được ngủ. Tên miền đã giữ chỗ cũng không làm ứng dụng đã tắt tiếp tục chạy."),
        ("Dùng miễn phí hay phải thuê VPS?", "Phần mềm và dịch vụ công cộng hiện được cung cấp miễn phí. Nếu tự vận hành máy chủ riêng, bạn tự trả chi phí VPS, tên miền và mạng theo nhà cung cấp mình chọn. VPS là một máy tính thuê chạy trên Internet."),
        ("Có cần tài khoản và xác thực email không?", "Tài khoản giúp quản lý kết nối và giữ tên dễ nhớ. Khả năng dùng không đăng nhập và yêu cầu xác thực email phụ thuộc chính sách dịch vụ. Hãy làm theo thông báo trong trang tài khoản trước khi dùng khóa kết nối."),
        ("Link HTTPS có bảo vệ dữ liệu riêng của tôi không?", "HTTPS bảo vệ đường truyền, nhưng link công khai không tự thêm màn hình đăng nhập cho ứng dụng. Chỉ chia sẻ dịch vụ đã sẵn sàng công khai; với thư mục, dùng mật khẩu và chọn quyền chỉ đọc khi không cần cho sửa hoặc xóa."),
        ("Tốc độ và thời gian hoạt động có được bảo đảm không?", "Không có cam kết dịch vụ luôn sẵn sàng hoặc băng thông không giới hạn. Tốc độ còn phụ thuộc mạng của bạn, ứng dụng đích và dung lượng dịch vụ. Xem giới hạn tài khoản trên trang này và thử truy cập thật trước khi gửi link."),
        ("Tôi chưa biết localhost, port hay tunnel là gì?", "Localhost là chính máy đang chạy lệnh; port là số cổng của ứng dụng, ví dụ 3000. Tunnel là đường chuyển tiếp giữa máy đó và địa chỉ công khai. Mục Giải thích từ ngữ có ví dụ dễ hiểu cho từng khái niệm."),
        ("ProxVN có chống được DDoS không?", "Server có giới hạn kết nối, phiên và yêu cầu để giảm một phần lạm dụng. Các giới hạn này không ngăn được tấn công từ nhiều nguồn làm đầy đường truyền Internet của server. CDN chỉ lọc lưu lượng thực sự đi qua nó; kết nối TCP, UDP và cổng điều khiển trực tiếp cần bảo vệ từ nhà cung cấp máy chủ hoặc mạng. Có link công khai không đồng nghĩa được bảo đảm chống DDoS."),
    ]
    faq_ld = {"@context": "https://schema.org", "@type": "FAQPage", "mainEntity": [
        {"@type": "Question", "name": q, "acceptedAnswer": {"@type": "Answer", "text": a}} for q, a in faq]}
    app_ld = {
        "@context": "https://schema.org", "@type": "SoftwareApplication", "name": "ProxVN Tunnel",
        "applicationCategory": "DeveloperApplication", "operatingSystem": "Windows, macOS, Linux, Android",
        "offers": {"@type": "Offer", "price": "0", "priceCurrency": "VND"},
        "description": "Chia sẻ ứng dụng web, game hoặc thư mục từ máy tính của bạn bằng kết nối chuyển tiếp công khai.",
        "url": SITE + "/vi/", "downloadUrl": SITE + "/vi/download", "softwareVersion": V,
    }
    org_ld = {"@context": "https://schema.org", "@type": "Organization", "name": "ProxVN", "url": SITE + "/",
              "logo": SITE + "/assets/img/icon-512.png", "sameAs": ["https://github.com/hoangtuvungcao/proxvn_tunnel_full"]}
    site_ld = {"@context": "https://schema.org", "@type": "WebSite", "name": "ProxVN", "url": SITE + "/vi/", "inLanguage": "vi"}

    features = [
        ("globe", "Cho người khác xem web", "Ứng dụng web đang chạy trên máy bạn có một link HTTPS để mở trong trình duyệt. HTTP/HTTPS là cách trình duyệt trao đổi dữ liệu với website."),
        ("terminal", "Kết nối tới ứng dụng", "Chuyển tiếp dịch vụ dùng TCP, chẳng hạn đăng nhập máy từ xa. Giữ cơ chế đăng nhập của dịch vụ đó; chỉ công khai khi bạn hiểu phạm vi truy cập."),
        ("game", "Chơi game cùng bạn bè", "Chuyển tiếp kết nối UDP cho game cần loại kết nối này. Hãy chọn đúng chế độ và số cổng theo tài liệu game, không phải game nào cũng dùng giống nhau."),
        ("folder", "Chia sẻ thư mục đã chọn", "Gửi link kèm mật khẩu để xem hoặc tải file. Quyền chỉ đọc tránh cho người nhận sửa hay xóa; WebDAV là lựa chọn gắn thư mục thành ổ mạng."),
        ("bot", "Tự động hóa khi cần", "MCP là cách công cụ AI gọi chương trình để mở hoặc dừng kết nối. Đây là chức năng nâng cao, không cần thiết khi bạn chỉ muốn chia sẻ một trang web."),
        ("shield", "Biết mình đang chia sẻ gì", "Kết nối được bảo vệ khi truyền dữ liệu, nhưng ứng dụng vẫn cần đăng nhập riêng nếu chứa dữ liệu cá nhân. Không chia sẻ thư mục chứa mật khẩu hoặc khóa tài khoản."),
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
      <h1>Chia sẻ ứng dụng trên máy bạn <span class="hl">bằng một đường link</span></h1>
      <p class="lead">Cho bạn bè xem web, thử ứng dụng, chơi game hoặc lấy file từ thư mục bạn chọn. Cài ProxVN trên máy chứa ứng dụng, giữ máy kết nối Internet rồi gửi địa chỉ được cấp. Dùng dịch vụ công cộng thì không cần thuê máy chủ.</p>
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
        <p class="install-note">Ví dụ ứng dụng đã chạy ở <code>localhost:3000</code> (cổng 3000 trên chính máy bạn), mở cửa sổ lệnh khác và chạy <code>proxvn http 3000</code>. <a href="/download">Xem lệnh cài và kiểm tra từng hệ điều hành</a>.</p>
      </div>
      <div class="hero-cta">
        <a class="btn btn-primary" href="/docs/">Bắt đầu nhanh {icon("arrow")}</a>
        <a class="btn btn-ghost" href="/download">{icon("download")} Cài theo hệ điều hành</a>
      </div>
      <div class="trust">
        <span>{icon("check")} Dịch vụ công cộng miễn phí</span>
        <span>{icon("check")} Windows · macOS · Linux · Android</span>
        <span>{icon("check")} Mã nguồn mở, tự host được</span>
      </div>
    </div>
    <div class="term" data-term>
      <div class="term-bar"><i></i><i></i><i></i><span class="tt">terminal</span>
        <div class="term-tabs" role="tablist" aria-label="Ví dụ">
          <button type="button" role="tab" data-scene="http" aria-selected="true">Web</button><button type="button" role="tab" data-scene="ssh" aria-selected="false">SSH</button><button type="button" role="tab" data-scene="game" aria-selected="false">Game</button><button type="button" role="tab" data-scene="share" aria-selected="false">File</button>
        </div>
      </div>
      <pre aria-live="polite"></pre>
    </div>
  </div>
</section>

<section class="band" aria-label="Cách hoạt động">
  <div class="container">
    <h2>Web của bạn vẫn chạy trên máy của bạn</h2>
    <p>Người xem mở link công khai → máy chủ ProxVN chuyển yêu cầu → chương trình trên máy bạn nhận yêu cầu → ứng dụng trả kết quả. Đường chuyển tiếp này gọi là <b>tunnel</b>. Cả ứng dụng và ProxVN phải tiếp tục chạy.</p>
    <p><a href="/blog/run-client">Làm thử từng bước từ thư mục trống</a> · <a href="/docs/glossary">Giải thích từ ngữ cho người mới</a></p>
  </div>
</section>

<section id="tinh-nang">
  <div class="container">
    <div class="section-head"><span class="kicker">Bạn có thể làm gì?</span><h2>Chọn đúng cách chia sẻ</h2><p>Web, game và thư mục dùng các chế độ khác nhau. Mỗi hướng dẫn đều chỉ rõ lệnh chạy ở máy nào và cách kiểm tra kết quả.</p></div>
    <div class="grid grid-3">{feat_html}</div>
  </div>
</section>

<section class="band" id="ddos">
  <div class="container">
    <div class="section-head"><span class="kicker">Bảo vệ</span><h2>Chống DDoS cho mọi cổng tunnel</h2><p>ProxVN lọc các đợt tấn công làm ngập mạng trước khi chúng tới ứng dụng của bạn. Link web và cổng TCP/UDP công khai đều nằm sau cùng một lớp bảo vệ, và máy của bạn không cần mở cổng nào.</p></div>
    <div class="grid grid-3"><div class="card"><div class="ic">{icon("shield")}</div><h3>Lọc tấn công ngập mạng</h3><p>Ngập kết nối mới, quá nhiều kết nối từ một địa chỉ, ngập UDP và gói tin dị dạng bị loại bỏ ngay tại máy chủ, trước khi chiếm băng thông của bạn.</p></div><div class="card"><div class="ic">{icon("lock")}</div><h3>Giấu địa chỉ thật của bạn</h3><p>Người truy cập chỉ thấy máy chủ trung gian. Máy của bạn chủ động kết nối ra ProxVN nên địa chỉ thật không bị công khai.</p></div><div class="card"><div class="ic">{icon("zap")}</div><h3>Chế độ đang bị tấn công</h3><p>Khi có tấn công, quản trị viên chuyển mọi cổng sang giới hạn chặt hơn chỉ với một thao tác, rồi chuyển lại khi đã hết.</p></div></div>
    <p class="shield-live" style="margin-top:20px" hidden><span class="dot" style="display:inline-block;margin-right:8px"></span><span data-shield>Đang kiểm tra trạng thái bảo vệ…</span></p>
    <p class="hint">Bảo vệ ở tầng mạng giúp hạn chế tấn công ngập lụt; không thay thế cho đăng nhập và cập nhật của chính ứng dụng.</p>
  </div>
</section>

<div class="container"><div class="ad-slot" data-ad="home_mid"></div></div>

<section class="band">
  <div class="container">
    <div class="section-head"><span class="kicker">3 bước</span><h2>Bắt đầu bằng ứng dụng đang chạy</h2></div>
    <div class="steps">
      <div class="step"><h3>Cài đặt</h3><p>Lệnh này dành cho Linux/macOS. Xem lệnh Windows ở trên hoặc <a href="/download">chọn hệ điều hành của bạn</a>.</p>{cmd("curl -fsSL https://__SITE_DOMAIN__/install.sh | sh")}</div>
      <div class="step"><h3>Mở kết nối</h3><p>Ứng dụng phải mở được ở <code>http://localhost:3000</code> trước. Đổi 3000 nếu ứng dụng dùng cổng khác.</p>{cmd("proxvn http 3000")}</div>
      <div class="step"><h3>Thử rồi chia sẻ</h3><p>Giữ lệnh vừa chạy, mở link được in ra trên điện thoại dùng mạng khác. Muốn giữ tên dễ nhớ thì đăng nhập và đăng ký tên trong trang tài khoản.</p><a href="/blog/run-client">Xem đầy đủ từ cài đặt đến kiểm tra →</a></div>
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
    <div class="section-head"><span class="kicker">Tài khoản của bạn</span><h2>Quản lý kết nối trên trình duyệt</h2><p>Console là tên trang quản lý tài khoản. Bạn đăng nhập để xem phần việc của mình; trang quản trị toàn hệ thống dành riêng cho người vận hành. <a href="/docs/console">Hướng dẫn từng mục →</a></p></div>
    <div class="grid grid-3">
      <div class="card"><h3>Xem và dừng kết nối của mình</h3><p>Chép lại địa chỉ đã cấp và dừng kết nối khi không cần chia sẻ. Để thấy kết nối thuộc tài khoản, chạy client bằng khóa kết nối của chính bạn.</p></div>
      <div class="card"><h3>Giữ tên dễ nhớ</h3><p>Đăng ký tên còn trống trước khi dùng. Việc giữ tên không giữ máy tính hoặc ứng dụng đang tắt tiếp tục hoạt động.</p></div>
      <div class="card"><h3>Bảo vệ tài khoản</h3><p>Xác thực email theo yêu cầu, đổi mật khẩu và thay khóa kết nối nếu bị lộ. Không gửi khóa hoặc ảnh chụp chứa khóa cho người khác.</p></div>
    </div>
  </div>
</section>

<section class="band">
  <div class="container">
    <div class="section-head"><span class="kicker">Chọn cách dùng</span><h2>Dùng dịch vụ có sẵn hay tự vận hành?</h2><p>Đa số người mới chỉ cần cài client trên máy của mình. Phần mềm ProxVN miễn phí; tự vận hành có thể phát sinh chi phí thuê máy và tên miền.</p></div>
    <div class="table-wrap"><table>
      <tr><th>Bạn cần biết</th><th>Dịch vụ công cộng</th><th>Máy chủ riêng</th></tr>
      <tr><td>Cài ở đâu?</td><td>Chỉ cài client trên máy chứa ứng dụng</td><td>Cài thêm server trên VPS của bạn</td></tr>
      <tr><td>Ai vận hành máy chủ?</td><td>Người vận hành dịch vụ ProxVN</td><td>Bạn tự lo cập nhật, mạng, tên miền và sao lưu</td></tr>
      <tr><td>Chi phí</td><td>Dịch vụ hiện miễn phí, áp dụng chính sách sử dụng chung</td><td>Phần mềm miễn phí; hạ tầng theo giá nhà cung cấp</td></tr>
      <tr><td>Nên bắt đầu ở đâu?</td><td><a href="/blog/run-client">Bài thực hành client</a></td><td><a href="/blog/self-host-server">Bài thực hành server Ubuntu</a></td></tr>
    </table></div>
  </div>
</section>

<section id="limits">
  <div class="container">
    <div class="section-head"><span class="kicker">Chính sách sử dụng</span><h2>Giới hạn tài khoản và những điều cần giữ chạy</h2><p>Các mức dưới được lấy từ chính sách dịch vụ hiện tại; chủ máy chủ riêng có thể đặt mức khác. Đây không phải cam kết tốc độ hay thời gian hoạt động.</p></div>
    <ul><li>Kết nối chạy đồng thời mỗi tài khoản: <b data-policy="tunnels_per_account">Xem trong tài khoản</b>.</li><li>Tên dễ nhớ mỗi tài khoản: <b data-policy="reserved_names_per_account">Xem trong tài khoản</b>.</li><li>Thời gian không dùng trước khi tên có thể được thu hồi: <b data-policy="reserved_name_idle_days">Xem trong tài khoản</b>.</li></ul>
    <p>Máy của bạn, ứng dụng và ProxVN phải tiếp tục hoạt động. Link công khai không thay thế đăng nhập ứng dụng, cũng không phải nơi lưu trữ dự án. Chỉ chia sẻ dữ liệu bạn được phép công khai.</p>
    <p><a href="/docs/account">Tài khoản và xác thực email</a> · <a href="/docs/troubleshooting">Làm gì khi kết nối không hoạt động?</a> · <a href="/docs/glossary">Giải thích từ ngữ</a></p>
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
    page("index.html", "ProxVN – Chia sẻ web, game và thư mục từ máy tính của bạn",
         "Cài ProxVN bằng lệnh để chia sẻ ứng dụng web, game hoặc thư mục trên máy bạn. Hướng dẫn dễ hiểu, dịch vụ công cộng miễn phí và lựa chọn tự vận hành máy chủ.",
         body, active="/", jsonld=[app_ld, faq_ld, org_ld, site_ld])


def build_download_vi():
    bc, bc_ld = breadcrumb([("Cài đặt", None)])
    body = f"""<div class="container prose" style="padding:40px 16px 64px;max-width:900px">
{bc}
<h1>Cài ProxVN bằng lệnh</h1>
<p class="lead">Chọn hệ điều hành của <b>máy chạy ứng dụng</b> rồi sao chép lệnh cài. Trình cài tự chọn bản phù hợp, kiểm tra SHA-256 (mã đối chiếu file tải về), đặt chương trình vào thư mục chạy lệnh và báo kết quả. Bạn không phải tự chọn từng file rời.</p>
<p>Chỉ cần client để dùng dịch vụ có sẵn. Người mở link web không phải cài ProxVN. Nếu bạn thực sự muốn tự vận hành một máy chủ riêng, dùng <a href="#server-install">phần cài server</a> phía dưới.</p>
<nav aria-label="Trong trang này"><p><a href="#client-install">Cài client</a> · <a href="#verify">Kiểm tra cài đặt</a> · <a href="#first-link">Mở link đầu tiên</a> · <a href="#account">Tài khoản</a> · <a href="#server-install">Máy chủ riêng</a></p></nav>
<h2 id="client-install">1. Chạy lệnh phù hợp với máy bạn</h2>
<p>Linux/macOS cần <code>curl</code>, kho chứng chỉ CA và <code>sha256sum</code> hoặc <code>shasum</code>. Ubuntu/Debian thiếu công cụ có thể chạy <code>sudo apt-get update &amp;&amp; sudo apt-get install -y curl ca-certificates coreutils</code>. macOS thường đã có sẵn <code>curl</code> và <code>shasum</code>. Windows cần PowerShell; Android cần Termux ARM64, không cài bằng APK.</p>
<div class="install" data-tabs data-os style="margin-bottom:28px">
  <div class="tabs" role="tablist"><button class="tab" data-tab="linux">Linux</button><button class="tab" data-tab="mac">macOS</button><button class="tab" data-tab="win">Windows</button><button class="tab" data-tab="android">Termux</button></div>
  <div data-panel="linux">{cmd('curl -fsSL https://__SITE_DOMAIN__/install.sh | sh')}
  <p><b>Hoặc dùng trình quản lý gói.</b> Kho ProxVN có chữ ký cài <code>/usr/bin/proxvn</code> cho mọi tài khoản và tự nâng cấp qua <code>proxvn-package-update.timer</code>. Debian, Ubuntu, Mint, Pop!_OS:</p>{pre('curl -fsSL https://proxvn.io.vn/bin/apt/proxvn-archive-keyring.gpg | sudo tee /usr/share/keyrings/proxvn-archive-keyring.gpg >/dev/null\necho "deb [signed-by=/usr/share/keyrings/proxvn-archive-keyring.gpg] https://proxvn.io.vn/bin/apt stable main" | sudo tee /etc/apt/sources.list.d/proxvn.list >/dev/null\nsudo apt update && sudo apt install proxvn')}
  <p>Fedora, RHEL, Rocky Linux, AlmaLinux:</p>{pre('sudo curl -fsSLo /etc/yum.repos.d/proxvn.repo https://proxvn.io.vn/bin/rpm/proxvn.repo\nsudo dnf install proxvn')}
  <p>openSUSE, file <code>.deb</code>/<code>.rpm</code> và cách bật/tắt tự cập nhật: <a href="/docs/client#linux-packages">gói Linux</a>.</p></div>
  <div data-panel="mac" hidden>{cmd('curl -fsSL https://__SITE_DOMAIN__/install.sh | sh')}</div>
  <div data-panel="win" hidden>{cmd("irm https://__SITE_DOMAIN__/install.ps1 | iex", "PS>")}</div>
  <div data-panel="android" hidden>{pre('pkg update\npkg install curl coreutils\ncurl -fsSL https://__SITE_DOMAIN__/install.sh | sh')}</div>
</div>
<p>Nếu muốn đọc trước nội dung script cài đặt, mở trực tiếp <a href="/install.sh">/install.sh</a> hoặc xem <a href="/docs/client#install">sổ tay cài client</a>. Windows chỉ dùng tùy chọn bỏ chặn cho tiến trình cài này, không đổi chính sách toàn máy. Không chạy script từ nguồn bạn không tin cậy. Checksum giúp phát hiện file tải lỗi; vì manifest và file đến từ cùng website, đây không phải chữ ký độc lập.</p>
<h2 id="verify">2. Kiểm tra đã cài đúng</h2>
<p>Windows: đóng rồi mở PowerShell mới để nhận đường dẫn lệnh vừa thêm. Linux/macOS: đọc đường dẫn trình cài báo; có thể là <code>/usr/local/bin</code> hoặc <code>~/.local/bin</code>. Termux dùng <code>$PREFIX/bin</code>.</p>
{cmd('proxvn version')}
{cmd('proxvn --help')}
<p>Nếu Linux/macOS báo không tìm thấy lệnh, chạy <code>export PATH="$HOME/.local/bin:$PATH"</code> rồi thử lại. Windows có thể kiểm tra trực tiếp bằng <code>&amp; "$env:LOCALAPPDATA\\ProxVN\\proxvn.exe" version</code>. Xem <a href="/docs/client#install">cách xử lý từng hệ điều hành</a> nếu vẫn lỗi.</p>
<h2 id="first-link">3. Chạy ứng dụng trước, rồi mở kết nối</h2>
<p>Ví dụ ứng dụng web của bạn đã mở được tại <code>http://localhost:3000</code>. Localhost nghĩa là chính máy bạn; 3000 là cổng của ứng dụng. Giữ ứng dụng chạy, mở cửa sổ lệnh khác và gõ:</p>
{cmd('proxvn http 3000')}
<p>Mở link HTTPS do chương trình in ra trên một thiết bị khác để thử. Đổi 3000 nếu ứng dụng dùng cổng khác. Máy, mạng, ứng dụng và ProxVN đều phải tiếp tục hoạt động. Nhấn <kbd>Ctrl+C</kbd> tại cửa sổ client để dừng chia sẻ.</p>
<p>Trình cài tải chương trình; nó không tự biết ứng dụng của bạn dùng cổng nào, không tự đăng nhập và không tự biến laptop thành máy chủ chạy cả ngày. Client mới dùng máy chủ công cộng tích hợp; tải trình cài từ website của server riêng không tự đổi địa chỉ server. <a href="/blog/run-client">Bài thực hành đầy đủ có trang mẫu để thử</a>.</p>
<h2 id="account">4. Gắn kết nối vào tài khoản khi cần</h2>
<p>Đăng ký hoặc đăng nhập <a href="/console/">trang quản lý</a>, xác thực email theo thông báo, rồi lấy khóa kết nối của chính bạn. API key là khóa để client nhận diện tài khoản, không phải mật khẩu đăng nhập.</p>
{cmd('proxvn login YOUR_ACCOUNT_API_KEY')}
<p>Thay <code>YOUR_ACCOUNT_API_KEY</code> bằng khóa của bạn và giữ kín. Lệnh chỉ lưu khóa trên máy; lần mở kết nối tiếp theo mới kiểm tra với server. Nếu đã dùng file cấu hình riêng, xem <a href="/docs/client#config">thứ tự chọn cấu hình</a>. Chạy lại lệnh HTTP sau khi đăng nhập để kết nối thuộc tài khoản.</p>
<div class="ad-slot" data-ad="docs_bottom"></div>
<div class="sponsor" style="margin-top:20px"></div>
<div class="callout" data-donate-box hidden style="margin-top:20px"><strong>ProxVN miễn phí cho cộng đồng.</strong> Nếu công cụ giúp ích cho bạn, có thể <a href="#" data-donate rel="noopener noreferrer" target="_blank">ủng hộ chi phí duy trì server →</a></div>
<h2 id="server-install">Máy chủ riêng: chỉ cài trên VPS của bạn</h2>
<p>VPS là máy thuê chạy trên Internet. Đây là lựa chọn nâng cao, cần tên miền, DNS, mở cổng mạng và kế hoạch sao lưu; tiền thuê máy/tên miền do bạn trả. Chuẩn bị theo <a href="/blog/self-host-server">bài thực hành Ubuntu</a> trước khi chạy, bao gồm cài curl và kho chứng chỉ CA (nếu muốn đọc trước script, mở <code>install-server.sh</code> trước khi chạy bước <code>sudo bash</code>). Thay các tên miền ví dụ bằng của bạn:</p>
{pre('curl -fsSLo install-server.sh https://proxvn.io.vn/install-server.sh\nsudo bash install-server.sh --domain example.com --public-host tunnel.example.com --source https://proxvn.io.vn')}
<p>Trình cài server kiểm tra file tải, tạo dịch vụ và đường dẫn vận hành. Bạn vẫn cần cấu hình đúng DNS/TLS và kiểm chứng danh tính máy chủ trước khi kết nối client. <a href="/docs/self-host">Tài liệu server đầy đủ</a> · <a href="/docs/glossary">Giải thích từ ngữ</a>.</p>
</div>"""
    page("download.html", "Cài ProxVN bằng lệnh – Windows, macOS, Linux, Termux", "Cài đúng bản ProxVN bằng lệnh cho từng hệ điều hành, kiểm tra cài đặt và mở kết nối đầu tiên. Có hướng dẫn riêng cho máy chủ Ubuntu.", body, active="/download", jsonld=[bc_ld])


def build_blog_vi():
    guides = guide_posts()
    posts = [
        ("proxvn-vs-ngrok", "ProxVN vs ngrok: nên chọn tunnel miễn phí nào?", "So sánh chi tiết ProxVN và ngrok bản miễn phí: trang cảnh báo, TCP/UDP, tên miền cố định, giới hạn và khả năng tự host.", "2026-11-30"),
        ("public-localhost-ra-internet", "5 cách public localhost ra Internet (và nên chọn cách nào)", "Port forwarding, VPS reverse proxy, Cloudflare Tunnel, ngrok và ProxVN: ưu nhược điểm từng cách để đưa ứng dụng local ra Internet.", "2026-11-30"),
    ]
    all_posts = [(g["slug"], g["title"], g["desc"], "2026-12-01") for g in guides] + posts
    cards = "".join(f'<a class="card" href="/blog/{s}"><span class="pill">{d}</span><h3 style="margin-top:10px">{html.escape(t)}</h3><p>{html.escape(ds)}</p></a>' for s, t, ds, d in all_posts)
    bc, bc_ld = breadcrumb([("Blog", None)])
    page("blog/index.html", "Blog ProxVN – Kinh nghiệm tunnel, webhook, self-host", "Bài viết về tunnel, test webhook, mở server game, self-host và mẹo phát triển web từ đội ngũ ProxVN.",
         f'<div class="container" style="padding:40px 16px 64px">{bc}<h1>Blog</h1><p class="lead">Hướng dẫn thực hành từ đầu đến cuối: cài client, public localhost và tự dựng server trên VPS. Có lệnh để sao chép, bước kiểm tra kết quả và bản dịch English tương ứng qua nút EN.</p><div class="grid grid-2">{cards}</div><div class="ad-slot" data-ad="docs_bottom"></div><div class="sponsor" style="margin-top:20px"></div><div class="callout" data-donate-box hidden style="margin-top:20px"><strong>ProxVN miễn phí cho cộng đồng.</strong> Nếu công cụ giúp ích cho bạn, có thể <a href="#" data-donate rel="noopener noreferrer" target="_blank">ủng hộ chi phí duy trì server →</a></div></div>',
         active="/blog/", jsonld=[bc_ld])

    def post(slug, title, desc, date, content):
        bc, bc_ld = breadcrumb([("Blog", "/blog/"), (title, None)])
        ld = {"@context": "https://schema.org", "@type": "BlogPosting", "headline": title, "description": desc, "datePublished": date,
              "dateModified": date, "inLanguage": "vi", "author": {"@type": "Organization", "name": "ProxVN"},
              "image": SITE + "/assets/img/og.png", "mainEntityOfPage": SITE + pfx() + "/blog/" + slug}
        page(f"blog/{slug}.html", title, desc,
             f'<div class="container" style="padding:40px 16px 64px"><article class="prose" style="margin:0 auto">{bc}<h1>{html.escape(title)}</h1><p class="meta">Đăng ngày {date} · ProxVN</p>{content}<div class="ad-slot" data-ad="docs_bottom"></div><div class="sponsor" style="margin-top:20px"></div><div class="callout" data-donate-box hidden style="margin-top:20px"><strong>ProxVN miễn phí cho cộng đồng.</strong> Nếu công cụ giúp ích cho bạn, có thể <a href="#" data-donate rel="noopener noreferrer" target="_blank">ủng hộ chi phí duy trì server →</a></div></article></div>',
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


    for guide in guides:
        post(guide["slug"], guide["title"], guide["desc"], "2026-12-01", guide["content"])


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
<p>ProxVN nghiêm cấm lừa đảo (phishing), phát tán mã độc, nội dung vi phạm pháp luật Việt Nam và tấn công hệ thống khác. Nếu phát hiện một link <code>*.__HTTP_DOMAIN__</code> vi phạm, vui lòng gửi link kèm mô tả tới <a data-abuse-email href="mailto:abuse@__SITE_DOMAIN__">abuse@__SITE_DOMAIN__</a>. Người vận hành xem xét báo cáo và có thể tắt kết nối hoặc hạn chế truy cập. Thời gian xử lý tùy trường hợp; gửi báo cáo không tự động chặn link.</p>
<h2>Liên hệ</h2>
<p>Email: <a data-contact-email href="mailto:contact@__SITE_DOMAIN__">contact@__SITE_DOMAIN__</a> · Mã nguồn: <a href="https://github.com/hoangtuvungcao/proxvn_tunnel_full" rel="noopener">GitHub</a></p>
<h2>Được giới thiệu trên</h2>
<p><a href="https://launchbuff.com/products/proxvn-l78kx9" target="_blank" rel="noopener noreferrer" title="Featured on LaunchBuff"><img src="https://launchbuff.com/badge-featured-dark.svg" alt="Featured on LaunchBuff" width="256" height="80" loading="lazy" decoding="async"></a></p>"""), jsonld=[bc_ld])

    bc, bc_ld = breadcrumb([("Chính sách bảo mật", None)])
    page("privacy.html", "Chính sách bảo mật – ProxVN", "Chính sách bảo mật của ProxVN Tunnel: dữ liệu được thu thập, cookie, quảng cáo và quyền của người dùng.", wrap(bc, """
<h1>Chính sách bảo mật</h1>
<p class="meta">Cập nhật: 01/12/2026</p>
<h2>1. Dữ liệu chúng tôi thu thập</h2>
<ul><li><b>Khi dùng tunnel:</b> địa chỉ IP kết nối, thời điểm kết nối, giao thức, tên miền con/port được cấp và tổng lưu lượng. Dữ liệu này được dùng để vận hành, chống lạm dụng và thống kê, và không bao gồm <b>nội dung</b> traffic.</li>
<li><b>Khi tạo hoặc dùng tài khoản:</b> tên đăng nhập, email, mật khẩu băm bcrypt, API key, vai trò, trạng thái xác thực email, ngôn ngữ/lựa chọn nhận tin, lịch sử IP đăng nhập và thông tin hồ sơ tùy chọn do bạn tự cung cấp (tên hiển thị, ảnh đại diện). Ảnh đại diện được lưu cùng tài khoản, chỉ phục vụ qua API tài khoản đã xác thực và được server giải mã rồi mã hóa lại. Tài khoản thông thường không yêu cầu ngày sinh, số điện thoại, địa chỉ nhà hay giấy tờ tùy thân. Liên kết xác thực/khôi phục dùng token một lần, chỉ lưu bản băm. Khi đổi email, địa chỉ hiện tại vẫn giữ nguyên cho đến khi địa chỉ mới được xác minh; email mới chờ xác minh được lưu cho tới khi xác nhận hoặc hủy.</li>
<li><b>Khi truy cập website:</b> hạ tầng máy chủ/mạng có thể ghi nhật ký truy cập theo cấu hình vận hành. Phông chữ được hiển thị bằng bộ phông có sẵn trên thiết bị; website không tải Google Fonts.</li></ul>
<h2>2. Cookie và quảng cáo</h2>
<p>Khi quản trị viên bật và cấu hình, trang công khai tải Google AdSense và/hoặc Google Analytics. Các dịch vụ này có thể dùng cookie và xử lý dữ liệu truy cập theo chính sách riêng. Có thể quản lý quảng cáo cá nhân hóa tại <a href="https://adssettings.google.com" rel="noopener">Cài đặt quảng cáo của Google</a> hoặc <a href="https://www.aboutads.info" rel="noopener">aboutads.info</a>. Đơn vị vận hành cần cấu hình việc quản lý đồng ý phù hợp; báo cáo sẵn sàng của ứng dụng không xác nhận yêu cầu đó.</p>
<p>Website và Console dùng bộ nhớ cục bộ của trình duyệt để lưu tùy chọn; Console còn lưu phiên đăng nhập tại đây. Console không có quảng cáo hay script theo dõi bên thứ ba.</p>
<p>Khi cấu hình SMTP, nhà cung cấp mail xử lý địa chỉ nhận và nội dung thư xác thực, khôi phục, cảnh báo bảo mật được bật. Thư cảnh báo có thể chứa IP đăng nhập và user agent trình duyệt. Thư thông báo chỉ gửi tới email đã xác thực và đồng ý nhận tin; dùng liên kết hủy đăng ký trong thư để ngừng thông báo.</p>
<h2>3. Lưu trữ và chia sẻ</h2>
<p>Ứng dụng không áp dụng chung thời hạn nhật ký 30 ngày: nhật ký hạ tầng theo cấu hình vận hành. IP đăng nhập không dùng quá 180 ngày được dọn khi tài khoản đó đăng nhập lần tiếp theo. Dữ liệu tài khoản còn lưu tới khi bị xóa; bản sao lưu cơ sở dữ liệu tự động mặc định giữ bảy ngày khi bật. Nhà cung cấp hạ tầng, mạng và dịch vụ mail/thống kê/quảng cáo được cấu hình xử lý dữ liệu cần thiết cho dịch vụ tương ứng. Chúng tôi không bán dữ liệu cá nhân; dữ liệu cũng có thể được cung cấp khi pháp luật yêu cầu.</p>
<h2>4. Lựa chọn và quyền của bạn</h2>
<p>Trong Console, hiện bạn chỉ có thể xem email và trạng thái xác thực, yêu cầu gửi lại email xác thực, làm mới trạng thái xác thực và đổi mật khẩu. Các thao tác hồ sơ khác cần Bearer token đã xác thực qua API hồ sơ: <code>PUT /api/profile/display-name</code> để đặt tên hiển thị; <code>POST/GET/DELETE /api/profile/avatar</code> để tải lên, xem hoặc xóa ảnh đại diện; <code>PUT /api/profile/prefs</code> để đổi ngôn ngữ và lựa chọn nhận thông báo; <code>PUT /api/profile/email</code> để yêu cầu đổi email (chỉ có hiệu lực sau khi xác nhận ở địa chỉ mới), còn <code>DELETE /api/profile/email</code> chỉ hủy yêu cầu đang chờ; và <code>GET /api/profile/export</code> để tải bản xuất dữ liệu tài khoản. Hiện không có route hay thao tác tự xóa tài khoản dành cho người dùng trong Console hoặc API hồ sơ. Liên hệ <a data-contact-email href="mailto:contact@__SITE_DOMAIN__">đơn vị vận hành dịch vụ</a> để yêu cầu xóa tài khoản hoặc hỏi về quyền truy cập, chỉnh sửa và các quyền khác theo luật áp dụng cho bạn. Nhật ký hạ tầng và bản sao lưu tuân theo thời hạn lưu được cấu hình.</p>
<p>Thông báo này mô tả cách ứng dụng hoạt động hiện tại; đây không phải kết luận pháp lý hay cam kết tuân thủ. Nghĩa vụ riêng tư còn tùy vào đơn vị vận hành, vị trí người dùng, cách xử lý dữ liệu và dịch vụ bên thứ ba. Đơn vị vận hành dịch vụ công cộng hoặc server tự host cần công bố thông tin pháp lý/liên hệ chính xác, mục đích và căn cứ xử lý, bên xử lý/chuyển dữ liệu, thời hạn lưu trữ và cách tiếp nhận yêu cầu quyền của người dùng khi pháp luật yêu cầu.</p>"""), jsonld=[bc_ld])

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
    write_if_changed(ROOT / "site.webmanifest", json.dumps({
        "name": "ProxVN Tunnel", "short_name": "ProxVN", "start_url": "/", "display": "standalone",
        "id": "/", "scope": "/", "description": "HTTPS, TCP, UDP tunnels and file sharing with ProxVN.",
        "background_color": "#f7f7f7", "theme_color": "#f7f7f7", "lang": "en",
        "icons": [{"src": "/assets/img/icon-192.png", "sizes": "192x192", "type": "image/png"},
                  {"src": "/assets/img/icon-512.png", "sizes": "512x512", "type": "image/png"},
                  {"src": "/favicon.svg", "sizes": "any", "type": "image/svg+xml"}]}, ensure_ascii=False, indent=2), encoding="utf-8")


from site_en import build_en  # noqa: E402  (English content lives in site_en.py)
from guide_client import build as build_client_guide, blog as client_blog  # noqa: E402
from guide_server import build as build_server_guide, blog as server_blog  # noqa: E402
from guide_glossary import build as build_glossary  # noqa: E402
from guide_ssh import build as build_ssh_guide  # noqa: E402


def guide_posts():
    """Return matching English/Vietnamese hands-on articles for the blog."""
    module = sys.modules[__name__]
    return [client_blog(module), server_blog(module)]


def build_all():
    """Build both languages; callers may set ROOT for an isolated preview."""
    global LANG
    LANG = "en"
    build_en(sys.modules[__name__])
    build_glossary(sys.modules[__name__])
    build_ssh_guide(sys.modules[__name__])
    LANG = "vi"
    build_home_vi()
    build_docs_vi()
    build_glossary(sys.modules[__name__])
    build_ssh_guide(sys.modules[__name__])
    build_download_vi()
    build_blog_vi()
    build_legal_vi()
    build_manifest()
    save_content_dates()


if __name__ == "__main__":
    os.chdir(ROOT)
    sys.modules["build_site"] = sys.modules[__name__]
    build_all()
    print("site built: EN at /, VI at /vi/")
