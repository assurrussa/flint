"""Negative controls for the consumer upgrade checks. Run from the repository root."""
import base64
import hashlib
import json
from pathlib import Path
import shutil
import subprocess
import sys
import tarfile
import tempfile
import unittest

from upgrade_client import (archive_proof, check_integrity, check_package, check_unchanged, installed_package,
                            snapshot, sources, vite_update)


class UpgradeChecks(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.host = Path(scratch.name)

    def test_vite_update_uses_the_selected_client_without_editing_host_files(self):
        for client, version in (("react", "8.3.8"), ("vue", "8.4.0")):
            ui = self.host / "flint-ui" / client
            scaffold = self.host / "ui/scaffold" / client
            ui.mkdir(parents=True)
            scaffold.mkdir(parents=True)
            target = json.dumps({"devDependencies": {"vite": version}})
            (scaffold / "package.json").write_text(target)
            manifest = ui / "package.json"
            old = json.dumps({"devDependencies": {"vite": "8.3.3"}, "private": True})
            manifest.write_text(old)
            self.assertEqual(vite_update(ui, self.host), version)
            self.assertEqual(manifest.read_text(), old)
            manifest.write_text(target)
            self.assertIsNone(vite_update(ui, self.host))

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

    def test_installed_files_match_archive_even_at_the_same_version(self):
        for client in ("react", "vue"):
            for suffix in ("", "-components"):
                package = f"flint-{client}{suffix}"
                name = "@assurrussa/" + package
                archive = Path("ui/sdk") / (package + ".tgz")
                contents = archive.read_bytes()
                expected = archive_proof(contents, name)
                installed = self.host / "node_modules" / name
                installed.mkdir(parents=True)
                with tarfile.open(archive, "r:gz") as source:
                    source.extractall(installed, filter="data")
                for item in (installed / "package").iterdir():
                    item.rename(installed / item.name)
                lock = json.loads((installed / "package.json").read_text())
                lock.update(resolved="file:flint-sdk.tgz", integrity=expected["integrity"])
                entry = {"packages": {"node_modules/" + name: lock}}
                (self.host / "package-lock.json").write_text(json.dumps(entry))
                self.assertEqual(installed_package(self.host, name, contents, "upgrade"), expected)
                changed = next(installed.rglob("*.js"))
                changed.write_text("throw new Error('stale SDK')")
                with self.assertRaisesRegex(SystemExit, "unexpected change"):
                    installed_package(self.host, name, contents, "upgrade")
                with self.assertRaisesRegex(SystemExit, "lockfile integrity"):
                    installed_package(self.host, name, contents + b"extra", "upgrade")

    def test_stale_sdk_metadata_with_valid_integrity(self):
        for client in ("react", "vue"):
            ui = self.host / "flint-ui" / client
            ui.mkdir(parents=True)
            sdk = Path(f"ui/sdk/flint-{client}.tgz").read_bytes()
            data = json.loads(Path(f"ui/scaffold/{client}/package-lock.json").read_text())
            path = f"node_modules/@assurrussa/flint-{client}"
            entry = data["packages"][path]
            changes = {
                "version": "0.0.0-stale",
                "dependencies": {},
                "peerDependencies": {**entry["peerDependencies"], "vite": "*"},
                "peerDependenciesMeta": {"vite": {"optional": True}},
            }
            for key, value in changes.items():
                with self.subTest(client=client, key=key):
                    data["packages"][path] = {**entry, key: value}
                    (ui / "package-lock.json").write_text(json.dumps(data))
                    with self.assertRaisesRegex(SystemExit, f"{client} upgrade: invalid SDK lockfile {key}$"):
                        check_integrity(ui, sdk, "upgrade")

    def test_missing_optional_peer_in_extension_lock(self):
        manifest = Path("examples/starter/web/testdata/catalog/ui/package.json")
        archive = self.host / "catalog.tgz"
        with tarfile.open(archive, "w:gz") as package:
            package.add(manifest, "package/package.json")
        contents = archive.read_bytes()
        entry = json.loads(manifest.read_text())
        name = entry["name"]
        entry["integrity"] = "sha512-" + base64.b64encode(hashlib.sha512(contents).digest()).decode()
        del entry["peerDependenciesMeta"]["@assurrussa/flint-vue"]
        lock = {"packages": {"node_modules/" + name: entry}}
        (self.host / "package-lock.json").write_text(json.dumps(lock))
        with self.assertRaisesRegex(SystemExit, f"invalid {name} lockfile peerDependenciesMeta$"):
            check_package(self.host, contents, "install", name)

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
