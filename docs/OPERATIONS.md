# ProxVN operations runbook

## Layout on a server installed with `install-server.sh`

| Path | Content |
|---|---|
| `/opt/proxvn/proxvn-server` | server binary (static) |
| `/opt/proxvn/frontend/` | website, docs, console |
| `/opt/proxvn/bin/` | client/server binaries offered on `/download` |
| `/opt/proxvn/documentation/` | release READMEs, changelog and operations/review documents copied during the 2026-12-01 rollout |
| `/etc/proxvn/proxvn.env` | configuration (root:proxvn 0640) |
| `/var/lib/proxvn/` | SQLite DB, `server.crt` (control cert → cert pin), `wildcard.*`, generated `jwt.secret`/`admin-password.txt` when applicable, `backups/` |
| `/var/lib/proxvn-updates/` | root-owned staged releases, lifecycle journals and installer-pending bundles for managed updates |
| `/etc/systemd/system/proxvn.service` | hardened unit (memory limit, sandbox, `CAP_NET_BIND_SERVICE`) |
| `/etc/systemd/system/proxvn-update.{service,timer}` | root-owned six-hour staging job; it never restarts the live tunnel service |
| `/etc/sysctl.d/90-proxvn.conf` | kernel tuning (BBR, backlogs, buffers) |
| `/etc/nginx/sites-available/proxvn.conf` | only if nginx already owned :80 — forwards the ProxVN domain to `127.0.0.1:8880` |

## Everyday commands

```bash
systemctl status proxvn
journalctl -u proxvn -f                 # live log
sudo systemctl restart proxvn           # after editing /etc/proxvn/proxvn.env
curl -s 127.0.0.1:8881/health           # liveness
curl -s 127.0.0.1:8881/metrics          # Prometheus metrics (loopback only)
```

## Upgrade

Installer-managed Linux deployments stage a compatible same-major release in
a separate timer (at most every six hours) without stopping the service.
Activation waits for a stopped/start boundary and local health confirmation;
that maintenance boundary can interrupt existing tunnel sessions.

To stage or inspect a standalone server without applying it:

```bash
proxvn-server update --check
proxvn-server update --status
proxvn-server update --stage
```

Apply a staged standalone release only while the server is stopped, then
confirm its local health. `--recover` handles an interrupted/unconfirmed
startup; `--rollback` restores the previous binary, website and matching
database snapshot. Rollback can discard writes made after that snapshot, so
take a separate backup first. See the [full update operations guide](UPDATES.md).

Re-running the installer is safe for live tunnels: without `--restart` it
stages the release (or keeps a verified bundle under
`/var/lib/proxvn-updates/installer-pending`) and does not replace or restart
the running service. Use `--restart` only in a planned maintenance window to
adopt/refresh managed units and replace the stopped deployment. Configuration,
certificates and data are preserved; still make a backup before migration.

Compatible clients reconnect after a maintenance restart and keep their
addresses (reservations are persisted every 2 minutes). Check the compatibility
requirements below before upgrading this security release.

### Security release migration

Back up the database, certificates and secrets before updating. For Docker, read the storage migration section below before recreating the old container.

* Existing Console/API JWT sessions must sign in again after this update: session validation now requires a credential version bound to the current password hash. Changing a password also invalidates that account's existing sessions. Preserve `JWT_SECRET` in the server environment, or `jwt.secret` when the server generated it; rotating it is not needed for this migration.
* Database migration 7 enforces email uniqueness after trimming surrounding spaces and ignoring case. If two existing accounts share that identity, startup fails with an explicit migration error and does not merge or delete accounts. Resolve the conflicting addresses with their owners before retrying. Check a consistent backup or stopped database with `SELECT lower(trim(email)), COUNT(*) FROM users GROUP BY lower(trim(email)) HAVING COUNT(*) > 1;` before the upgrade.
* This release uses tunnel protocol **9.0.0**. Upgrade the server and **all TCP, HTTP and UDP clients** together to matching 9.x releases. TCP/HTTP proxy callbacks now require the owning session's credential; UDP also changes its routing/authentication format. Peers with version 8.x, another major, or no version are rejected during registration with an actionable upgrade error; compatible 9.x minor/patch releases remain accepted. The updated client also rejects an old or unversioned server instead of opening a tunnel that cannot work securely. Do not mix old bundled/download binaries with the updated server.
* UDP packets now authenticate their direction, routing metadata and timestamps with replay protection. Synchronize both clocks and keep their difference within 30 seconds, or valid UDP packets will be rejected. Check NTP/time synchronization if UDP stops passing traffic after an upgrade.

## Backup & restore

A consistent online backup (`VACUUM INTO`) is written daily to `/var/lib/proxvn/backups/` (7 days kept).

```bash
sudo systemctl stop proxvn
sudo cp /var/lib/proxvn/backups/proxvn-YYYYMMDD-HHMMSS.db /var/lib/proxvn/proxvn.db
sudo rm -f /var/lib/proxvn/proxvn.db-wal /var/lib/proxvn/proxvn.db-shm
sudo chown proxvn:proxvn /var/lib/proxvn/proxvn.db && sudo systemctl start proxvn
```

Also keep a copy of `/var/lib/proxvn/server.crt` + `server.key`: they define the certificate pin users may have configured.

The 2026-12-01 production rollout has a separate, stopped-service snapshot at `/var/backups/proxvn/9.0.0-20261201-docsync/`: `application/` contains the previous application and downloads, `data/` contains the complete data directory, and `config/` contains the environment and systemd unit. The parent directory is root-only (`0700`). Restore the application and its matching database snapshot together when rolling back a schema-changing release. See [the production review](PRODUCTION_REVIEW.md#triển-khai-production-đã-xác-nhận) for the verified rollout results.

## Docker storage and monitoring

Before upgrading an existing Docker deployment, check where its current database lives. Earlier Compose deployments using the unmodified example `.env` could write to `/app/data` inside the container instead of the host bind mount. Stop that container and copy the whole directory to a separate backup **before recreating or removing it**:

```bash
docker compose stop proxvn-server
docker cp proxvn-server:/app/data ./data-container-backup
```

Use a new backup destination if that name already exists. Verify the recovered DB, WAL files, certificates and secrets, then migrate them into the host `data/` directory with UID/GID 1000 ownership before starting the updated container. Preserve a separate copy of any existing host `data/` directory; do not overwrite a valid database blindly. This migration is only needed when the old container actually stored state under `/app/data` (or another unmounted path).

Compose uses host networking on Linux. The dashboard/API stays on `127.0.0.1:8881`; avoid exposing that listener directly to the Internet. The server runs as UID/GID 1000, so prepare the persistent bind mount before its first start:

```bash
mkdir -p bin
sudo install -d -o 1000 -g 1000 -m 0700 data
docker compose up -d --build
```

Compose explicitly stores the DB at `/data/proxvn.db` and generated secrets, certificates and backups under `/data`, backed by the host `./data` directory. These container paths override relative storage paths from `.env`. Keep `data/` and its backups private. For an existing mount, check ownership before changing it; do not copy a live SQLite database without its WAL files. Stop the service before restoring, or use a consistent online backup from `data/backups/`.

Docker sets `PROXVN_AUTO_UPDATE=false` intentionally. Pull/build a new image,
review its release notes and recreate the container in an operator-controlled
maintenance window; the host updater cannot safely replace a running image.

Set `GRAFANA_PASSWORD` in `.env` to a random value of at least 16 characters (for example, generate one with `openssl rand -base64 32`), then enable the optional monitoring profile:

```bash
docker compose --profile monitoring up -d
ssh -L 3000:127.0.0.1:3000 -L 9090:127.0.0.1:9090 user@your-server
```

Open `http://127.0.0.1:3000` locally for Grafana or port 9090 for Prometheus. Both listeners bind to loopback, and Grafana refuses to start without the configured initial password. Grafana stores credentials in its persistent volume; changing the environment value does not reset an existing admin password. Monitoring images use explicit version tags; review release notes and update those pins deliberately.

## Release checks

Run `bash scripts/quality.sh` from a checkout before building a release. Local development and CI use the same gate and pinned versions of gosec and govulncheck. The gate fails if a required scanner cannot be installed or run. The only repository-wide gosec exclusion is the existing G104 unchecked-error backlog; other accepted false positives require a specific, explained annotation. A successful gate is evidence for the checked source and toolchain, not a substitute for staging HTTPS, reconnects, backups and mobile browser flows.

CI also checks every shipped JavaScript file and runs the browser-helper regression tests. Run the same checks locally with Node.js:

```bash
find scripts src/frontend src/backend/cmd/fileserver/static -type f -name '*.js' -print0 | xargs -0 -r -n 1 node --check
node --test scripts/frontend-regression.test.js
```

The release matrix runs native Go tests with vet and race detection on Ubuntu,
Windows and macOS. `bash scripts/check-platforms.sh` cross-compiles all eleven
release targets and compiles foreign desktop test binaries; it does not execute
those binaries. Android is compile-only in this repository and needs a device
or emulator for runtime testing. Native CI and the publisher/package tests are
required evidence before publication, not proof that a deployment has already
been performed.

CI builds and runs the production Docker image as UID 1000, checks private state permissions, HTTPS, website, Console and health, then recreates the container to check persistent state. The smoke test uses an isolated network with no published ports and removes its temporary container and data volume. Run it locally against a built test image:

```bash
docker build -t proxvn-server:test .
bash scripts/docker-smoke.sh proxvn-server:test
```

## Cloudflare

| Record | Value | Proxy |
|---|---|---|
| `A @` | server IP | Proxied |
| `A *` | server IP | Proxied |
| `A tunnel` | server IP | DNS only |

SSL/TLS mode **Full** (the origin uses a generated self-signed wildcard). For **Full (strict)**, create a Cloudflare Origin Certificate for `domain` + `*.domain`, save it as `/var/lib/proxvn/wildcard.crt` / `wildcard.key` (owner `proxvn`) and restart — the server reloads renewed certificates automatically.

Recommended Cloudflare settings: *Always Use HTTPS* on, *Minimum TLS* 1.2, *Brotli* on, a Cache Rule "cache everything" for `/assets/*` (assets are versioned with `?v=`), and *Bot Fight Mode* on.

## Email and account recovery

SMTP is optional and disabled by default. The implementation uses authenticated SMTP, including Gmail with an App Password; it does not contain a Cloudflare email provider. Configure the relay in `/etc/proxvn/proxvn.env` (or the container/server environment):

```dotenv
SMTP_ENABLED=true
SMTP_HOST=smtp.gmail.com
SMTP_PORT=587
SMTP_USER=your-address@gmail.com
SMTP_PASSWORD=your-app-password
SMTP_FROM=your-address@gmail.com
SMTP_FROM_NAME=ProxVN
SMTP_DAILY_LIMIT=450
```

Port 465 uses TLS from connection start; other supported relay ports require STARTTLS. For Gmail, use the same mailbox for `SMTP_USER` and `SMTP_FROM`. Keep the configuration private and restart ProxVN after changes. In Console → Website settings → Email & security, inspect mail status and send a test email before enabling mandatory verification. That policy applies only when SMTP is enabled. Verification links last 24 hours; password-reset links last 30 minutes. Existing accounts may need to verify their email after the policy is enabled.

Users can request password recovery from the login screen and resend verification emails. The administrator can select new-login, password-change and API-key security alerts. Email-change and opt-in broadcast endpoints also exist in the API; the current Console does not expose a complete preferences or broadcast screen. The configured daily mail limit is local to the mailer and does not override the provider's quota. If delivery fails, check relay credentials, TLS/STARTTLS support, outbound access and the daily limit; inspect service logs without sharing credentials or reset links.

## Website, search and advertising

Agent discovery, public documentation MCP and native authentication guidance are generated by the server. See the [agent-readiness runbook](AGENT-READINESS.md) for HTTP verification and the [DNS-AID/DNSSEC guide](AGENT-DNS.md) for the separate Cloudflare and registrar setup.

Console → Website settings manages registration/account limits, SEO verification, announcements, sponsor links, email policy and advertising. Default caps are 20 tunnels per IP and 10 per account; account-specific values appear in the Console and are configurable. The readiness report checks local setup only: it cannot confirm search indexing, AdSense approval or earnings.

Rendered AdSense placements are `home_mid` and `docs_bottom`; `docs_side` is reserved and not currently rendered. Configure a valid publisher ID, live slot IDs and matching `ads.txt` before enabling ads. IndexNow has an automatically generated key and a manual submission action in Console; after startup it also checks whether the sitemap fingerprint changed before submitting. Google Search Console sitemap submission remains a separate operator action. See [the Vietnamese admin/SEO/ads guide](ADMIN-SEO-ADS.vi.md) for the setup workflow.

## Capacity and tuning

* Memory: the installer sets `MemoryMax` to 40 % of RAM with a 512 MiB minimum; the Go runtime soft limit (`GOMEMLIMIT`) is 75 % of that. Monitor memory under your workload; these limits do not guarantee that an OOM kill cannot occur.
* Each active TCP/HTTP stream costs ~2 goroutines and ~64 KB of buffers; idle tunnels cost almost nothing.
* File descriptors: `LimitNOFILE=1048576`.
* Ephemeral ports stay at 32768–60999, outside the public tunnel range.
* Watch the Console → System overview (CPU, RSS, goroutines, FDs, free ports).

## Abuse handling

### Application resource limits

See [the source security review](DDOS_REVIEW.md) for changes and verification
performed on 2026-12-01; it is separate from production deployment evidence.

The public HTTP/HTTPS entry points use the following limits. These are process
resource safeguards, not a guarantee against a flood that saturates the origin's
network connection. Use upstream network protection for public TCP/UDP ports
and protect origin access to HTTP/HTTPS through the intended trusted edge.

| Resource | Limit |
|---|---|
| Accepted HTTP/HTTPS sockets, before TLS | 4,096 total; 128 per direct peer |
| Active HTTP requests, including streams | 2,048 total; 64 per visitor; 256 per tunnel |
| Public HTTP request rate | `RATE_LIMIT_RPS` with `RATE_LIMIT_BURST`, shared across all paths and hosts |
| API request rate | 30/second per visitor, burst 60, shared across API routes |
| Active API handlers | 128 total; WebSocket connections retain a slot |
| Concurrent password operations | 4 total across login, registration, reset, account changes and admin user creation; 2 concurrent login attempts per visitor |
| API request bodies | 1 MiB; password-processing routes 64 KiB; body arrival deadline 10 seconds at the public entry point |
| Pending native/SSH handshakes | 1,024 total; 32 per source; 15-second read/write deadline |
| Public TCP streams | 10,000 total; 128 per source, also subject to each tunnel's owned-stream cap |
| UDP sessions | 10,000 total; 256 per tunnel; new-session rate checked for both source and owner |
| Authenticated UDP traffic per tunnel | Aggregate both directions: 1,000 packets/second, burst 2,000; 32 MiB/second, burst 64 MiB |
| UDP work before authentication | Fixed server-wide budget: 10,000 packets/second, burst 20,000; 64 MiB/second, burst 128 MiB |

HTTP sockets from Cloudflare and loopback bridges still count toward the global
socket limit, but are exempt from the per-peer socket limit because each carries
many independent visitors. Once a request has a validated visitor identity, its
visitor limits apply normally. Unknown or malformed identities share a bounded
fallback rather than acquiring unlimited new state. HTTP visitor and transport
rate tables retain at most 16,384 identities each; when full, new identities are
rejected until idle state expires. API state has the same identity cap and a
bounded shared overflow. Existing counters are not evicted by address churn.

Mapped IPv4 addresses share their ordinary IPv4 budget, and IPv6 addresses in
one `/64` share a rate/concurrency budget. Administrator IP blocks remain exact
addresses, with normalized notation. A block entered as mapped IPv4 or expanded
IPv6 therefore also matches its equivalent address spelling. Old persisted
blocks are normalized on load; expired or invalid entries are ignored.

The example environment explicitly sets 100 HTTP requests/second and burst 200.
With no environment values, the existing config defaults are 10/second and burst
20. Values below 50 are now respected; zero or negative values fall back to safe
defaults. Tune the example values for legitimate users sharing a NAT. A rejected
HTTP request returns a small `429` or `503` with `Retry-After` and `no-store` so
an edge cannot cache the rejection for other visitors. API bodies must finish
arriving promptly; these body caps/deadlines do not apply to tunnel uploads, and
completed-body responses, SSE and upgraded streams retain their streaming behavior.

UDP authentication failures and replays consume only the separate global work
budget, not the victim tunnel's throughput quota. The authenticated packet limit
fits within the protocol's existing 65,536-nonce/60-second replay cache; changing
only the packet rate above that bound can interrupt otherwise valid traffic.
Traffic exceeding these finite budgets is dropped, including under a distributed
attack; these limits prioritize bounded resource use over admitting every peer.

The optional nginx bridge overwrites `X-Real-IP`/`X-Forwarded-For`, strips private
identity aliases and bounds idle header/body/connect waits. The Go entry point
only accepts `CF-Connecting-IP` from a verified Cloudflare hop, accepts a single
numeric address, and never treats a Cloudflare-claimed private/loopback address
as local administration. An inbound `X-Forwarded-Proto` or `CF-Visitor` from a
direct Internet peer cannot bypass the HTTPS redirect through the local bridge.
For an existing installation, review the generated bridge changes before your
next planned installer run; editing this source does not change a running VPS.

An SSH session whose first forward fails is closed after a short grace period
for terminal diagnostics. Disconnect cancels registration before cleanup waits
for it, preventing abandoned sessions from publishing a new tunnel. Ephemeral
TCP ports return to the pool when the SSH tunnel closes. SSH peers that complete
the handshake but never forward still occupy a shared connection slot for up to
the no-forward timeout; admission budgets bound this exposure but cannot reserve
capacity for every legitimate source during a distributed flood.

1. Console → All tunnels → search the reported hostname → **Disconnect** with an IP block (1 hour, 24 hours, 7 days or 30 days).
2. Or block an IP directly in Console → Security & ports.
3. Release an abusive reserved name in Console → Security & ports → Reserved subdomains, and delete the account in Users.

### SSH gateway (`ssh -R`)

Enabled with `SSH_GATEWAY_PORT` and/or `SSH_ON_HTTPS=true` (SSH on the HTTPS port, detected from the first bytes; open the port in the firewall). The tunnel hostname must be DNS-only for SSH on 443 and for `tls@`, because Cloudflare's proxy only forwards HTTP. HTTP and `tls@` tunnels share the HTTPS port (routed by subdomain/SNI) and use no public TCP port; only `tcp@` takes one. SSH sessions appear in Console → All tunnels with `via: ssh`; anonymous ones also carry `anonymous: true` and `expires_at`. Disconnect and IP block work the same as for the native client.

| | Anonymous (no API key) | With API key (`pvn_KEY@host` or `login@host`) |
|---|---|---|
| Lifetime | `SSH_ANON_TTL` (60 min) | unlimited |
| Concurrent | `SSH_ANON_MAX_PER_IP` (2, IPv6 per /64), `SSH_ANON_MAX_TOTAL` (300) | `max_tunnels_per_user` setting |
| Bandwidth / traffic | `SSH_ANON_BANDWIDTH_KBPS` (2048), `SSH_ANON_QUOTA_MB` (1024) | unlimited |
| Subdomain / port | random only | `-R name:80:…` / `-R 25565:…` |
| Browser visitors | safety warning page first (`SSH_ANON_WARNING`), responses `noindex` | no warning |

Modes (SSH username): default HTTP, `tcp@`, `tls@` (raw TLS relayed by SNI to the owner's server, end-to-end encrypted; **API key required**, because an anonymous owner could obtain a publicly trusted certificate for its subdomain and skip the warning page), `qr` (print a QR code), `login` (prompt for the API key).

Options (words after the host, Pinggy-compatible): `b:user:pass` basic auth, `k:token` bearer key, `w:ip/cidr,…` IP allowlist (also for `tcp@`/`tls@`), `a:Name:Value` / `u:Name:Value` / `r:Name` add / replace / remove request headers (`u:Host:…` rewrites Host), `co` CORS, `x:passpreflight` OPTIONS without auth, `x:xff[:Header]` visitor IP header, `x:localtls[:sni]` the local app speaks HTTPS, `x:nolog` no live log, `qr`. The proxy enforces them and holds traffic until they are applied, so no request reaches the app before auth/allowlist are active. Unknown options are listed in the user's terminal.

Inspector: `-L4300:localhost:4300` opens http://localhost:4300 with the tunnel's last 200 requests (headers, status, timing). It is served in-process over the SSH channel; every other `-L` target is refused, and the page only answers `localhost` Host headers (DNS rebinding).

Always enforced: only `-R` and the virtual inspector are accepted (no other `-L`/`-D`, no shell, command execution or sftp; the command words are only parsed as options), one forward per connection, a connection without `-R` is dropped, and 10 invalid API keys from one IP (refilling 1/min) block that IP for 30 minutes. If anonymous SSH tunnels are being abused, set `SSH_ANONYMOUS=false` (API keys keep working) or `SSH_ANON_TCP=false` and restart. Publish the host key fingerprint printed at startup (`[ssh] gateway on … host key SHA256:…`) so users can verify it.

## Incident checklist

| Symptom | Check |
|---|---|
| Site down, tunnels fine | `journalctl -u proxvn` for `[https]` errors; use Cloudflare SSL mode *Full*, or *Full (strict)* with a valid origin certificate |
| Clients can't connect | `ss -ltnp 'sport = :8882'`; firewall allows 8882/tcp+udp; DNS `tunnel` record is *DNS only* |
| Registration reports an incompatible protocol | upgrade both client and server to matching 9.x releases for TCP, HTTP and UDP; replace outdated client download binaries |
| UDP connects but passes no traffic after an upgrade | client/server use matching 9.x releases; both clocks are synchronized within 30 seconds |
| "no public ports available" | Console → Security & ports; widen `PUBLIC_PORT_START/END` |
| High memory | Console → System; `MEMORY_LIMIT_MB`/`MemoryMax`; look for a single tunnel with huge traffic |
| Port conflicts with another service | add it to `PORT_EXCLUDE` (busy ports are skipped automatically anyway) |
| `ssh -p 443 …` times out or shows HTTPS errors | the user must connect to the DNS-only `tunnel` hostname, not a Cloudflare-proxied name; `SSH_ON_HTTPS=true` is set; the log shows `[ssh] gateway on …` |
| ssh warns that the host key changed | the server was rebuilt without `DATA_DIR/ssh_host_ed25519_key`; restore it from backup (or publish the new fingerprint shown on `/docs/ssh`) |
| Self-hosted clients do not pick up a rotated certificate | the website must have a publicly trusted certificate; check `https://example.com/api/public/connection` returns the new pin (Console → Connection settings) |
