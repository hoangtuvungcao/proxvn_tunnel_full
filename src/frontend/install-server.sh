#!/usr/bin/env bash
# ProxVN Server installer / upgrader for Ubuntu & Debian (systemd).
#
#   curl -fsSL https://__SITE_DOMAIN__/install-server.sh | sudo bash -s -- --domain example.com
#
# Safe to re-run: existing config (/etc/proxvn/proxvn.env) and data
# (/var/lib/proxvn) are kept; only binaries, site files and the unit are updated.
#
# Options:
#   --domain D          Base domain (tunnels: https://<id>.D, site: https://D)   [required on first install]
#   --public-host H     Host shown for TCP/UDP tunnels (default: tunnel.D)
#   --ports A-B         Public port range (default 10000-20000)
#   --from-dir DIR      Install from a local bundle (proxvn-server, frontend/, bin/) instead of downloading
#   --source URL        Download source (default https://__SITE_DOMAIN__)
#   --no-tune           Skip kernel/sysctl tuning
#   --no-swap           Do not create a swap file
#   --no-nginx          Do not configure an nginx bridge even if nginx owns :80
#   --no-clients        Do not download client binaries for the /download page
set -euo pipefail

DOMAIN="" PUBLIC_HOST="" PORTS="10000-20000" FROM_DIR="" SOURCE="https://__SITE_DOMAIN__"
TUNE=1 SWAP=1 NGINX=1 CLIENTS=1
while [ $# -gt 0 ]; do
  case "$1" in
    --domain) DOMAIN="$2"; shift 2 ;;
    --public-host) PUBLIC_HOST="$2"; shift 2 ;;
    --ports) PORTS="$2"; shift 2 ;;
    --from-dir) FROM_DIR="$2"; shift 2 ;;
    --source) SOURCE="$2"; shift 2 ;;
    --no-tune) TUNE=0; shift ;;
    --no-swap) SWAP=0; shift ;;
    --no-nginx) NGINX=0; shift ;;
    --no-clients) CLIENTS=0; shift ;;
    -h|--help) sed -n '2,20p' "$0"; exit 0 ;;
    *) echo "Tham số không hợp lệ: $1" >&2; exit 2 ;;
  esac
done

log()  { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
ok()   { printf '\033[1;32m ok\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m !!\033[0m %s\n' "$*"; }
die()  { printf '\033[1;31mERR\033[0m %s\n' "$*" >&2; exit 1; }

[ "$(id -u)" = 0 ] || die "Cần chạy bằng root (sudo)"
command -v systemctl >/dev/null || die "Cần systemd"

APP=/opt/proxvn ETC=/etc/proxvn DATA=/var/lib/proxvn ENVF=/etc/proxvn/proxvn.env
case "$(uname -m)" in x86_64|amd64) ARCH=amd64 ;; aarch64|arm64) ARCH=arm64 ;; *) die "Kiến trúc chưa hỗ trợ: $(uname -m)" ;; esac

if [ -f "$ENVF" ]; then
  # shellcheck disable=SC1090
  EXIST_DOMAIN=$(grep -E '^HTTP_DOMAIN=' "$ENVF" | cut -d= -f2- || true)
  DOMAIN="${DOMAIN:-$EXIST_DOMAIN}"
fi
[ -n "$DOMAIN" ] || die "Thiếu --domain (vd: --domain example.com)"
DOMAIN=$(echo "$DOMAIN" | tr '[:upper:]' '[:lower:]' | sed 's#^https\?://##; s#/.*##')
PUBLIC_HOST="${PUBLIC_HOST:-tunnel.$DOMAIN}"
PSTART=${PORTS%-*} PEND=${PORTS#*-}

log "Cài ProxVN Server cho $DOMAIN (tunnel host: $PUBLIC_HOST, ports $PSTART-$PEND)"

# ---------------------------------------------------------------- user & dirs
id proxvn >/dev/null 2>&1 || useradd --system --home-dir "$DATA" --shell /usr/sbin/nologin proxvn
install -d -m 0755 "$APP" "$APP/frontend" "$APP/bin"
install -d -m 0750 -o proxvn -g proxvn "$DATA" "$DATA/backups"
install -d -m 0750 -o root -g proxvn "$ETC"

# ---------------------------------------------------------------- binaries
if [ -n "$FROM_DIR" ]; then
  [ -x "$FROM_DIR/proxvn-server" ] || die "$FROM_DIR/proxvn-server không tồn tại"
  install -m 0755 "$FROM_DIR/proxvn-server" "$APP/proxvn-server.new"
  rm -rf "$APP/frontend.new"; cp -a "$FROM_DIR/frontend" "$APP/frontend.new"
  if [ -d "$FROM_DIR/bin" ]; then rm -rf "$APP/bin.new"; cp -a "$FROM_DIR/bin" "$APP/bin.new"; fi
else
  command -v curl >/dev/null || { apt-get update -qq && apt-get install -y -qq curl ca-certificates; }
  tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
  curl -fsSL "$SOURCE/bin/server/proxvn-server-linux-$ARCH" -o "$tmp/proxvn-server" || die "Không tải được server binary"
  curl -fsSL "$SOURCE/bin/server/proxvn-web.tar.gz" -o "$tmp/web.tgz" || die "Không tải được giao diện web"
  install -m 0755 "$tmp/proxvn-server" "$APP/proxvn-server.new"
  rm -rf "$APP/frontend.new"; mkdir -p "$APP/frontend.new"; tar -xzf "$tmp/web.tgz" -C "$APP/frontend.new"
  if [ "$CLIENTS" = 1 ]; then
    mkdir -p "$APP/bin.new/client"
    for f in proxvn-linux-amd64 proxvn-linux-arm64 proxvn-darwin-amd64 proxvn-darwin-arm64 proxvn-windows-amd64.exe proxvn-android-arm64; do
      curl -fsSL "$SOURCE/bin/client/$f" -o "$APP/bin.new/client/$f" || warn "Không tải được $f"
    done
    curl -fsSL "$SOURCE/bin/SHA256SUMS-client.txt" -o "$APP/bin.new/SHA256SUMS-client.txt" || true
  fi
fi
mv -f "$APP/proxvn-server.new" "$APP/proxvn-server"
rm -rf "$APP/frontend.old"; [ -d "$APP/frontend" ] && mv "$APP/frontend" "$APP/frontend.old"; mv "$APP/frontend.new" "$APP/frontend"; rm -rf "$APP/frontend.old"
if [ -d "$APP/bin.new" ]; then rm -rf "$APP/bin"; mv "$APP/bin.new" "$APP/bin"; fi
chown -R root:root "$APP"
ok "Đã cài file chạy vào $APP"

# ---------------------------------------------------------------- port exclusions
# Every port already bound on this host inside the public range is excluded,
# so tunnels never collide with other services (the server also re-checks at runtime).
busy=$(ss -Hltnu 2>/dev/null | awk '{print $5}' | sed -E 's/.*:([0-9]+)$/\1/' | sort -un | \
  awk -v a="$PSTART" -v b="$PEND" '$1>=a && $1<=b' | paste -sd, - || true)

# :80 owned by something else (e.g. nginx)? → plain listener on loopback + bridge
PLAIN=":80"
if ss -Hltn 'sport = :80' 2>/dev/null | grep -q . && ! ss -Hltnp 'sport = :80' 2>/dev/null | grep -q proxvn-server; then
  PLAIN="127.0.0.1:8880"
fi
if ss -Hltn 'sport = :443' 2>/dev/null | grep -q . && ! ss -Hltnp 'sport = :443' 2>/dev/null | grep -q proxvn-server; then
  die "Cổng 443 đang bị chương trình khác dùng: $(ss -Hltnp 'sport = :443' | head -1)"
fi

# ---------------------------------------------------------------- config
rand() { head -c 64 /dev/urandom | od -An -tx1 | tr -d ' \n' | head -c "$1"; }
if [ ! -f "$ENVF" ]; then
  ADMIN_PASS=$(rand 16)
  cat > "$ENVF" <<CONF
# ProxVN Server configuration — sửa xong chạy: systemctl restart proxvn
HTTP_DOMAIN=$DOMAIN
SITE_DOMAIN=$DOMAIN
PUBLIC_HOST=$PUBLIC_HOST
TUNNEL_HOST=$PUBLIC_HOST
HTTP_PORT=443
HTTP_PLAIN_ADDR=$PLAIN
DASHBOARD_BIND=127.0.0.1

PUBLIC_PORT_START=$PSTART
PUBLIC_PORT_END=$PEND
# Port không bao giờ cấp cho tunnel (dịch vụ khác trên máy). Port bận lúc chạy cũng tự bị bỏ qua.
PORT_EXCLUDE=$busy

MAX_TUNNELS_PER_IP=20
RATE_LIMIT_RPS=100

DATA_DIR=$DATA
DB_PATH=$DATA/proxvn.db
FRONTEND_DIR=$APP/frontend
BIN_DIR=$APP/bin
AUTO_BACKUP=true
BACKUP_RETENTION_DAYS=7

JWT_SECRET=$(rand 64)
ADMIN_USERNAME=admin
ADMIN_PASSWORD=$ADMIN_PASS
CONF
  chmod 0640 "$ENVF"; chown root:proxvn "$ENVF"
  printf 'username: admin\npassword: %s\n' "$ADMIN_PASS" > "$DATA/admin-password.txt"
  chown proxvn:proxvn "$DATA/admin-password.txt"; chmod 0600 "$DATA/admin-password.txt"
  ok "Đã tạo cấu hình $ENVF"
else
  # keep operator config; only refresh auto-detected exclusions comment
  ok "Giữ nguyên cấu hình hiện có $ENVF"
fi

# ---------------------------------------------------------------- systemd
MEM_KB=$(awk '/MemTotal/{print $2}' /proc/meminfo)
MEM_MAX_MB=$(( MEM_KB / 1024 * 40 / 100 )); [ "$MEM_MAX_MB" -lt 512 ] && MEM_MAX_MB=512
MEM_HIGH_MB=$(( MEM_MAX_MB * 85 / 100 ))
GOMEM_MB=$(( MEM_MAX_MB * 75 / 100 ))
cat > /etc/systemd/system/proxvn.service <<UNIT
[Unit]
Description=ProxVN Tunnel Server
Documentation=https://$DOMAIN/docs/self-host
After=network-online.target
Wants=network-online.target
StartLimitIntervalSec=120
StartLimitBurst=10

[Service]
Type=simple
User=proxvn
Group=proxvn
EnvironmentFile=$ENVF
Environment=GOMEMLIMIT=${GOMEM_MB}MiB
WorkingDirectory=$DATA
ExecStart=$APP/proxvn-server -port 8881
Restart=always
RestartSec=2
TimeoutStopSec=15
KillSignal=SIGTERM

AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
PrivateDevices=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectKernelLogs=true
ProtectControlGroups=true
ProtectClock=true
ProtectHostname=true
RestrictSUIDSGID=true
RestrictRealtime=true
RestrictNamespaces=true
LockPersonality=true
MemoryDenyWriteExecute=true
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX AF_NETLINK
SystemCallArchitectures=native
ReadWritePaths=$DATA
ReadOnlyPaths=$APP $ETC
UMask=0027

LimitNOFILE=1048576
TasksMax=16384
MemoryHigh=${MEM_HIGH_MB}M
MemoryMax=${MEM_MAX_MB}M
CPUWeight=200
IOWeight=200
OOMScoreAdjust=-200

[Install]
WantedBy=multi-user.target
UNIT
ok "systemd unit (MemoryMax=${MEM_MAX_MB}M, GOMEMLIMIT=${GOMEM_MB}MiB)"

# ---------------------------------------------------------------- kernel tuning
if [ "$TUNE" = 1 ]; then
  modprobe tcp_bbr 2>/dev/null || true
  CC=cubic; grep -qw bbr /proc/sys/net/ipv4/tcp_available_congestion_control 2>/dev/null && CC=bbr
  cat > /etc/sysctl.d/90-proxvn.conf <<SYS
# ProxVN — network tuning for many concurrent tunnels (safe for other services)
net.core.somaxconn = 65535
net.core.netdev_max_backlog = 16384
net.ipv4.tcp_max_syn_backlog = 16384
net.ipv4.tcp_syncookies = 1
net.ipv4.tcp_fin_timeout = 15
net.ipv4.tcp_keepalive_time = 300
net.ipv4.tcp_keepalive_intvl = 30
net.ipv4.tcp_keepalive_probes = 5
net.ipv4.tcp_tw_reuse = 1
net.ipv4.tcp_slow_start_after_idle = 0
net.ipv4.tcp_mtu_probing = 1
net.core.default_qdisc = fq
net.ipv4.tcp_congestion_control = $CC
net.core.rmem_max = 16777216
net.core.wmem_max = 16777216
net.core.rmem_default = 262144
net.core.wmem_default = 262144
net.ipv4.tcp_rmem = 4096 131072 16777216
net.ipv4.tcp_wmem = 4096 65536 16777216
net.ipv4.udp_rmem_min = 16384
net.ipv4.udp_wmem_min = 16384
fs.file-max = 2097152
fs.nr_open = 2097152
vm.swappiness = 10
SYS
  # Ephemeral ports must not overlap the public tunnel range.
  read -r lo hi < /proc/sys/net/ipv4/ip_local_port_range
  if [ "$lo" -le "$PEND" ] && [ "$hi" -ge "$PSTART" ]; then
    echo "net.ipv4.ip_local_port_range = $(( PEND + 1 > 32768 ? PEND + 1 : 32768 )) 60999" >> /etc/sysctl.d/90-proxvn.conf
    warn "ip_local_port_range chồng lên dải tunnel — đã chỉnh"
  fi
  [ -d /proc/sys/net/netfilter ] && echo "net.netfilter.nf_conntrack_max = 524288" >> /etc/sysctl.d/90-proxvn.conf
  sysctl -q -p /etc/sysctl.d/90-proxvn.conf >/dev/null 2>&1 || sysctl -q --system >/dev/null 2>&1 || true
  mkdir -p /etc/systemd/journald.conf.d
  printf '[Journal]\nSystemMaxUse=500M\nMaxRetentionSec=30day\n' > /etc/systemd/journald.conf.d/90-proxvn.conf
  systemctl restart systemd-journald 2>/dev/null || true
  ok "Kernel tuning (congestion control: $CC)"
fi

if [ "$SWAP" = 1 ] && [ "$(awk '/SwapTotal/{print $2}' /proc/meminfo)" = 0 ] && [ ! -f /swapfile ]; then
  SW=$(( MEM_KB / 1024 / 4 )); [ "$SW" -gt 2048 ] && SW=2048; [ "$SW" -lt 512 ] && SW=512
  if fallocate -l "${SW}M" /swapfile 2>/dev/null || dd if=/dev/zero of=/swapfile bs=1M count="$SW" status=none; then
    chmod 600 /swapfile && mkswap -q /swapfile && swapon /swapfile && \
      grep -q '^/swapfile' /etc/fstab || echo '/swapfile none swap sw 0 0' >> /etc/fstab
    ok "Swap ${SW}M (chống OOM khi tải đột biến)"
  fi
fi

# ---------------------------------------------------------------- nginx bridge (only if nginx owns :80)
if [ "$NGINX" = 1 ] && [ "$PLAIN" != ":80" ] && command -v nginx >/dev/null 2>&1 && [ -d /etc/nginx/sites-available ]; then
  cat > /etc/nginx/sites-available/proxvn.conf <<NG
# ProxVN — forwards HTTP for $DOMAIN and *.$DOMAIN (Cloudflare Flexible / redirect) to ProxVN.
server {
    listen 80;
    listen [::]:80;
    server_name $DOMAIN .$DOMAIN;
    client_max_body_size 0;
    proxy_request_buffering off;
    proxy_buffering off;
    location / {
        proxy_pass http://$PLAIN;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header Upgrade \$http_upgrade;
        proxy_set_header Connection \$http_connection;
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
    }
}
NG
  ln -sf /etc/nginx/sites-available/proxvn.conf /etc/nginx/sites-enabled/proxvn.conf
  if nginx -t >/dev/null 2>&1; then systemctl reload nginx && ok "nginx :80 → ProxVN cho $DOMAIN (không ảnh hưởng site khác)"
  else rm -f /etc/nginx/sites-enabled/proxvn.conf; warn "nginx -t lỗi — đã gỡ cấu hình bridge"; fi
fi

# ---------------------------------------------------------------- start
systemctl daemon-reload
systemctl enable proxvn >/dev/null 2>&1
systemctl restart proxvn
for _ in $(seq 1 30); do
  curl -fsS http://127.0.0.1:8881/health >/dev/null 2>&1 && break; sleep 1
done
curl -fsS http://127.0.0.1:8881/health >/dev/null 2>&1 || { journalctl -u proxvn -n 40 --no-pager; die "Server không khởi động được"; }
PIN=$(openssl x509 -in "$DATA/server.crt" -outform DER 2>/dev/null | sha256sum | cut -d' ' -f1 || true)
IP=$(curl -fsS -4 https://api.ipify.org 2>/dev/null || hostname -I | awk '{print $1}')

cat <<DONE

  ProxVN Server đang chạy.

  Website / Console : https://$DOMAIN/  ·  https://$DOMAIN/console/
  Tài khoản admin   : $(sed -n 's/^password: /admin \/ /p' "$DATA/admin-password.txt" 2>/dev/null || echo "xem $DATA/admin-password.txt")
  Client kết nối    : proxvn --server $PUBLIC_HOST:8882 http 3000
  Cert pin (8882)   : ${PIN:-n/a}  (client tự ghi nhớ, không cần phát cho người dùng)
  Port loại trừ     : ${busy:-không có}

  DNS cần có trên Cloudflare (SSL/TLS mode: Full):
    A  @       $IP   Proxied (cam)
    A  *       $IP   Proxied (cam)
    A  tunnel  $IP   DNS only (xám)

  Log:      journalctl -u proxvn -f
  Cấu hình: $ENVF  (sau khi sửa: systemctl restart proxvn)

DONE
