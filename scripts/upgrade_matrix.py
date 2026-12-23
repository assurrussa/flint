"""Run the same consumer and live browser through upgrade and isolated recovery."""
from concurrent.futures import ThreadPoolExecutor
from contextlib import ExitStack, contextmanager
from datetime import datetime, timezone
from hashlib import sha256
import base64
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import socket
import subprocess
import time
import urllib.request

from fixture_env import fixture_environment
from upgrade_database import databases
from upgrade_mcp import MCPUpgrade, RC1


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


@contextmanager
def process(command, directory, env):
    child = subprocess.Popen(command, cwd=directory, env=env)
    try:
        yield child
    finally:
        if child.poll() is None:
            child.terminate()
            try:
                child.wait(timeout=25)
            except subprocess.TimeoutExpired:
                child.kill()
                child.wait()
                raise RuntimeError("Process did not quiesce before the next stage")


def wait_until(child, ready, label):
    deadline = time.monotonic() + 90
    while not ready():
        require(child.poll() is None, f"Process exited before {label}")
        require(time.monotonic() < deadline, f"Timed out before {label}")
        time.sleep(0.1)


class App:
    def __init__(self, binary, env, database, client_dir):
        self.binary = binary
        self.directory = Path(env["APP_BASE_PATH"])
        self.env = dict(env, DATABASE_URL=database.url, FLINT_CLIENT_DIR=str(client_dir))

    def run(self, *args, capture=False):
        return subprocess.run([self.binary, *args], cwd=self.directory, env=self.env, check=True,
                              text=True, timeout=90, stdout=subprocess.PIPE if capture else None).stdout

    def seed(self, work, engine):
        self.run("migrate", "--force")
        self.run("db:seed", "--force")
        fixture = "TestSeedAdministratorDirectoryBrowserFixture"
        env = dict(self.env, FLINT_TEST_DIRECTORY_FIXTURE=str(self.directory))
        if engine != "sqlite":
            key = f"FLINT_TEST_SECTIONS_{env['FLINT_CLIENT']}_{engine}_URL".upper()
            env.update(FLINT_TEST_SQL_FIXTURE=key, **{key: env["DATABASE_URL"]})
        output = subprocess.check_output([work / "seed-test", "-test.v", f"-test.run=^{fixture}$"],
                                         cwd=work / "shop", env=env, text=True, timeout=30)
        require(f"--- PASS: {fixture} (" in output, "Missing administration fixture")

    @contextmanager
    def serve(self):
        url = self.env["APP_URL"]
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))

        def ready():
            try:
                with opener.open(url + "/panel/login", timeout=2) as response:
                    return response.status == 200
            except OSError:
                return False

        command = [self.binary, "serve", "--host=127.0.0.1", "--port=" + url.rsplit(":", 1)[1]]
        with process(command, self.directory, self.env) as web:
            wait_until(web, ready, "web startup")
            yield
            require(web.poll() is None, "Web server exited unexpectedly")


class Browser:
    def __init__(self, web, env):
        self.web = web
        self.signals = Path(env["APP_BASE_PATH"]) / "signals"
        self.signals.mkdir()
        self.env = dict(fixture_environment(), UPGRADE_STAGE="matrix", UPGRADE_SIGNALS=str(self.signals),
                        APP_BASE_PATH=env["APP_BASE_PATH"], APP_URL=env["APP_URL"], FLINT_CLIENT=env["FLINT_CLIENT"])

    @contextmanager
    def run(self):
        command = ["node_modules/.bin/playwright", "test", "--config", "upgrade.config.mjs"]
        with process(command, self.web, self.env) as child:
            self.child = child
            yield
            require(child.wait(timeout=30) == 0, "Playwright failed")

    def wait(self, step):
        wait_until(self.child, (self.signals / step).exists, "browser checkpoint " + step)
        print("Browser checkpoint", step)

    def resume(self, step):
        (self.signals / (step + ".done")).touch(exist_ok=False)


def hashes(directory):
    return {str(path.relative_to(directory)): sha256(path.read_bytes()).hexdigest()
            for path in sorted(directory.rglob("*")) if path.is_file()}


def sso_schema(db):
    migration = "2026_12_20_010000_flint_admin_sso_providers"
    count = db.sql(f"SELECT COUNT(*) FROM migrations WHERE migration = '{migration}'")
    require(count in ("0", "1"), "Ambiguous SSO migration status")
    return "providers" if count == "1" else "legacy"


def sso_link(db, schema):
    columns = "account_id,identity_key,issuer,subject"
    if schema == "legacy":
        return db.sql(f"SELECT {columns} FROM flint_admin_sso_link")
    require(db.sql("SELECT provider_key FROM flint_admin_sso_links") == "default", "Unexpected SSO provider")
    return db.sql(f"SELECT {columns} FROM flint_admin_sso_links")


def seed_sso(app, db, options):
    # Only the offline migration command sees these origins. No issuer is contacted.
    App(app.binary, dict(app.env, **options), db, app.env["FLINT_CLIENT_DIR"]).run("migrate", "--force")
    schema = sso_schema(db)
    issuer, subject = options["FLINT_SSO_ISSUER"], "Original-Subject"
    identity = sha256(f"{len(issuer)}:{issuer}{subject}".encode()).hexdigest()
    account = db.sql("SELECT MIN(id) FROM flint_admin_accounts")
    require(account.isdecimal(), "SSO fixture needs an existing account")
    columns = "account_id,identity_key,issuer,subject"
    values = f"{account},'{identity}','{issuer}','{subject}'"
    if schema == "legacy":
        db.sql(f"INSERT INTO flint_admin_sso_link ({columns}) VALUES ({values})")
    else:
        db.sql(f"INSERT INTO flint_admin_sso_links ({columns},provider_key) VALUES ({values},'default')")
    expected = "\t".join([account, identity, issuer, subject])
    require(sso_link(db, schema) == expected, "Original SSO link missing")
    return schema, expected


def products(db):
    return db.sql("SELECT id,name,revision,price,photo_key FROM demo_products ORDER BY id")


def state(db):
    # Compare values, including the exact encrypted payloads, without printing them.
    product = products(db)
    require("UPGRADE LAMP" in product, "Product missing at checkpoint")
    operation = db.sql("SELECT id,owner,status,payload FROM flint_operations ORDER BY id")
    require(len(operation.splitlines()) == 1 and "\tqueued\t" in operation and operation.split("\t")[-1],
            "Expected one queued operation with a payload")
    job = db.sql("SELECT id,queue,attempts,payload,available_at,created_at FROM jobs ORDER BY id")
    require(len(job.splitlines()) == 1 and db.sql("SELECT COUNT(*) FROM jobs WHERE reserved_at IS NOT NULL") == "0",
            "Expected one unreserved job")
    catalog = {
        table: db.sql(f"SELECT * FROM {table} ORDER BY {key}")
        for table, key in (
            ("flint_rbac_roles", "role_id"), ("flint_rbac_perms", "permission_id"),
            ("flint_rbac_grants", "assignment_key"), ("flint_workspace", "setting_id"),
            ("audit_versions", "event_id"),
        )
    }
    require(all(catalog.values()), "Missing roles, preferences or history")
    return product, operation, job, catalog


def work_one(app, db, ready, forbidden=0):
    require(db.sql("SELECT COUNT(*) FROM jobs") == "1", "Expected one job for the worker")
    app.run("queue:work", "--sleep=1", "--max-jobs=1")
    require(db.sql("SELECT COUNT(*) FROM jobs") == "0", "Worker did not consume the job")
    outcomes = db.sql("SELECT status,code,rows_count FROM flint_operations ORDER BY status").splitlines()
    expected = ["failed\tforbidden\t0"] * forbidden + ["ready\t\t1"] * ready
    require(outcomes == expected, f"Unexpected operation outcomes: {outcomes}")
    require(db.sql("SELECT COUNT(*) FROM flint_op_objects") == str(ready), "Unexpected result object count")


def execute(app, db, browser):
    columns = "queue,payload,attempts,available_at,created_at"
    browser.wait("worker")
    # Preserve the original envelope, including Laravel's job UUID, for redelivery.
    db.sql(f"CREATE TABLE replay AS SELECT {columns} FROM jobs")
    work_one(app, db, 1)
    query = "SELECT id,owner,attempt,payload FROM flint_operations"
    finished = db.sql(query)
    files = hashes(app.directory / "storage/app")
    browser.resume("worker")
    browser.wait("redelivery")
    db.sql(f"INSERT INTO jobs ({columns}) SELECT {columns} FROM replay")
    db.sql("DROP TABLE replay")
    work_one(app, db, 1)
    require(db.sql(query) == finished and hashes(app.directory / "storage/app") == files,
            "Redelivery changed the export or files")
    browser.resume("redelivery")
    browser.wait("member")
    work_one(app, db, 2)
    browser.resume("member")
    browser.wait("revoked")
    work_one(app, db, 2, forbidden=1)
    browser.resume("revoked")
    browser.wait("enable-extras" if browser.env.get("UPGRADE_EXTRAS") else "restore")
    require(db.sql("SELECT price FROM demo_products WHERE name='NEW VALUE'") == "12020",
            "A stale draft changed the product")


def prepare_optional_data(db):
    # This is the stored v1 format, not a claim about a published predecessor.
    fixture = json.loads((Path(__file__).resolve().parents[1] / "testdata/upgrade/optional-v1.json").read_text())
    scope = fixture["scope"]
    require(re.fullmatch(r"[a-f0-9]{64}", scope) and fixture["bindingKey"] == "site.ga4",
            "Invalid optional report identity")
    snapshot = json.dumps(fixture["snapshot"], separators=(",", ":")).replace("'", "''")
    require(db.sql("SELECT COUNT(*) FROM flint_analytics_reports") == "0" and
            db.sql("SELECT COUNT(*) FROM demo_venue_drafts") == "0", "Unclean optional fixture")
    db.sql("INSERT INTO flint_analytics_bindings (binding_key, scope_key, version, ticket) "
           f"VALUES ('{fixture['bindingKey']}', '{scope}', 1, 1)")
    db.sql("INSERT INTO flint_analytics_reports (scope_key, days, ticket, success_id, failed, snapshot) "
           f"VALUES ('{scope}', 7, 1, 'upgrade-seven', FALSE, '{snapshot}')")
    return fixture


def old_posts(db):
    return db.sql("SELECT id,author,title,body,revision,deleted_at FROM personal_posts ORDER BY id")


def insert_post(db):
    owner = db.sql("SELECT id FROM flint_admin_accounts WHERE email='directory-owner@example.test'")
    require(owner.isdecimal(), "Missing original post owner")
    author = sha256(("flint-admin\x00" + owner).encode()).hexdigest()
    db.sql("INSERT INTO personal_posts (author,title,body,revision) "
           f"VALUES ('{author}','Upgrade article','Body before tagging',7)")


def original_posts(db):
    # Some historical sources predate the personal posts module.
    if db.sql("SELECT COUNT(*) FROM migrations WHERE migration='2026_12_19_000001_create_personal_posts'") == "0":
        return None
    insert_post(db)
    return old_posts(db)


def translations(db):
    return db.sql("SELECT id,name_english FROM demo_products ORDER BY id")


def prepare_fields(db, before, posts, previous_translations=None):
    require(products(db) == before, "Starter migration rewrote original products")
    if previous_translations is None:
        require(db.sql("SELECT COUNT(*) FROM demo_products WHERE name_english IS NULL OR name_english <> ''") == "0",
                "Unexpected translation for a pre-existing product")
    else:
        require(translations(db) == previous_translations, "Starter migration rewrote translations")
    db.sql("UPDATE demo_products SET name_english='Translated lamp' WHERE name='NEW VALUE'")
    require(db.sql("SELECT name_english FROM demo_products WHERE name='NEW VALUE'") == "Translated lamp"
            and products(db) == before, "Translation changed the original product")
    if posts is None:
        insert_post(db)
    else:
        require(old_posts(db) == posts, "Starter migration rewrote original posts")
    digest = sha256(b"upgrade label").hexdigest()
    db.sql("INSERT INTO personal_tags (name,normalized,label_hash) "
           f"VALUES ('Upgrade label','upgrade label','{digest}')")
    db.sql("INSERT INTO personal_post_tags (post_id,tag_id,field_key) "
           "SELECT p.id,t.id,'tags' FROM personal_posts p CROSS JOIN personal_tags t "
           f"WHERE p.title='Upgrade article' AND t.label_hash='{digest}'")
    require(db.sql("SELECT COUNT(*) FROM personal_post_tags WHERE field_key='tags'") == "1",
            "Missing tag link for saved post")
    now = int(time.time())
    db.sql("INSERT INTO personal_tag_drafts (token_hash,binding,name,expires_at) "
           f"VALUES ('{'a' * 64}','{'b' * 64}','Private draft',{now + 3600})")


def optional_state(db, fields=False):
    saved = (db.sql("SELECT binding_key,scope_key,version,ticket FROM flint_analytics_bindings"),
             db.sql("SELECT scope_key,days,ticket,success_id,failed,snapshot FROM flint_analytics_reports"),
             db.sql("SELECT scope_key,revision,expires_at,payload FROM demo_venue_drafts"))
    if not fields:
        return saved
    return saved + (products(db), translations(db), old_posts(db),
                    db.sql("SELECT id,summary FROM personal_posts ORDER BY id"),
                    db.sql("SELECT id,seed_key,name,make_id,model_id,year,note,quality,service,review,follow_up,rate_before,revision "
                           "FROM demo_clients ORDER BY id"),
                    db.sql("SELECT id,name,normalized,label_hash FROM personal_tags ORDER BY id"),
                    db.sql("SELECT id,post_id,tag_id,field_key FROM personal_post_tags ORDER BY id"),
                    db.sql("SELECT id,token_hash,binding,name,expires_at FROM personal_tag_drafts ORDER BY id"))


def optional_data(work, client, env, db, database, runtime, browser, posts, mcp):
    # Use the candidate's real Starter on the upgraded database, with the same
    # employee and no scheduler. Only the enabled Starter processes receive
    # the test key. The browser reads the stored report offline.
    key = subprocess.check_output(["openssl", "genpkey", "-algorithm", "RSA", "-pkeyopt", "rsa_keygen_bits:2048"],
                                  stderr=subprocess.DEVNULL, text=True)
    enabled = dict(FLINT_ANALYTICS="true", FLINT_ANALYTICS_HOST="store.example", FLINT_ANALYTICS_ZONE="UTC",
                   FLINT_GA4_PROPERTY="12345", FLINT_GA4_EMAIL="fixture@shop.iam.gserviceaccount.com",
                   FLINT_GA4_PRIVATE_KEY=key, FLINT_DEMO_VENUE_DRAFTS="true",
                   HTTPS_PROXY="http://127.0.0.1:1", NO_PROXY="localhost,127.0.0.1")
    binary = work / "candidate-starter"
    fields = bool(browser.env.get("UPGRADE_FIELDS"))
    if fields:
        before = products(db)
        translated = db.sql("SELECT COUNT(*) FROM migrations WHERE migration='2026_12_22_100000_product_translation'")
        previous_translations = translations(db) if translated == "1" else None
        enabled.update(FLINT_DEMO_POSTS="true", FLINT_DEMO_CLIENTS="true")
    if mcp:
        enabled.update(mcp.settings, FLINT_MCP_COMMANDS="true")
    app = App(binary, dict(env, **enabled), db, "")
    app.run("migrate", "--force")
    if fields:
        prepare_fields(db, before, posts, previous_translations)
        app.run("db:seed", "demo-clients", "--force")
    if mcp:
        mcp.replay(env, db)
    fixture = prepare_optional_data(db)
    with app.serve():
        browser.resume("enable-extras")
        browser.wait("disable-extras")
    saved = optional_state(db, fields)
    if fields:
        require(db.sql("SELECT summary FROM personal_posts WHERE title='Upgrade article'") == "Saved after upgrade",
                "Missing upgraded post summary")
        require(db.sql("SELECT name_english FROM demo_products WHERE name='NEW VALUE'") == "Edited lamp",
                "Missing translated product name")
    require(json.loads(db.sql("SELECT payload FROM demo_venue_drafts")) == fixture["draft"],
            "Stored Wizard payload no longer matches its version")
    backup = app.directory / "snapshot/optional"
    db.dump(backup)
    off_env = dict(env, FLINT_DEMO_POSTS="false", FLINT_DEMO_CLIENTS="false", FLINT_MCP="false") if fields else env
    off = App(binary, off_env, db, "")
    off.run("migrate", "--force")
    with off.serve():
        browser.resume("disable-extras")
        browser.wait("resume-extras")
    require(optional_state(db, fields) == saved, "Disabling optional features changed their data")
    if mcp:
        mcp.unchanged(db)
    app.run("migrate", "--force")
    with app.serve():
        browser.resume("resume-extras")
        browser.wait("recover-extras")
    require(optional_state(db, fields) == saved, "Migration replay changed saved Starter data")
    if mcp:
        mcp.unchanged(db)

    # Restore to a different database and process, without an in-memory cache.
    restored = runtime(client, "." + app.directory.name + ".optional")
    target = Path(restored["APP_BASE_PATH"])
    copy = database("optional" + client, target)
    copy.restore(backup)
    restored.update(APP_KEY=env["APP_KEY"], APP_URL=env["APP_URL"], **enabled)
    recovered = App(binary, restored, copy, "")
    recovered.run("migrate", "--force")
    if mcp:
        mcp.replay(restored, copy)
    with recovered.serve():
        browser.resume("recover-extras")
        browser.wait("restore")
    require(optional_state(copy, fields) == saved, "Did not recover the same optional data")
    return dict(source="first-schema", reports=True, drafts=True, disabled=True, restored=True)


def cell(work, host, engine, client, database, runtime, doctor, check_fields):
    print("Starting upgrade", engine, client)
    env = runtime(client, "." + engine)
    with socket.socket() as port:
        port.bind(("127.0.0.1", 0))
        env["APP_URL"] = f"http://127.0.0.1:{port.getsockname()[1]}"
    directory = Path(env["APP_BASE_PATH"])
    db = database("shop" + client, directory)
    old = App(work / "previous-app", env, db, work / "previous-dist" / client)
    old.seed(work, engine)
    posts = original_posts(db) if check_fields else None
    mcp = MCPUpgrade(work, env, db) if os.environ.get("FLINT_TEST_UPGRADE_FROM") == RC1 else None
    sso = dict(APP_URL="https://panel.example.test", FLINT_SSO_ISSUER="https://login.example.test",
               FLINT_SSO_CLIENT_ID="upgrade", FLINT_SSO_CLIENT_SECRET=secrets.token_hex(24),
               FLINT_SSO_STORAGE_KEY=base64.b64encode(secrets.token_bytes(32)).decode())
    original, link = seed_sso(old, db, sso)
    doctor(old.run, old.env, False)
    browser = Browser(host / "web", env)
    extras = None
    if (work / 'candidate-starter').is_file():
        browser.env['UPGRADE_EXTRAS'] = '1'
    if check_fields:
        require(browser.env.get('UPGRADE_EXTRAS'), "Missing candidate Starter for field migrations")
        browser.env['UPGRADE_FIELDS'] = '1'
    if mcp:
        browser.env['UPGRADE_MCP'] = '1'
    with ExitStack() as session:
        with old.serve():
            session.enter_context(browser.run())
            browser.wait("upgrade")
        # The web server has stopped. No worker runs until explicitly invoked.
        stamp = datetime.now(timezone.utc).isoformat().replace("+00:00", "Z")
        before = state(db)
        if mcp:
            mcp.unchanged(db)
        backup = directory / "snapshot"
        backup.mkdir()
        db.dump(backup / "database")
        shutil.copytree(directory / "storage", backup / "storage")
        media = hashes(backup / "storage/app")
        require(sha256((host / "web/signal-lamp.png").read_bytes()).hexdigest() in media.values(),
                "Snapshot does not contain the original photo")

        current = App(work / "shop-app", env, db, env["FLINT_CLIENT_DIR"])
        migrator = App(current.binary, dict(env, **sso), db, env["FLINT_CLIENT_DIR"])
        migrator.run("migrate", "--force")
        status = migrator.run("migrate:status", capture=True)
        migrated = sso_schema(db)
        require(sso_link(db, migrated) == link, "Migration changed SSO identity")
        require(state(db) == before, "Migration changed consumer data or queue")
        migrator.run("migrate", "--force")
        require(migrator.run("migrate:status", capture=True) == status and state(db) == before,
                "Migration replay changed schema status, consumer data or queue")
        require(sso_link(db, migrated) == link, "Migration replay changed SSO identity")
        doctor(current.run, current.env, True)
        with current.serve():
            browser.resume("upgrade")
            execute(current, db, browser)
        if browser.env.get("UPGRADE_EXTRAS"):
            extras = optional_data(work, client, env, db, database, runtime, browser, posts, mcp)

        start = time.monotonic()
        restored = runtime(client, "." + engine + ".restored")
        restored.update(APP_KEY=env["APP_KEY"], APP_URL=env["APP_URL"])
        target = Path(restored["APP_BASE_PATH"])
        restored_db = database("restored" + client, target)
        restored_db.restore(backup / "database")
        if posts is not None:
            require(old_posts(restored_db) == posts, "Restore did not recover original posts")
        require(sso_schema(restored_db) == original and sso_link(restored_db, original) == link,
                "Restore did not recover original SSO identity and schema")
        shutil.copytree(backup / "storage", target / "storage")
        require(state(restored_db) == before and hashes(target / "storage/app") == media,
                "Restored database, queue or files differ from the recovery point")
        recovered = App(old.binary, restored, restored_db, old.env["FLINT_CLIENT_DIR"])
        if mcp:
            mcp.replay(restored, restored_db, "previous")
        doctor(recovered.run, recovered.env, False)
        with recovered.serve():
            browser.resume("restore")
            browser.wait("restored-worker")
            work_one(recovered, restored_db, 1)
            browser.resume("restored-worker")
            browser.wait("verified")
            seconds = round(time.monotonic() - start, 3)
            browser.resume("verified")
    print(f"PASS upgrade {engine} {client} snapshot={stamp} restore={seconds}s")
    result = dict(engine=engine, client=client, status="pass", snapshotAt=stamp, restoreSeconds=seconds,
                  browser=True, worker=True, redelivery=True, revoked=True, restore=True,
                  sso=dict(source=original, target=migrated, restored=True), optional=extras)
    if mcp:
        result["mcp"] = dict(personalKey=True, remoteGrant=True, lifetimeDays=30,
                             pendingReplay=True, restored=True, externalProvider=False)
    return result


def rehearse(work, host, engines, clients, runtime, doctor, check_fields):
    serial = os.environ.get("FLINT_TEST_SERIAL") == "1"
    if serial:
        cells = []
        for engine in engines:
            with databases(engine) as database:
                for client in clients:
                    cells.append(cell(work, host, engine, client, database, runtime, doctor, check_fields))
    else:
        # Start disposable database containers in parallel and run all isolated
        # (engine, client) recovery cells concurrently with bounded workers.
        def run_engine(engine):
            with databases(engine) as database:
                if len(clients) == 1:
                    client = next(iter(clients))
                    return {(engine, client): cell(work, host, engine, client, database, runtime, doctor, check_fields)}
                with ThreadPoolExecutor(max_workers=len(clients)) as client_pool:
                    futures = {
                        client: client_pool.submit(
                            cell, work, host, engine, client, database, runtime, doctor, check_fields
                        )
                        for client in clients
                    }
                    return {(engine, client): future.result() for client, future in futures.items()}

        results = {}
        with ThreadPoolExecutor(max_workers=min(len(engines), 3)) as engine_pool:
            for part in engine_pool.map(run_engine, engines):
                results.update(part)
        cells = [results[(engine, client)] for engine in engines for client in clients]
    if os.environ.get("FLINT_TEST_UPGRADE_FROM") == RC1 and set(engines) == {"sqlite", "postgres", "mysql"}:
        from release_evidence import upgrades
        target = os.environ["FLINT_TEST_UPGRADE_TO"]
        upgrades({"from": RC1, "to": target, "cells": cells}, {"base": RC1, "commit": target})
    if os.environ.get("FLINT_REPORT_DIR"):
        path = Path(os.environ["FLINT_REPORT_DIR"]) / "upgrade-matrix.json"
        path.parent.mkdir(exist_ok=True, parents=True)
        path.write_text(json.dumps({"from": os.environ["FLINT_TEST_UPGRADE_FROM"],
                                    "to": os.environ["FLINT_TEST_UPGRADE_TO"], "cells": cells}, indent=2) + "\n")
