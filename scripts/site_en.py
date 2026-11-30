"""English (default) content for the ProxVN website. See build-site.py."""
import html


def build_en(m):
    cmd, pre, icon, page, docs_page, breadcrumb, SITE, V = m.cmd, m.pre, m.icon, m.page, m.docs_page, m.breadcrumb, m.SITE, m.V

    # ------------------------------------------------------------------ home
    faq = [
        ("Is ProxVN really free?", "Yes. The public server is free for personal, educational and development use, with no session time limit and no interstitial warning page in front of your tunnels. Running costs are covered by ads on this website and sponsors — never inside your tunnel."),
        ("How is ProxVN different from ngrok?", "TCP, UDP and folder sharing are included in the free tier, there is no browser warning page, logged-in users can reserve subdomains for free, and the whole stack is open source so you can self-host it."),
        ("Is it secure?", "The connection between your machine and the server is encrypted with TLS and the server certificate is pinned automatically, so nobody can impersonate it; UDP traffic is encrypted with AES-GCM. ProxVN does not store the content of your traffic."),
        ("Does it support WebSockets and large uploads?", "Yes. HTTP tunnels are fully streamed, so WebSockets, Server-Sent Events, long polling and multi-gigabyte uploads/downloads work without being limited by server memory."),
        ("Which platforms are supported?", "Windows, macOS (Intel and Apple Silicon), Linux (x86-64 and ARM64) and Android (Termux). Each build is a single self-contained binary."),
        ("Can I run my own server?", "Yes. One command installs the server on an Ubuntu/Debian VPS, including the admin console, user accounts, IP blocking and real-time statistics."),
    ]
    faq_ld = {"@context": "https://schema.org", "@type": "FAQPage", "mainEntity": [
        {"@type": "Question", "name": q, "acceptedAnswer": {"@type": "Answer", "text": a}} for q, a in faq]}
    app_ld = {"@context": "https://schema.org", "@type": "SoftwareApplication", "name": "ProxVN",
              "applicationCategory": "DeveloperApplication", "operatingSystem": "Windows, macOS, Linux, Android",
              "offers": {"@type": "Offer", "price": "0", "priceCurrency": "USD"},
              "description": "Free and stable ngrok alternative: expose localhost to the Internet over HTTPS, TCP and UDP.",
              "url": SITE + "/", "downloadUrl": SITE + "/download", "softwareVersion": V}
    org_ld = {"@context": "https://schema.org", "@type": "Organization", "name": "ProxVN", "url": SITE + "/",
              "logo": SITE + "/assets/img/icon-512.png", "sameAs": ["https://github.com/hoangtuvungcao/proxvn_tunnel_full"]}
    site_ld = {"@context": "https://schema.org", "@type": "WebSite", "name": "ProxVN", "url": SITE + "/", "inLanguage": "en"}

    features = [
        ("globe", "Instant HTTPS", "Every tunnel gets <code>https://name.__HTTP_DOMAIN__</code> with a valid certificate. WebSockets, SSE and keep-alive included."),
        ("terminal", "TCP for anything", "SSH, Remote Desktop, MySQL, PostgreSQL, Redis… Public ports are assigned randomly and never collide with busy ports."),
        ("game", "UDP for games", "Minecraft Bedrock, Palworld, Counter-Strike. UDP is AES-GCM encrypted and relayed natively — no TCP-over-UDP lag."),
        ("folder", "Folder sharing", "Send one link to let others browse, download or upload files. Mount it as a network drive via WebDAV."),
        ("bot", "MCP for AI agents", "<code>proxvn mcp</code> lets Claude Code, Cursor and other agents open tunnels to test webhooks and demos."),
        ("shield", "Secure by default", "TLS 1.2+ with automatic certificate pinning, rate limiting and abuse blocking. Nothing is ever injected into your traffic."),
    ]
    feat_html = "".join(f'<div class="card"><div class="ic">{icon(i)}</div><h3>{t}</h3><p>{d}</p></div>' for i, t, d in features)
    use_cases = [
        ("/docs/webhook", "webhook", "Test webhooks", "Stripe, PayPal, GitHub, Telegram bots — straight to your dev machine."),
        ("/docs/game-server", "game", "Host a game server", "Play with friends without touching your router."),
        ("/docs/file-sharing", "folder", "Send large files", "Share a folder behind a password-protected link."),
        ("/docs/mcp", "bot", "Let AI test for you", "Agents open a public URL for the app they are building."),
    ]
    uc_html = "".join(f'<a class="card" href="{h}"><div class="ic">{icon(i)}</div><h3>{t}</h3><p>{d}</p></a>' for h, i, t, d in use_cases)
    faq_html = "".join(f"<details><summary>{html.escape(q)}</summary><p>{html.escape(a)}</p></details>" for q, a in faq)

    body = f"""
<section class="hero">
  <div class="container hero-grid">
    <div>
      <span class="eyebrow"><span class="dot"></span><span data-status>Checking server status…</span></span>
      <h1>Expose localhost to the Internet <span class="hl">in one command</span></h1>
      <p class="lead">ProxVN is a <b>free, stable</b> ngrok alternative. HTTPS, TCP, UDP and folder sharing in a single binary — no sign-up, no warning pages, no session limits.</p>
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
        <p class="install-note">Then run <code>proxvn http 3000</code> — or just <code>proxvn</code> for a guided setup.</p>
      </div>
      <div class="hero-cta">
        <a class="btn btn-primary" href="/docs/">Get started {icon("arrow")}</a>
        <a class="btn btn-ghost" href="/download">{icon("download")} Download</a>
      </div>
      <div class="trust">
        <span>{icon("check")} Free, no time limits</span>
        <span>{icon("check")} Windows · macOS · Linux · Android</span>
        <span>{icon("check")} Open source &amp; self-hostable</span>
      </div>
    </div>
    <div class="term" data-term>
      <div class="term-bar"><i></i><i></i><i></i><span class="tt">terminal</span>
        <div class="term-tabs" role="tablist"><button data-scene="http" aria-selected="true">Web</button><button data-scene="ssh">SSH</button><button data-scene="game">Game</button><button data-scene="share">Files</button></div>
      </div>
      <pre aria-live="polite"></pre>
    </div>
  </div>
</section>

<section class="band" aria-label="Live statistics">
  <div class="container"><div class="stats">
    <div class="stat"><b data-stat="tunnels">–</b><span>Tunnels online</span></div>
    <div class="stat"><b data-stat="by_protocol.http">–</b><span>HTTP tunnels</span></div>
    <div class="stat"><b data-stat="by_protocol.tcp">–</b><span>TCP tunnels</span></div>
    <div class="stat"><b data-stat="uptime_seconds">–</b><span>Uptime</span></div>
  </div></div>
</section>

<section id="features">
  <div class="container">
    <div class="section-head"><span class="kicker">Features</span><h2>Everything you need to share a local service</h2><p>One tool instead of ngrok, frp and port forwarding. Simple enough for beginners, solid enough for engineering teams.</p></div>
    <div class="grid grid-3">{feat_html}</div>
  </div>
</section>

<div class="container"><div class="ad-slot" data-ad="home_mid"></div></div>

<section class="band">
  <div class="container">
    <div class="section-head"><span class="kicker">3 steps</span><h2>From your laptop to the Internet in a minute</h2></div>
    <div class="steps">
      <div class="step"><h3>Install</h3><p>One command on Linux, macOS or Windows — or download the binary.</p>{cmd("curl -fsSL https://__SITE_DOMAIN__/install.sh | sh")}</div>
      <div class="step"><h3>Start a tunnel</h3><p>Point it at the port your app is running on.</p>{cmd("proxvn http 3000")}</div>
      <div class="step"><h3>Share the link</h3><p>Send the HTTPS link to anyone. Log in to keep a fixed name.</p>{cmd("proxvn http 3000 --subdomain myapp")}</div>
    </div>
  </div>
</section>

<section>
  <div class="container">
    <div class="section-head"><span class="kicker">Use cases</span><h2>What people use ProxVN for</h2></div>
    <div class="grid grid-4">{uc_html}</div>
  </div>
</section>

<section>
  <div class="container">
    <div class="section-head"><span class="kicker">Console</span><h2>Everything visible, in real time</h2><p>A web console for your own tunnels and — for operators — the whole server: live metrics, users, IP blocking, ads and SEO. <a href="/docs/console">Tour the Console →</a></p></div>
    <div class="showcase">
      <figure class="shot"><img src="/assets/img/screens/console-system.webp?v={V}" alt="Live system overview" loading="lazy" width="1440" height="900"><figcaption>Live system overview</figcaption></figure>
      <div class="stack-shots">
        <figure class="shot"><img src="/assets/img/screens/console-tunnels.webp?v={V}" alt="Every tunnel, searchable, one-click disconnect" loading="lazy" width="1440" height="900"><figcaption>Every tunnel, searchable, one-click disconnect</figcaption></figure>
        <figure class="shot"><img src="/assets/img/screens/console-mobile.webp?v={V}" alt="Works on your phone" loading="lazy" width="390" height="844" style="max-width:220px;margin:0 auto"><figcaption>Works on your phone</figcaption></figure>
      </div>
    </div>
  </div>
</section>

<section class="band">
  <div class="container">
    <div class="section-head"><span class="kicker">Compare</span><h2>ProxVN vs ngrok (free plan)</h2><p>Full breakdown in <a href="/blog/proxvn-vs-ngrok">ProxVN vs ngrok</a>.</p></div>
    <div class="table-wrap"><table>
      <tr><th></th><th>ProxVN</th><th>ngrok Free</th></tr>
      <tr><td>Browser warning page</td><td class="yes">None</td><td class="no">Yes</td></tr>
      <tr><td>Reserved subdomains</td><td class="yes">Yes (free account)</td><td class="no">One random static domain</td></tr>
      <tr><td>TCP / UDP tunnels</td><td class="yes">Yes / Yes</td><td class="no">Card required / No</td></tr>
      <tr><td>Folder sharing (WebDAV)</td><td class="yes">Yes</td><td class="no">No</td></tr>
      <tr><td>MCP server for AI agents</td><td class="yes">Built in</td><td class="no">No</td></tr>
      <tr><td>Self-host the whole stack</td><td class="yes">Yes, open source</td><td class="no">No</td></tr>
    </table></div>
  </div>
</section>

<section id="faq">
  <div class="container">
    <div class="section-head"><span class="kicker">FAQ</span><h2>Frequently asked questions</h2></div>
    <div class="faq">{faq_html}</div>
    <div class="sponsor" style="margin-top:28px;max-width:52rem"></div>
  </div>
</section>
"""
    page("index.html", "ProxVN – Free ngrok alternative: HTTPS, TCP & UDP tunnels",
         "Expose localhost to the Internet in one command. ProxVN is a free, stable ngrok alternative with HTTPS, TCP, UDP, WebSockets and folder sharing. No sign-up required.",
         body, active="/", jsonld=[app_ld, faq_ld, org_ld, site_ld])

    # ------------------------------------------------------------------ docs
    docs_page("index", "Quick start", "Install ProxVN and expose localhost to the Internet in a minute: HTTP, TCP, UDP and folder sharing, no sign-up.", f"""
<h1>Quick start</h1>
<p class="lead">ProxVN exposes a service running on your machine (web app, API, SSH, game server…) to the Internet through an encrypted tunnel. No router configuration, no static IP, no account needed.</p>
<h2 id="install">1. Install</h2>
<p><b>Linux / macOS</b>:</p>
{cmd("curl -fsSL https://__SITE_DOMAIN__/install.sh | sh")}
<p><b>Windows</b> (PowerShell):</p>
{cmd("irm https://__SITE_DOMAIN__/install.ps1 | iex", "PS>")}
<p>Or grab a binary from the <a href="/download">download page</a>. ProxVN is a <b>single file</b> with no dependencies.</p>
<h2 id="run">2. Start your first tunnel</h2>
<p>If your web app runs on <code>localhost:3000</code>:</p>
{cmd("proxvn http 3000")}
<p>You get an HTTPS link like <code>https://abc123.__HTTP_DOMAIN__</code> that works from anywhere.</p>
<div class="callout ok"><p><b>Don't remember the commands?</b> Run <code>proxvn</code> with no arguments (or double-click it on Windows) and answer a few questions.</p></div>
<h2 id="modes">3. Modes</h2>
<div class="table-wrap"><table>
<tr><th>You want to</th><th>Command</th><th>Result</th></tr>
<tr><td>Share a website / API / webhook</td><td><code>proxvn http 3000</code></td><td><code>https://xxx.__HTTP_DOMAIN__</code></td></tr>
<tr><td>Use a memorable name</td><td><code>proxvn http 3000 --subdomain myshop</code></td><td><code>https://myshop.__HTTP_DOMAIN__</code></td></tr>
<tr><td>SSH, Remote Desktop, databases</td><td><code>proxvn tcp 22</code></td><td><code>__TUNNEL_HOST__:PORT</code></td></tr>
<tr><td>Game servers</td><td><code>proxvn udp 19132</code></td><td><code>__TUNNEL_HOST__:PORT</code> (UDP)</td></tr>
<tr><td>Share a folder</td><td><code>proxvn share ./docs</code></td><td>Password-protected web + WebDAV link</td></tr>
</table></div>
<h2 id="next">4. Next steps</h2>
<ul>
<li><a href="/docs/account">Create a free account</a> to reserve subdomains and run more tunnels.</li>
<li><a href="/docs/webhook">Receive webhooks</a> from Stripe, PayPal, GitHub or Telegram locally.</li>
<li><a href="/docs/mcp">Use ProxVN from Claude Code or Cursor</a> via MCP.</li>
<li><a href="/docs/self-host">Run your own server</a> with a single command.</li>
</ul>""")

    docs_page("cli", "CLI reference", "Every ProxVN client command, flag and config option: http, tcp, udp, share, login, lang, mcp, background services.", f"""
<h1>CLI reference</h1>
<p class="lead">Everything has sensible defaults — most of the time all you need is <code>proxvn http &lt;port&gt;</code>.</p>
<h2 id="commands">Commands</h2>
<div class="table-wrap"><table>
<tr><th>Command</th><th>Description</th></tr>
<tr><td><code>proxvn</code></td><td>Interactive setup for first-time users</td></tr>
<tr><td><code>proxvn http &lt;port&gt;</code></td><td>HTTP/HTTPS tunnel — WebSockets, SSE and large uploads supported</td></tr>
<tr><td><code>proxvn tcp &lt;port&gt;</code></td><td>Raw TCP tunnel (SSH, RDP, MySQL, PostgreSQL, Redis…)</td></tr>
<tr><td><code>proxvn udp &lt;port&gt;</code></td><td>AES-GCM encrypted UDP tunnel for games and realtime apps</td></tr>
<tr><td><code>proxvn share &lt;folder&gt;</code></td><td>Share a folder over web + WebDAV with a generated password</td></tr>
<tr><td><code>proxvn login &lt;api-key&gt;</code></td><td>Link tunnels to your account (key from the Console)</td></tr>
<tr><td><code>proxvn logout</code></td><td>Remove the saved API key</td></tr>
<tr><td><code>proxvn lang en|vi</code></td><td>Switch the CLI language</td></tr>
<tr><td><code>proxvn mcp</code></td><td>Run the MCP server for AI agents</td></tr>
<tr><td><code>proxvn version</code></td><td>Print the version</td></tr>
</table></div>
<h2 id="flags">Flags</h2>
<div class="table-wrap"><table>
<tr><th>Flag</th><th>Default</th><th>Meaning</th></tr>
<tr><td><code>--subdomain</code></td><td>random</td><td>Preferred HTTP subdomain (3–32 chars: a-z, 0-9, -)</td></tr>
<tr><td><code>--host</code></td><td><code>localhost</code></td><td>Forward to another machine on your LAN, e.g. <code>192.168.1.10</code></td></tr>
<tr><td><code>--server</code></td><td><code>__TUNNEL_HOST__:__TUNNEL_PORT__</code></td><td>Tunnel server address (self-hosting)</td></tr>
<tr><td><code>--cert-pin</code></td><td>automatic</td><td>Override the server certificate pin. Normally not needed: official servers are pinned in the client and self-hosted servers are remembered on first connect</td></tr>
<tr><td><code>--id</code></td><td>hostname</td><td>Display name in the Console</td></tr>
<tr><td><code>--ui=false</code></td><td><code>true</code></td><td>Plain log output instead of the live terminal UI</td></tr>
<tr><td><code>--lang</code></td><td>auto</td><td><code>en</code> or <code>vi</code> (also <code>PROXVN_LANG</code>)</td></tr>
<tr><td><code>--permissions</code></td><td><code>rw</code></td><td>Folder sharing: <code>r</code>, <code>rw</code>, <code>rwx</code></td></tr>
<tr><td><code>--user</code>, <code>--pass</code></td><td><code>proxvn</code>, generated</td><td>Credentials for shared folders</td></tr>
</table></div>
<h2 id="config">Config file</h2>
<p>ProxVN reads <code>~/.proxvn/config.json</code> or a <code>proxvn.json</code> next to the binary. Precedence: <b>flags &gt; config file &gt; defaults</b>.</p>
{pre('''{
  "server": "__TUNNEL_HOST__:__TUNNEL_PORT__",
  "proto": "http",
  "port": 3000,
  "subdomain": "myshop",
  "lang": "en",
  "token": "pvn_xxx (written by proxvn login)"
}''')}
<h2 id="background">Run in the background</h2>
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
<p>Put a shortcut to <code>proxvn.exe http 3000 --ui=false</code> in <code>shell:startup</code>, or use Task Scheduler with an "At log on" trigger.</p>
<h3>Docker Compose</h3>
{pre('''services:
  tunnel:
    image: alpine:3.20
    command: sh -c "wget -qO /proxvn https://__SITE_DOMAIN__/bin/client/proxvn-linux-amd64 && chmod +x /proxvn && /proxvn http web:80 --ui=false"
    restart: unless-stopped''')}
<h2 id="reconnect">Automatic reconnect</h2>
<p>If the network drops, the client reconnects with backoff (2s → 30s) and <b>keeps the same subdomain / port</b> for 10 minutes, so links you've shared keep working.</p>""")

    docs_page("account", "Accounts & reserved names", "Create a free ProxVN account to reserve subdomains, manage tunnels from the Console and get higher limits.", f"""
<h1>Accounts &amp; reserved names</h1>
<p class="lead">ProxVN works without an account. A free account lets you <b>reserve subdomains</b>, see and stop your tunnels from the browser, and raises your limits.</p>
<h2 id="signup">1. Sign up</h2>
<p>Open the <a href="/console/">Console</a>, choose <b>Sign up</b>, and enter a username, email and password.</p>
<h2 id="login">2. Log in from your machine</h2>
<p>In the Console go to <b>Account → API key</b>, copy the command and run it once:</p>
{cmd("proxvn login pvn_xxxxxxxxxxxxxxxx")}
<p>The key is stored in <code>~/.proxvn/config.json</code> (mode 600). From then on, every tunnel is linked to your account.</p>
<h2 id="reserve">3. Reserve a subdomain</h2>
<p>In the Console open <b>Subdomains</b> and reserve e.g. <code>myshop</code>. Only your account can use <code>https://myshop.__HTTP_DOMAIN__</code>:</p>
{cmd("proxvn http 3000 --subdomain myshop")}
<div class="callout"><p>Each account has a limit on reserved names and concurrent tunnels (shown in the Console). System names such as <code>www</code>, <code>api</code> and <code>admin</code> are reserved.</p></div>
<h2 id="console">4. Manage from the Console</h2>
<ul><li>Live view of your tunnels, bandwidth and connections.</li><li>Stop a tunnel remotely.</li><li>Rotate your API key if it leaks (the old one stops working immediately).</li><li>Change your password.</li></ul>""")

    docs_page("console", "Console (web dashboard)", "The ProxVN Console: live tunnels, reserved subdomains and API keys for users; system metrics, users, IP blocking, ports, ads and SEO for administrators.", f"""
<h1>Console</h1>
<p class="lead">The Console at <a href="/console/">/console/</a> is a browser dashboard that also works well on phones. What you see depends on your role: users get their own workspace, administrators also get system administration. English/Vietnamese and light/dark themes are built in.</p>
<figure class="shot"><img src="/assets/img/screens/console-system.webp?v={V}" alt="Console – system overview" loading="lazy" width="1440" height="900"><figcaption>System overview: tunnels, connections, CPU, memory and bandwidth in real time.</figcaption></figure>
<h2 id="users">For users</h2>
<div class="table-wrap"><table>
<tr><th>Section</th><th>What it does</th></tr>
<tr><td><b>My tunnels</b></td><td>Tunnels running with your API key: public address (click to copy), traffic, connections and uptime. <b>Stop</b> any of them remotely.</td></tr>
<tr><td><b>Subdomains</b></td><td>Reserve or release permanent subdomains, with ready-to-copy usage commands.</td></tr>
<tr><td><b>Account &amp; API key</b></td><td>A <code>proxvn login</code> command with your key, key rotation (the old key stops working immediately), quick commands for every mode, password change.</td></tr>
</table></div>
<figure class="shot"><img src="/assets/img/screens/console-mine.webp?v={V}" alt="Console – my tunnels" loading="lazy" width="1440" height="900"></figure>
<h2 id="admin">For administrators</h2>
<div class="table-wrap"><table>
<tr><th>Section</th><th>What it does</th></tr>
<tr><td><b>System overview</b></td><td>Tunnels per protocol, open connections, host and process CPU/RAM, goroutines, file descriptors, disk, free ports, and 6-hour bandwidth/tunnel charts. Pushed every 2 seconds over WebSocket.</td></tr>
<tr><td><b>All tunnels</b></td><td>Search, filter by HTTP/TCP/UDP, see owner, IP and client version. <b>Disconnect</b> with an optional <b>IP block</b> from 1 hour to 30 days.</td></tr>
<tr><td><b>Users</b></td><td>Create, delete, promote/demote admins, reset API keys, see live tunnels per user.</td></tr>
<tr><td><b>Security &amp; ports</b></td><td>Blocked IPs (add/remove), every user's reserved subdomains (release), port pool usage, exclusions and ports busy on the host.</td></tr>
<tr><td><b>Ads, SEO &amp; policy</b></td><td>Google AdSense (auto-generated <code>ads.txt</code>), ad slots, Google Analytics, Search Console/Bing verification, sponsor slot (website + CLI), announcement bar, contact/abuse email, donate link; sign-up toggle, per-account tunnel and subdomain limits, idle subdomain expiry. Applies instantly — no restart.</td></tr>
</table></div>
<figure class="shot"><img src="/assets/img/screens/console-tunnels.webp?v={V}" alt="Console – all tunnels" loading="lazy" width="1440" height="900"></figure>
<div class="callout"><p>The Console runs under a strict Content Security Policy with no third-party scripts, ads or tracking. Sessions expire after 24 hours.</p></div>""")

    docs_page("addresses", "Addresses, ports & reconnects", "How ProxVN assigns subdomains and ports, keeps your address through network drops and server restarts, and frees addresses that are no longer used.", f"""
<h1>Addresses, ports &amp; reconnects</h1>
<p class="lead">Exactly how ProxVN assigns and keeps addresses, so the links you share stay stable.</p>
<h2 id="assign">How addresses are assigned</h2>
<div class="table-wrap"><table>
<tr><th>Type</th><th>Assignment</th></tr>
<tr><td>HTTP</td><td>The subdomain you request (<code>--subdomain</code>) if it is free, otherwise a random 6-character name. Names reserved by another account, system names (<code>www</code>, <code>api</code>, <code>admin</code>…) and names shorter than 3 characters are never assigned.</td></tr>
<tr><td>TCP / UDP</td><td>A <b>random</b> port in the public range (default 10000–20000). Ports used by other services on the host and ports excluded by the operator are always skipped.</td></tr>
</table></div>
<h2 id="keep">Keeping your address through disconnects</h2>
<ul>
<li>When a client loses its connection the server <b>holds</b> its subdomain/port: <b>10 minutes</b> for guests, <b>24 hours</b> for logged-in accounts.</li>
<li>The client reconnects automatically (2 s → 30 s backoff) and gets the <b>same</b> address back.</li>
<li>The client stores its session key in <code>~/.proxvn/sessions.json</code>, so re-running the same command (same server, protocol and local port) also gets the previous address back within the hold window.</li>
<li><b>Reserved</b> subdomains (Console → Subdomains) are always yours regardless of the hold window.</li>
</ul>
<h2 id="server-restart">When the server restarts or crashes</h2>
<ul>
<li>The server records the address of every live tunnel <b>every 2 minutes</b>. After a restart — even an unclean crash — clients reconnect and receive exactly the same addresses.</li>
<li>On a controlled shutdown (upgrades) the server stops accepting new connections, saves state and exits; systemd restarts it within 2 seconds.</li>
<li>During the restart, visitors of an HTTP link see a "Tunnel offline" page for a few seconds; then everything resumes on its own.</li>
</ul>
<h2 id="release">Releasing addresses for others</h2>
<ul>
<li>After the hold window, ports return to the shared pool and random subdomains may be assigned to someone else. Cleanup runs every minute.</li>
<li>Reserved subdomains that are not used for <b>90 days</b> (configurable by the operator) are released automatically. You can also release them yourself in the Console.</li>
<li>Stopping the client with Ctrl+C closes the tunnel immediately; the address is only held as described above.</li>
</ul>
<h2 id="limits">Default limits on the public server</h2>
<div class="table-wrap"><table>
<tr><th></th><th>Guest</th><th>Account</th></tr>
<tr><td>Concurrent tunnels</td><td>20 per IP</td><td>10 per account (configurable)</td></tr>
<tr><td>Reserved subdomains</td><td>—</td><td>3</td></tr>
<tr><td>Address hold after disconnect</td><td>10 minutes</td><td>24 hours</td></tr>
<tr><td>Visitor rate on HTTP tunnels</td><td colspan="2">100 requests/second per visitor IP (flood protection)</td></tr>
</table></div>""")

    docs_page("webhook", "Test webhooks on localhost", "Receive webhooks from Stripe, PayPal, GitHub, Shopify, Telegram, payOS or VNPay on your local machine with a stable HTTPS URL — no deploy needed.", f"""
<h1>Test webhooks on localhost</h1>
<p class="lead">Payment providers (Stripe, PayPal, payOS, VNPay, MoMo), Git hosts and chat bots need a public <b>HTTPS</b> URL to deliver webhooks. ProxVN gives your dev machine one in seconds.</p>
<h2 id="steps">Steps</h2>
<ol>
<li>Run your backend locally, e.g. on port <code>8000</code> with a <code>POST /webhook</code> route.</li>
<li>Open a tunnel with a fixed name so you never have to update the URL:
{cmd("proxvn http 8000 --subdomain shop-dev")}</li>
<li>Register the webhook URL in the provider's dashboard:<br><code>https://shop-dev.__HTTP_DOMAIN__/webhook</code></li>
<li>Trigger a test event — the request hits your machine with <code>X-Forwarded-For</code> set to the sender's real IP.</li>
</ol>
<h2 id="example">Express example</h2>
{pre('''import express from "express";
const app = express();
app.use(express.json());

app.post("/webhook", (req, res) => {
  console.log("payload:", req.body);
  // TODO: verify the signature as documented by your provider
  res.json({ ok: true });
});

app.listen(8000);''')}
<h2 id="notes">Tips</h2>
<ul>
<li><b>Always verify signatures</b> (HMAC/checksum) — a tunnel URL is public.</li>
<li>Telegram needs valid HTTPS: <code>setWebhook?url=https://bot-dev.__HTTP_DOMAIN__/tg</code> works out of the box.</li>
<li>ProxVN never adds interstitial pages or modifies bodies, so signatures computed over the raw body stay valid.</li>
<li>Stripe CLI users: point <code>stripe listen --forward-to</code> at your tunnel URL to share events with teammates.</li>
</ul>""")

    docs_page("game-server", "Host a game server without port forwarding", "Play Minecraft, Palworld, Terraria or Counter-Strike with friends without opening router ports, using ProxVN TCP/UDP tunnels.", f"""
<h1>Host a game server without port forwarding</h1>
<p class="lead">ISPs often block inbound ports or use CGNAT. ProxVN gives your game server a public address your friends can join.</p>
<div class="table-wrap"><table>
<tr><th>Game</th><th>Protocol</th><th>Command</th></tr>
<tr><td>Minecraft Java</td><td>TCP</td><td><code>proxvn tcp 25565</code></td></tr>
<tr><td>Minecraft Bedrock / PE</td><td>UDP</td><td><code>proxvn udp 19132</code></td></tr>
<tr><td>Palworld</td><td>UDP</td><td><code>proxvn udp 8211</code></td></tr>
<tr><td>Terraria</td><td>TCP</td><td><code>proxvn tcp 7777</code></td></tr>
<tr><td>Counter-Strike / Source</td><td>UDP</td><td><code>proxvn udp 27015</code></td></tr>
<tr><td>Valheim</td><td>UDP</td><td><code>proxvn udp 2456</code></td></tr>
</table></div>
<h2 id="how">How</h2>
<ol><li>Start your game server as usual.</li><li>Run the matching command above.</li><li>Share the address shown (e.g. <code>__TUNNEL_HOST__:17021</code>) — friends enter it under Add Server / Direct Connect.</li></ol>
<div class="callout"><p>Public ports are held for 10 minutes if you disconnect. Log in for a more stable address across restarts.</p></div>
<h2 id="lag">Reduce lag</h2>
<ul><li>Use a wired connection for the host machine.</li><li>UDP is encrypted with AES-GCM and relayed directly — not wrapped in TCP.</li><li>If the game runs on another LAN machine, use <code>--host 192.168.x.x</code>.</li></ul>""")

    docs_page("file-sharing", "Share a folder with a link (WebDAV)", "Share a folder on your computer through a password-protected HTTPS link; browse and download in the browser or mount it as a WebDAV drive.", f"""
<h1>Share a folder with a link</h1>
<p class="lead">Turn any folder into a temporary online drive: recipients open a link in the browser or mount it as a network drive on Windows, macOS or Linux.</p>
{cmd("proxvn share ./docs")}
<p>ProxVN generates a random password and prints the link. Read-only sharing:</p>
{cmd("proxvn share ./docs --permissions r")}
<h2 id="mount">Mount as a network drive</h2>
{pre('''# Windows
net use Z: https://xxxx.__HTTP_DOMAIN__/webdav /user:proxvn PASSWORD

# macOS: Finder → Go → Connect to Server
https://xxxx.__HTTP_DOMAIN__/webdav

# Linux
sudo apt install davfs2
sudo mount -t davfs https://xxxx.__HTTP_DOMAIN__/webdav /mnt/proxvn''')}
<h2 id="security">Security</h2>
<ul><li>Access is always HTTPS and password protected.</li><li>Paths are confined to the shared folder (no path traversal).</li><li>Closing the window stops sharing immediately.</li></ul>""")

    docs_page("mcp", "MCP server for AI agents (Claude Code, Cursor)", "Connect ProxVN to Claude Code, Cursor or Codex through the Model Context Protocol so AI agents can open tunnels, receive webhooks and test local apps.", f"""
<h1>MCP for AI agents</h1>
<p class="lead"><code>proxvn mcp</code> runs a <a href="https://modelcontextprotocol.io" rel="noopener">Model Context Protocol</a> server over stdio. AI coding agents can call it to open tunnels on their own — for example when they need a public URL to test a webhook.</p>
<h2 id="tools">Tools</h2>
<div class="table-wrap"><table>
<tr><th>Tool</th><th>What it does</th></tr>
<tr><td><code>start_tunnel</code></td><td>Open an <code>http</code>/<code>tcp</code>/<code>udp</code> tunnel for a port and return the public URL</td></tr>
<tr><td><code>list_tunnels</code></td><td>List open tunnels</td></tr>
<tr><td><code>stop_tunnel</code></td><td>Close a tunnel by id</td></tr>
<tr><td><code>check_local_port</code></td><td>Check whether the local app is listening</td></tr>
<tr><td><code>server_status</code></td><td>ProxVN server status</td></tr>
</table></div>
<h2 id="claude-code">Claude Code</h2>
{cmd("claude mcp add proxvn -- proxvn mcp")}
<h2 id="json">Cursor / Claude Desktop / other clients</h2>
{pre('''{
  "mcpServers": {
    "proxvn": { "command": "proxvn", "args": ["mcp"] }
  }
}''')}
<p>If you ran <code>proxvn login</code>, tunnels opened by the agent are linked to your account too. For a self-hosted server add <code>"--server", "tunnel.your-domain:8882"</code> to <code>args</code>.</p>
<div class="callout warn"><p>Tunnels are public. Only let agents expose development apps, never services holding real data.</p></div>""")

    docs_page("self-host", "Self-host a ProxVN server", "Install ProxVN Server on an Ubuntu/Debian VPS with one command: Cloudflare-fronted HTTPS, systemd hardening, kernel tuning and automatic port-conflict avoidance.", f"""
<h1>Self-host a server</h1>
<p class="lead">Run ProxVN for your company or community. Minimum: 1 vCPU / 1 GB RAM, Ubuntu 22.04+ or Debian 12+, and a domain managed by Cloudflare.</p>
<h2 id="dns">1. Cloudflare DNS</h2>
<div class="table-wrap"><table>
<tr><th>Type</th><th>Name</th><th>Value</th><th>Proxy</th><th>Used for</th></tr>
<tr><td>A</td><td><code>@</code></td><td>VPS IP</td><td>On (orange)</td><td>Website, Console</td></tr>
<tr><td>A</td><td><code>*</code></td><td>VPS IP</td><td>On (orange)</td><td>HTTP tunnels <code>*.domain</code></td></tr>
<tr><td>A</td><td><code>tunnel</code></td><td>VPS IP</td><td><b>Off</b> (grey)</td><td>Client control :8882 + TCP/UDP</td></tr>
</table></div>
<p>Under <b>SSL/TLS → Overview</b> choose <b>Full</b>. The server generates its own origin certificate — nothing to create by hand.</p>
<h2 id="install">2. Install with one command</h2>
{cmd("curl -fsSL https://__SITE_DOMAIN__/install-server.sh | sudo bash -s -- --domain example.com")}
<p>The installer:</p>
<ul>
<li>Creates a <code>proxvn</code> system user and <code>/opt/proxvn</code>.</li>
<li>Writes <code>/etc/proxvn/proxvn.env</code> with a random JWT secret and admin password.</li>
<li><b>Detects ports already used by other services</b> and adds them to <code>PORT_EXCLUDE</code>; at runtime the server also skips any busy port.</li>
<li>Installs a hardened systemd service with memory/CPU limits and automatic restart.</li>
<li>Tunes the kernel (BBR, backlogs, UDP buffers, file descriptors) without touching other services.</li>
<li>If nginx already owns port 80, adds a bridge only for your domain.</li>
</ul>
<h2 id="firewall">3. Firewall (if enabled)</h2>
{pre('''sudo ufw allow 443/tcp
sudo ufw allow 8882/tcp
sudo ufw allow 8882/udp
sudo ufw allow 10000:20000/tcp
sudo ufw allow 10000:20000/udp''')}
<h2 id="config">4. Main settings</h2>
<div class="table-wrap"><table>
<tr><th>Variable</th><th>Example</th><th>Meaning</th></tr>
<tr><td><code>HTTP_DOMAIN</code></td><td><code>example.com</code></td><td>HTTP tunnels are <code>https://id.example.com</code></td></tr>
<tr><td><code>PUBLIC_HOST</code></td><td><code>tunnel.example.com</code></td><td>Address shown for TCP/UDP tunnels</td></tr>
<tr><td><code>PUBLIC_PORT_START/END</code></td><td><code>10000</code> / <code>20000</code></td><td>Public port range</td></tr>
<tr><td><code>PORT_EXCLUDE</code></td><td><code>3000,18787</code></td><td>Ports never assigned to tunnels</td></tr>
<tr><td><code>MAX_TUNNELS_PER_IP</code></td><td><code>20</code></td><td>Limit for anonymous users</td></tr>
<tr><td><code>DASHBOARD_BIND</code></td><td><code>127.0.0.1</code></td><td>Keep port 8881 private</td></tr>
</table></div>
<p>After editing: <code>sudo systemctl restart proxvn</code>. Logs: <code>journalctl -u proxvn -f</code>. Re-running the installer upgrades binaries and keeps your config and data.</p>
<h2 id="console">5. Sign in to the Console</h2>
<p>Clients trust your server automatically on first connect and refuse to connect if its certificate ever changes, so no pin needs to be distributed. Open <code>https://example.com/console/</code>. The initial admin password is stored in <code>/var/lib/proxvn/admin-password.txt</code> — change it after your first login.</p>""")

    docs_page("troubleshooting", "Troubleshooting", "Fix common ProxVN issues: cannot connect, 502 local service errors, changed subdomains, game lag and rate limits.", f"""
<h1>Troubleshooting</h1>
<h2 id="502">"Local service is not responding" (502)</h2>
<p>The tunnel is connected, but your app isn't running or listens on a different port. Check with <code>curl http://localhost:3000</code>. If the app only listens on a LAN IP, use <code>--host</code>.</p>
<h2 id="404">"Tunnel offline" (404)</h2>
<p>No client currently holds that subdomain: the ProxVN window was closed or the client is reconnecting. Start it again.</p>
<h2 id="connect">Cannot connect to the server</h2>
<ul><li>Make sure outbound TCP port <code>__TUNNEL_PORT__</code> isn't blocked (some corporate networks block it).</li><li>Run <code>proxvn version</code> and update from the <a href="/download">download page</a>.</li><li>"Server certificate changed": the server was reinstalled or someone is intercepting the connection. If you trust the change, delete the server's line in <code>~/.proxvn/known_servers.json</code>.</li></ul>
<h2 id="subdomain">My subdomain changed to a random one</h2>
<p>The name is in use, reserved by another account, a system name, or shorter than 3 characters. <a href="/docs/account">Reserve it</a> to keep it permanently.</p>
<h2 id="limit">"Too many tunnels" or "rate limit"</h2>
<p>To protect the service, each IP can open a limited number of tunnels and cannot re-register too quickly. Log in for higher limits.</p>
<h2 id="vite">Vite / Next.js "Invalid Host header"</h2>
<p>ProxVN sends <code>Host: localhost:PORT</code> to your app, so most dev servers work as-is. If yours still refuses, set <code>server.allowedHosts: true</code> (Vite) or read <code>X-Forwarded-Host</code> for the public hostname.</p>""")

    # ------------------------------------------------------------------ download
    rows = [("Windows", "x86-64", "client/proxvn-windows-amd64.exe"), ("macOS", "Apple Silicon (M1–M4)", "client/proxvn-darwin-arm64"),
            ("macOS", "Intel", "client/proxvn-darwin-amd64"), ("Linux", "x86-64", "client/proxvn-linux-amd64"),
            ("Linux", "ARM64 (Raspberry Pi 4/5, Graviton, Ampere)", "client/proxvn-linux-arm64"), ("Android", "ARM64 (Termux)", "client/proxvn-android-arm64")]
    srows = [("Linux", "x86-64", "server/proxvn-server-linux-amd64"), ("Linux", "ARM64", "server/proxvn-server-linux-arm64"),
             ("Windows", "x86-64", "server/proxvn-server-windows-amd64.exe")]
    tr = lambda rs: "".join(f'<tr><td>{o}</td><td>{a}</td><td><a class="btn btn-ghost btn-sm" href="/bin/{f}" rel="nofollow">{icon("download")} Download</a></td></tr>' for o, a, f in rs)
    bc, bc_ld = breadcrumb([("Download", None)])
    page("download.html", "Download ProxVN – Windows, macOS, Linux, Android", "Download the ProxVN client and server for Windows, macOS, Linux and Android. A single binary, installed in one command.", f"""<div class="container" style="padding:40px 16px 64px;max-width:900px">
{bc}<h1>Download ProxVN</h1>
<p class="lead">Every build is a single self-contained binary. The quickest way is the installer:</p>
<div class="install" data-tabs data-os style="margin-bottom:28px">
  <div class="tabs" role="tablist"><button class="tab" data-tab="linux">Linux / macOS</button><button class="tab" data-tab="win">Windows</button></div>
  <div data-panel="linux">{cmd("curl -fsSL https://__SITE_DOMAIN__/install.sh | sh")}</div>
  <div data-panel="win" hidden>{cmd("irm https://__SITE_DOMAIN__/install.ps1 | iex", "PS>")}</div>
</div>
<h2>Client</h2>
<div class="table-wrap"><table><tr><th>OS</th><th>Architecture</th><th></th></tr>{tr(rows)}</table></div>
<p class="muted" style="margin-top:12px">Verify downloads with <a href="/bin/SHA256SUMS-client.txt" rel="nofollow">SHA256SUMS-client.txt</a>. On Linux/macOS run <code>chmod +x</code> on the file.</p>
<div class="ad-slot" data-ad="docs_bottom"></div>
<h2 style="margin-top:40px">Server (self-host)</h2>
<p>We recommend the <a href="/docs/self-host">automatic installer</a>. Manual downloads:</p>
<div class="table-wrap"><table><tr><th>OS</th><th>Architecture</th><th></th></tr>{tr(srows)}</table></div>
<p class="muted" style="margin-top:12px"><a href="/bin/SHA256SUMS-server.txt" rel="nofollow">SHA256SUMS-server.txt</a></p>
</div>""", active="/download", jsonld=[bc_ld])

    # ------------------------------------------------------------------ blog
    posts = [
        ("proxvn-vs-ngrok", "ProxVN vs ngrok: which free tunnel should you use?", "A practical comparison of ProxVN and ngrok's free plan: warning pages, TCP/UDP, reserved names, limits and self-hosting.", "2026-11-30"),
        ("public-localhost-ra-internet", "5 ways to expose localhost to the Internet (and which to pick)", "Port forwarding, a VPS reverse proxy, Cloudflare Tunnel, ngrok and ProxVN: pros and cons of each way to put a local app online.", "2026-11-30"),
    ]
    cards = "".join(f'<a class="card" href="/blog/{s}"><span class="pill">{d}</span><h3 style="margin-top:10px">{html.escape(t)}</h3><p>{html.escape(ds)}</p></a>' for s, t, ds, d in posts)
    bc, bc_ld = breadcrumb([("Blog", None)])
    page("blog/index.html", "ProxVN Blog – Tunnels, webhooks and self-hosting", "Articles about tunnels, webhook testing, game servers, self-hosting and web development tips from the ProxVN team.",
         f'<div class="container" style="padding:40px 16px 64px">{bc}<h1>Blog</h1><p class="lead">Practical notes on tunnels, webhooks, self-hosting and shipping apps.</p><div class="grid grid-2">{cards}</div><div class="ad-slot" data-ad="docs_bottom"></div></div>',
         active="/blog/", jsonld=[bc_ld])

    def post(slug, title, desc, date, content):
        bc, bc_ld = breadcrumb([("Blog", "/blog/"), (title, None)])
        ld = {"@context": "https://schema.org", "@type": "BlogPosting", "headline": title, "description": desc, "datePublished": date,
              "dateModified": date, "inLanguage": "en", "author": {"@type": "Organization", "name": "ProxVN"},
              "image": SITE + "/assets/img/og.png", "mainEntityOfPage": SITE + "/blog/" + slug}
        page(f"blog/{slug}.html", title, desc,
             f'<div class="container" style="padding:40px 16px 64px"><article class="prose" style="margin:0 auto">{bc}<h1>{html.escape(title)}</h1><p class="meta">Published {date} · ProxVN</p>{content}<div class="ad-slot" data-ad="docs_bottom"></div><div class="sponsor"></div></article></div>',
             active="/blog/", jsonld=[bc_ld, ld], og_type="article")

    post(*posts[0], f"""
<p class="lead">ngrok is the best-known way to put localhost on the Internet. Its free plan, however, comes with friction many developers run into. Here's how ProxVN compares.</p>
<h2>No warning page</h2>
<p>ngrok's free plan shows an interstitial page before visitors reach HTML content. That gets in the way of client demos and redirect-based flows. ProxVN never inserts pages, scripts or ads into your traffic.</p>
<h2>Protocols</h2>
<div class="table-wrap"><table><tr><th></th><th>ProxVN</th><th>ngrok Free</th></tr>
<tr><td>HTTP/HTTPS, WebSocket</td><td class="yes">Yes</td><td class="yes">Yes</td></tr>
<tr><td>TCP</td><td class="yes">Yes</td><td class="no">Requires card verification</td></tr>
<tr><td>UDP</td><td class="yes">Yes</td><td class="no">No</td></tr>
<tr><td>Folder sharing / WebDAV</td><td class="yes">Yes</td><td class="no">No</td></tr>
<tr><td>MCP for AI agents</td><td class="yes">Yes</td><td class="no">Not official</td></tr></table></div>
<h2>Reserved names</h2>
<p>With a free ProxVN account you can reserve names like <code>your-app.__HTTP_DOMAIN__</code>, so webhook URLs never need updating.</p>
<h2>Self-hosting</h2>
<p>Both server and client are open source. Teams can run a private ProxVN server on their own VPS in one command — with an admin console, user accounts and IP blocking.</p>
<h2>When ngrok is still the right call</h2>
<p>If you need ngrok's paid enterprise features (OAuth at the edge, traffic policies, many global regions), ngrok is a solid choice. For everyday development, ProxVN is simpler and free.</p>
{cmd("proxvn http 3000")}""")

    post(*posts[1], f"""
<p class="lead">Finished a web app and want someone else to try it? There are five common approaches, each suited to a different situation.</p>
<h2>1. Router port forwarding</h2>
<p>Free and direct — but many ISPs use CGNAT so it simply doesn't work, your IP changes, there's no HTTPS, and you expose your home IP.</p>
<h2>2. VPS + reverse proxy</h2>
<p>Stable and fully under your control, but you deploy on every change, pay for the server, and it's slow for quick tests.</p>
<h2>3. Cloudflare Tunnel</h2>
<p>Free and powerful, but needs your own domain on Cloudflare, more setup, and no UDP for end users.</p>
<h2>4. ngrok</h2>
<p>Easy, but the free plan has a warning page and restricts TCP/UDP. See <a href="/blog/proxvn-vs-ngrok">ProxVN vs ngrok</a>.</p>
<h2>5. ProxVN</h2>
<p>One command, HTTPS immediately, TCP/UDP/folder sharing included, no sign-up:</p>
{cmd("proxvn http 3000")}
<h2>Which one?</h2>
<ul><li><b>Demos, webhooks, collaboration:</b> ProxVN or ngrok.</li><li><b>Long-running with your own domain:</b> Cloudflare Tunnel or <a href="/docs/self-host">self-hosted ProxVN</a>.</li><li><b>Production for real users:</b> deploy to a VPS or cloud.</li></ul>""")

    # ------------------------------------------------------------------ legal
    wrap = lambda bc, inner: f'<div class="container" style="padding:40px 16px 64px"><article class="prose" style="margin:0 auto">{bc}{inner}</article></div>'
    bc, bc_ld = breadcrumb([("About", None)])
    page("about.html", "About ProxVN", "ProxVN is an open-source tunneling project that makes exposing local apps to the Internet fast, free and safe.", wrap(bc, """
<h1>About ProxVN</h1>
<p class="lead">ProxVN is an open-source tunneling project. Our goal: sharing a demo, testing a webhook or hosting a game with friends should take one command — no routers, dynamic IPs or server setup.</p>
<h2>How it's funded</h2>
<p>The public server is supported by ads on this website (never inside your tunnels), sponsors and community donations. Reliability comes first: limits exist only to keep the service fair and stable for everyone.</p>
<h2 id="abuse">Report abuse</h2>
<p>Phishing, malware distribution, illegal content and attacks on other systems are strictly prohibited. If you find a <code>*.__HTTP_DOMAIN__</code> link that violates these rules, email the link and a short description to <a data-abuse-email href="mailto:abuse@__SITE_DOMAIN__">abuse@__SITE_DOMAIN__</a>. Reports are handled within 24 hours: the tunnel is blocked and the source IP banned.</p>
<h2>Contact</h2>
<p>Email: <a data-contact-email href="mailto:contact@__SITE_DOMAIN__">contact@__SITE_DOMAIN__</a> · Source: <a href="https://github.com/hoangtuvungcao/proxvn_tunnel_full" rel="noopener">GitHub</a></p>"""), jsonld=[bc_ld])

    bc, bc_ld = breadcrumb([("Privacy", None)])
    page("privacy.html", "Privacy Policy – ProxVN", "ProxVN privacy policy: what data we collect, cookies, advertising and your rights.", wrap(bc, """
<h1>Privacy Policy</h1>
<p class="meta">Last updated: November 30, 2026</p>
<h2>1. Data we collect</h2>
<ul><li><b>When you use a tunnel:</b> connecting IP address, connection time, protocol, assigned subdomain/port and total traffic volume. We use this to operate the service, prevent abuse and produce statistics. We do <b>not</b> store the content of your traffic.</li>
<li><b>When you create an account:</b> username, email and password (stored as a bcrypt hash).</li>
<li><b>When you visit this website:</b> standard server access logs.</li></ul>
<h2>2. Cookies and advertising</h2>
<p>This website may show ads from Google AdSense and use Google Analytics. These third parties, including Google, use cookies to serve ads based on your prior visits to this or other websites. You can opt out of personalised advertising at <a href="https://adssettings.google.com" rel="noopener">Google Ads Settings</a> or <a href="https://www.aboutads.info" rel="noopener">aboutads.info</a>.</p>
<p>The Console only uses your browser's local storage for your login session; it contains no ads or third-party tracking.</p>
<h2>3. Retention and sharing</h2>
<p>Connection logs are kept for at most 30 days. We do not sell personal data. Data is only disclosed to competent authorities where required by law.</p>
<h2>4. Your rights</h2>
<p>You can ask to access, correct or delete your account and related data by contacting <a data-contact-email href="mailto:contact@__SITE_DOMAIN__">contact@__SITE_DOMAIN__</a>.</p>"""), jsonld=[bc_ld])

    bc, bc_ld = breadcrumb([("Terms", None)])
    page("terms.html", "Terms of Service – ProxVN", "ProxVN terms of service and acceptable use policy.", wrap(bc, """
<h1>Terms of Service</h1>
<p class="meta">Last updated: November 30, 2026</p>
<h2>1. The service</h2>
<p>ProxVN provides a free public tunnel server "as is". We work hard to keep it stable but do not guarantee uptime, and may adjust usage limits to keep the service fair.</p>
<h2>2. Prohibited use</h2>
<ul><li>Fraud, phishing or impersonation of banks or brands; collecting credentials without consent.</li><li>Distributing malware, botnets or command-and-control servers.</li><li>Illegal content, copyright infringement, child sexual abuse material.</li><li>Attacking, scanning or overloading other systems; evading limits.</li><li>Running large-scale commercial services on the public server (please <a href="/docs/self-host">self-host</a>).</li></ul>
<h2>3. Enforcement</h2>
<p>We may stop tunnels, suspend accounts and block IPs that violate these terms without notice, and cooperate with authorities when required.</p>
<h2>4. Liability</h2>
<p>You are solely responsible for the content and services you expose. ProxVN is not liable for damages arising from use of the service.</p>
<h2>5. Software license</h2>
<p>The ProxVN software is distributed under the license in its source repository: free for non-commercial use.</p>"""), jsonld=[bc_ld])

    page("404.html", "Page not found – ProxVN", "The page you are looking for does not exist.", """<div class="container center" style="padding:96px 16px">
<span class="kicker">404</span><h1>Page not found</h1><p class="lead" style="margin:0 auto 24px">The link may have changed or no longer exists.</p>
<div class="hero-cta" style="justify-content:center"><a class="btn btn-primary" href="/">Back to home</a><a class="btn btn-ghost" href="/docs/">Read the docs</a></div></div>""", noindex=True)
