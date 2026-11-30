#!/bin/sh
# Start the ProxVN client for this machine. With no arguments it opens the
# guided setup; any arguments are passed through (e.g. ./run-client.sh http 3000).
cd "$(dirname "$0")"
case "$(uname -s)-$(uname -m)" in
  Linux-x86_64)  BIN=client/proxvn-linux-amd64 ;;
  Linux-aarch64) BIN=client/proxvn-linux-arm64 ;;
  Darwin-arm64)  BIN=client/proxvn-darwin-arm64 ;;
  Darwin-x86_64) BIN=client/proxvn-darwin-amd64 ;;
  *) echo "Unsupported platform: $(uname -s) $(uname -m)"; exit 1 ;;
esac
chmod +x "$BIN" 2>/dev/null
exec "./$BIN" "$@"
