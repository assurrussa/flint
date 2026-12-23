"""Negative controls for the consumer upgrade checks. Run from the repository root."""
import base64
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tarfile
import tempfile
import unittest
from unittest.mock import patch

from release_modules import CORE
from release_policy import BASELINE, PINS, SERIES, matrix_source, supported
from upgrade_client import (archive_proof, check_integrity, check_package, check_unchanged, installed_package,
                            snapshot, sources, vite_update)
from upgrade_database import SQLite
from upgrade_matrix import optional_state, original_posts, prepare_fields, products, translations
from upgrade_mcp import checkpoint
from upgrade_sdk import build_sdk, rc_sdk_versions


class UpgradeChecks(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.host = Path(scratch.name)
        # Exercise the first-release contract independently of future live pins.
        for override in (patch.dict(SERIES, {CORE: "v1.0.0"}), patch.dict(PINS, sdk="1.0.0", upgradeFrom=[])):
            override.start()
            self.addCleanup(override.stop)

    def test_rc_source_is_explicit_and_outside_stable_guarantees(self):
        source = "v1.0.0-rc.3"
        with patch.dict(PINS, upgradeFrom=[]):
            self.assertEqual(matrix_source("", "HEAD"), BASELINE)
            self.assertRaises(ValueError, supported, [source], "v1.0.0")
            for tag in (source, "refs/tags/" + source):
                for target in ("HEAD", "v1.0.0-rc.4", "refs/tags/v1.0.0"):
                    self.assertEqual(matrix_source(tag, target), "refs/tags/" + source)
            for tag in ("v1.0.0", "v1.0.0-rc.1", "v1.0.0-rc.2", "v1.0.0-rc.03", "v1.1.0-rc.4"):
                self.assertRaises(ValueError, matrix_source, tag, "HEAD")
            for target in (source, "refs/tags/v1.0.0-rc.2", "v1.0.0-rc.04", "v1.1.0"):
                self.assertRaises(ValueError, matrix_source, source, target)

    def test_rc_upgrade_checks_target_lineage_and_version(self):
        def git(*args):
            return subprocess.check_output(["git", *args], cwd=self.host, text=True).strip()

        env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
        env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1",
                   GIT_AUTHOR_NAME="Test", GIT_AUTHOR_EMAIL="test@example.test",
                   GIT_COMMITTER_NAME="Test", GIT_COMMITTER_EMAIL="test@example.test")
        source = "v1.0.0-rc.3"
        with patch.dict(os.environ, env, clear=True):
            git("init", "-q")
            tree = git("write-tree")
            before = git("commit-tree", tree, "-m", "source")
            after = git("commit-tree", tree, "-p", before, "-m", "target")
            git("tag", source, before)

            def versions(target="", commit=after, **settings):
                return rc_sdk_versions(source, target, before, commit, settings, self.host)

            self.assertEqual(versions(), ("1.0.0-rc.3", "1.0.0"))
            self.assertEqual(versions(FLINT_CANDIDATE_RC="4"), ("1.0.0-rc.3", "1.0.0-rc.4"))
            self.assertRaisesRegex(ValueError, "newer RC", versions, commit=before)
            self.assertRaisesRegex(ValueError, "ancestor", versions, commit=git("commit-tree", tree, "-m", "other"))
            self.assertRaisesRegex(ValueError, "newer RC", versions, FLINT_SDK_VERSION="1.0.0-rc.2")
            self.assertRaisesRegex(ValueError, "disagree", versions, FLINT_CANDIDATE_RC="4", FLINT_SDK_VERSION="1.0.0")
            git("tag", "v1.0.0-rc.4", after)
            self.assertEqual(versions(), ("1.0.0-rc.3", "1.0.0-rc.4"))
            self.assertRaisesRegex(ValueError, "does not match", versions, FLINT_SDK_VERSION="1.0.0")
            git("tag", "v1.0.0", after)
            self.assertEqual(versions(), ("1.0.0-rc.3", "1.0.0"))
            self.assertEqual(versions("v1.0.0-rc.4"), ("1.0.0-rc.3", "1.0.0-rc.4"))

    def test_versioned_sdk_builds_are_isolated_and_checked(self):
        seen = []

        def npm(args, *, check, env, cwd=None):
            version = env["FLINT_SDK_VERSION"]
            if args[1] == "ci":
                self.assertEqual(cwd, self.host / version / "ui")
                self.assertNotIn("--prefix", args)
                self.assertFalse((cwd / "node_modules").exists())
                seen.append(("ci", version, env.get("FLINT_CANDIDATE_RC")))
                return
            seen.append((args[-1], version, env.get("FLINT_CANDIDATE_RC")))
            if args[-1] == "build":
                for client in ("react", "vue"):
                    path = args[2] / "dist" / client / "flint-manifest.json"
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(json.dumps({"client": client, "sdkVersion": version}))
            elif args[-1] == "pack-sdk":
                for client in ("react", "vue", "react-components", "vue-components"):
                    path = args[2] / "sdk" / f"flint-{client}.tgz"
                    path.parent.mkdir(parents=True, exist_ok=True)
                    metadata = args[2] / "package.json"
                    metadata.write_text(json.dumps({"name": f"@assurrussa/flint-{client}", "version": version}))
                    with tarfile.open(path, "w:gz") as archive:
                        archive.add(metadata, "package/package.json")

        with patch.dict(os.environ, FLINT_CANDIDATE_RC="4", FLINT_SDK_VERSION="1.0.0-rc.4"), \
                patch("upgrade_sdk.subprocess.run", side_effect=npm):
            for version, candidate in (("1.0.0-rc.3", "3"), ("1.0.0-rc.4", "4"), ("1.0.0", None)):
                source = self.host / version
                (source / "ui").mkdir(parents=True)
                build_sdk(source, version)
                self.assertEqual(seen[-3:], [(cmd, version, candidate) for cmd in ("ci", "build", "pack-sdk")])
            self.assertEqual(os.environ["FLINT_CANDIDATE_RC"], "4")
            with patch("upgrade_sdk.subprocess.run"):
                self.assertRaisesRegex(ValueError, "expected upgrade SDK", build_sdk, source, "1.0.0-rc.3")
                components = "ui/sdk/flint-vue-components.tgz"
                shutil.copyfile(self.host / "1.0.0-rc.3" / components, source / components)
                self.assertRaisesRegex(ValueError, "flint-vue-components", build_sdk, source, "1.0.0")

    def test_upgrade_cannot_replace_shared_node_modules(self):
        (self.host / "ui").mkdir()
        (self.host / "ui/node_modules").symlink_to(Path.cwd() / "ui/node_modules")
        with patch("upgrade_sdk.subprocess.run") as run:
            self.assertRaisesRegex(ValueError, "shared upgrade dependencies", build_sdk, self.host, "1.0.0")
            run.assert_not_called()

    def test_vite_update_uses_the_selected_client_without_editing_host_files(self):
        for client, version in (("react", "8.3.8"), ("vue", "8.4.0")):
            ui = self.host / "flint-ui" / client
            scaffold = self.host / "ui/scaffold" / client
            ui.mkdir(parents=True)
            scaffold.mkdir(parents=True)
            target = json.dumps({"devDependencies": {"vite": version}})
            (scaffold / "package.json").write_text(target)
            (scaffold / "package-lock.json").write_text("{}")
            manifest = ui / "package.json"
            old = json.dumps({"devDependencies": {"vite": "8.3.3"}, "private": True})
            manifest.write_text(old)
            self.assertEqual(vite_update(ui, self.host), version)
            self.assertEqual(manifest.read_text(), old)
            manifest.write_text(target)
            self.assertIsNone(vite_update(ui, self.host))

    def test_unlocked_scaffold_keeps_the_exact_release_pin(self):
        ui = self.host / "flint-ui/react"
        scaffold = self.host / "ui/scaffold/react"
        ui.mkdir(parents=True)
        scaffold.mkdir(parents=True)
        (scaffold / "package.json").write_text(json.dumps({"devDependencies": {"vite": "^8.0.0"}}))
        pin = json.dumps({"devDependencies": {"vite": "8.3.8"}})
        (self.host / "ui/package.json").write_text(pin)
        manifest = ui / "package.json"
        manifest.write_text(pin)
        self.assertIsNone(vite_update(ui, self.host))
        manifest.write_text(json.dumps({"devDependencies": {"vite": "8.3.3"}}))
        self.assertEqual(vite_update(ui, self.host), "8.3.8")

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
