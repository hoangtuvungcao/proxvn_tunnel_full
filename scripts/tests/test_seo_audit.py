#!/usr/bin/env python3
"""Regression tests for the offline SEO preflight."""
import json
import pathlib
import subprocess
import sys
import tempfile
import unittest


ROOT = pathlib.Path(__file__).resolve().parents[2]
AUDITOR = ROOT / "scripts" / "seo-audit.py"


class SEOAuditTests(unittest.TestCase):
    def test_project_keyword_map_passes_without_network(self):
        result = subprocess.run(
            [sys.executable, str(AUDITOR)], cwd=ROOT, text=True, capture_output=True, check=False
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("22 mapped pages", result.stdout)
        self.assertIn("No network requests are made", result.stdout)
        self.assertIn("Summary: 22 pass, 0 warning, 0 error", result.stdout)

    def test_route_cannot_escape_frontend_root(self):
        with tempfile.TemporaryDirectory() as temp:
            base = pathlib.Path(temp)
            frontend = base / "frontend"
            frontend.mkdir()
            keyword_file = base / "keywords.json"
            keyword_file.write_text(json.dumps({
                "version": 1,
                "pages": [{"path": "/../../outside", "language": "en", "primary": "local tunnel"}],
            }), encoding="utf-8")
            result = subprocess.run(
                [sys.executable, str(AUDITOR), "--root", str(frontend), "--keywords", str(keyword_file)],
                cwd=ROOT, text=True, capture_output=True, check=False,
            )
            self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
            self.assertIn("route escapes frontend root", result.stdout)


if __name__ == "__main__":
    unittest.main()
