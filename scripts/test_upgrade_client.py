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
from upgrade_database import SQLite
from upgrade_matrix import optional_state, original_posts, prepare_fields, products, translations
from upgrade_mcp import checkpoint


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

    @staticmethod
    def lock_for_archive(client):
        name = f"@assurrussa/flint-{client}"
        archive = Path(f"ui/sdk/flint-{client}.tgz")
        contents = archive.read_bytes()
        expected = archive_proof(contents, name)
        with tarfile.open(archive, "r:gz") as source:
            entry = json.load(source.extractfile("package/package.json"))
        entry["resolved"] = "file:flint-sdk.tgz"
        entry["integrity"] = expected["integrity"]
        return {"packages": {"node_modules/" + name: entry}}

    def test_corrupt_archive_and_integrity(self):
        for client in ("react", "vue"):
            ui = self.host / "flint-ui" / client
            ui.mkdir(parents=True)
            archive = ui / "flint-sdk.tgz"
            lock = ui / "package-lock.json"
            original = Path(f"ui/sdk/flint-{client}.tgz")
            shutil.copyfile(original, archive)
            lock.write_text(json.dumps(self.lock_for_archive(client)))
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
            data = self.lock_for_archive(client)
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

    def test_starter_migration_guards(self):
        db = SQLite(self.host)
        db.path.touch()
        db.sql("CREATE TABLE migrations (migration)")
        self.assertIsNone(original_posts(db))
        db.sql("INSERT INTO migrations VALUES ('2026_12_19_000001_create_personal_posts')")
        db.sql("CREATE TABLE flint_admin_accounts (id,email,security_version)")
        db.sql("INSERT INTO flint_admin_accounts VALUES (17,'directory-owner@example.test',2)")
        db.sql("CREATE TABLE demo_products (id,name,revision,price,photo_key)")
        db.sql("INSERT INTO demo_products VALUES (2,'NEW VALUE',3,12020,'lamp.jpg')")
        db.sql("CREATE TABLE personal_posts (id INTEGER PRIMARY KEY,author,title,body,revision,deleted_at)")
        before, posts = products(db), original_posts(db)
        db.sql("ALTER TABLE personal_posts ADD COLUMN summary TEXT DEFAULT ''")
        db.sql("ALTER TABLE demo_products ADD COLUMN name_english TEXT DEFAULT ''")
        db.sql("UPDATE demo_products SET price=1")
        with self.assertRaisesRegex(RuntimeError, "original products"):
            prepare_fields(db, before, posts)
        db.sql("UPDATE demo_products SET price=12020, name_english=name")
        with self.assertRaisesRegex(RuntimeError, "Unexpected translation"):
            prepare_fields(db, before, posts)
        previous_translations = translations(db)
        db.sql("UPDATE demo_products SET name_english=''")
        with self.assertRaisesRegex(RuntimeError, "rewrote translations"):
            prepare_fields(db, before, posts, previous_translations)
        db.sql("CREATE TABLE personal_tags (id INTEGER PRIMARY KEY,name,normalized,label_hash)")
        db.sql("CREATE TABLE personal_post_tags (id INTEGER PRIMARY KEY,post_id,tag_id,field_key)")
        db.sql("CREATE TABLE personal_tag_drafts (id INTEGER PRIMARY KEY,token_hash,binding,name,expires_at)")
        db.sql("CREATE TABLE demo_clients (id,seed_key,name,make_id,model_id,year,note,quality,service,"
               "review,follow_up,rate_before,revision)")
        db.sql("INSERT INTO demo_clients VALUES (2,'client-card','Alex Morgan',1,1,2020,'Call later',4,0,0,0,1234,2)")
        db.sql("CREATE TABLE flint_analytics_bindings (binding_key,scope_key,version,ticket)")
        db.sql("CREATE TABLE flint_analytics_reports (scope_key,days,ticket,success_id,failed,snapshot)")
        db.sql("CREATE TABLE demo_venue_drafts (scope_key,revision,expires_at,payload)")
        prepare_fields(db, before, posts)
        db.sql("UPDATE personal_posts SET summary='Saved after upgrade'")
        saved = optional_state(db, True)
        backup = self.host / "fields.sqlite"
        db.dump(backup)
        for statement in ("UPDATE demo_products SET name_english=''", "UPDATE personal_posts SET revision=1",
                          "DELETE FROM personal_post_tags", "DELETE FROM personal_tags", "DELETE FROM personal_tag_drafts",
                          "UPDATE personal_posts SET summary=''", "UPDATE demo_clients SET quality=0",
                          "UPDATE demo_clients SET note=''", "UPDATE demo_clients SET year=1970",
                          "UPDATE demo_clients SET rate_before=0"):
            with self.subTest(statement=statement):
                db.sql(statement)
                self.assertNotEqual(optional_state(db, True), saved)
                db.restore(backup)
                self.assertEqual(optional_state(db, True), saved)

    def test_rc1_mcp_checkpoint_detects_grant_changes_and_duplicate_replay(self):
        db = SQLite(self.host)
        db.path.touch()
        db.sql("CREATE TABLE demo_products (name,price)")
        db.sql("INSERT INTO demo_products VALUES ('Desk Mat',150000)")
        common = "id,account_id,security_version,verified_mfa,grant_json,created_at,expires_at,revoked_at"
        db.sql(f"CREATE TABLE flint_mcp_keys ({common},digest)")
        db.sql(f"CREATE TABLE flint_mcp_remote_grants ({common},client_id,client_key,identity_key,last_used_at)")
        db.sql("CREATE TABLE flint_mcp_proposals (id,key_id,owner_hash,request_hash,digest,status,payload,"
               "created_at,expires_at,purge_at)")
        db.sql("INSERT INTO flint_mcp_keys VALUES ('k',1,1,0,'old',1,2592001,0,'d')")
        db.sql("INSERT INTO flint_mcp_remote_grants VALUES ('g',1,1,0,'read',1,2592001,0,'inventory','c','i',1)")
        db.sql("INSERT INTO flint_mcp_proposals VALUES ('p','k','o','r','d','pending','sealed',1,2,3)")
        original = checkpoint(db)
        db.sql("UPDATE flint_mcp_remote_grants SET last_used_at=2")
        self.assertEqual(checkpoint(db), original)
        db.sql("UPDATE flint_mcp_remote_grants SET grant_json='expanded'")
        self.assertNotEqual(checkpoint(db), original)
        db.sql("UPDATE flint_mcp_keys SET expires_at=2592002")
        with self.assertRaisesRegex(RuntimeError, "lifetime"):
            checkpoint(db)
        db.sql("UPDATE flint_mcp_keys SET expires_at=2592001")
        db.sql("INSERT INTO flint_mcp_proposals SELECT * FROM flint_mcp_proposals")
        with self.assertRaisesRegex(RuntimeError, "duplicated"):
            checkpoint(db)


if __name__ == "__main__":
    unittest.main()
