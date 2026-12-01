#!/usr/bin/env bash
set -euo pipefail

# Compilation checks only. Native tests run in the CI operating-system matrix;
# Android/Termux execution still requires an Android device or emulator.
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
backend_dir="$(cd "$script_dir/../src/backend" && pwd)"
platform_work_dir="$(mktemp -d "${TMPDIR:-/tmp}/proxvn-platforms.XXXXXXXX")"
trap 'rm -rf -- "$platform_work_dir"' EXIT
cd "$backend_dir"

compile_target() {
    local goos="$1" goarch="$2" command="$3" output="$4"
    printf 'Compiling %s for %s/%s\n' "$command" "$goos" "$goarch"
    CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go build -trimpath \
        -ldflags='-s -w -buildid=' -o "$platform_work_dir/$output" "./cmd/$command"
}

compile_target windows amd64 client proxvn-windows-amd64.exe
compile_target linux   amd64 client proxvn-linux-amd64
compile_target linux   arm64 client proxvn-linux-arm64
compile_target darwin  amd64 client proxvn-darwin-amd64
compile_target darwin  arm64 client proxvn-darwin-arm64
compile_target android arm64 client proxvn-android-arm64

compile_target linux   amd64 server proxvn-server-linux-amd64
compile_target linux   arm64 server proxvn-server-linux-arm64
compile_target windows amd64 server proxvn-server-windows-amd64.exe
compile_target darwin  arm64 server proxvn-server-darwin-arm64
compile_target darwin  amd64 server proxvn-server-darwin-amd64

# Build the whole test suite for foreign desktop platforms as well. This catches
# test-only portability errors without presenting cross-compilation as a test run.
for target in windows/amd64 darwin/amd64 darwin/arm64; do
    test_dir="$platform_work_dir/tests-${target//\//-}"
    mkdir -p "$test_dir"
    printf 'Compiling test binaries for %s (execution is separate)\n' "$target"
    CGO_ENABLED=0 GOOS="${target%/*}" GOARCH="${target#*/}" \
        go test -c -o "$test_dir/" ./...
done

printf 'All 11 release targets and desktop test binaries compiled successfully.\n'
