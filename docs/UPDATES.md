# ProxVN update operations

This document describes the updater shipped in the current source tree. It is
not a release announcement: a release is usable only after its complete,
immutable asset set has been published.

## What happens automatically

Client processes check the configured trusted HTTPS source in the background
(at most once every six hours), download a compatible release, and verify the
manifest SHA-256 digest before staging it. A background check never replaces a
running executable or restarts a tunnel. The staged client is adopted at the
next safe startup; an explicit `proxvn update` can check, show status, stage,
and (where the platform permits) hand off to the verified binary. Use
`PROXVN_AUTO_UPDATE=false` to opt out. `proxvn update --rollback` restores the
previous client for subsequent invocations.

A Linux client installed from the `.deb`/`.rpm` packages is owned by the
system package manager and never replaces itself (`proxvn update` only prints
the apt/dnf/zypper command). The package ships `proxvn-package-update.timer`,
enabled on first installation, which runs `/usr/lib/proxvn/package-update`
every six hours: it refreshes only the ProxVN repository and upgrades only the
`proxvn` package, waiting for the dpkg/rpm lock. Running tunnels keep their
executable until restarted. Opt out with `PROXVN_AUTO_UPDATE=false` in
`/etc/default/proxvn` or `systemctl disable --now proxvn-package-update.timer`;
an administrator's choice survives upgrades. Installing a package file by hand
registers the signed repository (marked as package-managed, removed again on
purge/erase), so those machines update too.

An installer-managed Linux server has a separate root-owned timer that stages
at most every six hours. Staging does not stop the service. Activation is only
performed at a stopped/start boundary, with a matching website bundle and a
database/WAL/SHM snapshot. The service confirms health on loopback after
startup; an unconfirmed or failed start is recovered automatically on the next
lifecycle. A maintenance stop is still a maintenance event: existing tunnel
connections are interrupted, and the updater does not promise zero downtime.
Use `--no-auto-update` at installation time to disable the timer. Docker sets
automatic updates off intentionally; update the image and recreate it during
an operator-controlled window.

Standalone servers stage with `proxvn-server update --stage` and apply only
while stopped with `proxvn-server update --apply`. Check with `--check` and
`--status`; use `--confirm`, `--recover`, or `--rollback` for the lifecycle
operations described by `proxvn-server update --help`. Rollback restores the
matching database snapshot and can discard writes made after that snapshot, so
take a separate backup before an explicit rollback.

## Trust and compatibility

The default source is `https://proxvn.io.vn/bin`. A source override must be an
operator-trusted HTTPS origin. The manifest is fetched with cache bypass and
each asset URL is constrained to that same HTTPS origin and immutable release
directory; the downloaded bytes are checked against the manifest SHA-256 and
size. Only stable same-major/protocol releases are considered automatically;
protocol-major migrations remain an explicit coordinated upgrade of the server
and every client. There is no independent signing key in this updater, so a
compromised authorized HTTPS origin could still publish a malicious manifest
and matching binaries. Protect the origin and review release provenance.

State is private per installation. A normal user install stages under
`~/.proxvn/updates`; a root-owned system install stages under
`/var/lib/proxvn-updates` and needs an explicit elevated maintenance action to
replace files. Re-running the server installer without `--restart` stages (or
keeps) a verified bundle and leaves live tunnels alone. Existing deployments
adopt the managed systemd units only when the operator chooses `--restart`.

## Server moves and certificate rotation (no client release)

Clients do not ship hardcoded certificate pins. Before each control connection
they fetch the tunnel address and one or two trusted pins from an HTTPS
discovery endpoint (`/api/public/connection`) whose certificate must validate
through the system trust store; redirects, unknown fields and malformed pins
are rejected and never fall back to trust-on-first-use.

* Official service: the default client uses
  `https://proxvn.io.vn/api/public/connection` automatically.
* Self-hosted servers, automatic: `--server tunnel.example.com:8882` without
  `--cert-pin` makes the client ask `https://tunnel.example.com` and then
  `https://example.com` (installer layout) for `/api/public/connection`. Only
  the pins are used, and only when the published `tunnel_addr` equals the
  server the user typed, so a website cannot redirect anyone. An accepted
  certificate also refreshes `~/.proxvn/known_servers.json`, so the client
  keeps working with the newest certificate while the website is down. When
  no candidate answers, the previous trust-on-first-use behaviour applies
  (re-checked every 10 minutes).
* Self-hosted servers, explicit: `--discovery-url
  https://example.com/api/public/connection` (or `discovery_url` in
  `~/.proxvn/config.json`, or `PROXVN_DISCOVERY_URL`) also takes the tunnel
  address from the website, so clients follow a change of tunnel hostname.
  The website must have a publicly trusted certificate (for example behind
  the Cloudflare proxy); otherwise distribute the pin with `--cert-pin`.

The values come from Console → Connection settings. To move to another VPS or
rotate `server.crt`: publish the new pin as the *next* pin, switch DNS or the
tunnel host, confirm that clients reconnect, then promote the new pin to
current and clear the old one. A client that meets a certificate outside the
published pins reloads discovery once before failing. An explicit `--cert-pin`
always overrides discovery. Changing the website domain itself (the discovery
trust anchor) still requires users to change their discovery URL.

The SSH gateway's host key (`DATA_DIR/ssh_host_ed25519_key`) is not covered
by discovery: copy it to the new server when migrating so `ssh` users do not
see a changed-host-key warning. Its fingerprint is shown on `/docs/ssh`.

## Publishing checklist

1. Choose a new stable semver version and build all twelve client/server/web
   assets with `./build-all.sh`.
2. Run the quality gate, native CI matrix, release-manifest/package tests and
   the cross-compilation checks. Cross-compilation is not native execution:
   Windows/macOS CI jobs provide native tests; Android is compile-only here.
3. Upload the complete `bin/releases/<version>/` directory and verify every
   copy and digest. Never mutate an existing version directory.
4. Build the Linux packages and repositories with
   `python3 scripts/linux-packages.py` (`build-all.sh` does this when a signing
   key exists). Upload `bin/apt/` and `bin/rpm/` together with the release;
   pool files and RPMs are immutable, index files are addressed by content
   hash, and `InRelease`/`repomd.xml` are written last.
5. Publish `bin/releases/stable.json` atomically only after the immutable
   version directory is complete. The server marks every download by
   mutability: `stable.json` and `SHA256SUMS-*` are `no-store`; versioned or
   content-addressed files (`releases/<ver>/`, `apt/pool/`, `by-hash/`,
   versioned `.rpm`, hashed RPM metadata) are cached for a year; every other
   name (installer binaries, `InRelease`, `Packages`, `repomd.xml`, keys,
   `*latest*` aliases) is `no-cache`, so a CDN never serves a stale copy after
   a release. Do not add CDN rules that override origin cache headers for
   `/bin/`.

### Linux repository signing key

`scripts/linux-packages.py --init-key` creates an RSA-4096 signing key in
`~/.config/proxvn/package-signing` (override with
`PROXVN_SIGNING_GNUPGHOME`; select a key with `PROXVN_SIGNING_KEY`). It signs
APT `InRelease`/`Release.gpg`, RPM packages and `repomd.xml.asc`. Never commit
it; back the directory up offline. Losing it means existing installs cannot
verify new releases. To rotate, ship the new public key inside a release signed
with the old key first: the package refreshes
`/usr/share/keyrings/proxvn-archive-keyring.gpg` on every upgrade.

No release is considered shipped by this repository until that publication
sequence has completed. The updater changes themselves do not imply a version
bump or a deployment.
