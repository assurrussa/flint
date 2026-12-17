"""Build both releases independently. Only the installed consumer crosses the upgrade."""
import base64
from contextlib import closing
import hashlib
import json
import os
from pathlib import Path
import secrets
import shutil
import socket
import sqlite3
import subprocess
import sys
import zipfile

work, current = map(Path, sys.argv[1:])
previous = work / "previous"
host = work / "shop"
starter = previous / "examples/starter"
fixtures = Path("testdata/upgrade")
module = "github.com/assurrussa/flint"
clients = {"react": "tsx", "vue": "vue"}


def run(*args, cwd=host, env=None, capture=False):
    return subprocess.run(args, check=True, cwd=cwd, env=env, text=True,
                          stdout=subprocess.PIPE if capture else None).stdout


def publish(source, version):
    # Match the release surface of test-backoffice.sh, including embedded SDKs.
    out = work / "proxy" / module / "@v"
    out.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(source / "go.mod", out / (version + ".mod"))
    info = {"Version": version, "Time": "2026-12-17T00:00:00Z"}
    (out / (version + ".info")).write_text(json.dumps(info))
    with (out / "list").open("a") as versions:
        print(version, file=versions)
    files = [source / "go.mod", source / "go.sum", *source.glob("*.go")]
    for name in (
        "appearance", "authhub", "authmail", "cmd", "crud", "dashboard", "datagrid",
        "internal", "locks", "notifyhub", "otp", "realtime", "resource", "workflows",
        "views", "ui/dist", "ui/scaffold", "ui/sdk", "ui/src/native",
    ):
        files.extend((source / name).rglob("*"))
    with zipfile.ZipFile(out / (version + ".zip"), "w", zipfile.ZIP_DEFLATED) as archive:
        for path in sorted(files):
            if path.is_file() and not path.name.endswith("_test.go"):
                archive.write(path, f"{module}@{version}/{path.relative_to(source).as_posix()}")


def install_host():
    # Keep the original app and its independent login, policies, seeds and storage.
    host.mkdir()
    for name in ("bootstrap", "database", "handlers", "models", "policies", "resources"):
        shutil.copytree(starter / name, host / name, ignore=shutil.ignore_patterns("*_test.go"))
    shutil.copy(starter / "administrator_directory_fixture_test.go", host)
    for path in host.rglob("*.go"):
        path.write_text(path.read_text().replace(module + "/examples/starter", "example.test/upgrade"))
    shutil.copy(fixtures / "main.go", host)
    lines = (starter / "go.mod").read_text().splitlines()
    with (host / "go.mod").open("w") as manifest:
        print("module example.test/upgrade\n", file=manifest)
        print(next(line for line in lines if line.startswith("go ")), file=manifest)
        for package in ("go.laravel.com", "github.com/assurrussa/gowebsocket", "github.com/klauspost/compress"):
            print("require", next(line.strip() for line in lines if line.strip().startswith(package + " ")), file=manifest)
    shutil.copy(starter / "go.sum", host)
    web = host / "web"
    web.mkdir()
    for name in ("package.json", "package-lock.json", "vite.config.js", "host.js", "category-live.js", "upload-live.js"):
        shutil.copy(starter / "web" / name, web)
    shutil.copy(starter / "web/testdata/signal-lamp.png", web)
    shutil.copy(starter / "web/tests/support.js", web)
    for path in fixtures.glob("*.mjs"):
        shutil.copy(path, web)
    npm(web, "ci")
    npm(web, "run", "build")


def npm(directory, *args):
    run("npm", "--no-fund", "--no-audit", "--prefer-offline", *args, cwd=directory)


def build_client(client, ext, source, upgrade):
    ui = host / "flint-ui" / client
    archive = ui / "flint-sdk.tgz"
    if upgrade:
        shutil.rmtree(ui / "dist")
        old = archive.read_bytes()
    run("go", "run", module + "/cmd/flint-ui", "-client", client)
    sdk = archive.read_bytes()
    if sdk != (source / "ui/sdk" / f"flint-{client}.tgz").read_bytes():
        raise SystemExit(f"{client}: consumer SDK does not match the selected Go release")
    if upgrade:
        if old == sdk:
            raise SystemExit(f"{client}: choose releases with different SDKs")
        npm(ui, "install", "--package-lock-only", "./flint-sdk.tgz")
    else:
        samples = starter / "web/testdata"
        shutil.copy(samples / f"catalog/ui/{client}/Code.{ext}", ui)
        shutil.copy(samples / f"catalog-hints/Guide.{ext}", ui)
        with (ui / "app.ts").open("a") as entry:
            print("\ndocument.documentElement.dataset.shop = 'existing'", file=entry)
        (ui / "vite.config.ts").write_text(f"""import {{ defineConfig }} from 'vite'
import {{ flintBuild }} from '@assurrussa/flint-{client}/build'

export default defineConfig(() => flintBuild('{client}', {{
  fields: {{ 'shop.code': './Code.{ext}' }},
  pages: {{ 'Shop/Guide': './Guide.{ext}' }},
  extensions: [{{ id: 'shop', messages: {{ en: {{ 'catalog.guide': 'Category guide', 'catalog.codeHint': 'Names use uppercase.' }} }} }}],
}}))
""")
    lock = json.loads((ui / "package-lock.json").read_text())
    integrity = lock["packages"]["node_modules/@assurrussa/flint-" + client]["integrity"]
    if integrity != "sha512-" + base64.b64encode(hashlib.sha512(sdk).digest()).decode():
        raise SystemExit(f"{client}: lockfile refers to a different SDK")
    npm(ui, "ci")
    npm(ui, "run", "typecheck")
    npm(ui, "run", "build")


def sources():
    # Compare all application files, including the Vite entry point and Go policies.
    result = {}
    for directory, folders, names in os.walk(host):
        folders[:] = [name for name in folders if name not in ("node_modules", "dist")]
        for name in names:
            path = Path(directory) / name
            if name not in ("go.mod", "go.sum", "flint-sdk.tgz", "package-lock.json"):
                result[path.relative_to(host)] = hashlib.sha256(path.read_bytes()).digest()
    return result


def build(source, version, upgrade):
    publish(source, version)
    # As in the clean consumer, keep upstream sums when a dependency changes.
    sums = set((host / "go.sum").read_text().splitlines())
    sums.update((source / "go.sum").read_text().splitlines())
    (host / "go.sum").write_text("\n".join(sorted(sums)) + "\n")
    run("go", "mod", "edit", f"-require={module}@{version}")
    run("go", "mod", "tidy")
    if run("go", "list", "-m", module, capture=True).strip() != f"{module} {version}":
        raise SystemExit("Expected the pinned release without a local replace directive")
    run("go", "build", "-buildvcs=false", "-o", work / "shop-app", ".")
    for client, ext in clients.items():
        build_client(client, ext, source, upgrade)


def runtime(client):
    directory = work / ("flint-browser." + client)
    directory.mkdir()
    (directory / "web").mkdir()
    (directory / "web/dist").symlink_to(host / "web/dist")
    # Do not inherit host database, auth, task selectors or storage configuration.
    env = {key: value for key, value in os.environ.items()
           if key in ("PATH", "HOME", "LANG", "TMPDIR", "TMP", "TEMP", "XDG_CACHE_HOME")
           or key.startswith(("GO", "PLAYWRIGHT_", "npm_config_"))}
    env.update(APP_ENV="local", APP_KEY="base64:" + base64.b64encode(secrets.token_bytes(32)).decode(),
               APP_BASE_PATH=str(directory), DATABASE_URL=f"sqlite:{directory}/starter.sqlite",
               FLINT_INDEPENDENT_AUTH="true", FLINT_ACCESS="true", FLINT_BASE_PATH="/panel",
               FLINT_CLIENT=client, FLINT_CLIENT_DIR=str(host / "flint-ui" / client / "dist"),
               FLINT_STARTER_VIDEO="false", FLINT_BACKGROUND_OPERATIONS="true", QUEUE_CONNECTION="database",
               FLINT_DEMO_CATALOG="true", FLINT_DEMO_AUDIT="true", FLINT_DEMO_PRODUCT_UPLOADS="true",
               FILESYSTEM_DISK="local", SESSION_DRIVER="database", LOG_LEVEL="error")
    return env


def queued_export(directory, upgraded=False):
    # Keep the worker stopped. The old job must survive the schema change
    # with its original encrypted payload and its original execution protocol.
    # The last Laravel command may remove SQLite's WAL shared-memory file.
    # Allow SQLite to rebuild it, require an existing DB and forbid SQL writes.
    database = (directory / "starter.sqlite").as_uri() + "?mode=rw"
    with closing(sqlite3.connect(database, uri=True)) as conn:
        conn.execute("PRAGMA query_only = ON")
        rows = conn.execute("SELECT id, owner, status, payload FROM flint_operations").fetchall()
        if len(rows) != 1 or rows[0][2] != "queued" or not rows[0][3]:
            raise SystemExit("Expected one queued export with a retained payload")
        if upgraded:
            migration = "2026_12_17_120000_add_flint_operation_execution"
            applied = conn.execute("SELECT count(*) FROM migrations WHERE migration = ?", (migration,)).fetchone()
            indexes = {row[1] for row in conn.execute("PRAGMA index_list(flint_operations)")}
            if applied != (1,) or "flint_op_exec_ack_idx" not in indexes:
                raise SystemExit("The operation execution migration or its index is missing")
            execution = conn.execute("SELECT exec_version, exec_ref, exec_writes, exec_ack FROM flint_operations").fetchone()
            if execution != (0, "", 0, 0):
                raise SystemExit("The legacy export changed execution protocol")
        return rows[0]


def exercise(env, stage):
    directory = Path(env["APP_BASE_PATH"])
    with socket.socket() as port:
        port.bind(("127.0.0.1", 0))
        env["APP_URL"] = f"http://127.0.0.1:{port.getsockname()[1]}"
    print(stage, env["FLINT_CLIENT"])

    def app(*args, capture=False):
        return run(work / "shop-app", *args, cwd=directory, env=env, capture=capture)

    if stage == "upgrade":
        original_export = queued_export(directory)
    app("migrate", "--force")
    if stage == "install":
        app("db:seed", "--force")
        fixture = "TestSeedAdministratorDirectoryBrowserFixture"
        output = run("go", "test", "-count=1", "-v", "-run", f"^{fixture}$", ".",
                     env=dict(env, FLINT_TEST_DIRECTORY_FIXTURE=str(directory)), capture=True)
        if f"--- PASS: {fixture} (" not in output:
            raise SystemExit("The test administrator fixture did not run")
    else:
        before = app("migrate:status", capture=True)
        app("migrate", "--force")
        if before != app("migrate:status", capture=True):
            raise SystemExit("Replaying migrations changed their status")
        if queued_export(directory, upgraded=True) != original_export:
            raise SystemExit("Migration changed the existing queued export")
        print("Operation execution migration verified, queued export unchanged")
    report = json.loads(app("flint:doctor", "--json", capture=True))
    info = report["info"]
    if not (report["ok"] and info["verifiedAssets"] > 0 and info["customClient"]
            and info["client"] == env["FLINT_CLIENT"] and info["basePath"] == "/panel"):
        raise SystemExit("The custom client failed flint:doctor")
    print(f'flint:doctor OK, {info["verifiedAssets"]} verified assets')
    run("node_modules/.bin/playwright", "test", "--config", "upgrade.config.mjs",
        cwd=host / "web", env=dict(env, UPGRADE_STAGE=stage))


install_host()
build(previous, "v0.0.0-upgrade.1", False)
original = sources()
environments = [runtime(client) for client in clients]
for env in environments:
    exercise(env, "install")
build(current, "v0.0.0-upgrade.2", True)
if sources() != original:
    raise SystemExit("Upgrading modified the host sources")
for env in environments:
    exercise(env, "upgrade")
