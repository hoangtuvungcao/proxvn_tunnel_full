"""Release publishing regressions against isolated build and publication fixtures."""

import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts/release-manifest.py"
CLIENTS = (
    "proxvn-linux-amd64", "proxvn-linux-arm64", "proxvn-darwin-amd64",
    "proxvn-darwin-arm64", "proxvn-windows-amd64.exe", "proxvn-android-arm64",
)
SERVERS = (
    "proxvn-server-linux-amd64", "proxvn-server-linux-arm64",
    "proxvn-server-darwin-amd64", "proxvn-server-darwin-arm64",
    "proxvn-server-windows-amd64.exe", "proxvn-web.tar.gz",
)


class ReleaseManifestTests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix="proxvn-release-tests-")
        self.addCleanup(self.temporary.cleanup)
        self.bin = Path(self.temporary.name) / "build outputs"
        for kind, names in (("client", CLIENTS), ("server", SERVERS)):
            (self.bin / kind).mkdir(parents=True)
            for name in names:
                (self.bin / kind / name).write_bytes(f"release fixture {name}\n".encode())
        self.releases = self.bin / "releases"

    def run_publish(self, version="9.0.1", published_at="2026-12-01T00:00:00Z", **options):
        return subprocess.run(
            [sys.executable, str(SCRIPT), "--bin-dir", str(self.bin),
             "--version", version, "--published-at", published_at],
            stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True,
            check=False, timeout=15, **options,
        )

    def assert_success(self, result):
        self.assertEqual(result.returncode, 0, result.stdout)

    def stable_bytes(self):
        return (self.releases / "stable.json").read_bytes()

    def assert_no_staging(self):
        self.assertEqual([item.name for item in self.releases.iterdir() if item.name.startswith(".")], [])

    def test_complete_release_manifest_matches_published_bytes(self):
        self.assert_success(self.run_publish())
        release = self.releases / "9.0.1"
        manifest_bytes = (release / "manifest.json").read_bytes()
        self.assertEqual(self.stable_bytes(), manifest_bytes)
        manifest = json.loads(manifest_bytes)
        self.assertEqual(manifest["schema"], 1)
        self.assertEqual(manifest["version"], "9.0.1")
        self.assertEqual(manifest["protocol_major"], 9)
        self.assertEqual(manifest["published_at"], "2026-12-01T00:00:00Z")
        self.assertEqual(set(manifest["assets"]), set(CLIENTS + SERVERS))
        for kind, names in (("client", CLIENTS), ("server", SERVERS)):
            for name in names:
                with self.subTest(name=name):
                    metadata = manifest["assets"][name]
                    self.assertEqual(metadata["url"], f"releases/9.0.1/{kind}/{name}")
                    content = (self.bin / metadata["url"]).read_bytes()
                    self.assertEqual(content, (self.bin / kind / name).read_bytes())
                    self.assertEqual(metadata["sha256"], hashlib.sha256(content).hexdigest())
                    self.assertEqual(metadata["size"], len(content))
        self.assert_no_staging()

    def test_repeat_identical_release_preserves_original_publication(self):
        self.assert_success(self.run_publish())
        manifest = self.stable_bytes()
        asset = self.releases / "9.0.1/client/proxvn-linux-amd64"
        original_mtime = asset.stat().st_mtime_ns
        self.assert_success(self.run_publish(published_at="2026-12-02T01:02:03Z"))
        self.assertEqual(self.stable_bytes(), manifest)
        self.assertEqual(asset.stat().st_mtime_ns, original_mtime)
        self.assert_no_staging()

    @unittest.skipUnless(os.name == "posix", "POSIX serving permissions")
    def test_private_builder_umask_does_not_hide_public_release_assets(self):
        self.assert_success(self.run_publish(umask=0o077))
        for directory in (self.releases, self.releases / "9.0.1", self.releases / "9.0.1/client", self.releases / "9.0.1/server"):
            with self.subTest(directory=directory):
                self.assertEqual(directory.stat().st_mode & 0o777, 0o755)
        self.assertEqual((self.releases / "stable.json").stat().st_mode & 0o777, 0o644)
        self.assertEqual((self.releases / "9.0.1/manifest.json").stat().st_mode & 0o777, 0o644)
        self.assertEqual((self.releases / "9.0.1/client/proxvn-linux-amd64").stat().st_mode & 0o777, 0o755)
        self.assertEqual((self.releases / "9.0.1/server/proxvn-web.tar.gz").stat().st_mode & 0o777, 0o644)

    def test_changed_content_for_same_version_cannot_replace_release_or_stable(self):
        self.assert_success(self.run_publish())
        previous = self.stable_bytes()
        original = (self.releases / "9.0.1/client/proxvn-linux-amd64").read_bytes()
        (self.bin / "client/proxvn-linux-amd64").write_bytes(b"different build")
        result = self.run_publish()
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn("bump the version", result.stdout)
        self.assertEqual(self.stable_bytes(), previous)
        self.assertEqual((self.releases / "9.0.1/client/proxvn-linux-amd64").read_bytes(), original)
        self.assert_no_staging()

    def test_missing_asset_never_promotes_incomplete_release(self):
        self.assert_success(self.run_publish())
        previous = self.stable_bytes()
        for kind, names in (("client", CLIENTS), ("server", SERVERS)):
            for name in names:
                with self.subTest(name=name):
                    asset = self.bin / kind / name
                    content = asset.read_bytes()
                    asset.unlink()
                    result = self.run_publish(version="9.0.2")
                    self.assertNotEqual(result.returncode, 0, result.stdout)
                    self.assertEqual(self.stable_bytes(), previous)
                    self.assertFalse((self.releases / "9.0.2").exists())
                    asset.write_bytes(content)
        self.assert_no_staging()

    def test_empty_asset_never_promotes_incomplete_release(self):
        self.assert_success(self.run_publish())
        previous = self.stable_bytes()
        (self.bin / "server/proxvn-web.tar.gz").write_bytes(b"")
        result = self.run_publish(version="9.0.2")
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn("empty release asset", result.stdout)
        self.assertEqual(self.stable_bytes(), previous)
        self.assertFalse((self.releases / "9.0.2").exists())
        self.assert_no_staging()

    def test_next_version_promotes_without_changing_previous_release(self):
        self.assert_success(self.run_publish())
        previous = (self.releases / "9.0.1/manifest.json").read_bytes()
        (self.bin / "client/proxvn-linux-arm64").write_bytes(b"next version")
        self.assert_success(self.run_publish(version="9.1.0"))
        self.assertEqual((self.releases / "9.0.1/manifest.json").read_bytes(), previous)
        self.assertEqual(json.loads(self.stable_bytes())["version"], "9.1.0")
        self.assertEqual(self.stable_bytes(), (self.releases / "9.1.0/manifest.json").read_bytes())

    def test_corrupted_existing_release_cannot_be_republished(self):
        self.assert_success(self.run_publish())
        previous = self.stable_bytes()
        (self.releases / "9.0.1/server/proxvn-web.tar.gz").write_bytes(b"damaged")
        result = self.run_publish()
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn("damaged asset", result.stdout)
        self.assertEqual(self.stable_bytes(), previous)
        self.assert_no_staging()

    def test_stable_cannot_be_downgraded_accidentally(self):
        self.assert_success(self.run_publish())
        previous = self.stable_bytes()
        result = self.run_publish(version="9.0.0")
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn("backwards", result.stdout)
        self.assertEqual(self.stable_bytes(), previous)
        self.assertFalse((self.releases / "9.0.0").exists())
        self.assert_no_staging()

    def test_invalid_version_or_timestamp_cannot_create_releases(self):
        for version in ("../9.0.1", "9.0.1/../../escape", "v9.0.1", "09.0.1", "9.0.1-rc.1", "9.0", "2147483648.0.1"):
            with self.subTest(version=version):
                self.assertNotEqual(self.run_publish(version=version).returncode, 0)
        for published_at in ("", "2026-02-30T00:00:00Z", "2026-12-01", "2026-12-01T00:00:00+07:00"):
            with self.subTest(published_at=published_at):
                self.assertNotEqual(self.run_publish(published_at=published_at).returncode, 0)
        self.assertFalse(self.releases.exists())

    def test_publication_lock_prevents_concurrent_publishers(self):
        self.releases.mkdir()
        lock = self.releases / ".publish.lock"
        lock.mkdir()
        result = self.run_publish()
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn("locked", result.stdout)
        self.assertTrue(lock.is_dir())
        self.assertFalse((self.releases / "stable.json").exists())

    def test_invalid_existing_stable_is_preserved(self):
        self.releases.mkdir()
        stable = self.releases / "stable.json"
        for invalid in (b"not json", b"null", b'{"version":"9.0.1"}'):
            with self.subTest(invalid=invalid):
                stable.write_bytes(invalid)
                result = self.run_publish()
                self.assertNotEqual(result.returncode, 0, result.stdout)
                self.assertEqual(stable.read_bytes(), invalid)
                self.assertFalse((self.releases / "9.0.1").exists())
                self.assert_no_staging()

    def test_symlinked_build_asset_is_rejected(self):
        asset = self.bin / "client/proxvn-linux-amd64"
        asset.unlink()
        try:
            asset.symlink_to(self.bin / "client/proxvn-linux-arm64")
        except (OSError, NotImplementedError):
            self.skipTest("symlinks unavailable")
        result = self.run_publish()
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn("unsafe", result.stdout)
        self.assertFalse(self.releases.exists())


@unittest.skipUnless(os.name == "posix" and shutil.which("bash") and shutil.which("sha256sum"), "build-all.sh requires POSIX build tools")
class BuildAllPublicationTests(unittest.TestCase):
    """Exercise the release build wiring without compiling or touching repo bin/."""

    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix="proxvn-build-publication-")
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        (self.root / "scripts").mkdir()
        (self.root / "src/backend/internal/tunnel").mkdir(parents=True)
        (self.root / "src/backend/internal/tunnel/messages.go").write_text('const Version = "9.0.1"\n')
        shutil.copyfile(ROOT / "build-all.sh", self.root / "build-all.sh")
        for script in ("release-manifest.py", "package-web.py"):
            shutil.copyfile(ROOT / "scripts" / script, self.root / "scripts" / script)
        (self.root / "scripts/build-site.py").write_text(
            "from pathlib import Path\n"
            "frontend = Path(__file__).resolve().parents[1] / 'src/frontend'\n"
            "frontend.mkdir(parents=True, exist_ok=True)\n"
            "(frontend / 'index.html').write_text('<!doctype html><title>release</title>')\n"
        )
        mock_bin = self.root / "mock-bin"
        mock_bin.mkdir()
        go = mock_bin / "go"
        go.write_text(
            f"#!{sys.executable}\n"
            "import os, sys\n"
            "from pathlib import Path\n"
            "target = Path(sys.argv[sys.argv.index('-o') + 1])\n"
            "if target.name != os.environ.get('MOCK_SKIP_ASSET'):\n"
            "    target.write_bytes(('compiled fixture ' + target.name).encode())\n"
        )
        go.chmod(0o755)
        # Never let a test build reach the developer's real package signing key.
        self.environment = {**os.environ, "PATH": f"{mock_bin}{os.pathsep}{os.environ['PATH']}", "SOURCE_DATE_EPOCH": "0",
                            "PROXVN_SIGNING_GNUPGHOME": str(self.root / "no-signing-key")}

    def run_build(self, **environment):
        return subprocess.run(
            ["bash", str(self.root / "build-all.sh")], cwd=self.root,
            env={**self.environment, **environment},
            stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True,
            check=False, timeout=30,
        )

    def test_build_publishes_complete_release_and_identical_rebuild_is_idempotent(self):
        first = self.run_build()
        self.assertEqual(first.returncode, 0, first.stdout)
        stable = self.root / "bin/releases/stable.json"
        manifest = stable.read_bytes()
        snapshot = json.loads(manifest)
        self.assertEqual(set(snapshot["assets"]), set(CLIENTS + SERVERS))
        for metadata in snapshot["assets"].values():
            contents = (self.root / "bin" / metadata["url"]).read_bytes()
            self.assertEqual(hashlib.sha256(contents).hexdigest(), metadata["sha256"])
        # Regenerated website files get new filesystem mtimes on the next build.
        # The packaged bytes and immutable release must still remain identical.
        second = self.run_build()
        self.assertEqual(second.returncode, 0, second.stdout)
        self.assertEqual(stable.read_bytes(), manifest)

    def test_incomplete_build_cannot_change_existing_stable_release(self):
        first = self.run_build()
        self.assertEqual(first.returncode, 0, first.stdout)
        stable = self.root / "bin/releases/stable.json"
        manifest = stable.read_bytes()
        missing = self.run_build(MOCK_SKIP_ASSET="proxvn-linux-arm64")
        self.assertNotEqual(missing.returncode, 0, missing.stdout)
        self.assertIn("required regular file is missing", missing.stdout)
        self.assertEqual(stable.read_bytes(), manifest)


if __name__ == "__main__":
    unittest.main()
