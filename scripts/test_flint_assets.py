#!/usr/bin/env python3
"""Verify that build_flint_assets.py produces a standalone stdlib-only Go module."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

from build_flint_assets import ROOT, build_assets_module
from go_modules import ensure_unfiltered


class BuildFlintAssetsTest(unittest.TestCase):
    def test_generates_and_tests_standalone_module(self):
        dist = ROOT / "ui" / "dist"
        for client in ("react", "vue"):
            self.assertTrue((dist / client / "flint-manifest.json").is_file(), "Run make ui-build first")
        with tempfile.TemporaryDirectory(prefix="flint-assets-test-") as tmp:
            out = Path(tmp) / "flint-assets"
            build_assets_module(dist, out)
            go_mod = (out / "go.mod").read_text(encoding="utf-8")
            self.assertIn("module github.com/assurrussa/flint-assets", go_mod)
            self.assertNotIn("require", go_mod)
            self.assertTrue((out / "react" / "embed.go").is_file())
            self.assertTrue((out / "vue" / "embed.go").is_file())
            self.assertTrue((out / "react" / "dist" / "app.js").is_file())
            self.assertTrue((out / "vue" / "dist" / "app.js").is_file())
            env = {**os.environ, "GOWORK": "off"}
            ensure_unfiltered(env)
            go = os.environ.get("GO", "go")
            res = subprocess.run([go, "test", "-count=1", "./..."], cwd=out, env=env, text=True, capture_output=True)
            self.assertEqual(res.returncode, 0, res.stdout + res.stderr)


if __name__ == "__main__":
    unittest.main()
