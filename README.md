<p align="center"><img src="src/frontend/assets/img/icon-192.png" width="88" alt="ProxVN"></p>
<h1 align="center">ProxVN</h1>
<p align="center"><b>The free, stable ngrok alternative.</b><br>Expose localhost to the Internet over HTTPS, TCP and UDP — one binary, no sign-up.</p>
<p align="center"><a href="https://proxvn.io.vn">Website</a> · <a href="https://proxvn.io.vn/docs/">Docs</a> · <a href="https://proxvn.io.vn/download">Download</a> · <a href="https://proxvn.io.vn/console/">Console</a> · <a href="README.vi.md">Tiếng Việt</a></p>

---

## Quick start

```bash
# Linux / macOS / Android (Termux)
curl -fsSL https://proxvn.io.vn/install.sh | sh

# Windows (PowerShell)
irm https://proxvn.io.vn/install.ps1 | iex
```

```bash
proxvn                      # guided setup — no flags to remember
proxvn http 3000            # → https://<id>.proxvn.io.vn
proxvn http 3000 --subdomain myshop
proxvn tcp 22               # SSH / RDP / databases → tunnel.proxvn.io.vn:<port>
proxvn udp 19132            # game servers
proxvn share ./folder       # password-protected web + WebDAV share
proxvn login <api-key>      # link tunnels to your account (reserved names)
proxvn mcp                  # MCP server for Claude Code, Cursor, …
proxvn lang vi              # Vietnamese CLI
```

## Screenshots

<p align="center"><img src="docs/images/landing.png" alt="Website" width="860"></p>

| Console — system overview (admin) | Console — all tunnels |
|---|---|
| <img src="docs/images/console-system.png" alt="Console — system overview (admin)"> | <img src="docs/images/console-tunnels.png" alt="Console — all tunnels"> |

<p align="center"><img src="docs/images/console-mine.png" alt="Console — my tunnels (user)" width="640"><br><sub>Console — my tunnels (user)</sub></p>

## Features

| | |
|---|---|
| **HTTPS tunnels** | Streamed end-to-end: WebSockets, SSE, long polling, multi-GB uploads. Constant memory per request. |
| **TCP & UDP** | Random public ports that never collide with other services on the host. UDP is AES-GCM encrypted. |
| **Folder sharing** | Web UI + WebDAV with generated password and r / rw / rwx permissions. |
| **Accounts** | Free accounts reserve subdomains, see/stop tunnels in the Console, higher limits. |
| **MCP** | `proxvn mcp` exposes `start_tunnel`, `list_tunnels`, `stop_tunnel`, … to AI agents. |
| **Console** | Role-based web console: user workspace + admin (live metrics, all tunnels, users, IP blocks, ports, ads/SEO/policy). |
| **Security** | TLS 1.2+, certificate pinning, per-IP / per-account limits, visitor rate limiting, IP blocklist, hardened systemd unit. |
| **Bilingual** | Website, Console, CLI and tunnel error pages in English (default) and Vietnamese. |

## Self-host a server

```bash
curl -fsSL https://proxvn.io.vn/install-server.sh | sudo bash -s -- --domain example.com
```

Cloudflare DNS: `A @` and `A *` → server IP (**proxied**), `A tunnel` → server IP (**DNS only**), SSL/TLS mode **Full**.
The installer creates a sandboxed systemd service, tunes the kernel, excludes ports already used on the host, and adds an nginx bridge only if nginx already owns port 80.
Full guide: [docs/self-host](https://proxvn.io.vn/docs/self-host) · configuration reference: [`.env.server.example`](.env.server.example).

Docker alternative: `cp .env.server.example .env && docker compose up -d`.

## Architecture

```
visitor ──HTTPS──▶ Cloudflare ──▶ :443  ProxVN server ──┐
visitor ──TCP/UDP────────────────▶ :10000-20000 ─────────┤ data streams (TLS)
                                                          ▼
                          :8882 control (TLS) ◀── proxvn client ──▶ localhost:3000
```

* One Go binary serves the website, Console, API and all tunnels; static assets are pre-gzipped in memory.
* HTTP traffic is reverse-proxied over per-request data streams (pooled, TLS session resumption) — no buffering.
* SQLite (pure Go, WAL) for accounts/settings with daily online backups; tunnel state lives in memory.

## Build from source

```bash
./build-all.sh                 # all platforms (static, no cgo) + web bundle + checksums
python3 scripts/build-site.py  # regenerate the website (EN at /, VI at /vi/)
cd src/backend && go test ./...
```

Requires Go 1.25+ and Python 3.10+.

## Project layout

```
src/backend/cmd/server     tunnel server, HTTPS front door, site/API/console backend
src/backend/cmd/client     CLI: wizard, TUI, MCP, folder sharing
src/backend/internal       HTTP proxy, database, auth, config, protocol
src/frontend               website, docs, blog, console, installers (install*.sh/.ps1)
scripts/                   website generator (build-site.py = VI, site_en.py = EN), quality checks
bin/                       release binaries, checksums, run-*.sh/.bat helpers
deploy/                    Prometheus config (docker compose --profile monitoring)
docs/OPERATIONS.md         operator runbook (upgrade, backup, Cloudflare, incidents)
CHANGELOG.md               release notes
```

## License

Free for non-commercial use — see [LICENSE](LICENSE).
