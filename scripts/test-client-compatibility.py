"""Exercise contract 9 with the last pre-Slug client and today's Starter."""
import base64
from concurrent.futures import ThreadPoolExecutor
import json
import os
from pathlib import Path
import secrets
import shutil
import socket
import subprocess
import tempfile
import threading

from fixture_env import fixture_environment
from upgrade_client import archive, check_integrity, vite_update

BASE = "1bbc9a73748b26b38672f77e91d7258e7671546c"
WEB = Path("examples/starter/web").resolve()
GO = os.environ.get("GO", "go")
NPM = os.environ.get("NPM", "npm")
PRINT_LOCK = threading.Lock()
PORT_LOCK = threading.Lock()
USED_PORTS = set()


def alloc_port():
    with PORT_LOCK:
        for _ in range(100):
            with socket.socket() as sock:
                sock.bind(("127.0.0.1", 0))
                port = sock.getsockname()[1]
            if port not in USED_PORTS:
                USED_PORTS.add(port)
                return str(port)
    raise RuntimeError("Unable to allocate browser port")


def run(*args, cwd=None, env=None):
    res = subprocess.run(args, cwd=cwd, env=env or fixture_environment(), text=True,
                         stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    if res.returncode != 0:
        raise SystemExit(f"Command {args} failed ({res.returncode}):\n{res.stdout}\n{res.stderr}")
    return res.stdout


def browse(work, directory, client, label, dist, editable):
    env = fixture_environment()
    report = directory / "browser.json"
    port = alloc_port()
    port_key = "FLINT_REACT_PORT" if client == "react" else "FLINT_VUE_PORT"
    env.update(FLINT_TEST_STARTER_BIN=str(work / "starter"), FLINT_TEST_CLIENTS=client,
               FLINT_TEST_STOCK_DIST=str(dist), FLINT_STARTER_VIDEO="false",
               FLINT_DEMO_GALLERY="true", BCRYPT_ROUNDS="4",
               FLINT_CHECK_PROFILE=f"compat_{client}_{label}_{int(editable)}",
               PLAYWRIGHT_JSON_OUTPUT_NAME=str(report),
               **{port_key: port})
    args = []
    if editable:
        env["FLINT_TEST_SECTIONS"] = "sqlite"
    else:
        args = ["tests/demo-catalog.spec.js", "--grep", "shows native relationships"]
    subprocess.run([NPM, "run", "test:browser", "--", "--reporter=list,json", *args],
                   env=env, cwd=WEB, check=True)
    result = json.loads(report.read_text())
    files = {Path(suite["file"]).name for suite in result["suites"]}
    required = {"slug.spec.js", "sections.spec.js"} if editable else {"demo-catalog.spec.js"}
    projects = [project["name"] for project in result["config"]["projects"]]
    stats = result["stats"]
    if (projects != [client] or files != required or not stats["expected"] or
            any(stats[k] for k in ("unexpected", "skipped", "flaky"))):
        raise SystemExit(f"Unexpected browser result for {client}: {files} {stats}")
    return stats["expected"]


def scenario(work, client, label, dist, editable):
    case = f"{client} {label} slug={editable}"
    directory = work / case
    directory.mkdir()
    env = fixture_environment()
    env.update(APP_BASE_PATH=str(directory), APP_ENV="local", DATABASE_URL=f"sqlite:{directory}/app.sqlite",
               APP_KEY="base64:" + base64.b64encode(secrets.token_bytes(32)).decode(),
               BCRYPT_ROUNDS="4",
               FLINT_INDEPENDENT_AUTH=str(editable).lower(), FLINT_CLIENT=client, FLINT_CLIENT_DIR=str(dist),
               FLINT_DEMO_GALLERY="true",
               FLINT_DEMO_CATALOG="true", FLINT_ACCESS="true", FLINT_DEMO_MESSAGES="false", FLINT_DEMO_POSTS="false",
               FLINT_STARTER_VIDEO="false", FLINT_BACKGROUND_OPERATIONS="false", SESSION_DRIVER="database")
    starter = work / "starter"
    if label == "previous" and editable:
        # Registration must fail before Laravel can even dispatch an Artisan command.
        result = subprocess.run([starter, "route:list"], cwd=directory, env=env, capture_output=True, text=True)
        expected = ("resource demo-sellers field slug", "slugEditor", f"flint-ui -client {client}")
        if result.returncode == 0 or not all(s in result.stderr + result.stdout for s in expected):
            raise SystemExit(f"{case}: expected a specific SDK rebuild diagnostic, got {result.stderr}")
        with PRINT_LOCK:
            print(f"PASS {case} rejected at registration, demo-sellers.slug, flint-ui -client {client}", flush=True)
        return
    run(starter, "migrate", "--force", cwd=directory, env=env)
    info = json.loads(run(starter, "flint:doctor", "--strict", "--json", cwd=directory, env=env))["info"]
    manifest = json.loads((dist / "flint-manifest.json").read_text())
    if (info["client"] != client or info["contract"] != 9 or not info["customClient"] or
            not any(r["key"] == "demo-sellers" for r in info["resources"]) or
            ("slugEditor" in info["capabilities"]) != (label != "previous") or
            info["verifiedAssets"] != len(manifest["assetHashes"])):
        raise SystemExit(f"{case}: wrong client, resource or metadata")
    embedded = json.loads(Path(f"ui/dist/{client}/flint-manifest.json").read_text())
    for key in ("sdkVersion", "sdkFingerprint"):
        expected = None if label == "previous" else embedded[key]
        if not embedded[key] or info.get(key) != expected or manifest.get(key) != expected:
            raise SystemExit(f"{case}: unexpected {key}")
    count = browse(work, directory, client, label, dist, editable)
    with PRINT_LOCK:
        print(f"PASS {case} strict doctor, browser checks: {count}", flush=True)


def recover(work, client):
    # Start with the real previous scaffold and stale lockfile. No host command
    # can run when an installed client blocks registration.
    ui = work / "flint-ui" / client
    shutil.copytree(work / "ui/scaffold" / client, ui)
    run(work / "prepare", "-client", client, cwd=work)
    # Post-decoupling prepare-ui preserves host files and no longer embeds
    # flint-sdk.tgz; stage the candidate SDK archive locally for npm recovery.
    shutil.copyfile(Path(f"ui/sdk/flint-{client}.tgz"), ui / "flint-sdk.tgz")
    # Starter's slug.spec.js exercises /panel/ui-gallery, which became opt-in
    # for custom client builds (gallery: true).
    vite_cfg = ui / "vite.config.ts"
    vite_text = vite_cfg.read_text()
    if "gallery:" not in vite_text:
        vite_cfg.write_text(vite_text.replace(f"flintBuild('{client}', {{", f"flintBuild('{client}', {{ gallery: true,"))
    # The host owns package.json. Follow the same upgrade steps as the guide.
    sdk = archive(ui, Path("."), "recovery")
    if version := vite_update(ui, Path(".")):
        run(NPM, "pkg", "set", "devDependencies.vite=" + version, cwd=ui)
    run(NPM, "install", "--package-lock-only", "./flint-sdk.tgz", "--no-fund", "--no-audit", "--prefer-offline", cwd=ui)
    check_integrity(ui, sdk, "recovery")
    run(NPM, "ci", "--no-fund", "--no-audit", "--prefer-offline", cwd=ui)
    run(NPM, "run", "typecheck", cwd=ui)
    run(NPM, "run", "build", cwd=ui)
    return ui / "dist"


def run_client(work, client, serial):
    if serial:
        for editable in (False, True):
            scenario(work, client, "previous", work / "ui/dist" / client, editable)
        rebuilt = recover(work, client)
        for editable in (False, True):
            scenario(work, client, "rebuilt", rebuilt, editable)
        return
    with ThreadPoolExecutor(max_workers=3) as pool:
        prev_ro = pool.submit(scenario, work, client, "previous", work / "ui/dist" / client, False)
        prev_ed = pool.submit(scenario, work, client, "previous", work / "ui/dist" / client, True)
        rebuilt_fut = pool.submit(recover, work, client)
        prev_ro.result()
        prev_ed.result()
        rebuilt = rebuilt_fut.result()
        reb_ro = pool.submit(scenario, work, client, "rebuilt", rebuilt, False)
        reb_ed = pool.submit(scenario, work, client, "rebuilt", rebuilt, True)
        reb_ro.result()
        reb_ed.result()


with tempfile.TemporaryDirectory(prefix="flint-clients-") as temp:
    work = Path(temp).resolve()
    serial = os.environ.get("FLINT_TEST_SERIAL") == "1"
    previous = work / "previous.tar"

    def prepare_starter():
        if os.getenv('FLINT_CHECK_SHARE'):
            shutil.copy2(Path(os.environ['FLINT_CHECK_SHARE']) / 'starter', work / 'starter')
        else:
            run(GO, "-C", "examples/starter", "build", "-o", work / "starter", ".")

    def unpack_previous():
        run("git", "archive", "--output=" + str(previous), BASE, "ui/scaffold")
        run("tar", "-xf", previous, "-C", work)
        # Synthesize the pre-Slug contract-9 dist manifest without keeping
        # historical compiled bundles in Git history.
        for client in ("react", "vue"):
            dst = work / "ui/dist" / client
            shutil.copytree(Path("ui/dist") / client, dst)
            manifest_path = dst / "flint-manifest.json"
            manifest = json.loads(manifest_path.read_text())
            for key in ("slugEditor", "sdkVersion", "sdkFingerprint"):
                manifest.pop(key, None)
            manifest_path.write_text(json.dumps(manifest))

    if serial:
        unpack_previous()
        prepare_starter()
        run(GO, "build", "-o", work / "prepare", "./cmd/flint-ui")
        for client in ("react", "vue"):
            run_client(work, client, True)
    else:
        with ThreadPoolExecutor(max_workers=3) as pool:
            futs = [
                pool.submit(unpack_previous),
                pool.submit(prepare_starter),
                pool.submit(run, GO, "build", "-o", work / "prepare", "./cmd/flint-ui"),
            ]
            for fut in futs:
                fut.result()
        (work / "flint-ui").mkdir(exist_ok=True)
        with ThreadPoolExecutor(max_workers=2) as pool:
            futs = [pool.submit(run_client, work, client, False) for client in ("react", "vue")]
            for fut in futs:
                fut.result()
