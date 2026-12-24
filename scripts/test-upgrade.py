"""Build both releases independently. Only the installed consumer crosses the upgrade."""
import base64
from concurrent.futures import ThreadPoolExecutor
from contextlib import closing
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import socket
import sqlite3
import subprocess
import sys
import zipfile

from fixture_env import fixture_environment
from upgrade_client import archive, check_integrity, check_unchanged, snapshot, sources, vite_update
from upgrade_sdk import build_sdk, rc_sdk_versions

work, current = map(Path, sys.argv[1:3])
rc_source, rc_target = sys.argv[3:]
previous = work / "previous"
host = work / "shop"
starter = previous / "examples/starter"
fixtures = Path("testdata/upgrade")
module = "github.com/assurrussa/flint"
clients = {"react": "tsx", "vue": "vue"}


def run(*args, cwd=host, env=None, capture=False):
    if env is None:
        env = fixture_environment()
    return subprocess.run(args, check=True, cwd=cwd, env=env, text=True,
                          stdout=subprocess.PIPE if capture else None).stdout


def ensure_ui_artifacts(source, rev):
    if (source / "ui/sdk/flint-react.tgz").is_file() and (source / "ui/dist/react/flint-manifest.json").is_file():
        return
    repo = Path.cwd()
    head_ui = run("git", "rev-parse", "HEAD:ui", cwd=repo, capture=True).strip()
    rev_ui = run("git", "rev-parse", "--verify", "--end-of-options", f"{rev}:ui", cwd=repo, capture=True).strip()
    ui_clean = not run("git", "status", "--porcelain", "--", "ui", cwd=repo, capture=True).strip()
    if (
        rev_ui == head_ui
        and ui_clean
        and (repo / "ui/sdk/flint-react.tgz").is_file()
        and (repo / "ui/dist/react/flint-manifest.json").is_file()
    ):
        for sub in ("dist", "sdk"):
            dst = source / "ui" / sub
            if dst.exists():
                shutil.rmtree(dst)
            shutil.copytree(repo / "ui" / sub, dst)
        return
    build_sdk(source)


def rewrite_adapter_mod(text, version):
    out = []
    in_replace = False
    for line in text.splitlines():
        stripped = line.strip()
        if in_replace:
            if stripped == ")":
                in_replace = False
            continue
        if stripped.startswith("replace ("):
            in_replace = True
            continue
        if stripped.startswith("replace "):
            continue
        line = re.sub(
            r"(github\.com/assurrussa/flint(?:/integrations/[a-z0-9_-]+)?)\s+\S+",
            rf"\1 {version}",
            line,
        )
        out.append(line)
    return "\n".join(out) + "\n"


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
        "access", "adminauth", "ai", "appearance", "authhub", "authmail", "cmd", "crud", "dashboard", "datagrid", "ext",
        "form", "history", "inbox", "inspector", "internal", "locks", "mcp", "monitor", "notifyhub", "oidc", "operations",
        "otp", "profile", "realtime", "resource", "sociallogin", "tags", "telemetry", "workflows",
        "views", "ui/dist", "ui/scaffold", "ui/sdk", "ui/src/native",
    ):
        if (source / name).exists():
            files.extend((source / name).rglob("*"))
    with zipfile.ZipFile(out / (version + ".zip"), "w", zipfile.ZIP_DEFLATED) as archive:
        for path in sorted(files):
            if path.is_file() and not path.name.endswith("_test.go"):
                archive.write(path, f"{module}@{version}/{path.relative_to(source).as_posix()}")

    adapters = []
    integrations_dir = source / "integrations"
    if integrations_dir.is_dir():
        for adapter in sorted(integrations_dir.iterdir()):
            if not (adapter / "go.mod").is_file():
                continue
            adapter_mod = f"{module}/integrations/{adapter.name}"
            adapters.append(adapter_mod)
            aout = work / "proxy" / adapter_mod / "@v"
            aout.mkdir(parents=True, exist_ok=True)
            mod_text = rewrite_adapter_mod((adapter / "go.mod").read_text(), version)
            (aout / (version + ".mod")).write_text(mod_text)
            (aout / (version + ".info")).write_text(json.dumps(info))
            with (aout / "list").open("a") as versions:
                print(version, file=versions)
            with zipfile.ZipFile(aout / (version + ".zip"), "w", zipfile.ZIP_DEFLATED) as archive:
                for path in sorted(adapter.rglob("*")):
                    if path.is_file() and not path.name.endswith("_test.go"):
                        rel = path.relative_to(adapter).as_posix()
                        data = mod_text.encode() if rel == "go.mod" else path.read_bytes()
                        archive.writestr(f"{adapter_mod}@{version}/{rel}", data)
    return adapters


def merge_sums(source):
    sums = set((host / "go.sum").read_text().splitlines()) if (host / "go.sum").is_file() else set()
    if (source / "go.sum").is_file():
        sums.update((source / "go.sum").read_text().splitlines())
    integrations_dir = source / "integrations"
    if integrations_dir.is_dir():
        for sumfile in sorted(integrations_dir.glob("*/go.sum")):
            sums.update(sumfile.read_text().splitlines())
    (host / "go.sum").write_text("\n".join(sorted(s for s in sums if s.strip())) + "\n")


def install_host():
    # Keep the original app and its independent login, policies, seeds and storage.
    host.mkdir()
    for name in ("bootstrap", "database", "handlers", "lang", "models", "policies", "resources"):
        if (starter / name).is_dir():
            shutil.copytree(starter / name, host / name, ignore=shutil.ignore_patterns("*_test.go"))
    if (starter / "posts").is_dir():
        shutil.copytree(starter / "posts", host / "posts", ignore=shutil.ignore_patterns("*_test.go"))
    shutil.copy(starter / "administrator_directory_fixture_test.go", host)
    for path in host.rglob("*.go"):
        path.write_text(path.read_text().replace(module + "/examples/starter", "example.test/upgrade"))
    shutil.copy(fixtures / "main.go", host)
    raw_mod = (starter / "go.mod").read_text()
    out_lines = []
    in_replace = False
    for line in raw_mod.splitlines():
        stripped = line.strip()
        if in_replace:
            if stripped == ")":
                in_replace = False
            continue
        if stripped.startswith("replace ("):
            in_replace = True
            continue
        if stripped.startswith("replace "):
            continue
        if stripped.startswith("module "):
            out_lines.append("module example.test/upgrade")
            continue
        out_lines.append(line)
    (host / "go.mod").write_text("\n".join(out_lines) + "\n")
    shutil.copy(starter / "go.sum", host)
    merge_sums(previous)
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
    stage = "upgrade" if upgrade else "install"
    if upgrade:
        old = archive(ui, previous, "before upgrade")
        check_integrity(ui, old, "before upgrade")
    run("go", "run", module + "/cmd/flint-ui", "-client", client)
    has_lock = (source / "ui/scaffold" / client / "package-lock.json").exists()
    if not has_lock:
        # Releases after flint-assets decoupling ship npm SDKs instead of embedding
        # flint-sdk.tgz inside the Go module; stage the candidate archive locally.
        shutil.copyfile(source / "ui/sdk" / f"flint-{client}.tgz", ui / "flint-sdk.tgz")
    if not has_lock and not upgrade:
        # Only the initial install owns these pins. On upgrade the host has
        # already adopted its new Vite peer, and we verify its files unchanged.
        pkg_path = ui / "package.json"
        pkg = json.loads(pkg_path.read_text())
        ui_pkg = json.loads((source / "ui/package.json").read_text())
        exact = {**ui_pkg.get("dependencies", {}), **ui_pkg.get("devDependencies", {})}
        for section in ("dependencies", "devDependencies"):
            for dep in list(pkg.get(section, {})):
                if dep in exact:
                    pkg[section][dep] = exact[dep]
        pkg["dependencies"][f"@assurrussa/flint-{client}"] = "file:flint-sdk.tgz"
        pkg_path.write_text(json.dumps(pkg, indent=2) + "\n")
    sdk = archive(ui, source, stage)
    if upgrade:
        if old == sdk:
            check_integrity(ui, sdk, stage)
            print(f"{client} upgrade: retained SDK, lockfile and dist")
            return False
        shutil.rmtree(ui / "dist")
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
        if not has_lock:
            npm(ui, "install", "--package-lock-only", "./flint-sdk.tgz")
    check_integrity(ui, sdk, stage)
    npm(ui, "ci")
    npm(ui, "run", "typecheck")
    npm(ui, "run", "build")
    print(f"{client} {stage}: built client from verified SDK")
    return True


def build(source, version, upgrade):
    adapters = publish(source, version)
    # As in the clean consumer, keep upstream sums when a dependency changes.
    merge_sums(source)
    host_mod = (host / "go.mod").read_text()
    edit_args = [f"-require={module}@{version}"]
    for adapter_mod in adapters:
        if re.search(rf"(?m)^\s*{re.escape(adapter_mod)}\s+", host_mod):
            edit_args.append(f"-require={adapter_mod}@{version}")
    run("go", "mod", "edit", *edit_args)
    run("go", "mod", "tidy")
    if run("go", "list", "-m", module, capture=True).strip() != f"{module} {version}":
        raise SystemExit("Expected the pinned release without a local replace directive")
    run("go", "build", "-buildvcs=false", "-o", work / "shop-app", ".")
    if os.environ.get("FLINT_TEST_SERIAL") == "1":
        return {client: build_client(client, ext, source, upgrade) for client, ext in clients.items()}
    with ThreadPoolExecutor(max_workers=len(clients)) as pool:
        futures = {client: pool.submit(build_client, client, ext, source, upgrade) for client, ext in clients.items()}
        return {client: future.result() for client, future in futures.items()}


def runtime(client, suffix=""):
    directory = work / ("flint-browser." + client + suffix)
    directory.mkdir()
    (directory / "web").mkdir()
    (directory / "web/dist").symlink_to(host / "web/dist")
    env = fixture_environment()
    env.update(APP_ENV="local", APP_KEY="base64:" + base64.b64encode(secrets.token_bytes(32)).decode(),
               APP_BASE_PATH=str(directory), DATABASE_URL=f"sqlite:{directory}/starter.sqlite",
               BCRYPT_ROUNDS="4", FLINT_UI_DIST=str(current / "ui/dist"),
               FLINT_INDEPENDENT_AUTH="true", FLINT_ACCESS="true", FLINT_BASE_PATH="/panel",
               FLINT_CLIENT=client, FLINT_CLIENT_DIR=str(host / "flint-ui" / client / "dist"),
               FLINT_STARTER_VIDEO="false", FLINT_BACKGROUND_OPERATIONS="true", QUEUE_CONNECTION="database",
               FLINT_DEMO_CATALOG="true", FLINT_DEMO_AUDIT="true", FLINT_DEMO_PRODUCT_UPLOADS="true",
               SESSION_DRIVER="database", LOG_LEVEL="error")
    return env


def queued_export(directory):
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
        migration = "2026_12_17_120000_add_flint_operation_execution"
        applied, = conn.execute("SELECT count(*) FROM migrations WHERE migration = ?", (migration,)).fetchone()
        indexes = {row[1] for row in conn.execute("PRAGMA index_list(flint_operations)")}
        columns = {row[1] for row in conn.execute("PRAGMA table_info(flint_operations)")}
        protocol = ("exec_version", "exec_ref", "exec_store", "exec_binding", "exec_writes", "exec_deadline", "exec_ack")
        indexed = "flint_op_exec_ack_idx" in indexes
        if not applied and not indexed and columns.isdisjoint(protocol):
            # The migration must give the old export the legacy protocol defaults.
            return (rows[0], (0, "", "", "", 0, 0, 0)), False
        if applied != 1 or not indexed or not columns.issuperset(protocol):
            raise SystemExit("Inconsistent operation execution migration, columns or index")
        execution = conn.execute("SELECT " + ", ".join(protocol) + " FROM flint_operations").fetchone()
        return (rows[0], execution), True


def exercise(env, stage):
    directory = Path(env["APP_BASE_PATH"])
    with socket.socket() as port:
        port.bind(("127.0.0.1", 0))
        env["APP_URL"] = f"http://127.0.0.1:{port.getsockname()[1]}"
    print(stage, env["FLINT_CLIENT"])

    def app(*args, capture=False):
        return run(work / "shop-app", *args, cwd=directory, env=env, capture=capture)

    if stage == "upgrade":
        original_export, already_migrated = queued_export(directory)
    app("migrate", "--force")
    if stage == "install":
        app("db:seed", "--force")
        fixture = "TestSeedAdministratorDirectoryBrowserFixture"
        output = run("go", "test", "-count=1", "-v", "-run", f"^{fixture}$", ".",
                     env=dict(env, FLINT_TEST_DIRECTORY_FIXTURE=str(directory)), capture=True)
        if f"--- PASS: {fixture} (" not in output:
            raise SystemExit("The test administrator fixture did not run")
    else:
        if queued_export(directory) != (original_export, True):
            raise SystemExit("Missing operation execution migration or changed queued export")
        before = app("migrate:status", capture=True)
        app("migrate", "--force")
        if before != app("migrate:status", capture=True):
            raise SystemExit("Replaying migrations changed their status")
        if queued_export(directory) != (original_export, True):
            raise SystemExit("Replaying migrations changed the execution schema or queued export")
        transition = "already present before upgrade" if already_migrated else "applied during upgrade"
        print(f"Operation execution migration {transition}, queued export unchanged")
    strict = stage == "upgrade" and os.environ.get("FLINT_TEST_UPGRADE_STRICT") == "1"
    doctor(app, env, strict)
    run("node_modules/.bin/playwright", "test", "--config", "upgrade.config.mjs",
        cwd=host / "web", env=dict(env, UPGRADE_STAGE=stage))


def doctor(app, env, strict):
    args = ["flint:doctor", "--json"]
    if strict:
        args.append("--strict")
    report = json.loads(app(*args, capture=True))
    if strict and not any(check["id"] == "database.schema" and check.get("connection") == "panel"
                          and check["status"] == "ok" for check in report["checks"]):
        raise SystemExit("The upgraded panel writer did not pass flint:doctor --strict")
    info = report["info"]
    if not (report["ok"] and info["verifiedAssets"] > 0 and info["customClient"]
            and info["client"] == env["FLINT_CLIENT"] and info["basePath"] == "/panel"):
        raise SystemExit("The custom client failed flint:doctor")
    print(f'{" ".join(args)} OK, {info["verifiedAssets"]} verified assets')


before = os.environ["FLINT_TEST_UPGRADE_FROM"]
after = os.environ.get("FLINT_TEST_UPGRADE_TO") or "HEAD"
if rc_source:
    # The same UI tree can produce two different SDK versions. Never copy
    # checkout artifacts into either side of a tagged RC migration.
    try:
        old_sdk, new_sdk = rc_sdk_versions(rc_source, rc_target, before, after, os.environ)
        print(f"RC migration SDK: {old_sdk} -> {new_sdk}")
        build_sdk(previous, old_sdk)
        build_sdk(current, new_sdk)
    except ValueError as error:
        raise SystemExit(str(error)) from error
else:
    ensure_ui_artifacts(previous, before)
    ensure_ui_artifacts(current, after)
install_host()
build(previous, "v0.0.0-upgrade.1", False)
original = sources(host)
installed = {client: snapshot(host / "flint-ui" / client) for client in clients}
engines = os.environ.get("FLINT_MATRIX_ENGINES", "").split()
if engines:
    shutil.copy2(work / "shop-app", work / "previous-app")
    for client in clients:
        shutil.copytree(host / "flint-ui" / client / "dist", work / "previous-dist" / client)
    run("go", "test", "-c", "-o", work / "seed-test", ".")
else:
    environments = [runtime(client) for client in clients]
    if os.environ.get("FLINT_TEST_SERIAL") == "1":
        for env in environments:
            exercise(env, "install")
    else:
        with ThreadPoolExecutor(max_workers=len(environments)) as pool:
            list(pool.map(lambda e: exercise(e, "install"), environments))
# The host adopts the new SDK's Vite peer before refreshing its lockfile.
# Keep this deliberate package edit separate from prepare-ui. The full source
# snapshot on either side still catches changes to host-owned files.
check_unchanged(original, sources(host), "before client dependency update")
for client in clients:
    if (previous / f"ui/sdk/flint-{client}.tgz").read_bytes() == (current / f"ui/sdk/flint-{client}.tgz").read_bytes():
        continue
    ui = host / "flint-ui" / client
    if version := vite_update(ui, current):
        npm(ui, "pkg", "set", "devDependencies.vite=" + version)
original = sources(host)
rebuilt = build(current, "v0.0.0-upgrade.2", True)
check_unchanged(original, sources(host), "host upgrade")
for client in clients:
    ui = host / "flint-ui" / client
    # Check after both clients have been prepared, including cross-client writes.
    check_integrity(ui, archive(ui, current, "before browser"), "before browser")
    if not rebuilt[client]:
        check_unchanged(installed[client], snapshot(ui), f"{client} upgrade")
if engines:
    from upgrade_matrix import rehearse
    from upgrade_mcp import RC1, build_mcp_checkpoint
    # The consumer above remains unchanged. Use the candidate Starter for
    # opt-in features which did not exist in its original dependencies.
    check_fields = (current / "examples/starter/bootstrap/post_tag_store.go").is_file()
    build_tasks = []
    if (current / "examples/starter/analytics.go").exists() and (current / "examples/starter/bootstrap/venue_drafts.go").exists():
        build_tasks.append(lambda: run("go", "build", "-mod=readonly", "-buildvcs=false", "-o",
                                       work / "candidate-starter", ".", cwd=current / "examples/starter"))
    if os.environ["FLINT_TEST_UPGRADE_FROM"] == RC1:
        if not check_fields:
            raise SystemExit("The RC1 migration rehearsal requires the RC2 Starter")
        build_tasks.append(lambda: build_mcp_checkpoint(run, work, "previous", previous))
        build_tasks.append(lambda: build_mcp_checkpoint(run, work, "candidate", current))
    if build_tasks:
        if os.environ.get("FLINT_TEST_SERIAL") == "1" or len(build_tasks) == 1:
            for fn in build_tasks:
                fn()
        else:
            with ThreadPoolExecutor(max_workers=len(build_tasks)) as pool:
                for future in [pool.submit(fn) for fn in build_tasks]:
                    future.result()
    rehearse(work, host, engines, clients, runtime, doctor, check_fields=check_fields)
else:
    def run_upgrade(env):
        exercise(env, "upgrade")
        client = env["FLINT_CLIENT"]
        action = "rebuilt" if rebuilt[client] else "retained"
        print(f"PASS {client}: {action} SDK, install and upgrade browser checks passed", flush=True)

    if os.environ.get("FLINT_TEST_SERIAL") == "1":
        for env in environments:
            run_upgrade(env)
    else:
        with ThreadPoolExecutor(max_workers=len(environments)) as pool:
            for future in [pool.submit(run_upgrade, env) for env in environments]:
                future.result()
