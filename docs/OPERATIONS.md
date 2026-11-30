# ProxVN operations runbook

## Layout on a server installed with `install-server.sh`

| Path | Content |
|---|---|
| `/opt/proxvn/proxvn-server` | server binary (static) |
| `/opt/proxvn/frontend/` | website, docs, console |
| `/opt/proxvn/bin/` | client/server binaries offered on `/download` |
| `/etc/proxvn/proxvn.env` | configuration (root:proxvn 0640) |
| `/var/lib/proxvn/` | SQLite DB, `server.crt` (control cert → cert pin), `wildcard.*`, `jwt.secret`, `admin-password.txt`, `backups/` |
| `/etc/systemd/system/proxvn.service` | hardened unit (memory limit, sandbox, `CAP_NET_BIND_SERVICE`) |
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

Re-run the installer — config and data are kept:

```bash
curl -fsSL https://proxvn.io.vn/install-server.sh | sudo bash
# or from a local bundle (proxvn-server + frontend/ + bin/):
sudo bash install-server.sh --from-dir ./bundle
```

Clients reconnect within seconds and keep their addresses (reservations are persisted every 2 minutes).

## Backup & restore

A consistent online backup (`VACUUM INTO`) is written daily to `/var/lib/proxvn/backups/` (7 days kept).

```bash
sudo systemctl stop proxvn
sudo cp /var/lib/proxvn/backups/proxvn-YYYYMMDD-HHMMSS.db /var/lib/proxvn/proxvn.db
sudo rm -f /var/lib/proxvn/proxvn.db-wal /var/lib/proxvn/proxvn.db-shm
sudo chown proxvn:proxvn /var/lib/proxvn/proxvn.db && sudo systemctl start proxvn
```

Also keep a copy of `/var/lib/proxvn/server.crt` + `server.key`: they define the certificate pin users may have configured.

## Cloudflare

| Record | Value | Proxy |
|---|---|---|
| `A @` | server IP | Proxied |
| `A *` | server IP | Proxied |
| `A tunnel` | server IP | DNS only |

SSL/TLS mode **Full** (the origin uses a generated self-signed wildcard). For **Full (strict)**, create a Cloudflare Origin Certificate for `domain` + `*.domain`, save it as `/var/lib/proxvn/wildcard.crt` / `wildcard.key` (owner `proxvn`) and restart — the server reloads renewed certificates automatically.

Recommended Cloudflare settings: *Always Use HTTPS* on, *Minimum TLS* 1.2, *Brotli* on, a Cache Rule "cache everything" for `/assets/*` (assets are versioned with `?v=`), and *Bot Fight Mode* on.

## Capacity and tuning

* Memory: `MemoryMax` is 40 % of RAM; the Go runtime soft limit (`GOMEMLIMIT`) is 75 % of that, so the GC works harder before the kernel would ever OOM-kill.
* Each active TCP/HTTP stream costs ~2 goroutines and ~64 KB of buffers; idle tunnels cost almost nothing.
* File descriptors: `LimitNOFILE=1048576`.
* Ephemeral ports stay at 32768–60999, outside the public tunnel range.
* Watch the Console → System overview (CPU, RSS, goroutines, FDs, free ports).

## Abuse handling

1. Console → All tunnels → search the reported hostname → **Disconnect** with an IP block (24 h – 30 days).
2. Or block an IP directly in Console → Security & ports.
3. Release an abusive reserved name in Console → Security & ports → Reserved subdomains, and delete the account in Users.

## Incident checklist

| Symptom | Check |
|---|---|
| Site down, tunnels fine | `journalctl -u proxvn` for `[https]` errors; Cloudflare SSL mode must be *Full* |
| Clients can't connect | `ss -ltnp 'sport = :8882'`; firewall allows 8882/tcp+udp; DNS `tunnel` record is *DNS only* |
| "no public ports available" | Console → Security & ports; widen `PUBLIC_PORT_START/END` |
| High memory | Console → System; `MEMORY_LIMIT_MB`/`MemoryMax`; look for a single tunnel with huge traffic |
| Port conflicts with another service | add it to `PORT_EXCLUDE` (busy ports are skipped automatically anyway) |
