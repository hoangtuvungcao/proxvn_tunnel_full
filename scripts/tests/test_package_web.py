"""Reproducible archive and safe-source checks for the release web bundle."""

import gzip
import os
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
import unittest


SCRIPT = Path(__file__).resolve().parents[1] / "package-web.py"


class PackageWebTests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix="proxvn-web-package-")
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        self.source = self.root / "frontend"
        (self.source / "assets").mkdir(parents=True)
        (self.source / "index.html").write_text("<!doctype html><title>Release</title>")
        (self.source / "assets/site.js").write_text("console.log('release');\n")
        self.output = self.root / "server/proxvn-web.tar.gz"

    def run_package(self, output=None, **environment):
        return subprocess.run(
            [sys.executable, str(SCRIPT), "--source", str(self.source),
             "--output", str(output or self.output)],
            env={**os.environ, "SOURCE_DATE_EPOCH": "0", **environment},
            stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True,
            check=False, timeout=15,
        )

    def test_repeated_packaging_ignores_file_mtimes_and_host_permissions(self):
        first = self.run_package()
        self.assertEqual(first.returncode, 0, first.stdout)
        original = self.output.read_bytes()
        for path in self.source.rglob("*"):
            os.utime(path, (1800000000, 1800000000))
            path.chmod(0o755 if path.is_file() else 0o700)
        second = self.run_package()
        self.assertEqual(second.returncode, 0, second.stdout)
        self.assertEqual(self.output.read_bytes(), original)
        self.assertEqual(list(self.output.parent.glob(".web-*")), [])

    def test_tar_members_have_sorted_paths_fixed_timestamps_and_numeric_owner(self):
        result = self.run_package(SOURCE_DATE_EPOCH="1796083200")
        self.assertEqual(result.returncode, 0, result.stdout)
        with tarfile.open(self.output, "r:gz") as archive:
            members = archive.getmembers()
            self.assertEqual([member.name for member in members], [".", "./assets", "./assets/site.js", "./index.html"])
            for member in members:
                with self.subTest(member=member.name):
                    self.assertEqual(member.uid, 0)
                    self.assertEqual(member.gid, 0)
                    self.assertEqual(member.uname, "")
                    self.assertEqual(member.gname, "")
                    self.assertEqual(member.mtime, 1796083200)
                    self.assertEqual(member.mode, 0o755 if member.isdir() else 0o644)
                    self.assertTrue(member.isdir() or member.isfile())
            self.assertEqual(archive.extractfile("./index.html").read(), (self.source / "index.html").read_bytes())
        # RFC1952 stores gzip MTIME as a little-endian unsigned integer.
        compressed = self.output.read_bytes()
        self.assertEqual(int.from_bytes(compressed[4:8], "little"), 1796083200)
        self.assertEqual(compressed[3] & 8, 0, "gzip must not include a host-dependent filename")
        self.assertTrue(gzip.decompress(compressed))

    def test_invalid_epoch_preserves_previous_archive(self):
        self.assertEqual(self.run_package().returncode, 0)
        original = self.output.read_bytes()
        for epoch in ("-1", "4294967296", "not-a-number"):
            with self.subTest(epoch=epoch):
                result = self.run_package(SOURCE_DATE_EPOCH=epoch)
                self.assertNotEqual(result.returncode, 0, result.stdout)
                self.assertEqual(self.output.read_bytes(), original)

    def test_output_inside_web_root_is_rejected(self):
        result = self.run_package(output=self.source / "bundle.tar.gz")
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn("outside", result.stdout)
        self.assertFalse((self.source / "bundle.tar.gz").exists())

    def test_missing_index_preserves_previous_archive(self):
        self.assertEqual(self.run_package().returncode, 0)
        original = self.output.read_bytes()
        (self.source / "index.html").unlink()
        result = self.run_package()
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn("missing root index.html", result.stdout)
        self.assertEqual(self.output.read_bytes(), original)

    def test_symlink_source_is_rejected_without_replacing_archive(self):
        self.assertEqual(self.run_package().returncode, 0)
        original = self.output.read_bytes()
        try:
            (self.source / "linked.html").symlink_to(self.source / "index.html")
        except (OSError, NotImplementedError):
            self.skipTest("symlinks unavailable")
        result = self.run_package()
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn("link or special file", result.stdout)
        self.assertEqual(self.output.read_bytes(), original)


if __name__ == "__main__":
    unittest.main()
