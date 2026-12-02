# Changelog

## 9.1.5 — 2026-12-02 — CDN-safe download caching

Compatible with every 9.x client and server (same tunnel protocol).

### Server
- Downloads under `/bin/` are now cached by mutability. Versioned and content-addressed files (`releases/<ver>/`, `apt/pool/`, `by-hash/`, versioned `.rpm`, hashed RPM metadata) stay cacheable for a year; names whose content changes with each release (installer binaries, `InRelease`, `Packages`, `repomd.xml`, keys, `*latest*` aliases) are `no-cache`. Previously every name was `max-age=3600`, so Cloudflare kept serving the old APT/DNF indexes for up to an hour after a release, and an installer could fetch a cached binary that no longer matched the fresh `SHA256SUMS`.

## 9.1.4 — 2026-12-02 — Unified docs & console CSP fix

Compatible with every 9.x client and server (same tunnel protocol).

### Docs
- Every docs page (English and Vietnamese) now follows one frame: title, one-sentence lead, a "Use it when / You need / You get" summary card, an automatic table of contents, consistently numbered sections and the same help box. The site build fails when a page breaks the frame, and `scripts/tests/test_docs_frame.py` guards it.
- CLI reference adds `proxvn update`, `--discovery-url` and an environment-variable table; Troubleshooting gains a lead and an install/update section; Quick start links the Linux packages.
- Corrected pages that still described a certificate pin built into the client; pins come from the HTTPS discovery endpoint.

### Web
- One dark style for every command block: one-line commands inside install tabs were white while multi-line blocks were dark. Long commands wrap instead of being cut off, and the copy button no longer leaves an empty band above the code.
- Docs pages had no side margin on phones (`.docs` padding overrode the container gutter).

### Server
- The Console CSP allows the Cloudflare Web Analytics beacon that the CDN injects, removing the CSP violation logged on every Console visit.

## 9.1.3 — 2026-12-02 — Linux packages & installer fixes

Compatible with every 9.x client and server (same tunnel protocol).

### Linux packages (APT, DNF, zypper)
- New signed `.deb` and `.rpm` packages for x86-64 and ARM64, served from `https://proxvn.io.vn/bin/apt` and `/bin/rpm` (Debian, Ubuntu, Mint, Pop!_OS, Fedora, RHEL, Rocky, AlmaLinux, openSUSE). Install with `apt`, `dnf` or `zypper`, or from a downloaded package file, which registers the repository itself.
- Real automatic updates for packaged installs: `proxvn-package-update.timer` checks every six hours and upgrades only the `proxvn` package, only from the ProxVN repository, waiting for the package-manager lock. Opt out with `PROXVN_AUTO_UPDATE=false` in `/etc/default/proxvn` or by disabling the timer; an administrator's choice survives upgrades.
- A packaged client never replaces `/usr/bin/proxvn` itself (which would desynchronise dpkg/rpm); `proxvn update` points to the package manager instead, while `proxvn update --check` still reports new releases.
- `scripts/linux-packages.py` builds the packages with a pinned nfpm and writes the repositories without distribution tools: APT indexes are published by hash (CDN-safe), RPM metadata uses content-addressed files, and published versions are immutable. `build-all.sh` runs it when a signing key exists.

### Installer
- `install.ps1` is ASCII-only, so `powershell -File install.ps1` works on Windows PowerShell 5.1 (UTF-8 text without a BOM was read as ANSI and broke string literals). Messages follow `PROXVN_LANG` or the Windows culture (Vietnamese or English).

### Docs
- Client guide: new Linux packages section; the update section now describes automatic updates on every platform. Download pages list the package-manager option.

## 9.1.2 — 2026-12-02 — Brand icons, SEO & Console fixes

### Brand & Icons
- Replaced remaining legacy Windows `.ico` and `rsrc_windows.syso` resources for both client and server binaries with the canonical monochrome black ProxVN mark, and added multi-size `/favicon.ico` (`48x48`, `32x32`, `16x16`) with stable unversioned icon/manifest URLs.

### Web & Security
- Deferred Google Analytics loader to `5800 ms` with improved AdBlock re-enable detection, added `COOP` and `HSTS` preload headers, LRU caching, full admin/blog pagination, and TOTP 2FA support.

## 9.1.1 — 2026-12-01 — Console

### Fixed
- Account page: display name and profile picture were saved but never shown again. A leftover second `loadProfile` declaration (after an early `return`) was hoisted over the real one; the Console CSP also blocked the `blob:` images used to show private avatars. The profile is now loaded at sign-in, so the name and picture appear on every page.

### Console
- Account split into sub-pages with tabs: Profile (picture with preview and drag-and-drop, display name, verification), Email & preferences, Security & API key (with quick commands, including SSH), Data & privacy.
- New user Overview (default after sign-in): live KPIs with limits, "Start a tunnel" with client and SSH tabs filled in for this server, live tunnels, reserved names and guides.
- New admin Activity page backed by `/api/admin/events`: tunnels opened/closed/refused/stopped and IP blocks (in-memory, last 500, repeated events grouped), with search, filters, hourly counters and one-click IP blocking.
- System overview adds top tunnels by traffic, top source addresses, an SSH gateway panel and recent events; All tunnels adds source (client / SSH / anonymous SSH) and traffic-sort filters.
- Motion and stability: page-enter animation, skeleton loaders, counting KPIs, highlighted new rows, offline banner, polling paused in hidden tabs; all motion respects `prefers-reduced-motion`.

## 9.1.0 — 2026-12-01

Compatible with every 9.x client and server (same tunnel protocol). Upgrading the
server enables the SSH gateway only when it is configured; clients pick up 9.1.0
through the normal background update.

### SSH gateway
- New zero-install tunnels with the stock OpenSSH client: `ssh -p 443 -R0:localhost:3000 tunnel.example.com` (HTTP) or `tcp@…` (TCP). Enable with `SSH_ON_HTTPS=true` (shared HTTPS port, on by default for new installer setups) and/or a dedicated `SSH_GATEWAY_PORT`.
- Anonymous SSH tunnels run under a strict policy: 60 min lifetime, 2 per IP, bandwidth and traffic quota, random subdomain/port only, and a click-through safety page for browser visitors (anti-phishing, `noindex`). Sessions with an API key (`pvn_KEY@host`, or `login@host` to be prompted) have none of these limits and may choose a subdomain with `-R name:80:localhost:3000`.
- Only remote forwarding is accepted; local/dynamic forwarding, shell, exec and sftp are refused. Repeated invalid API keys block the source IP.
- `SSH_ON_HTTPS=true` accepts `ssh -p 443` on the HTTPS port (protocol detection), for networks that only allow web traffic. HTTP and TLS tunnels share that port and use no public TCP port.
- Pinggy-style options after the host: basic auth `b:`, bearer key `k:`, IP allowlist `w:`, header rules `a:`/`u:`/`r:`, CORS `co`, `x:xff`, `x:localtls` for local HTTPS apps, `x:passpreflight`, `x:nolog`, `qr`.
- Live request log in the ssh terminal, QR code of the URL, and a web inspector through `-L4300:localhost:4300`.
- `tls@` end-to-end TLS tunnels relayed by SNI (API key required).
- Visitor safety page and web inspector: ProxVN branding, light/dark themes, subtle motion that respects `prefers-reduced-motion`; live inspector badge and highlighted new requests.
- New docs page `/docs/ssh` (EN/VI) with commands filled in for each server (port, host, key fingerprint), an SSH row in Quick start, a self-host section, SSH status in Console → System, and SSH enabled on port 443 for new `install-server.sh` installs.

### Self-hosted certificate rotation
- Clients connecting to a self-hosted `--server tunnel.example.com:8882` without `--cert-pin` now fetch authenticated certificate pins from the server's own website (`https://tunnel.example.com` or `https://example.com` + `/api/public/connection`, verified HTTPS). Only pins are taken, and only when the published tunnel address matches the chosen server. Certificate rotation and VPS moves no longer need a new client or manual pin edits; without a reachable website the previous trust-on-first-use behaviour applies.
- Self-host docs and the installer summary recommend discovery instead of distributing a fixed pin; `docs/UPDATES.md` describes server moves and certificate rotation.

### Documentation
- README (EN/VI) rewritten around three ways to start (client, plain `ssh`, own server), with SSH screenshots, a security and stability section and an updated architecture diagram.
- `docs/DDOS_REVIEW.md` covers the SSH gateway's abuse controls; `docs/OPERATIONS.md` gains SSH and certificate-rotation incident checks.

### DDoS and resource hardening

- Bound HTTP, API and transport limiter memory; normalize mapped IPv4 and group IPv6 rate budgets by `/64` without broadening exact-address administrator blocks.
- Reject excess TCP/TLS work before creating handlers; cap active HTTP requests, public TCP streams and UDP flows. Apply visitor rate limits to every public HTTP route, including unknown hosts and redirects.
- Share API concurrency and password-processing admission across endpoints; bound JSON bodies and API body arrival time while preserving tunnel uploads, SSE and WebSockets.
- Validate and sanitize proxy identity headers; reject ambiguous forwarded identities and forged local/Cloudflare identities. Harden the installer's optional nginx bridge.
- Separate UDP authentication-work and authenticated throughput budgets so invalid/replayed datagrams cannot consume another tunnel's quota. Keep packet rates within the existing bounded replay window.
- Close rejected SSH forwards promptly, serialize registration with teardown and release ephemeral public ports on disconnect so reconnect churn cannot leak tunnel resources.
- Refresh compatible JWT, compression, networking and rate-limiter dependencies, and document vetted scanner false positives at their individual trust boundaries.
- Update Goldmark to v1.7.17 to address the reachable XSS advisory GO-2026-5320 found by the final vulnerability scan.

### Updates
- Add HTTPS-origin, SHA-256-verified release staging for clients and servers, limited to compatible same-major releases.
- Background checks stage without replacing live client processes or restarting server tunnels; managed systemd activation waits for a stopped/start boundary and confirms local health before retaining the new release.
- Add explicit status/check/stage/apply/confirm/recover/rollback controls, private updater state, installer `--no-auto-update` and maintenance-only `--restart` behavior. Docker automatic updates remain disabled by design.
- Add an immutable all-platform release manifest and deterministic web archive publisher checks. Native Ubuntu/Windows/macOS tests and cross-compilation checks are release evidence; Android remains compile-only here.

## 9.0.0 — 2026-12-01

### Upgrade requirements
- Upgrade the server and every HTTP, TCP and UDP client together to matching 9.x releases. Registration rejects 8.x and unversioned peers because data callbacks and UDP authentication have changed.
- Existing Console/API sessions must sign in again. Preserve the database, certificates and JWT secret; check email uniqueness and any old Docker container-local data before upgrading. See [the migration runbook](docs/OPERATIONS.md#security-release-migration).

### Security and stability
- Bind HTTP/TCP data callbacks to their owning tunnel session; authenticate UDP direction, routing metadata and timestamps, with replay protection. UDP peers need clocks synchronized within 30 seconds.
- Revalidate account roles and password-bound session credentials; protect the last administrator, harden CORS/Origin handling, and enforce normalized email uniqueness.
- Confine shared files with a filesystem root, require write preconditions for file editing, protect private database/secrets, and verify installer checksums and archive paths.
- Fix reconnect races, resource cleanup, queue bounds and graceful shutdown; persist Docker database and generated secrets under the mounted data directory.
- Update the Go requirement to 1.26.11 and refresh affected dependencies; document the remaining G104 unchecked-error backlog in the production review.

### Accounts, Console and website
- Add optional SMTP verification, password recovery and configurable security alerts, plus admin mail status and test delivery. Gmail App Passwords and other authenticated SMTP relays are supported; SMTP is disabled by default.
- Improve admin user management, mobile layouts, save/error states, SEO/ads readiness and IndexNow submission. Readiness does not certify search indexing, advertising approval or revenue.
- Refresh the brand assets and synchronize English/Vietnamese CLI, account, sharing and self-host documentation with the implementation.

## 8.0.0 — 2026-11-30

### Highlights
- **Streaming HTTP tunnels**: requests are reverse-proxied over pooled data streams — WebSockets, SSE and multi-GB uploads work with constant memory (previously whole bodies were buffered and JSON-encoded).
- **Smart port pool**: random allocation that skips ports used by other services on the host (`/proc/net` + bind check) plus `PORT_EXCLUDE`.
- **Accounts for CLI users**: `proxvn login <api-key>`, reserved subdomains, per-account limits, self-service Console.
- **Role-based Console** (`/console/`) replacing the old dashboards: live system metrics over WebSocket, all tunnels with disconnect/IP-block, users, security & ports, ads/SEO/policy settings.
- **New website**: English at `/`, Vietnamese at `/vi/`, documentation, blog, legal pages, SEO (hreflang, JSON-LD, sitemap, OG images), AdSense/sponsor slots managed from the Console.
- **Friendlier CLI**: guided setup when run without arguments, `proxvn http|tcp|udp|share <…>`, English/Vietnamese UI, MCP server (`proxvn mcp`), automatic certificate pinning (built-in pins + trust-on-first-use).
- **Resilience**: addresses survive client restarts (`~/.proxvn/sessions.json`) and server crashes (reservations persisted every 2 min); 10 min hold for guests, 24 h for accounts; idle reserved names released after 90 days.
- **One-command production install** (`install-server.sh`): hardened systemd unit, kernel tuning (BBR), swap, journald limits, nginx bridge only when nginx owns :80.
- **Static builds**: pure-Go SQLite, no cgo — one binary per platform runs anywhere.

### Security
- Random JWT secret and admin password instead of public defaults.
- Admin WebSocket requires an admin token and same-origin.
- Visitor IP derived only from trusted hops (Cloudflare ranges, local nginx); spoofed headers stripped.
- Handshake deadlines, control-write deadlines, accept-loop backoff, panic recovery.
- Strict CSP for the Console, HSTS/nosniff/frame options for the site, TLS ≥ 1.2, internal ports bound to loopback, `/metrics` loopback-only.

### Fixes
- Clients sharing a hostname no longer kick each other off; concurrent registrations can no longer share an ID.
- HTTP tunnels no longer consume a public port.
- User IDs normalised (delete/update by ID works); reservation expiry stored in UTC.
- Client TUI timer leak, legacy HTTP transport leak, per-packet UDP goroutines, abandoned outbound UDP sessions.
- `ip_local_port_range` no longer overlaps the tunnel range.
