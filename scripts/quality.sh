#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
BACKEND_DIR="$ROOT_DIR/src/backend"

# Keep local and CI scans identical. Review these pins when updating Go.
readonly GOSEC_VERSION=v2.27.1
readonly GOVULNCHECK_VERSION=v1.10.0
TOOLS_DIR="${QUALITY_TOOLS_DIR:-${XDG_CACHE_HOME:-${HOME}/.cache}/proxvn/quality-tools}"

# Never turn a missing scanner into a successful quality gate. Install the
# pinned tool in its own cache rather than depending on PATH or a Docker daemon.
tool_binary() {
    local name="$1" module="$2" version="$3"
    local install_dir="$TOOLS_DIR/$name/$version"
    local binary="$install_dir/$name"
    if [[ ! -x "$binary" ]]; then
        printf 'Installing %s %s...\n' "$name" "$version" >&2
        mkdir -p "$install_dir"
        if ! GOBIN="$install_dir" go install "$module@$version"; then
            printf 'ERROR: could not install required scanner %s %s.\n' "$name" "$version" >&2
            return 1
        fi
    fi
    printf '%s\n' "$binary"
}

cd "$BACKEND_DIR"
printf '=== ProxVN quality checks ===\n'

printf '\n[1/6] Checking Go formatting...\n'
unformatted="$(gofmt -l .)"
if [[ -n "$unformatted" ]]; then
    printf 'ERROR: run gofmt on these files:\n%s\n' "$unformatted" >&2
    exit 1
fi

printf '\n[2/6] Verifying module checksums...\n'
go mod verify

printf '\n[3/6] Running go vet...\n'
go vet ./...

printf '\n[4/6] Running tests with the race detector...\n'
go test -race -timeout "${GO_TEST_TIMEOUT:-5m}" ./...

printf '\n[5/6] Running gosec %s...\n' "$GOSEC_VERSION"
gosec_binary="$(tool_binary gosec github.com/securego/gosec/v2/cmd/gosec "$GOSEC_VERSION")"
# G104 is the existing unchecked-error backlog (for example response/deferred
# writes). All other rules remain enabled; document false positives at the
# individual call site with a reason instead of disabling a whole rule.
"$gosec_binary" -exclude=G104 ./...

printf '\n[6/6] Running govulncheck %s...\n' "$GOVULNCHECK_VERSION"
govulncheck_binary="$(tool_binary govulncheck golang.org/x/vuln/cmd/govulncheck "$GOVULNCHECK_VERSION")"
"$govulncheck_binary" ./...

printf '\n=== ALL QUALITY CHECKS PASSED ===\n'
