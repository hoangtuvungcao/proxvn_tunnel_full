# L4 shield and NovaWAF link

*Tóm tắt (VI):* Lá chắn L4 lọc tấn công SYN, ngập kết nối, ngập UDP và gói tin
dị dạng ngay trong nhân Linux cho các cổng của ProxVN. Bật/tắt và chỉnh giới
hạn trong Console → Lá chắn L4. Liên kết NovaWAF (Console → Liên kết NovaWAF)
cho phép NovaWAF tạo tunnel ẩn cho máy chủ gốc của website và cổng L4 cố định.
Tắt liên kết không xóa gì: dịch vụ bị tạm ngưng và trở lại nguyên trạng khi
bật lại.

## L4 shield

ProxVN never runs as root. The privileged part is a small helper,
`proxvn-shield`, that owns one nftables table, `inet proxvn_shield`, and listens
on `/run/proxvn-shield/shield.sock` (mode 0660, group `proxvn`; peers are also
checked with SO_PEERCRED). `proxvn-server` sends it the complete rule set and
ban/unban batches.

What it does, per source address (IPv6 per /64):

| Check | Normal | Under attack |
|---|---|---|
| New TCP connections/s on public ports (burst) | 60 (120) | 20 (40) |
| Open TCP connections on public ports | 256 | 64 |
| New connections/s on the client port (burst) | 500 (1000) | 300 (600) |
| Open connections on the client port | 4096 | 2048 |
| UDP packets/s on UDP ports (burst) | 5000 (10000) | 1500 (3000) |

Plus: addresses blocked in Console → Security (and by the abuse detector) are
dropped in the kernel; malformed TCP flag combinations are dropped; Cloudflare's
ranges are exempt on 443; the allow list is never limited.

Only ProxVN's ports are matched: the HTTPS port, the SSH gateway port, the
client port and the public port range. Ports that other services on the host
listen on are excluded automatically (they also show in the Console).

The client port limits are higher than the public ones because the ProxVN
client opens one TLS connection per proxied stream.

### Install

```sh
install -m 0755 proxvn-shield /opt/proxvn/proxvn-shield
install -m 0644 deploy/proxvn-shield.service /etc/systemd/system/
systemctl daemon-reload && systemctl enable --now proxvn-shield
```

Then Console → L4 shield → turn on. The rules can be checked without applying
them: the helper validates every script with `nft -c` first.

Turn it off from the Console, or remove the table by hand:
`nft delete table inet proxvn_shield`.

### Blocklist feed

Optional: an `https://` URL that returns one IP or CIDR per line (`#`
comments). Fetched every 10 minutes with an optional Bearer token; entries
expire 45 minutes after the last fetch that listed them. Private, loopback and
prefixes wider than /16 (IPv4) or /32 (IPv6) are ignored. A honeypot's
`blocklist.txt` is the intended source.

### Public status

`GET /api/public/shield` returns only `enabled`, `mode`, `since` and a dropped
packet total (cached 30 s). No limits, ports or addresses. The home page shows
it while the shield is on.

## NovaWAF link

Optional, off by default. Console → NovaWAF link → Active creates the link key
(`nwl1_…`, shown once). Paste it into NovaWAF's admin page.

- **Management API** `/api/link/v1/*` — HMAC-SHA256 over
  `METHOD\nREQUEST_URI\nUNIX_TIME\nsha256(body)` in `X-Link-Sig`, with
  `X-Link-Version: 1` and `X-Link-Time` (±120 s, replay cache).
- **Origin tunnels** — `PUT /api/link/v1/origins/:ref` creates a hidden account
  with its own API key and a random subdomain `o-xxxxxxxxxx`. The site owner
  runs `proxvn http <port>` or `ssh -R o-xxxxxxxxxx:80:localhost:<port>` with
  that key. The tunnel is edge-only: a request without a valid
  `X-ProxVN-Edge: <unix>.<hex>` header (HMAC with the edge key, over
  `subdomain\nunix`) gets the "tunnel offline" page, so the WAF cannot be
  bypassed. The edge key is `HMAC(link key, "proxvn-edge-v1")`; it cannot call
  the management API.
- **L4 apps** — `PUT /api/link/v1/l4/:ref` with `{"protocol":"tcp"|"udp"}`
  reserves a fixed public port for a hidden account.
- **Sharing port 443 with a NovaWAF edge on the same host** — set
  `NOVAWAF_TLS_BACKEND=127.0.0.1:8443` in the server environment. TLS for
  names ProxVN does not own is relayed there with a PROXY protocol v2 header.

Modes: *Active*; *Paused* (traffic flows, no changes); *Disconnecting* (traffic
flows until the grace period ends, then services are suspended); *Off*
(suspended now). Nothing is deleted; turning the link back on restores every
service. Replacing the key keeps the old one valid for 24 hours.
