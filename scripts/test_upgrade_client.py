"""Negative controls for the consumer upgrade checks. Run from the repository root."""
import json
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest

from upgrade_client import check_unchanged, snapshot, sources


class UpgradeChecks(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.host = Path(scratch.name)

    def test_corrupt_archive_and_integrity(self):
        for client in ("react", "vue"):
            ui = self.host / "flint-ui" / client
            ui.mkdir(parents=True)
            archive = ui / "flint-sdk.tgz"
            lock = ui / "package-lock.json"
            original = Path(f"ui/sdk/flint-{client}.tgz")
            shutil.copyfile(original, archive)
            shutil.copyfile(f"ui/scaffold/{client}/package-lock.json", lock)
            cmd = [sys.executable, "-B", "scripts/upgrade_client.py", ui, ".", "preflight"]
            subprocess.run(cmd, check=True)
            archive.write_bytes(b"damaged archive")
            result = subprocess.run(cmd, text=True, capture_output=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn(f"{client} preflight: SDK archive", result.stderr)
            shutil.copyfile(original, archive)
            data = json.loads(lock.read_text())
            data["packages"][f"node_modules/@assurrussa/flint-{client}"]["integrity"] = "sha512-broken"
            lock.write_text(json.dumps(data))
            result = subprocess.run(cmd, text=True, capture_output=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn(f"{client} preflight: invalid SDK lockfile integrity", result.stderr)

    def test_retained_client(self):
        ui = self.host / "flint-ui/react"
        (ui / "dist/assets").mkdir(parents=True)
        (ui / "dist/flint-manifest.json").write_text("{}")
        for file in ("package-lock.json", "dist/assets/lazy.js"):
            with self.subTest(file=file):
                (ui / file).write_text("original")
                before = snapshot(ui)
                (ui / file).write_text("changed")
                with self.assertRaisesRegex(SystemExit, f"react upgrade: unexpected change to {file}"):
                    check_unchanged(before, snapshot(ui), "react upgrade")

    def test_host_sources(self):
        for file in ("main.go", "models/Product.go", "flint-ui/react/Guide.tsx",
                     "flint-ui/vue/slots/Header.vue", "flint-ui/vue/vite.config.ts", "web/package-lock.json"):
            with self.subTest(file=file):
                path = self.host / file
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text("original")
                before = sources(self.host)
                path.write_text("changed")
                with self.assertRaisesRegex(SystemExit, f"host upgrade: unexpected change to {file}"):
                    check_unchanged(before, sources(self.host), "host upgrade")


if __name__ == "__main__":
    unittest.main()
