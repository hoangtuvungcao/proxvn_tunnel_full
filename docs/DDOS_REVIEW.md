# DDoS and security source review — 2026-12-01

This review covers the local source tree. It does not certify a running VPS or
record a production deployment. No production service restart, firewall change
or remote deployment was performed as part of this review. Other in-progress
workspace changes were preserved.

## Changes

- Bound HTTP connection and request admission before expensive TLS or handler
  work. Keep admission until streaming and upgraded connections finish. Apply
  visitor rate limits to public site/API routes, tunnels, redirects, unknown
  hosts and offline hosts.
- Bound API concurrency, aggregate request rates, request bodies and body
  arrival time. Share a small password-work budget across endpoints before
  bcrypt. Reserve login attempts before password verification and limit
  parallel attempts from one visitor.
- Bound visitor, API, transport and throttled-log state. Preserve active
  counters during address churn, normalize mapped IPv4 and share IPv6 `/64`
  rate budgets. Keep administrator IP blocks exact-address and normalize
  persisted blocks. Throttle full-table log cleanup as well as log output.
- Check native/SSH transport admission before creating handlers. Limit public
  TCP streams and UDP flow creation. Separate fixed global UDP authentication
  work from authenticated owner throughput; forged or replayed packets cannot
  spend another tunnel's throughput quota.
- Validate trusted proxy identity, reject ambiguous forwarded identities and
  prevent Cloudflare-claimed local addresses from acquiring local privileges.
  Tighten the optional nginx bridge's identity headers and connection waits.
- Close failed SSH forwarding sessions promptly, serialize registration with
  disconnect and return ephemeral TCP ports to the allocation pool.
- Correct an email-token regression test to simulate the existing resend
  cooldown before requesting its next link; the production cooldown remains
  enforced.

Exact limits, overflow behavior, configuration defaults and compatibility notes
are documented in [Application resource limits](OPERATIONS.md#application-resource-limits).
Tunnel uploads, SSE and WebSocket streaming have regression coverage.

## SSH gateway and anonymous tunnels

The SSH gateway (`ssh -R`, see [OPERATIONS.md](OPERATIONS.md#ssh-gateway-ssh--r))
is the lowest-friction way to publish content, so it has its own layers:

- Admission: the same blocklist, per-IP pending-handshake and connection-rate
  budgets, global handshake rate and connection semaphore as the native port;
  15 s handshake deadline. On the shared HTTPS port, protocol detection runs
  per connection with a short read deadline (a silent client is treated as SSH
  after 1.5 s, TLS clients speak immediately) and inherits the front door's
  connection guards.
- Protocol surface: only `tcpip-forward`. Shell, `exec` (the command is parsed
  as option words, never executed), sftp, agent and every `direct-tcpip`
  target except the in-process inspector (`localhost:4300`) are refused, so
  the gateway cannot reach the server's own network. One forward per
  connection; connections without a forward are closed.
- Credentials: API keys are shape-checked before the database lookup; 10
  invalid keys per IP (refilling one per minute) block the IP for 30 minutes.
- Anonymous quotas: hard lifetime, concurrent sessions per IP (`/64` for IPv6)
  and server-wide, shared bandwidth throttle, total traffic quota, 64
  concurrent streams, random subdomain/port only, `tls@` passthrough refused.
- Visitors: browser navigations to anonymous HTTP tunnels get a click-through
  warning served by the proxy. Its form token is bound to subdomain, visitor IP
  and a 10-minute window; the acknowledgement is a `__Host-` cookie
  HMAC-bound to the tunnel session, so it neither crosses subdomains nor
  survives a recycled name. Responses carry `X-Robots-Tag: noindex`.
- Owner options (`b:`, `k:`, `w:` …) are enforced by the proxy, and traffic is
  held until they are applied, so no request reaches an app before its
  configured authentication or allowlist.

## Dependency changes

| Module | Updated version |
|---|---|
| `github.com/golang-jwt/jwt/v5` | `v5.4.0` |
| `github.com/klauspost/compress` | `v1.20.5` |
| `golang.org/x/net` | `v0.63.0` |
| `golang.org/x/time` | `v0.16.0` |
| `github.com/yuin/goldmark` | `v1.7.17` |

The final vulnerability scan found reachable Goldmark XSS advisory
`GO-2026-5320` in the concurrently added blog renderer's `v1.7.16` dependency.
Updating to the scanner's fixed version `v1.7.17` removed that finding. Existing
Go `1.26.11` compatibility was retained.

## Verification

- Formatting, `go mod verify`, `go vet ./...` and the full
  `go test -race -timeout 5m ./...` suite passed.
- `gosec v2.27.1 -exclude=G104 ./...` passed with zero unsuppressed findings.
  The existing G104 unchecked-error backlog remains excluded. Reviewed false
  positives have individual comments explaining the relevant trust boundary;
  no additional rule was disabled globally.
- After updating Goldmark, `go mod verify`,
  `go test -race ./cmd/server -count=1` and the final
  `govulncheck v1.10.0 ./...` passed; the last scan reported
  `No vulnerabilities found.`
- Installer shell syntax passed. All 66 Python regression tests and 24
  JavaScript regression tests passed. `git diff --check` passed.
- Cross-compilation passed for the 11 configured client/server release targets
  and Windows/macOS desktop test binaries. This was compilation only, not native
  execution on those operating systems, and preceded the final Goldmark patch.

The combined checks above passed in stages. The single quality-script run first
stopped on Goldmark, and its affected server tests and vulnerability scan were
rerun after that dependency was fixed.

## Remaining operational limits

Application admission cannot prevent an attack from saturating the origin
network connection. Public TCP/UDP services still need protection upstream of
the server, and HTTP/HTTPS origin access should follow the intended trusted-edge
design. Source changes and the installer template do not apply themselves to an
existing installation.

These are finite process resource budgets, not a measured throughput guarantee.
No production load test was performed. Tune limits against the actual machine
and legitimate shared-NAT usage before increasing them. A sufficiently broad
flood can still compete for the fixed admission capacity, including the bounded
SSH no-forward window and the 1.5 s protocol-detection window on the shared
HTTPS port. If anonymous SSH tunnels are abused, `SSH_ANONYMOUS=false` keeps
API-key users working; `SSH_ON_HTTPS=false` removes SSH from port 443. Keep the data directory and SSH host key private to the
service account; host-key paths remain trusted local operator configuration.
