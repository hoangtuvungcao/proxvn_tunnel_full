"""English (default) content for the ProxVN website. See build-site.py."""
import html


def build_en(m):
    cmd, pre, icon, page, docs_page, breadcrumb, SITE, V = m.cmd, m.pre, m.icon, m.page, m.docs_page, m.breadcrumb, m.SITE, m.V

    # ------------------------------------------------------------------ home
    faq = [
        ("What does ProxVN do?", "It gives an app or service running on your machine an address other people can reach over the Internet. Install the ProxVN client on that machine, keep your app running, then share the address it prints."),
        ("Does my computer need to stay on?", "Yes. Your machine, your app and the ProxVN client all need to stay running and connected. Closing the client, stopping the app, sleeping the machine or losing Internet access interrupts the link. ProxVN does not upload or host a copy of your app."),
        ("Do I need an account?", "You can try a tunnel without an account when the server permits it. An account lets you associate tunnels with your workspace and reserve available web names, subject to server policy. Check the Console for registration availability and your limits."),
        ("Is the public service free?", "The official public service is offered without a ProxVN subscription fee. It is shared infrastructure with configurable limits, and availability or speed is not guaranteed. If you run your own server, you pay your hosting provider and any domain costs."),
        ("Where should I install the client?", "Install it on the machine that can reach your app: Windows, macOS, Linux or Android with Termux. Start your app first, confirm its local address works, then point ProxVN at the same port."),
        ("Can I keep the same web address?", "Sign in, reserve an available name in the Console and use that name in your client command. Reservations follow the server's limits and inactivity policy. Keeping a name does not keep an offline app reachable."),
        ("Is a shared link private?", "Treat it as a public address. Anyone who obtains it may try to use the service behind it. Keep your app's authentication enabled, protect shared folders with a password and never publish API keys, passwords or development secrets."),
        ("When should I run my own server?", "Use your own server when you need to choose the domain, set account rules or operate the service yourself. You will need a publicly reachable server and must maintain it. The server walkthrough covers installation, configuration, backups and upgrades."),
        ("Does ProxVN prevent DDoS attacks?", "The server has connection, session and request limits to reduce some abuse. These cannot stop a distributed attack that fills the server's Internet connection. A CDN only filters traffic that actually passes through it; direct TCP, UDP and control connections need protection from the hosting or network provider. A public link does not guarantee DDoS protection."),
    ]
    faq_ld = {"@context": "https://schema.org", "@type": "FAQPage", "mainEntity": [
        {"@type": "Question", "name": q, "acceptedAnswer": {"@type": "Answer", "text": a}} for q, a in faq]}
    app_ld = {"@context": "https://schema.org", "@type": "SoftwareApplication", "name": "ProxVN",
              "applicationCategory": "DeveloperApplication", "operatingSystem": "Windows, macOS, Linux, Android",
              "offers": {"@type": "Offer", "price": "0", "priceCurrency": "USD"},
              "description": "Share a local web app, service or folder through a public Internet address with the ProxVN client.",
              "url": SITE + "/", "downloadUrl": SITE + "/download", "softwareVersion": V}
    org_ld = {"@context": "https://schema.org", "@type": "Organization", "name": "ProxVN", "url": SITE + "/",
              "logo": SITE + "/assets/img/icon-512.png", "sameAs": ["https://github.com/hoangtuvungcao/proxvn_tunnel_full"]}
    site_ld = {"@context": "https://schema.org", "@type": "WebSite", "name": "ProxVN", "url": SITE + "/", "inLanguage": "en"}

    features = [
        ("globe", "Share a web app", "HTTP is the connection used by web apps. ProxVN gives yours an HTTPS link, so visitors can open it in a browser over an encrypted connection."),
        ("terminal", "Connect to other services", "TCP carries a continuous connection, as used by remote access and databases. Only publish services you intend to expose, with their own login protection."),
        ("game", "Connect compatible games", "UDP sends individual packets, which some games and voice tools use. Choose the mode your application requires; each game may need additional configuration."),
        ("folder", "Share a folder", "Let someone browse or download selected files. WebDAV is an optional way to open that folder as a network drive. Add a password before sharing private files."),
        ("bot", "Connect an AI tool", "MCP is a standard that lets an AI application call tools. ProxVN's MCP mode can let a compatible application create a link to your local app."),
        ("shield", "Keep control of access", "Encrypted connections protect traffic in transit, but a public link still needs your app's access controls. Stop the tunnel when sharing is finished."),
    ]
    feat_html = "".join(f'<div class="card"><div class="ic">{icon(i)}</div><h3>{t}</h3><p>{d}</p></div>' for i, t, d in features)
    use_cases = [
        ("/docs/webhook", "webhook", "Receive app notifications", "Test a webhook: a request another service sends to your app when an event happens."),
        ("/docs/game-server", "game", "Play with friends", "Connect a compatible game server running on your own machine."),
        ("/docs/file-sharing", "folder", "Share selected files", "Publish a folder with a password and stop sharing when you finish."),
        ("/docs/mcp", "bot", "Work with an AI tool", "Give a compatible AI application a way to create a link for testing."),
    ]
    uc_html = "".join(f'<a class="card" href="{h}"><div class="ic">{icon(i)}</div><h3>{t}</h3><p>{d}</p></a>' for h, i, t, d in use_cases)
    faq_html = "".join(f"<details><summary>{html.escape(q)}</summary><p>{html.escape(a)}</p></details>" for q, a in faq)

    body = f"""
<section class="hero">
  <div class="container hero-grid">
    <div>
      <span class="eyebrow"><span class="dot"></span><span data-status>Checking server status…</span></span>
      <h1>Share an app on your computer <span class="hl">with an Internet link</span></h1>
      <p class="lead">Run the ProxVN client beside your app, then share the public address it gives you. Useful for showing a website, testing incoming requests, connecting a game or sharing selected files.</p>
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
        <p class="install-note">If your web app already runs on port <code>3000</code>, run <code>proxvn http 3000</code>. Or run <code>proxvn</code> for guided setup. Keep your app, the client and your machine running.</p>
      </div>
      <div class="hero-cta">
        <a class="btn btn-primary" href="/docs/">Get started {icon("arrow")}</a>
        <a class="btn btn-ghost" href="/download">{icon("download")} Install for your OS</a>
      </div>
      <div class="trust">
        <span>{icon("check")} Free public service; limits apply</span>
        <span>{icon("check")} Windows · macOS · Linux · Android</span>
        <span>{icon("check")} Open source &amp; self-hostable</span>
      </div>
    </div>
    <div class="term" data-term>
      <div class="term-bar"><i></i><i></i><i></i><span class="tt">terminal</span>
        <div class="term-tabs" role="tablist" aria-label="Examples"><button type="button" role="tab" data-scene="http" aria-selected="true">Web</button><button type="button" role="tab" data-scene="ssh" aria-selected="false">SSH</button><button type="button" role="tab" data-scene="game" aria-selected="false">Game</button><button type="button" role="tab" data-scene="share" aria-selected="false">Files</button></div>
      </div>
      <pre aria-live="polite"></pre>
    </div>
  </div>
</section>

<section class="band" aria-label="How sharing works">
  <div class="container"><div class="stats">
    <div class="stat"><b>Your app</b><span>Runs on your machine</span></div>
    <div class="stat"><b>The client</b><span>Connects your app to ProxVN</span></div>
    <div class="stat"><b>Public link</b><span>Comes from the relay server</span></div>
    <div class="stat"><b>Your visitor</b><span>Uses that link to reach your app</span></div>
  </div></div>
</section>

<section id="features">
  <div class="container">
    <div class="section-head"><span class="kicker">What it can do</span><h2>Choose what you want to share</h2><p>A tunnel is the connection that carries visitors' traffic to your running app. New to these terms? See the <a href="/docs/glossary">plain-language glossary</a>.</p></div>
    <div class="grid grid-3">{feat_html}</div>
  </div>
</section>

<section class="band" id="ddos">
  <div class="container">
    <div class="section-head"><span class="kicker">Protection</span><h2>Anti-DDoS on every tunnel port</h2><p>ProxVN filters network floods before they reach your app. Web links and public TCP/UDP ports sit behind the same protection, and your own machine never needs an open port.</p></div>
    <div class="grid grid-3"><div class="card"><div class="ic">{icon("shield")}</div><h3>Flood filtering</h3><p>Floods of new connections, too many open connections from one address, UDP floods and malformed packets are dropped at the server, before they use your bandwidth.</p></div><div class="card"><div class="ic">{icon("lock")}</div><h3>Your address stays private</h3><p>Visitors only reach the relay. Your machine connects out to ProxVN, so its real address is not published.</p></div><div class="card"><div class="ic">{icon("zap")}</div><h3>Under-attack mode</h3><p>When an attack starts, the operator switches every port to stricter limits in one step, then back when it is over.</p></div></div>
    <p class="shield-live" style="margin-top:20px" hidden><span class="dot" style="display:inline-block;margin-right:8px"></span><span data-shield>Checking protection status…</span></p>
    <p class="hint">Network-level protection limits floods; it does not replace your app's own login and updates.</p>
  </div>
</section>

<div class="container"><div class="ad-slot" data-ad="home_mid"></div></div>

<section class="band">
  <div class="container">
    <div class="section-head"><span class="kicker">3 steps</span><h2>Start with an app that works on your machine</h2></div>
    <div class="steps">
      <div class="step"><h3>Install the client</h3><p>Install on the same machine as your app. This example is for Linux/macOS; use the Windows command above or the <a href="/download">installation page</a>.</p>{cmd("curl -fsSL https://__SITE_DOMAIN__/install.sh | sh")}</div>
      <div class="step"><h3>Connect your app</h3><p>For a website already working at <code>http://localhost:3000</code>, open another terminal and run:</p>{cmd("proxvn http 3000")}</div>
      <div class="step"><h3>Share the address</h3><p>Copy the address printed by the client. For a chosen name such as <code>myapp</code>, sign in and reserve it first:</p>{cmd("proxvn http 3000 --subdomain myapp")}</div>
    </div>
    <p>Follow the <a href="/blog/run-client">complete client walkthrough</a> for account setup, other platforms and background use. A reserved name follows the server's rules; it does not keep your app online for you.</p>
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
    <div class="section-head"><span class="kicker">Your account</span><h2>Manage what you share</h2><p>The Console is the website where you sign in and manage your own tunnels, names and account key. <a href="/docs/console">Learn how to use it →</a></p></div>
    <div class="grid grid-3">
      <div class="card"><h3>Your connections</h3><p>Find the tunnels associated with your account, copy their public addresses and stop a connection when sharing is finished.</p></div>
      <div class="card"><h3>Your web names</h3><p>Reserve an available name for a web link, view the matching client command and release a name you no longer need. Limits and inactivity rules apply.</p></div>
      <div class="card"><h3>Your account key</h3><p>Use your private API key to connect the client to your account. An API key is a password for a program: keep it out of screenshots, shared commands and source code.</p></div>
    </div>
  </div>
</section>

<section class="band">
  <div class="container">
    <div class="section-head"><span class="kicker">Choose how to use it</span><h2>Public service or your own server?</h2><p>Both use the same ProxVN client. A server is the Internet-connected machine that relays traffic to it; it does not replace the machine running your app.</p></div>
    <div class="table-wrap"><table>
      <tr><th>Question</th><th>Official public service</th><th>Your own ProxVN server</th></tr>
      <tr><td>What do I install?</td><td>The client on the machine running your app.</td><td>The client, plus the server on a publicly reachable machine such as a VPS (a rented virtual server).</td></tr>
      <tr><td>Who runs the relay?</td><td>The public-service operator.</td><td>You maintain the server, updates, backups and access rules.</td></tr>
      <tr><td>Which address do visitors use?</td><td>A name or public port provided by the service.</td><td>Your configured domain or server address.</td></tr>
      <tr><td>What does it cost?</td><td>No ProxVN subscription fee; service limits apply.</td><td>ProxVN is open source. Your hosting provider and domain registrar may charge fees.</td></tr>
      <tr><td>Who sets limits?</td><td>The public-service operator; check your account.</td><td>You configure account policies within your server's capacity.</td></tr>
      <tr><td>Where do I start?</td><td><a href="/blog/run-client">Follow the client walkthrough</a>.</td><td><a href="/blog/self-host-server">Follow the server walkthrough</a>.</td></tr>
    </table></div>
  </div>
</section>

<section id="limits">
  <div class="container">
    <div class="section-head"><span class="kicker">Before you share</span><h2>Service limits and responsibilities</h2><p>The values below come from this server's public policy. They are configurable, may change and are not an availability or performance guarantee. Your account can have different limits; check the Console.</p></div>
    <div class="grid grid-3">
      <div class="card"><h3>Active tunnels per account</h3><p data-policy="tunnels_per_account">Check your account</p><p>A tunnel is one active connection published by the client.</p></div>
      <div class="card"><h3>Reserved web names per account</h3><p data-policy="reserved_names_per_account">Check your account</p><p>Only available names can be reserved.</p></div>
      <div class="card"><h3>Reserved-name inactivity rule</h3><p><span data-policy="reserved_name_idle_days">Check your account</span></p><p>Unused reservations may expire under the server's policy.</p></div>
    </div>
    <div class="callout"><p>Keep your machine, app and client online. Connection quality depends on your network, the relay and the application. Protect private services with a login; do not share passwords or keys. Read the <a href="/terms">terms</a>, <a href="/privacy">privacy notice</a> and <a href="/docs/client">client handbook</a> before publishing sensitive content.</p></div>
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
    page("index.html", "ProxVN – Share your local app with an Internet link",
         "Install the ProxVN client to share a running web app, service or folder. Learn how it works, what stays online, account limits and when to run your own server.",
         body, active="/", jsonld=[app_ld, faq_ld, org_ld, site_ld])

    # ------------------------------------------------------------------ docs
    m.build_client_guide(m)
    docs_page("index", "Quick start", "Install ProxVN and expose localhost to the Internet in a minute: HTTP, TCP, UDP and folder sharing, no sign-up.", f"""
<h1>Quick start</h1>
<p class="lead">ProxVN exposes a service running on your machine (web app, API, SSH, game server…) to the Internet through an encrypted tunnel. No router configuration, no static IP, no account needed.</p>
<h2 id="install">1. Install</h2>
<p><b>Linux / macOS</b>:</p>
{cmd("curl -fsSL https://__SITE_DOMAIN__/install.sh | sh")}
<p><b>Windows</b> (PowerShell):</p>
{cmd("irm https://__SITE_DOMAIN__/install.ps1 | iex", "PS>")}
<p>Prefer a Linux package manager (apt, dnf, zypper)? See <a href="/docs/client#linux-packages">Linux packages</a>. Every installation method updates itself afterwards. See the <a href="/download">installation page</a> for prerequisites, Android/Termux, command checks and PATH help.</p>
<h2 id="run">2. Start your first tunnel</h2>
<p>If your web app runs on <code>localhost:3000</code>:</p>
{cmd("proxvn http 3000")}
<p>You get an HTTPS link like <code>https://abc123.__HTTP_DOMAIN__</code> that works from anywhere.</p>
<div class="callout ok"><p><b>Don't remember the commands?</b> Run <code>proxvn</code> in a terminal with no arguments. If no config file exists, it asks a few setup questions; otherwise it uses your saved configuration.</p></div>
<h2 id="modes">3. Modes</h2>
<div class="table-wrap"><table>
<tr><th>You want to</th><th>Command</th><th>Result</th></tr>
<tr><td>Share a website / API / webhook</td><td><code>proxvn http 3000</code></td><td><code>https://xxx.__HTTP_DOMAIN__</code></td></tr>
<tr><td>Use a memorable name</td><td><code>proxvn http 3000 --subdomain myshop</code></td><td><code>https://myshop.__HTTP_DOMAIN__</code></td></tr>
<tr><td>SSH, Remote Desktop, databases</td><td><code>proxvn tcp 22</code></td><td><code>__TUNNEL_HOST__:PORT</code></td></tr>
<tr><td>Game servers</td><td><code>proxvn udp 19132</code></td><td><code>__TUNNEL_HOST__:PORT</code> (UDP)</td></tr>
<tr><td>Share a folder</td><td><code>proxvn share ./docs</code></td><td>Password-protected web + WebDAV link</td></tr>
<tr><td>Nothing to install, just <code>ssh</code></td><td><code>ssh __SSH_P__-R0:localhost:3000 __TUNNEL_HOST__</code></td><td><code>https://xxx.__HTTP_DOMAIN__</code> · <a href="/docs/ssh">details</a></td></tr>
</table></div>
<h2 id="next">4. Next steps</h2>
<p>Need every step and its expected result? Follow the <a href="/docs/client">complete client guide</a>, the <a href="/blog/run-client">client walkthrough</a> or the <a href="/blog/self-host-server">VPS self-hosting walkthrough</a>. The EN/VI button opens the matching translation of each page.</p>
<ul>
<li><a href="/docs/account">Create a free account</a> to reserve subdomains and manage tunnels with account-specific limits.</li>
<li><a href="/docs/webhook">Receive webhooks</a> from Stripe, PayPal, GitHub or Telegram locally.</li>
<li><a href="/docs/mcp">Use ProxVN from Claude Code or Cursor</a> via MCP.</li>
<li><a href="/docs/self-host">Run your own server</a>: DNS, firewall, installation, certificates, clients, backups and upgrades.</li>
</ul>""")

    docs_page("cli", "CLI reference", "Every ProxVN client command, flag and config option: http, tcp, udp, share, login, lang, mcp, background services.", f"""
<h1>CLI reference</h1>
<p class="lead">Everything has sensible defaults — most of the time all you need is <code>proxvn http &lt;port&gt;</code>.</p>
<p>This page is a command reference. The <a href="/docs/client">complete client guide</a> walks through installation, localhost checks, account setup, background services and removal.</p>
<div class="callout warn"><p><b>Upgrading from 8.x to 9.x:</b> upgrade the server and every client together. All 8.x TCP, HTTP and UDP clients are incompatible with this release. Existing Console sessions must sign in again; changing a password also invalidates that account's sessions.</p></div>
<h2 id="commands">Commands</h2>
<div class="table-wrap"><table>
<tr><th>Command</th><th>Description</th></tr>
<tr><td><code>proxvn</code></td><td>Interactive setup when run in a terminal without an existing config; otherwise use configured defaults</td></tr>
<tr><td><code>proxvn http &lt;port&gt;</code></td><td>HTTP/HTTPS tunnel — WebSockets, SSE and large uploads supported</td></tr>
<tr><td><code>proxvn tcp &lt;port&gt;</code></td><td>Raw TCP tunnel (SSH, RDP, MySQL, PostgreSQL, Redis…)</td></tr>
<tr><td><code>proxvn udp &lt;port&gt;</code></td><td>AES-GCM encrypted UDP tunnel for games and realtime apps</td></tr>
<tr><td><code>proxvn share &lt;folder&gt;</code></td><td>Share a folder over web + WebDAV with a generated password</td></tr>
<tr><td><code>proxvn login &lt;api-key&gt;</code></td><td>Link tunnels to your account (key from the Console)</td></tr>
<tr><td><code>proxvn logout</code></td><td>Remove the key in <code>~/.proxvn/config.json</code>; environment tokens and keys in other files remain</td></tr>
<tr><td><code>proxvn lang en|vi</code></td><td>Switch the CLI language</td></tr>
<tr><td><code>proxvn mcp</code></td><td>Run the MCP server for AI agents</td></tr>
<tr><td><code>proxvn update</code></td><td>Download, verify and install the latest compatible release now. <code>--check</code> only compares, <code>--status</code> shows a staged update without network access, <code>--rollback</code> restores the previous client. A client installed from the Linux packages points you to apt, dnf or zypper instead</td></tr>
<tr><td><code>proxvn version</code></td><td>Print the version</td></tr>
</table></div>
<h2 id="flags">Flags</h2>
<div class="table-wrap"><table>
<tr><th>Flag</th><th>Default</th><th>Meaning</th></tr>
<tr><td><code>--config</code></td><td>auto-discover</td><td>Read defaults from a specified JSON file</td></tr>
<tr><td><code>--proto</code></td><td><code>tcp</code></td><td><code>http</code>, <code>tcp</code> or <code>udp</code>; normally selected by the subcommand</td></tr>
<tr><td><code>--port</code></td><td><code>80</code></td><td>Local port; a positional port also works</td></tr>
<tr><td><code>--token</code></td><td>environment/config</td><td>Account API key; no token means an anonymous tunnel</td></tr>
<tr><td><code>--subdomain</code></td><td>random</td><td>Preferred HTTP subdomain (3–32 chars: a-z, 0-9, -)</td></tr>
<tr><td><code>--host</code></td><td><code>localhost</code></td><td>Forward to another machine on your LAN, e.g. <code>192.168.1.10</code></td></tr>
<tr><td><code>--server</code></td><td><code>tunnel.proxvn.io.vn:8882</code></td><td>Tunnel server address; set this for a self-hosted server</td></tr>
<tr><td><code>--cert-pin</code></td><td>automatic</td><td>Override the server certificate pin. Normally not needed: the client fetches current pins from the server's HTTPS discovery endpoint and remembers self-hosted servers in <code>~/.proxvn/known_servers.json</code></td></tr>
<tr><td><code>--discovery-url</code></td><td>automatic</td><td>HTTPS URL of <code>/api/public/connection</code> that supplies the tunnel address and certificate pins, so clients follow a server move; also <code>discovery_url</code> in the config or <code>PROXVN_DISCOVERY_URL</code></td></tr>
<tr><td><code>--insecure</code></td><td><code>false</code></td><td>Disable certificate verification, including pinning; testing only</td></tr>
<tr><td><code>--id</code></td><td>hostname</td><td>Display name in the Console</td></tr>
<tr><td><code>--ui=false</code></td><td><code>true</code></td><td>Plain log output instead of the live terminal UI</td></tr>
<tr><td><code>--lang</code></td><td>auto</td><td><code>en</code> or <code>vi</code> (also <code>PROXVN_LANG</code>)</td></tr>
<tr><td><code>--file</code></td><td>off</td><td>Share a directory; equivalent to <code>proxvn share &lt;folder&gt;</code></td></tr>
<tr><td><code>--permissions</code></td><td><code>rw</code></td><td><code>r</code> reads; <code>rw</code> also writes/deletes; <code>rwx</code> currently has the same file operations and does not execute programs</td></tr>
<tr><td><code>--user</code>, <code>--pass</code></td><td><code>proxvn</code>, generated</td><td>Credentials for shared folders</td></tr>
</table></div>
<h2 id="environment">Environment variables</h2>
<div class="table-wrap"><table>
<tr><th>Variable</th><th>Meaning</th></tr>
<tr><td><code>PROXVN_TOKEN</code></td><td>Account API key, used when <code>--token</code> is not given</td></tr>
<tr><td><code>PROXVN_CONFIG</code></td><td>Path of the JSON config file to read</td></tr>
<tr><td><code>PROXVN_LANG</code></td><td><code>en</code> or <code>vi</code> for CLI messages</td></tr>
<tr><td><code>PROXVN_AUTO_UPDATE</code></td><td><code>false</code> stops background self-updates (in <code>/etc/default/proxvn</code> it also stops the Linux package timer)</td></tr>
<tr><td><code>PROXVN_UPDATE_SOURCE</code></td><td>Trusted HTTPS release source; default <code>https://proxvn.io.vn/bin</code></td></tr>
<tr><td><code>PROXVN_DISCOVERY_URL</code></td><td>Discovery endpoint, same as <code>--discovery-url</code></td></tr>
</table></div>
<h2 id="config">Config file</h2>
<p>ProxVN uses the first readable, valid JSON config: an explicit <code>--config</code> path, or otherwise <code>PROXVN_CONFIG</code>, <code>proxvn.json</code> beside the binary, <code>proxvn.json</code> in the working directory, then <code>~/.proxvn/config.json</code>. Files are not merged. An explicit path disables fallback to the other locations.</p>
<p>Flags override config values, which override built-in defaults. For the API key the order is <code>--token</code> → <code>PROXVN_TOKEN</code> → config <code>token</code>. Language uses <code>--lang</code> → <code>PROXVN_LANG</code> → config <code>lang</code> → <code>LC_ALL</code>/<code>LC_MESSAGES</code>/<code>LANG</code>, falling back to English. Built-in forwarding defaults are <code>localhost:80</code>, TCP and terminal UI enabled.</p>
{pre('''{
  "server": "__TUNNEL_HOST__:__TUNNEL_PORT__",
  "proto": "http",
  "port": 3000,
  "subdomain": "myshop",
  "lang": "en",
  "token": "pvn_xxx (written by proxvn login)"
}''')}
<p>Certificate pin order is an explicit/configured <code>cert_pin</code>, then the pins published by the HTTPS discovery endpoint (the official server uses <code>https://proxvn.io.vn/api/public/connection</code> automatically), then the host:port entry in <code>~/.proxvn/known_servers.json</code>. A new self-hosted server is trusted on first use; independently verify its initial SHA-256 fingerprint when authenticity matters.</p>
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
<p>Replace <code>youruser</code> with the Linux account that installed ProxVN and saved its login. Run <code>command -v proxvn</code> and use that absolute binary path in <code>ExecStart</code>; the installer may choose <code>~/.local/bin</code>. For account tunnels, specify that user's absolute config path with <code>--config</code>. See the <a href="/docs/client#background">complete background-service example</a>.</p>
{pre('''sudo systemctl daemon-reload
sudo systemctl enable --now proxvn-myapp
sudo systemctl status proxvn-myapp --no-pager
sudo journalctl -u proxvn-myapp -n 50 --no-pager''')}
<h3>Windows</h3>
<p>Put a shortcut to <code>proxvn.exe http 3000 --ui=false</code> in <code>shell:startup</code>, or use Task Scheduler with an "At log on" trigger.</p>
<h3>Docker Compose</h3>
<p>Prepare the executable on Linux, or a Linux/WSL2 environment with the same architecture as the container. Run these commands in the Compose project directory. The installer selects the matching Linux build and verifies SHA-256 before you copy it into the mounted file. Windows/macOS executables cannot run in a Linux container.</p>
{pre('''curl -fsSL https://__SITE_DOMAIN__/install.sh | sh
export PATH="$HOME/.local/bin:$PATH"
install -m 0755 "$(command -v proxvn)" ./proxvn-linux
./proxvn-linux version''')}
<p>Add this client service to an existing Compose project with a <code>web</code> service listening on port 80 on the same network:</p>
{pre('''services:
  tunnel:
    image: alpine:3.20
    volumes:
      - ./proxvn-linux:/usr/local/bin/proxvn:ro
    command: ["/usr/local/bin/proxvn", "http", "80", "--host", "web", "--ui=false"]
    restart: unless-stopped''')}
<p>The <code>./proxvn-linux</code> executable must match the container's architecture. The numeric port and <code>--host</code> are separate arguments. The client makes outbound connections; it needs no published container port. See the <a href="/docs/client#install">installation and verification instructions</a> if preparation fails.</p>
<h2 id="reconnect">Automatic reconnect</h2>
<p>If the network drops, the client retries with backoff from 2s to 30s plus jitter (folder sharing: 3s to 30s). Addresses are held for 10 minutes for anonymous tunnels or 24 hours for account tunnels. See <a href="/docs/addresses">addresses and reconnects</a> for the reservation rules.</p>""")

    docs_page("account", "Accounts & reserved names", "Create a free ProxVN account to reserve subdomains, manage tunnels, verify email and recover your password.", f"""
<h1>Accounts &amp; reserved names</h1>
<p class="lead">ProxVN works without an account. A free account lets you <b>reserve subdomains</b> and see and stop your tunnels from the browser, with account-specific limits shown in the Console.</p>
<h2 id="signup">1. Sign up</h2>
<p>Open the <a href="/console/">Console</a>, choose <b>Sign up</b>, and enter a username, email and password.</p>
<p>Registration can be disabled by the administrator. When SMTP is available, the server sends a verification link valid for 24 hours. If the email-verification policy is enabled, unverified regular accounts cannot sign in or use account features; administrators can still sign in. When the policy is off, an unverified account can still be used. If the message is missing, enter your username or email on the sign-in screen and choose <b>Resend verification email</b>. The button waits 60 seconds between requests. If mail is disabled or unavailable, a new message cannot be sent; you can still open an earlier link and refresh your status in the Console.</p>
<h2 id="login">2. Log in from your machine</h2>
<p>In the Console go to <b>Account → API key</b>, copy the command and run it once:</p>
{cmd("proxvn login pvn_xxxxxxxxxxxxxxxx")}
<p>The key is stored in <code>~/.proxvn/config.json</code> (mode 600) and is used when that is the active config file. A <code>proxvn.json</code> beside the binary/in the working directory or <code>PROXVN_CONFIG</code> can take precedence; files are not merged. <code>PROXVN_TOKEN</code> and <code>--token</code> can also override the saved key. See <a href="/docs/client#config">explicit configuration selection</a>. <code>proxvn logout</code> only removes the key in the user config, not environment tokens or keys in other files.</p>
<h2 id="reserve">3. Reserve a subdomain</h2>
<p>In the Console open <b>Subdomains</b> and reserve e.g. <code>myshop</code>. Only your account can use <code>https://myshop.__HTTP_DOMAIN__</code>:</p>
{cmd("proxvn http 3000 --subdomain myshop")}
<div class="callout"><p>Each account has a limit on reserved names and concurrent tunnels (shown in the Console). System names such as <code>www</code>, <code>api</code> and <code>admin</code> are reserved.</p></div>
<h2 id="console">4. Manage from the Console</h2>
<ul><li>Live view of your tunnels, bandwidth and connections.</li><li>Stop a tunnel remotely.</li><li>Rotate your API key if it leaks (the old one stops working immediately).</li><li>View your email and verification status, request another verification message when mail is available, refresh status after following a link, view your profile and change your password. Password changes invalidate existing Console/API sessions.</li></ul>
<h2 id="recovery">5. Email and password recovery</h2>
<p>Choose <a href="/console/#/forgot">Forgot password?</a> on the sign-in screen. When SMTP is available, the server sends a single-use link valid for 30 minutes. The response does not reveal whether an account exists. If SMTP is not configured or mail is temporarily unavailable, the request reports that mail is unavailable; contact the server administrator.</p>
<p>With SMTP enabled, verified mailboxes can receive security notices for unfamiliar-IP sign-ins, password changes/resets, email changes and API-key changes, according to the administrator's alert settings. Announcements are sent only to verified addresses that opted in; their unsubscribe link turns off announcements without suppressing security mail.</p>
<h3 id="profile-api">Email and profile API</h3>
<p>The Console currently shows your email and verification status, can request another link when mail is available, refresh status after verification and change your password. The profile endpoints below require a Console Bearer token. <code>GET /api/profile</code> returns verification status and any pending email address. <code>PUT /api/profile/email</code> accepts <code>email</code> and your current <code>password</code>; working SMTP is required to send its 24-hour confirmation link. The current address remains on the account until you confirm the new one. Open the confirmation link to apply the new email; the link is single-use and expires after 24 hours. Cancel a pending request with <code>DELETE /api/profile/email</code>. The server applies a 60-second resend limit; when SMTP is disabled or unavailable, an email-change or verification request fails and the current address does not change. <code>POST /api/profile/resend-verification</code> requests another message for an unverified account. <code>PUT /api/profile/prefs</code> accepts <code>lang</code> (<code>en</code>/<code>vi</code>) and <code>marketing_opt_in</code>. <code>GET /api/profile/export</code> downloads JSON containing profile data, tunnels and reserved names, but not the password or API key. There is currently no user self-service account-deletion action in the Console or profile API.</p>""")

    docs_page("console", "Console (account dashboard)", "Use the ProxVN Console to manage your own tunnels, reserve web names and protect the private API key that connects your client to your account.", f"""
<h1>Console</h1>
<p class="lead">The <a href="/console/">Console</a> is your account dashboard in a browser. It lets you manage the tunnels connected with your account, reserve available web names and get the private key your client needs. You can choose English or Vietnamese and a light or dark theme.</p>
<p>The Console does not run your app or the client for you. Keep both running on your machine while sharing. Need help with a term? Open the <a href="/docs/glossary">glossary</a>.</p>
<h2 id="users">For users</h2>
<div class="table-wrap"><table>
<tr><th>What you want to do</th><th>Where to look</th></tr>
<tr><td><b>Find or stop your shared app</b></td><td><b>My tunnels</b> lists connections started with your account's API key. Copy the public address to share it. Use <b>Stop</b> to end a connection; stop or change the client too if it tries to reconnect.</td></tr>
<tr><td><b>Choose a web name</b></td><td><b>Subdomains</b> lets you reserve an available name and copy its client command. A subdomain is the name before the main domain, such as <code>myapp</code> in <code>myapp.__HTTP_DOMAIN__</code>. Reservations follow account limits and the server's inactivity policy.</td></tr>
<tr><td><b>Connect the client to your account</b></td><td><b>Account &amp; API key</b> provides your private key and login command. Run that command privately on your own machine. See <a href="/docs/account">account setup</a> for configuration details.</td></tr>
<tr><td><b>Protect your account</b></td><td>Use account settings to change your password or replace an exposed API key. Key replacement invalidates the old key; update the client wherever you saved it. Never paste real keys into a support post or a screenshot.</td></tr>
</table></div>
<h3>Start using your account</h3>
<ol><li>Open the Console and sign in. If registration is available, create an account first.</li><li>Find your account's client login command and run it on the machine where ProxVN is installed.</li><li>Start your app, then run the matching ProxVN command. Your connection should appear under <b>My tunnels</b>.</li><li>When you finish, stop the client and confirm the public link is no longer serving your app.</li></ol>
<p>An account does not make a public link private. Keep authentication enabled in your app, and only share files you intend others to access. Tunnels created without your account key are not associated with your account's list.</p>
<h2 id="admin">For administrators</h2>
<p>An administrator is a person trusted to operate a ProxVN server. This role has additional permissions for accounts, service policy and abuse handling. A regular user manages their own workspace; using the public service does not require administrator access.</p>
<p>If you operate your own server, follow the <a href="/docs/self-host">self-hosting handbook</a> for installation and maintenance. Use separate administrator credentials, grant that role only when necessary and keep configuration secrets private.</p>
<h3 id="readiness">Before sharing</h3>
<ul><li>Check that the local app works before starting a tunnel.</li><li>Confirm the public address opens the intended service, with the intended login protection.</li><li>Check your account's limits before reserving a name or adding connections.</li><li>Leave passwords, account keys and private configuration out of screenshots and shared logs.</li></ul>
<div class="callout"><p>Only enter account credentials on the server you intend to use. Sign out on shared devices. If a key or password is exposed, replace it promptly and review your active tunnels.</p></div>""")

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
<tr><td>HTTP request rate</td><td colspan="2">Per-visitor request and short-burst limits set by the operator</td></tr>
</table></div>
<p>These are software defaults; the operator can change them. See the current account limits in the Console. Request limits reduce some application abuse; they do not protect an Internet connection from a bandwidth-saturating DDoS attack. See <a href="/docs/self-host#ports">network exposure and protection</a> when operating your own server.</p>""")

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
<h2 id="permissions">Permissions</h2>
<p>The default <code>rw</code> permits browsing, downloading, uploading, creating directories, deleting, copying and moving files. Choose <code>r</code> when recipients should only browse and download. <code>rwx</code> currently permits the same file operations as <code>rw</code>; it does not run files or shell commands.</p>
<h2 id="mount">Mount as a network drive</h2>
{pre('''# Windows
net use Z: https://xxxx.__HTTP_DOMAIN__/webdav /user:proxvn *

# macOS: Finder → Go → Connect to Server
https://xxxx.__HTTP_DOMAIN__/webdav

# Linux
sudo apt install davfs2
sudo mkdir -p /mnt/proxvn
sudo mount -t davfs https://xxxx.__HTTP_DOMAIN__/webdav /mnt/proxvn''')}
<p>Replace <code>xxxx</code> with the actual name printed by the client. On Windows, <code>*</code> prompts for the password; on Linux enter the share's username/password when the mount command asks.</p>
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
<tr><td><code>check_local_port</code></td><td>Check a TCP connection to the local app; this does not verify that a UDP service works</td></tr>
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
<p>In 9.x, MCP-created tunnels are anonymous; MCP does not forward the API key saved by <code>proxvn login</code>. Use the regular CLI for account-linked tunnels and reserved names. For a self-hosted server, add <code>"--server", "tunnel.example.com:8882", "--cert-pin", "VERIFIED_SHA256_PIN"</code> after <code>"mcp"</code> in <code>args</code>; see <a href="/docs/self-host#client">how to obtain your server's pin</a>.</p>
<div class="callout warn"><p>Tunnels are public. Only let agents expose development apps, never services holding real data.</p></div>""")

    m.build_server_guide(m)

    docs_page("troubleshooting", "Troubleshooting", "Fix common ProxVN issues: cannot connect, 502 local service errors, changed subdomains, game lag and rate limits.", f"""
<h1>Troubleshooting</h1>
<p class="lead">Find the message you see below and apply its fix. Check in this order: your app on the machine, the ProxVN client, then the network and server.</p>
<h2 id="install">Installation or update problems</h2>
<ul><li><b><code>proxvn</code>: command not found:</b> open a new terminal. On Linux/macOS run <code>export PATH="$HOME/.local/bin:$PATH"</code>; on Windows open a new PowerShell window. A Linux package installs <code>/usr/bin/proxvn</code>.</li><li><b>An old version still runs:</b> <code>command -v proxvn</code> (Linux/macOS) or <code>Get-Command proxvn -All</code> (Windows) shows which copy is used. Keep one installation method per machine.</li><li><b>Check for a newer release:</b> <code>proxvn update --check</code>; install it now with <code>proxvn update</code>. For a Linux package use <code>sudo apt update &amp;&amp; sudo apt install --only-upgrade proxvn</code> or <code>sudo dnf upgrade --refresh proxvn</code>.</li><li><b>apt reports a signature error (NO_PUBKEY):</b> download the key again as shown in <a href="/docs/client#linux-packages">Linux packages</a>.</li></ul>
<h2 id="502">"Local service is not responding" (502)</h2>
<p>The tunnel is connected, but your app isn't running or listens on a different port. Check with <code>curl http://localhost:3000</code>. If the app only listens on a LAN IP, use <code>--host</code>.</p>
<h2 id="404">"Tunnel offline" (404)</h2>
<p>No client currently holds that subdomain: the ProxVN window was closed or the client is reconnecting. Start it again.</p>
<h2 id="connect">Cannot connect to the server</h2>
<ul><li>Make sure outbound TCP port <code>__TUNNEL_PORT__</code> isn't blocked (some corporate networks block it).</li><li>Run <code>proxvn version</code> and update using the commands on the <a href="/download">installation page</a>; 9.x requires matching upgraded clients and server.</li><li>"Server certificate changed": stop and verify the new SHA-256 fingerprint with the operator through a trusted channel. For a confirmed self-hosted rotation, update an explicit/configured pin or remove only that host:port entry from <code>~/.proxvn/known_servers.json</code>. For the official service, the client reloads the published pins from <code>/api/public/connection</code> once before failing; if the warning remains, check the <a href="/about">service status</a> instead of overriding it. Do not bypass the warning with <code>--insecure</code>.</li></ul>
<h2 id="subdomain">My subdomain changed to a random one</h2>
<p>The name is in use, reserved by another account, a system name, or shorter than 3 characters. <a href="/docs/account">Reserve it</a> to keep it permanently.</p>
<h2 id="limit">"Too many tunnels" or "rate limit"</h2>
<p>Anonymous tunnels use a per-IP cap (default 20); account tunnels use a separate per-account cap (default 10). The Console shows current account limits, which are not necessarily higher. Registration and visitor rate limits are separate abuse controls.</p>
<h2 id="vite">Vite / Next.js "Invalid Host header"</h2>
<p>ProxVN sends <code>Host: localhost:PORT</code> to your app, so most dev servers work as-is. If yours still refuses, set <code>server.allowedHosts: true</code> (Vite) or read <code>X-Forwarded-Host</code> for the public hostname.</p>""")

    # ------------------------------------------------------------------ download
    bc, bc_ld = breadcrumb([("Install", None)])
    page("download.html", "Install ProxVN – Windows, macOS, Linux, Android", "Install ProxVN with the command for your operating system, verify the client and connect your running app. Separate instructions for your own server.", f"""<div class="container prose" style="padding:40px 16px 64px;max-width:900px">
{bc}<h1>Install ProxVN</h1>
<p class="lead">Choose your operating system and run its installation command in a terminal. Install the client on the machine that can reach your app. You do not need to install a server to use the official public service.</p>
<h2 id="client-install">1. Install the client</h2>
<div class="install" data-tabs data-os style="margin-bottom:28px">
  <div class="tabs" role="tablist"><button class="tab" role="tab" data-tab="linux">Linux</button><button class="tab" role="tab" data-tab="mac">macOS</button><button class="tab" role="tab" data-tab="win">Windows</button><button class="tab" role="tab" data-tab="android">Android / Termux</button></div>
  <div data-panel="linux"><p>For Linux x86-64 or ARM64. You need <code>curl</code>, trusted HTTPS certificates and <code>sha256sum</code> (or <code>shasum</code>). On Ubuntu/Debian, install prerequisites if missing:</p>{pre("sudo apt-get update\nsudo apt-get install -y curl ca-certificates coreutils")}
  {cmd("curl -fsSL https://__SITE_DOMAIN__/install.sh | sh")}<p>For a normal user, the installer uses <code>~/.local/bin</code>. When run as root, it uses <code>/usr/local/bin</code>. Read the destination it prints.</p>
  <p><b>Or use your package manager.</b> The signed ProxVN repository installs <code>/usr/bin/proxvn</code> for every user and upgrades it automatically through <code>proxvn-package-update.timer</code>. Debian, Ubuntu, Mint, Pop!_OS:</p>{pre('curl -fsSL https://proxvn.io.vn/bin/apt/proxvn-archive-keyring.gpg | sudo tee /usr/share/keyrings/proxvn-archive-keyring.gpg >/dev/null\necho "deb [signed-by=/usr/share/keyrings/proxvn-archive-keyring.gpg] https://proxvn.io.vn/bin/apt stable main" | sudo tee /etc/apt/sources.list.d/proxvn.list >/dev/null\nsudo apt update && sudo apt install proxvn')}
  <p>Fedora, RHEL, Rocky Linux, AlmaLinux:</p>{pre('sudo curl -fsSLo /etc/yum.repos.d/proxvn.repo https://proxvn.io.vn/bin/rpm/proxvn.repo\nsudo dnf install proxvn')}
  <p>openSUSE, <code>.deb</code>/<code>.rpm</code> files and update controls: <a href="/docs/client#linux-packages">Linux packages</a>.</p></div>
  <div data-panel="mac" hidden><p>For Intel and Apple Silicon Macs. The installer uses the system's <code>curl</code> and <code>shasum</code> to install the correct build:</p>{cmd("curl -fsSL https://__SITE_DOMAIN__/install.sh | sh")}<p>In your normal user account it installs into <code>~/.local/bin</code>. Read the reported directory and follow the PATH check below.</p></div>
  <div data-panel="win" hidden><p>For Windows x86-64. Open PowerShell in your own user account and run:</p>{cmd("irm https://__SITE_DOMAIN__/install.ps1 | iex", "PS>")}<p>The installer saves <code>proxvn.exe</code> in <code>%LOCALAPPDATA%\\ProxVN</code> and adds that directory to your user PATH. Open a new PowerShell window before the next step. An organization-managed device may require administrator assistance if scripts are blocked.</p></div>
  <div data-panel="android" hidden><p>For Android ARM64 with Termux. Run these commands inside Termux, without sudo:</p>{pre("pkg update\npkg install curl coreutils\ncurl -fsSL https://__SITE_DOMAIN__/install.sh | sh")}<p>The client is installed into Termux's <code>$PREFIX/bin</code>. Android battery-saving or background restrictions may interrupt a running tunnel.</p></div>
</div>
<p>The installer detects the supported operating system and processor and checks the client file against a SHA-256 checksum from the same HTTPS source before installing it. A checksum detects a mismatched file; it is not an independent publisher signature. To read the script first and understand each step, use the <a href="/docs/client#install">client handbook</a>.</p>
<h2 id="verify">2. Check the installed command</h2>
{cmd("proxvn version")}
<p>You should see the installed version. If the command is not found on Linux/macOS and the reported destination was <code>~/.local/bin</code>, add it to this terminal's PATH and check again:</p>
{pre('export PATH="$HOME/.local/bin:$PATH"\ncommand -v proxvn\nproxvn version')}
<p>PATH is the list of directories your terminal searches for commands. To keep the setting, add that export line to the startup file for your shell. On Windows, reopen PowerShell; if needed, run the installed command directly:</p>
{cmd('& "$env:LOCALAPPDATA\\ProxVN\\proxvn.exe" version', "PS>")}
<p>If another version still runs, use <code>command -v proxvn</code> on Linux/macOS or <code>Get-Command proxvn -All</code> in PowerShell to find the older installation.</p>
<h2 id="first-link">3. Connect a running app</h2>
<p>Start your app first. If it works in a browser at <code>http://localhost:3000</code>, leave it running, open another terminal and run:</p>
{cmd("proxvn http 3000")}
<p>Copy the public HTTPS address printed by ProxVN and test it from another device or mobile data. Replace <code>3000</code> with your app's actual port. Keep the app, client and machine online; press <code>Ctrl+C</code> in the client terminal to stop sharing.</p>
<p>A fresh official client uses <code>tunnel.proxvn.io.vn:8882</code> by default. Installing from another website does not automatically change that built-in server. Existing configuration and command-line options can select a different server; follow the <a href="/docs/client#self-host">private-server client instructions</a> if that is your intention.</p>
<h2 id="account">4. Attach your account when needed</h2>
<p>You can try a guest tunnel when server policy allows it. To manage a tunnel in your account or request a reserved web name, sign in to the <a href="/console/">Console</a>, copy your private API key and replace the placeholder below on your own machine:</p>
{cmd("proxvn login YOUR_PRIVATE_API_KEY")}
<p>Never publish your real key. The login command saves it locally; it does not test it against the server. Stop and restart your tunnel, then confirm it appears in the Console under <b>My tunnels</b>. If another configuration file or environment token is selected, follow the <a href="/docs/client#config">configuration precedence guide</a>. Complete email verification if the server requests it.</p>
<p>Continue with the <a href="/blog/run-client">step-by-step client walkthrough</a> or the <a href="/docs/client">full client handbook</a> for other modes, persistent setup, updates and troubleshooting. To update the client, stop it and rerun the installer for your operating system, then check <code>proxvn version</code> again.</p>
<div class="ad-slot" data-ad="docs_bottom"></div>
<div class="sponsor" style="margin-top:20px"></div>
<div class="callout" data-donate-box hidden style="margin-top:20px"><strong>ProxVN is free to use.</strong> If it saves you time, you can <a href="#" data-donate rel="noopener noreferrer" target="_blank">support server hosting costs →</a></div>
<h2 id="server-install" style="margin-top:40px">Your own server: a separate installation</h2>
<p>Only do this if you want to operate the relay yourself. You need an Ubuntu/Debian server with systemd, sudo access, a domain you control and correctly configured DNS and firewall rules. Hosting and domain costs are yours. Read the <a href="/blog/self-host-server">complete server walkthrough</a> before running the installer on that server, including installing curl, CA certificates and less to read the script.</p>
<p>Replace <code>example.com</code> with your own domain. This installs and configures server software; it is not the client installation command:</p>
{pre("curl -fsSL https://proxvn.io.vn/install-server.sh -o /tmp/proxvn-install-server.sh\nsudo bash /tmp/proxvn-install-server.sh --domain example.com --source https://proxvn.io.vn")}
<p>To review the script beforehand, inspect <code>/tmp/proxvn-install-server.sh</code> with <code>less</code> after downloading. The server installer verifies its downloaded bundle using SHA-256 before replacing installed files. Follow the <a href="/docs/self-host">server handbook</a> for certificates, connecting clients, backups and safe upgrades.</p>
</div>""", active="/download", jsonld=[bc_ld])

    # ------------------------------------------------------------------ blog
    guides = m.guide_posts()
    posts = [
        ("proxvn-vs-ngrok", "ProxVN vs ngrok: which free tunnel should you use?", "A practical comparison of ProxVN and ngrok's free plan: warning pages, TCP/UDP, reserved names, limits and self-hosting.", "2026-11-30"),
        ("public-localhost-ra-internet", "5 ways to expose localhost to the Internet (and which to pick)", "Port forwarding, a VPS reverse proxy, Cloudflare Tunnel, ngrok and ProxVN: pros and cons of each way to put a local app online.", "2026-11-30"),
    ]
    all_posts = [(g["slug"], g["title"], g["desc"], "2026-12-01") for g in guides] + posts
    cards = "".join(f'<a class="card" href="/blog/{s}"><span class="pill">{d}</span><h3 style="margin-top:10px">{html.escape(t)}</h3><p>{html.escape(ds)}</p></a>' for s, t, ds, d in all_posts)
    bc, bc_ld = breadcrumb([("Blog", None)])
    page("blog/index.html", "ProxVN Blog – Tunnels, webhooks and self-hosting", "Articles about tunnels, webhook testing, game servers, self-hosting and web development tips from the ProxVN team.",
         f'<div class="container" style="padding:40px 16px 64px">{bc}<h1>Blog</h1><p class="lead">End-to-end walkthroughs for installing the client, publishing localhost and hosting your own VPS server. Copy the commands, check each result and use the VI button for the matching Vietnamese guide.</p><div class="grid grid-2">{cards}</div><div class="ad-slot" data-ad="docs_bottom"></div><div class="sponsor" style="margin-top:20px"></div><div class="callout" data-donate-box hidden style="margin-top:20px"><strong>ProxVN is free to use.</strong> If it saves you time, you can <a href="#" data-donate rel="noopener noreferrer" target="_blank">support server hosting costs →</a></div></div>',
         active="/blog/", jsonld=[bc_ld])

    def post(slug, title, desc, date, content):
        bc, bc_ld = breadcrumb([("Blog", "/blog/"), (title, None)])
        ld = {"@context": "https://schema.org", "@type": "BlogPosting", "headline": title, "description": desc, "datePublished": date,
              "dateModified": date, "inLanguage": "en", "author": {"@type": "Organization", "name": "ProxVN"},
              "image": SITE + "/assets/img/og.png", "mainEntityOfPage": SITE + "/blog/" + slug}
        page(f"blog/{slug}.html", title, desc,
             f'<div class="container" style="padding:40px 16px 64px"><article class="prose" style="margin:0 auto">{bc}<h1>{html.escape(title)}</h1><p class="meta">Published {date} · ProxVN</p>{content}<div class="ad-slot" data-ad="docs_bottom"></div><div class="sponsor" style="margin-top:20px"></div><div class="callout" data-donate-box hidden style="margin-top:20px"><strong>ProxVN is free to use.</strong> If it saves you time, you can <a href="#" data-donate rel="noopener noreferrer" target="_blank">support server hosting costs →</a></div></article></div>',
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

    for guide in guides:
        post(guide["slug"], guide["title"], guide["desc"], "2026-12-01", guide["content"])

    # ------------------------------------------------------------------ legal
    wrap = lambda bc, inner: f'<div class="container" style="padding:40px 16px 64px"><article class="prose" style="margin:0 auto">{bc}{inner}</article></div>'
    bc, bc_ld = breadcrumb([("About", None)])
    page("about.html", "About ProxVN", "ProxVN is an open-source tunneling project that makes exposing local apps to the Internet fast, free and safe.", wrap(bc, """
<h1>About ProxVN</h1>
<p class="lead">ProxVN is an open-source tunneling project. Our goal: sharing a demo, testing a webhook or hosting a game with friends should take one command — no routers, dynamic IPs or server setup.</p>
<h2>How it's funded</h2>
<p>The public server is supported by ads on this website (never inside your tunnels), sponsors and community donations. Reliability comes first: limits exist only to keep the service fair and stable for everyone.</p>
<h2 id="abuse">Report abuse</h2>
<p>Phishing, malware distribution, illegal content and attacks on other systems are strictly prohibited. If you find a <code>*.__HTTP_DOMAIN__</code> link that violates these rules, email the link and a short description to <a data-abuse-email href="mailto:abuse@__SITE_DOMAIN__">abuse@__SITE_DOMAIN__</a>. The operator reviews reports and may disable the connection or restrict access. Review times vary; sending a report does not automatically block a link.</p>
<h2>Contact</h2>
<p>Email: <a data-contact-email href="mailto:contact@__SITE_DOMAIN__">contact@__SITE_DOMAIN__</a> · Source: <a href="https://github.com/hoangtuvungcao/proxvn_tunnel_full" rel="noopener">GitHub</a></p>
<h2>Featured on</h2>
<p><a href="https://launchbuff.com/products/proxvn-l78kx9" target="_blank" rel="noopener noreferrer" title="Featured on LaunchBuff"><img src="https://launchbuff.com/badge-featured-dark.svg" alt="Featured on LaunchBuff" width="256" height="80" loading="lazy" decoding="async"></a></p>"""), jsonld=[bc_ld])

    bc, bc_ld = breadcrumb([("Privacy", None)])
    page("privacy.html", "Privacy Policy – ProxVN", "ProxVN privacy policy: what data we collect, cookies, advertising and your rights.", wrap(bc, """
<h1>Privacy Policy</h1>
<p class="meta">Last updated: December 1, 2026</p>
<h2>1. Data we collect</h2>
<ul><li><b>When you use a tunnel:</b> connecting IP address, connection time, protocol, assigned subdomain/port and total traffic volume. We use this to operate the service, prevent abuse and produce statistics. We do <b>not</b> store the content of your traffic.</li>
<li><b>When you create or use an account:</b> username, email, bcrypt password hash, API key, role, email-verification status, language/news preferences, sign-in IP history and optional profile details you choose to provide (display name and avatar). Avatars are kept with the account and served through authenticated account routes; uploaded images are decoded and re-encoded by the server. We do not ask for a date of birth, phone number, home address or government ID for a standard account. Verification/reset links use single-use tokens whose hashes are stored in the database. When you request an email change, the current address stays on the account until the new address is verified; the pending address is stored until it is confirmed or cancelled.</li>
<li><b>When you visit this website:</b> hosting/network infrastructure may record access logs according to its configuration. Fonts use the device's installed system fonts; the site does not load Google Fonts.</li></ul>
<h2>2. Cookies and advertising</h2>
<p>When enabled and configured by the administrator, public pages load Google AdSense and/or Google Analytics. Those services may use cookies and process visit data under their own policies. You can manage personalised ads at <a href="https://adssettings.google.com" rel="noopener">Google Ads Settings</a> or <a href="https://www.aboutads.info" rel="noopener">aboutads.info</a>. Applicable consent-management requirements must be configured by the operator; the application's readiness report does not certify them.</p>
<p>The site and Console use browser local storage for preferences; the Console also stores its login session there. The Console contains no ads or third-party tracking scripts.</p>
<p>When SMTP is configured, the mail provider processes recipient addresses and message contents for verification, recovery and enabled security alerts. Security notices may include the sign-in IP and browser user agent. Announcements require a verified address and opt-in; use their unsubscribe link to stop announcements.</p>
<h2>3. Retention and sharing</h2>
<p>The application does not enforce a universal 30-day log-retention period: infrastructure logs follow operator settings. Account sign-in IPs unused for over 180 days are pruned when that account next signs in. Account data persists until removed, and automatic database backups default to seven days when enabled. Hosting, network and configured mail/analytics/advertising providers process data needed for those services. We do not sell personal data; legally required disclosures may also be made.</p>
<h2>4. Your choices and rights</h2>
<p>In the Console, you can currently view your email and verification status, request another verification message, refresh verification status and change your password. Other profile actions require an authenticated profile API Bearer token: <code>PUT /api/profile/display-name</code> sets the display name; <code>POST/GET/DELETE /api/profile/avatar</code> uploads, views or removes the avatar; <code>PUT /api/profile/prefs</code> changes language and optional announcements; <code>PUT /api/profile/email</code> requests an email change (effective only after confirmation at the new address), while <code>DELETE /api/profile/email</code> only cancels a pending request; and <code>GET /api/profile/export</code> downloads the account-data export. There is currently no self-service account-deletion route or action in the Console or profile API. Contact <a data-contact-email href="mailto:contact@__SITE_DOMAIN__">the service operator</a> to request account deletion or ask about access, correction or other rights available under laws that apply to you. Infrastructure logs and database backups follow their configured retention periods.</p>
<p>This notice describes the application's current behavior; it is not a legal determination or a guarantee of compliance. Privacy obligations depend on who operates the service, where users are located, and how data and third-party services are used. A public-service operator or self-host operator must publish its own accurate legal identity and contact details, purposes and lawful basis, processor and transfer information, retention periods, and process for handling rights requests, as applicable.</p>"""), jsonld=[bc_ld])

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
