#!/usr/bin/env bash
# Build ProxVN client + server (static, no cgo) for every platform, the web bundle used by the
# server installer, SHA-256 checksums, and immutable versioned update releases.
#   ./build-all.sh            (from the repository root)
set -euo pipefail
cd "$(dirname "$0")"

VERSION=$(sed -n 's/^const Version = "\(.*\)"/\1/p' src/backend/internal/tunnel/messages.go)
COMMIT=$(git rev-parse --short HEAD 2>/dev/null || echo dev)
LDFLAGS="-s -w -buildid="
export CGO_ENABLED=0

echo "ProxVN $VERSION ($COMMIT)"
rm -rf bin/client bin/server
mkdir -p bin/client bin/server

build() { # goos goarch pkg out
  printf '  %-8s %-6s %s\n' "$1" "$2" "$4"
  (cd src/backend && GOOS=$1 GOARCH=$2 go build -trimpath -ldflags="$LDFLAGS" -o "../../$4" "$3")
}

echo "client:"
build windows amd64 ./cmd/client bin/client/proxvn-windows-amd64.exe
build linux   amd64 ./cmd/client bin/client/proxvn-linux-amd64
build linux   arm64 ./cmd/client bin/client/proxvn-linux-arm64
build darwin  amd64 ./cmd/client bin/client/proxvn-darwin-amd64
build darwin  arm64 ./cmd/client bin/client/proxvn-darwin-arm64
build android arm64 ./cmd/client bin/client/proxvn-android-arm64

echo "server:"
build linux   amd64 ./cmd/server bin/server/proxvn-server-linux-amd64
build linux   arm64 ./cmd/server bin/server/proxvn-server-linux-arm64
build windows amd64 ./cmd/server bin/server/proxvn-server-windows-amd64.exe
build darwin  arm64 ./cmd/server bin/server/proxvn-server-darwin-arm64
build darwin  amd64 ./cmd/server bin/server/proxvn-server-darwin-amd64

echo "web bundle:"
python3 scripts/build-site.py >/dev/null
python3 scripts/package-web.py --source src/frontend --output bin/server/proxvn-web.tar.gz
echo "  bin/server/proxvn-web.tar.gz"

(cd bin/client && sha256sum * > ../SHA256SUMS-client.txt)
(cd bin/server && sha256sum * > ../SHA256SUMS-server.txt)
echo "checksums: bin/SHA256SUMS-client.txt, bin/SHA256SUMS-server.txt"

# Publish discovery metadata only after every platform and web asset is built.
# Existing version directories are immutable: changed builds need a new version.
python3 scripts/release-manifest.py --version "$VERSION"

# Signed .deb/.rpm packages and the APT/RPM repositories under bin/apt and bin/rpm.
# The signing key lives outside the repository (see docs/UPDATES.md).
if [ -d "${PROXVN_SIGNING_GNUPGHOME:-$HOME/.config/proxvn/package-signing}" ]; then
  python3 scripts/linux-packages.py --version "$VERSION"
else
  echo "linux packages: skipped (no signing key; create one with: python3 scripts/linux-packages.py --init-key)"
fi
