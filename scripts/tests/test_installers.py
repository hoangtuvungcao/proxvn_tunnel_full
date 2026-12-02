"""Installer regression tests: local release fixtures, no network/system install.

Run with: python3 -m unittest discover -s scripts/tests -p test_installers.py
"""

import hashlib
import io
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tarfile
import tempfile
import textwrap
import unittest


ROOT = Path(__file__).resolve().parents[2]
CLIENT_FILES = (
    "proxvn-linux-amd64", "proxvn-linux-arm64", "proxvn-darwin-amd64",
    "proxvn-darwin-arm64", "proxvn-windows-amd64.exe", "proxvn-android-arm64",
)


class InstallerFixtures(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix="proxvn-installers-")
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        self.release = self.root / "release"
        self.mock_bin = self.root / "mock-bin"
        self.mock_bin.mkdir()
        self.temp = self.root / "tmp"
        self.temp.mkdir()
        self.log = self.root / "calls.log"
        self.environment = {
            **os.environ,
            "PATH": f"{self.mock_bin}{os.pathsep}{os.environ['PATH']}",
            "HOME": str(self.root / "home"),
            "PREFIX": str(self.root / "termux"),
            "LOCALAPPDATA": str(self.root / "appdata"),
            "TMPDIR": str(self.temp),
            "TMP": str(self.temp),
            "TEMP": str(self.temp),
            "PROXVN_BASE": "https://release.invalid",
            "MOCK_RELEASE": str(self.release),
            "MOCK_CALLS": str(self.log),
        }
        self.write_mock("uname", """
            import sys
            print('Linux' if '-s' in sys.argv else 'aarch64')
        """)
        self.write_mock("curl", """
            import os
            from pathlib import Path
            import shutil
            import sys
            from urllib.parse import urlsplit
            args = sys.argv[1:]
            with open(os.environ['MOCK_CALLS'], 'a') as log:
                log.write('curl ' + ' '.join(args) + '\\n')
            if os.environ.get('NO_DOWNLOAD'):
                sys.exit(98)
            if '--proto' not in args or '--proto-redir' not in args:
                sys.exit(97)
            url = next(arg for arg in args if arg.startswith('https://'))
            source = Path(os.environ['MOCK_RELEASE']) / urlsplit(url).path.lstrip('/')
            if not source.is_file():
                sys.exit(22)
            shutil.copyfile(source, args[args.index('-o') + 1])
        """)
        # Server tests stop at the first installation write. All preparation
        # before this sentinel runs against private temporary fixture files.
        self.write_mock("id", "import sys\nprint('0') if '-u' in sys.argv else None")
        self.write_mock("systemctl", "raise SystemExit('systemctl must never run')")
        self.write_mock("install", "print('STAGED_BUNDLE_VERIFIED')\nraise SystemExit(77)")
        self.write_mock("useradd", "raise SystemExit('useradd must never run')")
        for filename in CLIENT_FILES:
            self.write_release(f"bin/client/{filename}", f"verified {filename}\n".encode())
        self.write_release("bin/server/proxvn-server-linux-arm64", b"verified server\n")
        self.make_archive()
        self.manifest("client", CLIENT_FILES)
        self.manifest("server", ("proxvn-server-linux-arm64", "proxvn-web.tar.gz"))

    def write_mock(self, name, source):
        target = self.mock_bin / name
        target.write_text(f"#!{sys.executable}\n" + textwrap.dedent(source))
        target.chmod(0o755)

    def write_release(self, name, content):
        target = self.release / name
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(content)
        return target

    def manifest(self, kind, names):
        lines = [
            f"{hashlib.sha256((self.release / 'bin' / kind / name).read_bytes()).hexdigest()}  {name}\n"
            for name in names
        ]
        return self.write_release(f"bin/SHA256SUMS-{kind}.txt", "".join(lines).encode())

    def make_archive(self, extra=None):
        archive = self.release / "bin/server/proxvn-web.tar.gz"
        archive.parent.mkdir(parents=True, exist_ok=True)
        with tarfile.open(archive, "w:gz") as bundle:
            data = b"<!doctype html><title>ProxVN fixture</title>"
            index = tarfile.TarInfo("./index.html")
            index.size = len(data)
            bundle.addfile(index, io.BytesIO(data))
            if extra is not None:
                info = tarfile.TarInfo(extra[0])
                info.type = extra[1]
                info.linkname = extra[2] if len(extra) > 2 else ""
                if info.isfile():
                    info.size = 1
                    bundle.addfile(info, io.BytesIO(b"x"))
                else:
                    bundle.addfile(info)

    def run_script(self, filename, *arguments, **environment):
        return subprocess.run(
            ["sh" if filename == "install.sh" else "bash", str(ROOT / "src/frontend" / filename), *arguments],
            env={**self.environment, **environment},
            text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
            check=False, timeout=15,
        )

    def run_server(self, *arguments, **environment):
        return self.run_script(
            "install-server.sh", "--domain", "example.com",
            "--no-tune", "--no-swap", "--no-nginx", *arguments, **environment,
        )

    def assert_rejected(self, result):
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertNotIn("STAGED_BUNDLE_VERIFIED", result.stdout)
        self.assertEqual(list(self.temp.iterdir()), [], "temporary downloads were not removed")


class InstallerTests(InstallerFixtures):
    def test_client_installs_verified_binary_and_ignores_inherited_sudo(self):
        result = self.run_script("install.sh", SUDO="must-not-run")
        self.assertEqual(result.returncode, 0, result.stdout)
        installed = self.root / "termux/bin/proxvn"
        self.assertEqual(installed.read_bytes(), b"verified proxvn-android-arm64\n")
        self.assertTrue(os.access(installed, os.X_OK))
        self.assertEqual(list(self.temp.iterdir()), [])

    def test_client_missing_manifest_preserves_existing_installation(self):
        installed = self.root / "termux/bin/proxvn"
        installed.parent.mkdir(parents=True)
        installed.write_bytes(b"existing client")
        (self.release / "bin/SHA256SUMS-client.txt").unlink()
        self.assert_rejected(self.run_script("install.sh"))
        self.assertEqual(installed.read_bytes(), b"existing client")

    def test_client_rejects_missing_duplicate_or_malformed_manifest_entries(self):
        manifest = self.release / "bin/SHA256SUMS-client.txt"
        valid = manifest.read_bytes()
        for content in (b"", b"0" * 64 + b"  other-file\n", valid + valid,
                        b"not-a-hash  proxvn-android-arm64\n"):
            with self.subTest(content=content):
                manifest.write_bytes(content)
                self.assert_rejected(self.run_script("install.sh"))
        self.assertFalse((self.root / "termux/bin/proxvn").exists())

    def test_client_rejects_corrupted_binary(self):
        self.write_release("bin/client/proxvn-android-arm64", b"corrupted")
        self.assert_rejected(self.run_script("install.sh"))
        self.assertFalse((self.root / "termux/bin/proxvn").exists())

    def test_client_requires_https_source(self):
        self.assert_rejected(self.run_script("install.sh", PROXVN_BASE="http://release.invalid"))
        self.assertFalse(self.log.exists())

    def test_client_accepts_uppercase_hash_and_binary_manifest_marker(self):
        manifest = self.release / "bin/SHA256SUMS-client.txt"
        lines = manifest.read_text().splitlines()
        manifest.write_text("\n".join(line[:64].upper() + " *" + line[66:] for line in lines) + "\n")
        result = self.run_script("install.sh")
        self.assertEqual(result.returncode, 0, result.stdout)

    def test_downloads_are_tied_to_the_published_checksums(self):
        # A CDN copy of the previous release must never be fetched against the
        # new SHA256SUMS: every payload URL carries a release-specific query.
        self.assertEqual(self.run_script("install.sh").returncode, 0)
        client_calls = [line for line in self.log.read_text().splitlines() if "/bin/client/" in line]
        self.assertTrue(client_calls)
        for line in client_calls:
            self.assertRegex(line, r"/bin/client/proxvn-[a-z0-9-]+\?sha256=[0-9a-f]{64}\b")
        self.log.unlink()
        self.run_server()
        for line in self.log.read_text().splitlines():
            if "/bin/client/" in line or "/bin/server/" in line:
                self.assertRegex(line, r"\?rev=[0-9a-f]{16}\b")

    def test_server_verifies_every_client_before_first_installation_write(self):
        result = self.run_server()
        self.assertEqual(result.returncode, 77, result.stdout)
        self.assertIn("STAGED_BUNDLE_VERIFIED", result.stdout)
        calls = self.log.read_text()
        for filename in CLIENT_FILES:
            self.assertIn(f"/bin/client/{filename}", calls)
        self.assertEqual(list(self.temp.iterdir()), [])

    def test_server_rejects_missing_server_manifest(self):
        (self.release / "bin/SHA256SUMS-server.txt").unlink()
        self.assert_rejected(self.run_server())

    def test_server_rejects_missing_or_duplicate_server_checksum(self):
        manifest = self.release / "bin/SHA256SUMS-server.txt"
        original = manifest.read_bytes()
        for content in (b"", original + original, b"x  proxvn-server-linux-arm64\n"):
            with self.subTest(content=content):
                manifest.write_bytes(content)
                self.assert_rejected(self.run_server())

    def test_server_rejects_corrupted_binary_or_web_archive(self):
        for relative in ("bin/server/proxvn-server-linux-arm64", "bin/server/proxvn-web.tar.gz"):
            with self.subTest(relative=relative):
                path = self.release / relative
                original = path.read_bytes()
                path.write_bytes(original + b"corrupted")
                self.assert_rejected(self.run_server())
                path.write_bytes(original)

    def test_server_rejects_missing_or_corrupted_bundled_client(self):
        for relative in ("bin/SHA256SUMS-client.txt", "bin/client/proxvn-android-arm64"):
            with self.subTest(relative=relative):
                path = self.release / relative
                original = path.read_bytes()
                path.unlink()
                self.assert_rejected(self.run_server())
                path.write_bytes(original)
        self.write_release("bin/client/proxvn-android-arm64", b"corrupted")
        self.assert_rejected(self.run_server())

    def test_server_can_explicitly_skip_client_downloads(self):
        (self.release / "bin/SHA256SUMS-client.txt").unlink()
        result = self.run_server("--no-clients")
        self.assertEqual(result.returncode, 77, result.stdout)
        self.assertNotIn("/bin/client/", self.log.read_text())

    def test_server_rejects_unsafe_archive_paths_and_types_even_with_valid_hash(self):
        cases = (
            ("../escaped", tarfile.REGTYPE),
            ("/absolute", tarfile.REGTYPE),
            ("assets/../../escaped", tarfile.REGTYPE),
            ("assets/line\nbreak", tarfile.REGTYPE),
            ("assets/back\\slash", tarfile.REGTYPE),
            ("assets/link", tarfile.SYMTYPE, "/tmp"),
            ("assets/hardlink", tarfile.LNKTYPE, "./index.html"),
            ("assets/pipe", tarfile.FIFOTYPE),
        )
        for extra in cases:
            with self.subTest(extra=extra):
                self.make_archive(extra)
                self.manifest("server", ("proxvn-server-linux-arm64", "proxvn-web.tar.gz"))
                self.assert_rejected(self.run_server())
        self.assertFalse((self.root / "escaped").exists())

    def test_server_trusted_local_bundle_does_not_download(self):
        local = self.root / "local bundle"
        (local / "frontend").mkdir(parents=True)
        (local / "frontend/index.html").write_text("local site")
        (local / "proxvn-server").write_bytes(b"local executable")
        (local / "proxvn-server").chmod(0o755)
        result = self.run_server("--from-dir", str(local), NO_DOWNLOAD="1")
        self.assertEqual(result.returncode, 77, result.stdout)
        self.assertFalse(self.log.exists())

    def test_server_rejects_invalid_options_without_installing(self):
        for options in (("--source", "http://release.invalid"),
                        ("--domain", "example.com\nJWT_SECRET=injected"),
                        ("--public-host", "example.com\nBAD=value"),
                        ("--ports", "65536-65537"), ("--ports", "20000-10000"),
                        ("--ports", "not-a-range"), ("--source",)):
            with self.subTest(options=options):
                self.assert_rejected(self.run_server(*options))
        self.assertFalse(self.log.exists())

    def test_server_installer_failure_restores_files_and_prior_unit_state(self):
        real_install = shutil.which("install", path="/usr/bin:/bin")
        self.assertIsNotNone(real_install)
        source = (ROOT / "src/frontend/install-server.sh").read_text()
        rollback_cases = (
            (False, False, False, False),
            (False, True, False, False),
            (True, True, True, True),
        )
        for initially_active, initially_enabled, timer_active, timer_enabled in rollback_cases:
            with self.subTest(service_active=initially_active, service_enabled=initially_enabled,
                              timer_active=timer_active, timer_enabled=timer_enabled):
                case_root = self.root / f"rollback-{initially_active}-{initially_enabled}-{timer_active}"
                app = case_root / "opt/proxvn"
                data = case_root / "var/lib/proxvn"
                etc = case_root / "etc/proxvn"
                updates = case_root / "var/lib/proxvn-updates"
                units = case_root / "etc/systemd/system"
                backups = case_root / "var/backups/proxvn"
                sysctl = case_root / "etc/sysctl.d"
                for directory in (app / "frontend", app / "bin", data, etc, units, sysctl):
                    directory.mkdir(parents=True, exist_ok=True)
                (app / "proxvn-server").write_bytes(b"old server executable")
                (app / "proxvn-server").chmod(0o755)
                (app / "frontend/index.html").write_text("old frontend")
                (data / "proxvn.db").write_text("old database")
                (etc / "proxvn.env").write_text("HTTP_DOMAIN=example.com\nDATA_DIR=" + str(data) + "\n")
                old_service = b"old proxvn service unit\n"
                (units / "proxvn.service").write_bytes(old_service)
                old_timer_units = {}
                if timer_enabled:
                    for name, contents in (
                        ("proxvn-update.service", b"old proxvn update service unit\n"),
                        ("proxvn-update.timer", b"old proxvn update timer unit\n"),
                    ):
                        (units / name).write_bytes(contents)
                        old_timer_units[name] = contents

                installer = case_root / "install-server.sh"
                replacements = (
                    ("/opt/proxvn", str(app)),
                    ("/etc/proxvn", str(etc)),
                    ("/var/lib/proxvn", str(data)),
                    ("/etc/systemd/system", str(units)),
                    ("/var/backups/proxvn", str(backups)),
                    ("/etc/sysctl.d", str(sysctl)),
                )
                test_source = source
                for original, replacement in replacements:
                    test_source = test_source.replace(original, replacement)
                # The separate update-state directory has a longer prefix than
                # DATA_DIR; keep its production-relative location in the fixture.
                test_source = test_source.replace(str(data) + "-updates", str(updates))
                installer.write_text(test_source)
                installer.chmod(0o755)

                calls = case_root / "systemctl.log"
                starts = case_root / "service-start-count"
                self.write_mock("systemctl", f"""
                    import os, sys
                    from pathlib import Path
                    args = sys.argv[1:]
                    with open(os.environ['MOCK_SYSTEMCTL_CALLS'], 'a') as log:
                        log.write(' '.join(args) + '\\n')
                    if args[:2] == ['is-active', '--quiet']:
                        unit = args[2]
                        active = os.environ.get('MOCK_SERVICE_ACTIVE' if unit == 'proxvn' else 'MOCK_TIMER_ACTIVE') == '1'
                        raise SystemExit(0 if active else 3)
                    if args[:2] == ['is-enabled', '--quiet']:
                        unit = args[2]
                        enabled = os.environ.get('MOCK_SERVICE_ENABLED' if unit == 'proxvn' else 'MOCK_TIMER_ENABLED') == '1'
                        raise SystemExit(0 if enabled else 1)
                    if args == ['start', 'proxvn']:
                        count_path = Path(os.environ['MOCK_SERVICE_STARTS'])
                        count = int(count_path.read_text()) if count_path.exists() else 0
                        count_path.write_text(str(count + 1))
                        # Fail the candidate's first start to enter installer recovery.
                        raise SystemExit(1 if count == 0 else 0)
                    raise SystemExit(0)
                """)
                self.write_mock("install", f"""
                    import os, sys
                    args = sys.argv[1:]
                    safe_args = []
                    skip = False
                    for index, arg in enumerate(args):
                        if skip:
                            skip = False
                            continue
                        if arg in ('-o', '-g'):
                            skip = True
                            continue
                        safe_args.append(arg)
                    os.execv(os.environ['REAL_INSTALL'], [os.environ['REAL_INSTALL'], *safe_args])
                """)
                self.write_mock("chown", "raise SystemExit(0)")
                result = subprocess.run(
                    ["bash", str(installer), "--domain", "example.com", "--source", "https://release.invalid",
                     "--restart", "--no-clients", "--no-tune", "--no-swap", "--no-nginx"],
                    env={
                        **self.environment,
                        "PATH": f"{self.mock_bin}{os.pathsep}{os.environ['PATH']}",
                        "MOCK_SYSTEMCTL_CALLS": str(calls),
                        "MOCK_SERVICE_STARTS": str(starts),
                        "MOCK_SERVICE_ACTIVE": "1" if initially_active else "0",
                        "MOCK_TIMER_ACTIVE": "1" if timer_active else "0",
                        "MOCK_SERVICE_ENABLED": "1" if initially_enabled else "0",
                        "MOCK_TIMER_ENABLED": "1" if timer_enabled else "0",
                        "REAL_INSTALL": real_install,
                    },
                    text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                    check=False, timeout=30,
                )
                self.assertNotEqual(result.returncode, 0, result.stdout)
                self.assertEqual((app / "proxvn-server").read_bytes(), b"old server executable")
                self.assertEqual((app / "frontend/index.html").read_text(), "old frontend")
                self.assertEqual((data / "proxvn.db").read_text(), "old database")
                self.assertEqual((units / "proxvn.service").read_bytes(), old_service)
                for name, contents in old_timer_units.items():
                    self.assertEqual((units / name).read_bytes(), contents)
                for name in ("proxvn-update.service", "proxvn-update.timer"):
                    if name not in old_timer_units:
                        self.assertFalse((units / name).exists())
                self.assertTrue(calls.exists(), result.stdout)
                unit_calls = calls.read_text().splitlines()
                self.assertEqual(unit_calls.count("start proxvn"), 2 if initially_active else 1, unit_calls)
                self.assertEqual(unit_calls.count("start proxvn-update.timer"), 1 if timer_active else 0, unit_calls)
                self.assertIn(("enable" if initially_enabled else "disable") + " proxvn", unit_calls)
                self.assertIn(("enable" if timer_enabled else "disable") + " proxvn-update.timer", unit_calls)


@unittest.skipUnless(shutil.which("pwsh"), "PowerShell is unavailable")
class PowerShellInstallerTests(InstallerFixtures):
    def run_powershell(self, **environment):
        harness = r"""
          function Invoke-WebRequest {
            param([switch]$UseBasicParsing, [int]$MaximumRedirection,
                  [int]$TimeoutSec, [string]$Uri, [string]$OutFile)
            if (-not $PSBoundParameters.ContainsKey('MaximumRedirection') -or $MaximumRedirection -ne 0) {
              throw 'HTTPS redirect protection is required'
            }
            if ($OutFile -and $Uri -notmatch '\?sha256=[0-9a-f]{64}$') { throw 'binary URL must carry its checksum' }
            $source = Join-Path $env:MOCK_RELEASE ([Uri]$Uri).AbsolutePath.TrimStart('/')
            if (-not (Test-Path -LiteralPath $source)) { throw [Net.WebException]::new('fixture not found') }
            if ($OutFile) { Copy-Item -LiteralPath $source -Destination $OutFile }
            else { @{ Content = [IO.File]::ReadAllText($source) } }
          }
          function Unblock-File { param($Path, $ErrorAction) }
          $originalUserPath = [Environment]::GetEnvironmentVariable('Path', 'User')
          try { & $env:INSTALLER_SCRIPT }
          finally { [Environment]::SetEnvironmentVariable('Path', $originalUserPath, 'User') }
        """
        return subprocess.run(
            ["pwsh", "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", harness],
            env={**self.environment, "INSTALLER_SCRIPT": str(ROOT / "src/frontend/install.ps1"), **environment},
            text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
            check=False, timeout=30,
        )

    def test_powershell_installs_verified_binary(self):
        result = self.run_powershell()
        self.assertEqual(result.returncode, 0, result.stdout)
        self.assertEqual((self.root / "appdata/ProxVN/proxvn.exe").read_bytes(),
                         b"verified proxvn-windows-amd64.exe\n")
        self.assertEqual(list(self.temp.iterdir()), [])

    def test_powershell_rejects_missing_manifest_and_preserves_existing_client(self):
        installed = self.root / "appdata/ProxVN/proxvn.exe"
        installed.parent.mkdir(parents=True)
        installed.write_bytes(b"existing client")
        (self.release / "bin/SHA256SUMS-client.txt").unlink()
        self.assert_rejected(self.run_powershell())
        self.assertEqual(installed.read_bytes(), b"existing client")

    def test_powershell_rejects_invalid_or_ambiguous_manifest(self):
        manifest = self.release / "bin/SHA256SUMS-client.txt"
        original = manifest.read_bytes()
        for content in (b"", original + original, b"bad  proxvn-windows-amd64.exe\n"):
            with self.subTest(content=content):
                manifest.write_bytes(content)
                self.assert_rejected(self.run_powershell())

    def test_powershell_rejects_corrupted_binary(self):
        self.write_release("bin/client/proxvn-windows-amd64.exe", b"corrupted")
        self.assert_rejected(self.run_powershell())
        self.assertFalse((self.root / "appdata/ProxVN/proxvn.exe").exists())

    def test_powershell_requires_https_source(self):
        self.assert_rejected(self.run_powershell(PROXVN_BASE="http://release.invalid"))

    def test_powershell_messages_follow_language(self):
        vietnamese = self.run_powershell(PROXVN_LANG="vi_VN")
        self.assertEqual(vietnamese.returncode, 0, vietnamese.stdout)
        self.assertIn("Đã kiểm tra checksum SHA-256", vietnamese.stdout)
        self.assertIn("Tài liệu: https://release.invalid/docs/", vietnamese.stdout)
        english = self.run_powershell(PROXVN_LANG="en")
        self.assertEqual(english.returncode, 0, english.stdout)
        self.assertIn("SHA-256 checksum verified", english.stdout)
        self.assertNotIn("\\u", english.stdout + vietnamese.stdout)


class PowerShellEncodingTests(unittest.TestCase):
    def test_windows_installer_is_ascii(self):
        # Windows PowerShell 5.1 reads BOM-less scripts with the ANSI code page,
        # so `powershell -File install.ps1` breaks on any UTF-8 text. ASCII also
        # avoids a stray U+FEFF when the script is piped through `irm | iex`.
        data = (ROOT / "src/frontend/install.ps1").read_bytes()
        self.assertFalse(data.startswith(b"\xef\xbb\xbf"))
        bad = sorted({i + 1 for i, line in enumerate(data.splitlines()) if any(b > 0x7F for b in line)})
        self.assertEqual(bad, [], "install.ps1 must stay ASCII-only; use \\uXXXX escapes with L")


if __name__ == "__main__":
    unittest.main()
