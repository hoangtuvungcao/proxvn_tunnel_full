"""End-to-end checks for scripts/linux-packages.py (skipped without gpg/nfpm)."""
import gzip
import hashlib
import importlib.util
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
import xml.etree.ElementTree as ET
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts/linux-packages.py"
spec = importlib.util.spec_from_file_location("linux_packages", SCRIPT)
linux_packages = importlib.util.module_from_spec(spec)
spec.loader.exec_module(linux_packages)


def nfpm_available():
    if os.environ.get("NFPM"):
        return True
    cache = Path(os.environ.get("XDG_CACHE_HOME") or Path.home() / ".cache")
    return (cache / "proxvn/quality-tools/nfpm" / linux_packages.NFPM_VERSION / "nfpm").exists()


class PackagingInputsTests(unittest.TestCase):
    def test_package_scripts_are_posix_sh(self):
        for name in ("package-update.sh", "postinstall.sh", "preremove.sh", "postremove.sh"):
            with self.subTest(name=name):
                subprocess.run(["sh", "-n", str(ROOT / "packaging/linux" / name)], check=True)

    def test_postremove_marker_matches_postinstall(self):
        post = (ROOT / "packaging/linux/postinstall.sh").read_text()
        remove = (ROOT / "packaging/linux/postremove.sh").read_text()
        marker = remove.split("MARK='", 1)[1].split("'", 1)[0]
        self.assertIn("MARK='" + marker, post)

    def test_timer_name_does_not_clash_with_server_updater(self):
        # install-server.sh owns proxvn-update.timer on servers.
        self.assertTrue((ROOT / "packaging/linux/proxvn-package-update.timer").exists())
        self.assertNotIn("proxvn-update.timer", (ROOT / "packaging/linux/nfpm.yaml").read_text())


@unittest.skipUnless(shutil.which("gpg") and shutil.which("gpgv") and nfpm_available(), "gpg/nfpm unavailable")
class RepositoryBuildTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory()
        base = Path(cls.tmp.name)
        cls.bin = base / "bin"
        (cls.bin / "client").mkdir(parents=True)
        cls.env = {**os.environ, "PROXVN_SIGNING_GNUPGHOME": str(base / "gnupg")}
        subprocess.run([sys.executable, str(SCRIPT), "--init-key"], env=cls.env, check=True, stdout=subprocess.DEVNULL)
        for version in ("9.0.1", "9.0.2"):
            for arch in ("amd64", "arm64"):
                (cls.bin / "client" / f"proxvn-linux-{arch}").write_text(f"#!/bin/sh\necho proxvn {version}\n")
            subprocess.run([sys.executable, str(SCRIPT), "--version", version, "--bin-dir", str(cls.bin)],
                           env=cls.env, check=True, stdout=subprocess.DEVNULL)
        cls.keyring = cls.bin / "apt/proxvn-archive-keyring.gpg"

    @classmethod
    def tearDownClass(cls):
        cls.tmp.cleanup()

    def gpgv(self, *files):
        return subprocess.run(["gpgv", "--keyring", str(self.keyring), *map(str, files)],
                              stdout=subprocess.PIPE, stderr=subprocess.STDOUT, check=False)

    def test_apt_release_is_signed_and_indexes_match(self):
        dist = self.bin / "apt/dists/stable"
        self.assertEqual(self.gpgv(dist / "InRelease").returncode, 0)
        self.assertEqual(self.gpgv(dist / "Release.gpg", dist / "Release").returncode, 0)
        release = (dist / "Release").read_text()
        self.assertIn("Acquire-By-Hash: yes", release)
        for arch in ("amd64", "arm64"):
            packages = (dist / f"main/binary-{arch}/Packages").read_bytes()
            digest = hashlib.sha256(packages).hexdigest()
            self.assertIn(f" {digest} ", release)
            self.assertEqual((dist / f"main/binary-{arch}/by-hash/SHA256" / digest).read_bytes(), packages)
            self.assertEqual(gzip.decompress((dist / f"main/binary-{arch}/Packages.gz").read_bytes()), packages)
            text = packages.decode()
            self.assertEqual(text.count("Package: proxvn"), 2)
            self.assertLess(text.index("Version: 9.0.2"), text.index("Version: 9.0.1"))
            for line in text.splitlines():
                if line.startswith("Filename: "):
                    deb = self.bin / "apt" / line.split(": ", 1)[1]
                    self.assertTrue(deb.is_file(), deb)

    def test_rpm_repodata_is_signed_and_consistent(self):
        for arch in ("x86_64", "aarch64"):
            repodata = self.bin / "rpm" / arch / "repodata"
            self.assertEqual(self.gpgv(repodata / "repomd.xml.asc", repodata / "repomd.xml").returncode, 0)
            ns = {"r": "http://linux.duke.edu/metadata/repo", "c": "http://linux.duke.edu/metadata/common",
                  "rpm": "http://linux.duke.edu/metadata/rpm"}
            repomd = ET.parse(repodata / "repomd.xml")
            primary = None
            for data in repomd.findall("r:data", ns):
                href = data.find("r:location", ns).get("href")
                blob = (self.bin / "rpm" / arch / href).read_bytes()
                self.assertEqual(hashlib.sha256(blob).hexdigest(), data.find("r:checksum", ns).text)
                if data.get("type") == "primary":
                    primary = ET.fromstring(gzip.decompress(blob))
            packages = primary.findall("c:package", ns)
            self.assertEqual(sorted(p.find("c:version", ns).get("ver") for p in packages), ["9.0.1", "9.0.2"])
            for package in packages:
                rpm = self.bin / "rpm" / arch / package.find("c:location", ns).get("href")
                self.assertEqual(hashlib.sha256(rpm.read_bytes()).hexdigest(), package.find("c:checksum", ns).text)
                files = [f.text for f in package.findall("c:format/c:file", ns)]
                self.assertIn("/usr/bin/proxvn", files)
                self.assertIn("/etc/default/proxvn", files)

    def test_published_packages_are_immutable_and_latest_alias_tracks_newest(self):
        deb = self.bin / "apt/pool/main/p/proxvn/proxvn_9.0.2_amd64.deb"
        before = deb.read_bytes()
        result = subprocess.run([sys.executable, str(SCRIPT), "--version", "9.0.2", "--bin-dir", str(self.bin)],
                                env=self.env, check=True, stdout=subprocess.PIPE, text=True)
        self.assertIn("keep", result.stdout)
        self.assertEqual(deb.read_bytes(), before)
        self.assertEqual((self.bin / "apt/proxvn_latest_amd64.deb").read_bytes(), before)
        control = linux_packages.deb_control(deb)
        self.assertIn("Version: 9.0.2-1", control)
        info = linux_packages.rpm_info(self.bin / "rpm/x86_64/proxvn-9.0.2-1.x86_64.rpm")
        self.assertEqual((info["name"], info["version"], info["arch"]), ("proxvn", "9.0.2", "x86_64"))


if __name__ == "__main__":
    unittest.main()
