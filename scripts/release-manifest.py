#!/usr/bin/env python3
"""Publish verified build outputs as an immutable release and atomic stable manifest.

Run after build-all.sh, or use --bin-dir to publish a prepared build directory.
The HTTPS server exposes this directory under /bin/. Every asset URL is relative
to that download root, so clients keep downloads on the configured HTTPS origin.
"""

import argparse
from contextlib import contextmanager
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import tempfile


ROOT = Path(__file__).resolve().parents[1]
ASSETS = {
    "client": (
        "proxvn-linux-amd64", "proxvn-linux-arm64", "proxvn-darwin-amd64",
        "proxvn-darwin-arm64", "proxvn-windows-amd64.exe", "proxvn-android-arm64",
    ),
    "server": (
        "proxvn-server-linux-amd64", "proxvn-server-linux-arm64",
        "proxvn-server-darwin-amd64", "proxvn-server-darwin-arm64",
        "proxvn-server-windows-amd64.exe", "proxvn-web.tar.gz",
    ),
}
VERSION = re.compile(r"(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\Z")
SHA256 = re.compile(r"[0-9a-f]{64}\Z")


def version_tuple(version):
    if not isinstance(version, str) or not VERSION.fullmatch(version):
        raise ValueError("version must be a stable semantic version such as 9.0.1")
    parts = tuple(map(int, version.split(".")))
    if any(part > 2**31 - 1 for part in parts):
        raise ValueError("version components must fit in a signed 32-bit integer")
    return parts


def timestamp(value):
    try:
        parsed = datetime.strptime(value, "%Y-%m-%dT%H:%M:%SZ")
    except (TypeError, ValueError) as error:
        raise ValueError("published_at must be a UTC RFC3339 timestamp with seconds") from error
    if parsed.strftime("%Y-%m-%dT%H:%M:%SZ") != value:
        raise ValueError("published_at must use YYYY-MM-DDTHH:MM:SSZ")
    return value


def digest(path):
    checksum = hashlib.sha256()
    size = 0
    with path.open("rb") as source:
        for chunk in iter(lambda: source.read(1024 * 1024), b""):
            checksum.update(chunk)
            size += len(chunk)
    if size == 0:
        raise ValueError(f"empty release asset: {path}")
    return checksum.hexdigest(), size


def regular_file(path):
    if path.is_symlink() or not path.is_file():
        raise ValueError(f"required regular file is missing or unsafe: {path}")


def read_manifest(path):
    regular_file(path)
    try:
        manifest = json.loads(path.read_text(encoding="utf-8"))
        if not isinstance(manifest, dict):
            raise ValueError("manifest must be an object")
        parts = version_tuple(manifest["version"])
        if type(manifest["schema"]) is not int or manifest["schema"] != 1:
            raise ValueError("unsupported manifest schema")
        if type(manifest["protocol_major"]) is not int or manifest["protocol_major"] != parts[0]:
            raise ValueError("manifest protocol major does not match version")
        timestamp(manifest["published_at"])
        entries = manifest["assets"]
        if not isinstance(entries, dict) or set(entries) != {name for names in ASSETS.values() for name in names}:
            raise ValueError("manifest does not contain the complete release asset set")
        for kind, names in ASSETS.items():
            for name in names:
                asset = entries[name]
                if not isinstance(asset, dict) or asset.get("url") != f"releases/{manifest['version']}/{kind}/{name}":
                    raise ValueError(f"invalid asset URL: {name}")
                if not isinstance(asset.get("sha256"), str) or not SHA256.fullmatch(asset["sha256"]):
                    raise ValueError(f"invalid SHA-256: {name}")
                if type(asset.get("size")) is not int or asset["size"] <= 0:
                    raise ValueError(f"invalid asset size: {name}")
        return manifest
    except (KeyError, TypeError, json.JSONDecodeError, UnicodeError, ValueError) as error:
        raise ValueError(f"invalid existing manifest {path}: {error}") from error


def encode_manifest(manifest):
    return (json.dumps(manifest, indent=2, sort_keys=True) + "\n").encode("utf-8")


def write_file(path, data):
    with path.open("wb") as output:
        output.write(data)
        path.chmod(0o644)
        output.flush()
        os.fsync(output.fileno())


def copy_asset(source, target):
    with source.open("rb") as incoming, target.open("wb") as output:
        shutil.copyfileobj(incoming, output)
        target.chmod(0o644 if target.name.endswith(".tar.gz") else 0o755)
        output.flush()
        os.fsync(output.fileno())


def sync_directory(directory):
    # Windows supports fsync on files but not opening directories for fsync.
    # POSIX needs both file data and parent entries durable before promotion.
    if os.name == "posix":
        descriptor = os.open(directory, os.O_RDONLY | getattr(os, "O_DIRECTORY", 0))
        try:
            os.fsync(descriptor)
        finally:
            os.close(descriptor)


@contextmanager
def publish_lock(releases):
    lock = releases / ".publish.lock"
    try:
        lock.mkdir()
    except FileExistsError as error:
        raise ValueError(f"release publication is locked: {lock}; check for an active publisher before removing a stale lock") from error
    try:
        yield
    finally:
        lock.rmdir()


def verify_existing(release, candidate):
    if release.is_symlink() or not release.is_dir():
        raise ValueError(f"release version path is not a regular directory: {release}")
    existing = read_manifest(release / "manifest.json")
    # An idempotent publication retains the original publication time.
    comparable = {**candidate, "published_at": existing["published_at"]}
    if existing != comparable:
        raise ValueError(f"immutable release {candidate['version']} already exists with different content; bump the version")
    expected = {"manifest.json", *ASSETS}
    for kind, names in ASSETS.items():
        for name in names:
            asset = release / kind / name
            expected.add(f"{kind}/{name}")
            regular_file(asset)
            checksum, size = digest(asset)
            if (checksum, size) != (existing["assets"][name]["sha256"], existing["assets"][name]["size"]):
                raise ValueError(f"immutable release has a damaged asset: {asset}")
    actual = set()
    for item in release.rglob("*"):
        if item.is_symlink():
            raise ValueError(f"immutable release contains a symlink: {item}")
        actual.add(item.relative_to(release).as_posix())
    if actual != expected:
        raise ValueError(f"immutable release contains unexpected or missing files: {release}")
    return existing


def publish(bin_dir, version, published_at=None):
    parts = version_tuple(version)
    published_at = timestamp(published_at) if published_at is not None else datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    bin_dir = Path(bin_dir).resolve()
    # Validate every input before creating a release or changing stable metadata.
    for kind, names in ASSETS.items():
        source_dir = bin_dir / kind
        if source_dir.is_symlink() or not source_dir.is_dir():
            raise ValueError(f"missing or unsafe build directory: {source_dir}")
        for name in names:
            regular_file(source_dir / name)
    releases = bin_dir / "releases"
    if releases.is_symlink():
        raise ValueError(f"release directory must not be a symlink: {releases}")
    releases.mkdir(exist_ok=True)
    # Download assets remain readable by the serving account even when a root
    # release build uses umask 077. Private staging locks keep their own modes.
    releases.chmod(0o755)
    sync_directory(bin_dir)
    stable = releases / "stable.json"
    release = releases / version
    with publish_lock(releases):
        if stable.exists() or stable.is_symlink():
            previous = read_manifest(stable)
            if version_tuple(previous["version"]) > parts:
                raise ValueError(f"refusing to move stable backwards from {previous['version']} to {version}")
        with tempfile.TemporaryDirectory(prefix=f".{version}-", dir=releases) as temporary:
            staged = Path(temporary)
            staged.chmod(0o755)
            manifest = {
                "schema": 1,
                "version": version,
                "protocol_major": parts[0],
                "published_at": published_at,
                "assets": {},
            }
            for kind, names in ASSETS.items():
                (staged / kind).mkdir()
                (staged / kind).chmod(0o755)
                for name in names:
                    asset = staged / kind / name
                    copy_asset(bin_dir / kind / name, asset)
                    checksum, size = digest(asset)
                    manifest["assets"][name] = {
                        "url": f"releases/{version}/{kind}/{name}",
                        "sha256": checksum,
                        "size": size,
                    }
                sync_directory(staged / kind)
            if release.exists() or release.is_symlink():
                manifest = verify_existing(release, manifest)
            else:
                write_file(staged / "manifest.json", encode_manifest(manifest))
                sync_directory(staged)
                staged.rename(release)
                sync_directory(releases)
            # Both the complete version directory and manifest exist before the
            # discovery URL is atomically replaced. Never edit a release in place.
            descriptor, temporary_manifest = tempfile.mkstemp(prefix=".stable-", dir=releases)
            os.close(descriptor)
            pointer = Path(temporary_manifest)
            try:
                write_file(pointer, encode_manifest(manifest))
                os.replace(pointer, stable)
                sync_directory(releases)
            finally:
                pointer.unlink(missing_ok=True)
    return release


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", required=True, help="stable semantic version, e.g. 9.0.1")
    parser.add_argument("--bin-dir", type=Path, default=ROOT / "bin", help="directory containing client/ and server/ build outputs")
    parser.add_argument("--published-at", help="UTC RFC3339 timestamp, e.g. 2026-12-01T00:00:00Z")
    args = parser.parse_args()
    try:
        release = publish(args.bin_dir, args.version, args.published_at)
    except (OSError, ValueError) as error:
        parser.exit(1, f"Release publication failed: {error}\n")
    print(f"Immutable release: {release}")
    print(f"Stable manifest: {release.parent / 'stable.json'}")


if __name__ == "__main__":
    main()
