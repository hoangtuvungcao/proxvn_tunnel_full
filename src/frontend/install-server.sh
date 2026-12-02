#!/usr/bin/env bash
# ProxVN Server installer / upgrader for Ubuntu & Debian (systemd).
#
#   curl -fsSL https://__SITE_DOMAIN__/install-server.sh | sudo bash -s -- --domain example.com
#
# Safe to re-run: running deployments stage an update without restarting.
# Use --restart only in a maintenance window to adopt/refresh managed units.
#
# Options:
#   --domain D          Base domain (tunnels: https://<id>.D, site: https://D)   [required on first install]
#   --public-host H     Host shown for TCP/UDP tunnels (default: tunnel.D)
#   --ports A-B         Public port range (default 10000-20000)
#   --from-dir DIR      Install from a local bundle (proxvn-server, frontend/, bin/) instead of downloading
#   --source URL        HTTPS download source (default https://__SITE_DOMAIN__)
#   --no-tune           Skip kernel/sysctl tuning
#   --no-swap           Do not create a swap file
#   --no-nginx          Do not configure an nginx bridge even if nginx owns :80
#   --no-clients        Do not download client binaries for the /download page
#   --no-auto-update    Disable scheduled release downloads (manual updates still work)
#   --restart           Allow replacing/restarting an existing deployment during maintenance
set -euo pipefail

DOMAIN="" PUBLIC_HOST="" PORTS="10000-20000" FROM_DIR="" SOURCE="https://__SITE_DOMAIN__"
TUNE=1 SWAP=1 NGINX=1 CLIENTS=1 AUTO_UPDATE=1 RESTART=0
while [ $# -gt 0 ]; do
  case "$1" in
    --domain|--public-host|--ports|--from-dir|--source)
      [ $# -ge 2 ] && [ -n "$2" ] || { printf 'Thiếu giá trị cho %s\n' "$1" >&2; exit 2; } ;;
  esac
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
    --no-auto-update) AUTO_UPDATE=0; shift ;;
    --restart) RESTART=1; shift ;;
    -h|--help) sed -n '2,22p' "$0"; exit 0 ;;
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
UPDATES=/var/lib/proxvn-updates
case "$(uname -m)" in x86_64|amd64) ARCH=amd64 ;; aarch64|arm64) ARCH=arm64 ;; *) die "Kiến trúc chưa hỗ trợ: $(uname -m)" ;; esac

if [ -f "$ENVF" ]; then
  # shellcheck disable=SC1090
  EXIST_DOMAIN=$(grep -E '^HTTP_DOMAIN=' "$ENVF" | cut -d= -f2- || true)
  DOMAIN="${DOMAIN:-$EXIST_DOMAIN}"
fi
[ -n "$DOMAIN" ] || die "Thiếu --domain (vd: --domain example.com)"
DOMAIN=$(echo "$DOMAIN" | tr '[:upper:]' '[:lower:]' | sed 's#^https\?://##; s#/.*##')
PUBLIC_HOST="${PUBLIC_HOST:-tunnel.$DOMAIN}"
valid_host() {
  local label host="$1"
  [ ${#host} -le 253 ] && [[ "$host" =~ ^[a-zA-Z0-9.-]+$ && "$host" != *..* && "$host" != .* && "$host" != *. ]] || return 1
  local -a labels
  IFS=. read -r -a labels <<< "$host"
  for label in "${labels[@]}"; do
    [[ "$label" =~ ^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$ ]] || return 1
  done
  [ ${#labels[@]} -gt 0 ]
}
valid_host "$DOMAIN" || die "--domain không phải tên miền hợp lệ"
valid_host "$PUBLIC_HOST" || die "--public-host không phải hostname hợp lệ"
SOURCE=${SOURCE%/}
[[ "$SOURCE" =~ ^https://[a-zA-Z0-9._:-]+(/[a-zA-Z0-9._~/-]*)?$ ]] || die "--source cần là URL HTTPS không có query, credential hoặc ký tự cấu hình"
[[ "$PORTS" =~ ^[0-9]{1,5}-[0-9]{1,5}$ ]] || die "--ports cần có dạng A-B"
PSTART=${PORTS%-*} PEND=${PORTS#*-}
PSTART=$((10#$PSTART)) PEND=$((10#$PEND))
[ "$PSTART" -ge 1024 ] && [ "$PEND" -le 65535 ] && [ "$PSTART" -le "$PEND" ] || die "--ports phải nằm trong 1024-65535 và A <= B"

log "Cài ProxVN Server cho $DOMAIN (tunnel host: $PUBLIC_HOST, ports $PSTART-$PEND)"

# Stage and verify the complete bundle before replacing any installed files.
tmp=$(mktemp -d)
rollback_needed=0
maintenance_backup=""
timer_was_active=0
service_was_active=0
timer_was_enabled=0
service_was_enabled=0
cleanup() {
  local status=$? unit restore_failed=0
  trap - EXIT
  if [ "$rollback_needed" = 1 ]; then
    warn "Cài đặt lỗi; khôi phục ứng dụng và database từ $maintenance_backup"
    systemctl stop proxvn-update.timer >/dev/null 2>&1 || true
    systemctl stop proxvn >/dev/null 2>&1 || true
    for unit in proxvn.service proxvn-update.service proxvn-update.timer; do
      if [ -f "$maintenance_backup/units/$unit" ]; then
        cp -a "$maintenance_backup/units/$unit" "/etc/systemd/system/$unit" || restore_failed=1
      else
        rm -f "/etc/systemd/system/$unit" || restore_failed=1
      fi
    done
    # Preserve the failed deployment for inspection instead of destroying it.
    if [ -d "$APP" ]; then mv "$APP" "$maintenance_backup/failed-application" || restore_failed=1; fi
    if [ -d "$DATA" ]; then mv "$DATA" "$maintenance_backup/failed-data" || restore_failed=1; fi
    if [ "$restore_failed" = 0 ]; then
      cp -a "$maintenance_backup/application" "$APP" || restore_failed=1
      cp -a "$maintenance_backup/data" "$DATA" || restore_failed=1
    fi
    if [ "$restore_failed" = 0 ]; then
      systemctl daemon-reload || restore_failed=1
      if [ "$service_was_enabled" = 1 ]; then systemctl enable proxvn || restore_failed=1
      else systemctl disable proxvn >/dev/null 2>&1 || true; fi
      if [ "$timer_was_enabled" = 1 ]; then systemctl enable proxvn-update.timer || restore_failed=1
      else systemctl disable proxvn-update.timer >/dev/null 2>&1 || true; fi
      if [ "$service_was_active" = 1 ]; then systemctl start proxvn || restore_failed=1; fi
      if [ "$timer_was_active" = 1 ]; then systemctl start proxvn-update.timer || restore_failed=1; fi
    fi
    [ "$restore_failed" = 0 ] || warn "Khôi phục chưa hoàn tất; giữ nguyên snapshot $maintenance_backup để quản trị viên xử lý"
    [ "$status" != 0 ] || status=1
  fi
  rm -rf "$tmp"
  exit "$status"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
download() {
  curl --proto '=https' --proto-redir '=https' --tlsv1.2 -fsSL --connect-timeout 15 --max-time 300 --retry 3 "$1" -o "$2"
}
verify_sha256() {
  local manifest="$1" name="$2" path="$3" want got
  want=$(awk -v name="$name" '
    $2 == name || $2 == "*" name {
      if (NF != 2 || length($1) != 64 || $1 ~ /[^0-9a-fA-F]/) exit 1
      hash = tolower($1); count++
    }
    END { if (count != 1) exit 1; print hash }
  ' "$manifest") || die "Checksum SHA-256 cho $name bị thiếu hoặc không hợp lệ"
  got=$(sha256sum "$path" | awk '{print tolower($1)}')
  [ "$want" = "$got" ] || die "Checksum SHA-256 không khớp: $name"
}
extract_web() {
  local archive="$1" destination="$2"
  # Escaped listings make control characters unambiguous. Reject links and
  # special files as well as absolute/traversing names before extracting as root.
  LC_ALL=C tar --list --gzip --file "$archive" --quoting-style=escape > "$tmp/web.paths" || die "Gói web không hợp lệ"
  awk 'index($0, "\\") || $0 ~ /^\// || $0 ~ /(^|\/)\.\.(\/|$)/ { exit 1 } END { if (NR == 0) exit 1 }' "$tmp/web.paths" || die "Gói web chứa đường dẫn không an toàn"
  LC_ALL=C tar --list --verbose --gzip --file "$archive" --quoting-style=escape > "$tmp/web.types" || die "Gói web không hợp lệ"
  awk 'substr($0, 1, 1) != "-" && substr($0, 1, 1) != "d" { exit 1 }' "$tmp/web.types" || die "Gói web chứa liên kết hoặc file đặc biệt"
  mkdir -p "$destination"
  tar --extract --gzip --file "$archive" --directory "$destination" --no-same-owner --no-same-permissions
  [ -f "$destination/index.html" ] || die "Gói web thiếu index.html"
  find "$destination" -type d -exec chmod 0755 {} +
  find "$destination" -type f -exec chmod 0644 {} +
}

if [ -n "$FROM_DIR" ]; then
  [ -x "$FROM_DIR/proxvn-server" ] || die "$FROM_DIR/proxvn-server không tồn tại"
  [ -d "$FROM_DIR/frontend" ] || die "$FROM_DIR/frontend không tồn tại"
  cp "$FROM_DIR/proxvn-server" "$tmp/proxvn-server"
  cp -a "$FROM_DIR/frontend" "$tmp/frontend"
  if [ -d "$FROM_DIR/bin" ]; then cp -a "$FROM_DIR/bin" "$tmp/bin"; fi
else
  SOURCE=${SOURCE%/}
  case "$SOURCE" in https://?*) ;; *) die "--source phải dùng HTTPS (bundle cục bộ dùng --from-dir)" ;; esac
  command -v curl >/dev/null || { apt-get update -qq && apt-get install -y -qq curl ca-certificates; }
  command -v sha256sum >/dev/null || die "Cần sha256sum để kiểm tra file tải về"
  download "$SOURCE/bin/SHA256SUMS-server.txt" "$tmp/server.sums" || die "Không tải được checksum server"
  # Tie every download URL to this release's checksums so a CDN copy of an
  # older file can never be served against them.
  rev=$(sha256sum "$tmp/server.sums" | cut -c1-16)
  download "$SOURCE/bin/server/proxvn-server-linux-$ARCH?rev=$rev" "$tmp/proxvn-server" || die "Không tải được server binary"
  verify_sha256 "$tmp/server.sums" "proxvn-server-linux-$ARCH" "$tmp/proxvn-server"
  download "$SOURCE/bin/server/proxvn-web.tar.gz?rev=$rev" "$tmp/web.tgz" || die "Không tải được giao diện web"
  verify_sha256 "$tmp/server.sums" proxvn-web.tar.gz "$tmp/web.tgz"
  extract_web "$tmp/web.tgz" "$tmp/frontend"
  if [ "$CLIENTS" = 1 ]; then
    mkdir -p "$tmp/bin/client"
    download "$SOURCE/bin/SHA256SUMS-client.txt" "$tmp/bin/SHA256SUMS-client.txt" || die "Không tải được checksum client"
    for f in proxvn-linux-amd64 proxvn-linux-arm64 proxvn-darwin-amd64 proxvn-darwin-arm64 proxvn-windows-amd64.exe proxvn-android-arm64; do
      download "$SOURCE/bin/client/$f?rev=$rev" "$tmp/bin/client/$f" || die "Không tải được $f"
      verify_sha256 "$tmp/bin/SHA256SUMS-client.txt" "$f" "$tmp/bin/client/$f"
    done
  fi
fi

# ---------------------------------------------------------------- user & dirs
id proxvn >/dev/null 2>&1 || useradd --system --home-dir "$DATA" --shell /usr/sbin/nologin proxvn
install -d -m 0755 "$APP" "$APP/frontend" "$APP/bin"
install -d -m 0750 -o proxvn -g proxvn "$DATA" "$DATA/backups"
install -d -m 0750 -o root -g proxvn "$ETC"
install -d -m 0700 -o root -g root "$UPDATES"

# Re-running an installer must not interrupt an existing tunnel. Updated
# deployments already have the managed updater; older ones retain a verified
# local bundle until the operator chooses a maintenance restart explicitly.
if [ -s "$APP/proxvn-server" ] && [ "$RESTART" = 0 ]; then
  if LC_ALL=C grep -aq 'PROXVN_UPDATE_MANAGED' "$APP/proxvn-server" && [ -z "$FROM_DIR" ]; then
    DATA_DIR="$DATA" PROXVN_UPDATE_STATE_DIR="$UPDATES" \
      "$APP/proxvn-server" update --stage --source "$SOURCE/bin"
    ok "Bản mới được tải/xác minh; sẽ áp dụng ở lần khởi động dịch vụ tiếp theo"
  else
    install -d -m 0700 "$UPDATES/installer-pending"
    install -m 0755 "$tmp/proxvn-server" "$UPDATES/installer-pending/proxvn-server"
    rm -rf "$UPDATES/installer-pending/frontend"
    cp -a "$tmp/frontend" "$UPDATES/installer-pending/frontend"
    if [ -d "$tmp/bin" ]; then
      rm -rf "$UPDATES/installer-pending/bin"
      cp -a "$tmp/bin" "$UPDATES/installer-pending/bin"
    fi
    warn "Đã giữ bundle xác minh tại $UPDATES/installer-pending; dịch vụ đang chạy không bị restart"
    warn "Trong cửa sổ bảo trì, sao lưu rồi chạy lại installer với --from-dir $UPDATES/installer-pending --restart"
  fi
  exit 0
fi

if [ -s "$APP/proxvn-server" ]; then
  warn "--restart: dừng dịch vụ để thay bản trong cửa sổ bảo trì đã chọn"
  install -d -m 0700 /var/backups/proxvn
  maintenance_backup=$(mktemp -d /var/backups/proxvn/installer-XXXXXXXX)
  install -d -m 0700 "$maintenance_backup/units"
  for unit in proxvn.service proxvn-update.service proxvn-update.timer; do
    if [ -f "/etc/systemd/system/$unit" ]; then cp -a "/etc/systemd/system/$unit" "$maintenance_backup/units/$unit"; fi
  done
  if systemctl is-active --quiet proxvn-update.timer; then timer_was_active=1; fi
  if systemctl is-active --quiet proxvn; then service_was_active=1; fi
  if systemctl is-enabled --quiet proxvn-update.timer; then timer_was_enabled=1; fi
  if systemctl is-enabled --quiet proxvn; then service_was_enabled=1; fi
  systemctl stop proxvn-update.timer >/dev/null 2>&1 || true
  systemctl stop proxvn
  # Snapshot the stopped database, including WAL/SHM, alongside the application.
  # Do not replace any installed files unless the complete snapshot succeeds.
  if ! cp -a "$APP" "$maintenance_backup/application" || ! cp -a "$DATA" "$maintenance_backup/data"; then
    if [ "$service_was_active" = 1 ]; then systemctl start proxvn || true; fi
    if [ "$timer_was_active" = 1 ]; then systemctl start proxvn-update.timer || true; fi
    die "Không tạo được snapshot đầy đủ; giữ bản cũ"
  fi
  rollback_needed=1
fi

# ---------------------------------------------------------------- binaries
install -m 0755 "$tmp/proxvn-server" "$APP/proxvn-server.new"
rm -rf "$APP/frontend.new"; cp -a "$tmp/frontend" "$APP/frontend.new"
if [ -d "$tmp/bin" ]; then rm -rf "$APP/bin.new"; cp -a "$tmp/bin" "$APP/bin.new"; fi
mv -f "$APP/proxvn-server.new" "$APP/proxvn-server"
rm -rf "$APP/frontend.old"; [ -d "$APP/frontend" ] && mv "$APP/frontend" "$APP/frontend.old"; mv "$APP/frontend.new" "$APP/frontend"; rm -rf "$APP/frontend.old"
if [ -d "$tmp/bin" ]; then rm -rf "$APP/bin"; mv "$APP/bin.new" "$APP/bin"; fi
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
RATE_LIMIT_BURST=200

# Tunnel bằng SSH, không cần cài client: ssh -p 443 -R0:localhost:3000 $PUBLIC_HOST
# SSH dùng chung cổng 443 với HTTPS (không cần mở thêm cổng firewall).
SSH_ON_HTTPS=true
# Cổng SSH riêng (vd 2222, nhớ mở firewall); 0 = không dùng.
SSH_GATEWAY_PORT=0
# false = bắt buộc API key. Giới hạn dưới đây chỉ áp dụng cho tunnel ẩn danh.
SSH_ANONYMOUS=true
SSH_ANON_TCP=true
SSH_ANON_TTL=60m
SSH_ANON_MAX_PER_IP=2
SSH_ANON_MAX_TOTAL=300
SSH_ANON_BANDWIDTH_KBPS=2048
SSH_ANON_QUOTA_MB=1024
# Trang cảnh báo an toàn cho người xem tunnel ẩn danh bằng trình duyệt.
SSH_ANON_WARNING=true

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
Environment=PROXVN_UPDATE_MANAGED=true
Environment=PROXVN_UPDATE_STATE_DIR=$UPDATES
Environment=PROXVN_UPDATE_SOURCE=$SOURCE/bin
WorkingDirectory=$DATA
ExecStartPre=+$APP/proxvn-server update --apply
ExecStart=$APP/proxvn-server -port 8881
ExecStartPost=+$APP/proxvn-server update --confirm
ExecStopPost=+$APP/proxvn-server update --recover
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

# Downloads happen in a separate root-owned service. This unit never starts,
# stops or restarts the tunnel service; activation happens before its next start.
cat > /etc/systemd/system/proxvn-update.service <<UNIT
[Unit]
Description=Download and verify the next compatible ProxVN release
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
User=root
EnvironmentFile=$ENVF
Environment=PROXVN_UPDATE_STATE_DIR=$UPDATES
Environment=PROXVN_UPDATE_SOURCE=$SOURCE/bin
WorkingDirectory=$DATA
ExecStart=$APP/proxvn-server update --stage --automatic
TimeoutStartSec=300
UMask=0077
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
ReadWritePaths=$UPDATES
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
UNIT
cat > /etc/systemd/system/proxvn-update.timer <<UNIT
[Unit]
Description=Check for compatible ProxVN releases without interrupting tunnels

[Timer]
OnBootSec=15min
OnUnitActiveSec=6h
RandomizedDelaySec=15min
Persistent=true
Unit=proxvn-update.service

[Install]
WantedBy=timers.target
UNIT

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
    client_header_timeout 10s;
    client_body_timeout 30s;
    keepalive_timeout 30s;
    reset_timedout_connection on;
    proxy_request_buffering off;
    proxy_buffering off;
    location / {
        proxy_pass http://$PLAIN;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$remote_addr;
        proxy_set_header Forwarded "";
        proxy_set_header X-Proxvn-Real-Ip "";
        proxy_set_header Upgrade \$http_upgrade;
        proxy_set_header Connection \$http_connection;
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
        proxy_connect_timeout 5s;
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
if [ "$AUTO_UPDATE" = 1 ]; then
  systemctl enable --now proxvn-update.timer >/dev/null 2>&1
else
  systemctl disable --now proxvn-update.timer >/dev/null 2>&1 || true
fi
systemctl start proxvn
for _ in $(seq 1 30); do
  curl -fsS http://127.0.0.1:8881/health >/dev/null 2>&1 && break; sleep 1
done
curl -fsS http://127.0.0.1:8881/health >/dev/null 2>&1 || { journalctl -u proxvn -n 40 --no-pager; die "Server không khởi động được"; }
rollback_needed=0
if [ -n "$maintenance_backup" ]; then ok "Giữ snapshot trước nâng cấp tại $maintenance_backup"; fi
PIN=$(openssl x509 -in "$DATA/server.crt" -outform DER 2>/dev/null | sha256sum | cut -d' ' -f1 || true)
IP=$(curl -fsS -4 https://api.ipify.org 2>/dev/null || hostname -I | awk '{print $1}')
# Clients derive https://DOMAIN from tunnel.DOMAIN automatically; any other
# tunnel hostname needs the discovery URL spelled out.
if [ "$PUBLIC_HOST" = "tunnel.$DOMAIN" ]; then
  CLIENT_LINE="proxvn --server $PUBLIC_HOST:8882 http 3000"
else
  CLIENT_LINE="proxvn --discovery-url https://$DOMAIN/api/public/connection http 3000"
fi
if grep -Eq '^SSH_ON_HTTPS=true|^SSH_GATEWAY_PORT=[1-9]' "$ENVF"; then
  SSH_FP=$(ssh-keygen -lf "$DATA/ssh_host_ed25519_key" 2>/dev/null | awk '{print $2}' || true)
  SSH_LINE="ssh -p 443 -R0:localhost:3000 $PUBLIC_HOST   (key ${SSH_FP:-xem Console → Hệ thống})"
else
  SSH_LINE="chưa bật — thêm SSH_ON_HTTPS=true vào $ENVF rồi systemctl restart proxvn"
fi

cat <<DONE

  ProxVN Server đang chạy.

  Website / Console : https://$DOMAIN/  ·  https://$DOMAIN/console/
  Tài khoản admin   : $(sed -n 's/^password: /admin \/ /p' "$DATA/admin-password.txt" 2>/dev/null || echo "xem $DATA/admin-password.txt")
  Client kết nối    : $CLIENT_LINE
                      (client tự lấy pin đã xác thực từ https://$DOMAIN: đổi VPS/chứng chỉ không cần
                       cập nhật client; cần website có chứng chỉ tin cậy công khai, vd Cloudflare proxy)
  Không cần client  : $SSH_LINE
  Cert pin (8882)   : ${PIN:-n/a}  (dự phòng: proxvn --server $PUBLIC_HOST:8882 --cert-pin <pin> http 3000)
  Port loại trừ     : ${busy:-không có}

  DNS cần có trên Cloudflare (SSL/TLS mode: Full):
    A  @       $IP   Proxied (cam)
    A  *       $IP   Proxied (cam)
    A  tunnel  $IP   DNS only (xám)

  Log:      journalctl -u proxvn -f
  Cấu hình: $ENVF  (sau khi sửa: systemctl restart proxvn)

DONE
