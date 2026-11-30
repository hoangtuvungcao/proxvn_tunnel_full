#!/bin/sh
# Run the ProxVN server in the foreground (for testing).
# For production on Linux use the installer instead:
#   curl -fsSL https://proxvn.io.vn/install-server.sh | sudo bash -s -- --domain example.com
cd "$(dirname "$0")/.."
[ -f .env ] || echo "No .env found - copy .env.server.example to .env (defaults are used otherwise)."
case "$(uname -m)" in aarch64|arm64) A=arm64 ;; *) A=amd64 ;; esac
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
exec "./bin/server/proxvn-server-$OS-$A" -port 8881
