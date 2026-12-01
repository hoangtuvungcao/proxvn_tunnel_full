"""Regression tests for security-gate failures, without network or Go builds."""

import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import textwrap
import unittest


class QualityGateTests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix="proxvn-quality-")
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        (self.root / "scripts").mkdir()
        (self.root / "src/backend").mkdir(parents=True)
        self.script = self.root / "scripts/quality.sh"
        shutil.copyfile(Path(__file__).resolve().parents[1] / "quality.sh", self.script)
        self.mock_bin = self.root / "mock-bin"
        self.mock_bin.mkdir()
        self.calls = self.root / "calls.log"
        self.environment = {
            **os.environ,
            "PATH": f"{self.mock_bin}{os.pathsep}{os.environ['PATH']}",
            "QUALITY_TOOLS_DIR": str(self.root / "scanner cache"),
            "MOCK_CALLS": str(self.calls),
        }
        self.write_mock("gofmt", """
            import os
            import sys
            if os.environ.get("UNFORMATTED"):
                print("cmd/server/main.go")
            sys.exit(int(os.environ.get("GOFMT_EXIT", "0")))
        """)
        self.write_mock("go", """
            import os
            from pathlib import Path
            import sys
            with open(os.environ["MOCK_CALLS"], "a") as log:
                log.write(" ".join(sys.argv[1:]) + "\\n")
            if sys.argv[1] == "install":
                name = sys.argv[2].split("@")[0].rsplit("/", 1)[-1]
                if os.environ.get("FAIL_INSTALL") == name:
                    sys.exit(72)
                binary = Path(os.environ["GOBIN"]) / name
                binary.write_text(
                    "#!" + sys.executable + "\\n"
                    "import os, sys\\n"
                    "sys.exit(int(os.environ.get('" + name.upper() + "_EXIT', '0')))\\n"
                )
                binary.chmod(0o755)
            else:
                sys.exit(int(os.environ.get("GO_EXIT", "0")))
        """)

    def write_mock(self, name, source):
        target = self.mock_bin / name
        target.write_text(f"#!{sys.executable}\n" + textwrap.dedent(source))
        target.chmod(0o755)

    def run_gate(self, **overrides):
        return subprocess.run(
            ["bash", str(self.script)],
            cwd=self.root,
            env={**self.environment, **overrides},
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            timeout=10,
            check=False,
        )

    def assert_gate_failed(self, result):
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertNotIn("ALL QUALITY CHECKS PASSED", result.stdout)

    def test_missing_scanner_installation_failure_cannot_pass(self):
        result = self.run_gate(FAIL_INSTALL="gosec")
        self.assert_gate_failed(result)
        self.assertIn("could not install required scanner gosec", result.stdout)
        self.assertNotIn("govulncheck@", self.calls.read_text())

    def test_security_findings_cannot_pass(self):
        result = self.run_gate(GOSEC_EXIT="1")
        self.assert_gate_failed(result)
        self.assertNotIn("govulncheck@", self.calls.read_text())

    def test_vulnerabilities_cannot_pass(self):
        self.assert_gate_failed(self.run_gate(GOVULNCHECK_EXIT="3"))

    def test_go_failure_cannot_pass(self):
        self.assert_gate_failed(self.run_gate(GO_EXIT="2"))
        self.assertNotIn("install ", self.calls.read_text())

    def test_formatting_failure_cannot_pass(self):
        result = self.run_gate(UNFORMATTED="1")
        self.assert_gate_failed(result)
        self.assertIn("cmd/server/main.go", result.stdout)
        self.assertFalse(self.calls.exists())

    def test_gofmt_execution_failure_cannot_pass(self):
        self.assert_gate_failed(self.run_gate(GOFMT_EXIT="2"))
        self.assertFalse(self.calls.exists())

    def test_success_installs_pinned_tools_and_reuses_cache(self):
        for _ in range(2):
            result = self.run_gate()
            self.assertEqual(result.returncode, 0, result.stdout)
            self.assertIn("ALL QUALITY CHECKS PASSED", result.stdout)
        calls = self.calls.read_text()
        self.assertEqual(calls.count("install github.com/securego/gosec/v2/cmd/gosec@v2.27.1"), 1)
        self.assertEqual(calls.count("install golang.org/x/vuln/cmd/govulncheck@v1.10.0"), 1)
        self.assertEqual(calls.count("test -race -timeout 5m ./..."), 2)


if __name__ == "__main__":
    unittest.main()
