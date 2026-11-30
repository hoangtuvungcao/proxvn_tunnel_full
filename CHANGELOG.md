# Changelog

## 8.0.0 — 2026-11-30

### Highlights
- **Streaming HTTP tunnels**: requests are reverse-proxied over pooled data streams — WebSockets, SSE and multi-GB uploads work with constant memory (previously whole bodies were buffered and JSON-encoded).
- **Smart port pool**: random allocation that skips ports used by other services on the host (`/proc/net` + bind check) plus `PORT_EXCLUDE`.
- **Accounts for CLI users**: `proxvn login <api-key>`, reserved subdomains, per-account limits, self-service Console.
- **Role-based Console** (`/console/`) replacing the old dashboards: live system metrics over WebSocket, all tunnels with disconnect/IP-block, users, security & ports, ads/SEO/policy settings.
- **New website**: English at `/`, Vietnamese at `/vi/`, 13 docs pages, blog, legal pages, full SEO (hreflang, JSON-LD, sitemap, OG images), AdSense/sponsor slots managed from the Console.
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
