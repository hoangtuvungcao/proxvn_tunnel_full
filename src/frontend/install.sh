#!/bin/sh
# ProxVN client installer — Linux, macOS, Android (Termux)
#   curl -fsSL https://__SITE_DOMAIN__/install.sh | sh
set -eu

BASE="${PROXVN_BASE:-https://__SITE_DOMAIN__}"
say() { printf '  %s\n' "$*"; }
die() { printf '  Lỗi: %s\n' "$*" >&2; exit 1; }

os=$(uname -s | tr '[:upper:]' '[:lower:]')
arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) die "kiến trúc $arch chưa được hỗ trợ — tải thủ công tại $BASE/download" ;;
esac
case "$os" in
  linux) if [ -n "${PREFIX:-}" ] && echo "$PREFIX" | grep -q termux; then os=android; fi ;;
  darwin) ;;
  *) die "hệ điều hành $os chưa được hỗ trợ — trên Windows dùng: irm $BASE/install.ps1 | iex" ;;
esac
[ "$os" = android ] && [ "$arch" != arm64 ] && die "Android chỉ hỗ trợ ARM64"

file="proxvn-$os-$arch"
url="$BASE/bin/client/$file"
tmp=$(mktemp -d 2>/dev/null || mktemp -d -t proxvn)
trap 'rm -rf "$tmp"' EXIT

printf '\n  ProxVN Tunnel — đang cài đặt cho %s/%s\n\n' "$os" "$arch"
if command -v curl >/dev/null 2>&1; then
  curl -fL --progress-bar "$url" -o "$tmp/proxvn" || die "không tải được $url"
  curl -fsSL "$BASE/bin/SHA256SUMS-client.txt" -o "$tmp/sums" 2>/dev/null || true
elif command -v wget >/dev/null 2>&1; then
  wget -q --show-progress "$url" -O "$tmp/proxvn" || die "không tải được $url"
  wget -q "$BASE/bin/SHA256SUMS-client.txt" -O "$tmp/sums" 2>/dev/null || true
else
  die "cần curl hoặc wget"
fi

# Verify checksum when available
if [ -s "$tmp/sums" ]; then
  want=$(grep " $file\$" "$tmp/sums" | awk '{print $1}' | head -n1 || true)
  if [ -n "$want" ]; then
    if command -v sha256sum >/dev/null 2>&1; then got=$(sha256sum "$tmp/proxvn" | awk '{print $1}')
    else got=$(shasum -a 256 "$tmp/proxvn" | awk '{print $1}'); fi
    [ "$want" = "$got" ] || die "checksum không khớp — file tải về có thể bị hỏng"
    say "Đã kiểm tra checksum SHA-256"
  fi
fi
chmod +x "$tmp/proxvn"

if [ "$os" = android ]; then dest="$PREFIX/bin"
elif [ -w /usr/local/bin ]; then dest=/usr/local/bin
elif command -v sudo >/dev/null 2>&1 && [ -t 0 -o -t 1 ]; then dest=/usr/local/bin; SUDO=sudo
else dest="$HOME/.local/bin"; fi
mkdir -p "$dest" 2>/dev/null || ${SUDO:-} mkdir -p "$dest"
if [ "$os" = darwin ]; then xattr -d com.apple.quarantine "$tmp/proxvn" 2>/dev/null || true; fi
${SUDO:-} mv "$tmp/proxvn" "$dest/proxvn"

say "Đã cài: $dest/proxvn"
case ":$PATH:" in *":$dest:"*) ;; *) say "Thêm vào PATH:  export PATH=\"$dest:\$PATH\"" ;; esac
printf '\n  Bắt đầu:\n    proxvn                 # hướng dẫn từng bước\n    proxvn http 3000       # web → https://xxx.__HTTP_DOMAIN__\n    proxvn tcp 22          # SSH\n\n  Tài liệu: %s/docs/\n\n' "$BASE"
