"""Exercise contract 9 with the last pre-Slug client and today's Starter."""
import base64
import json
import os
from pathlib import Path
import secrets
import shutil
import subprocess
import tempfile

from fixture_env import fixture_environment
from upgrade_client import archive, check_integrity, vite_update

BASE = "5680d481fc03edb352d8ac3210ae69c097b5d62b"
WEB = Path("examples/starter/web").resolve()
GO = os.environ.get("GO", "go")
NPM = os.environ.get("NPM", "npm")


def run(*args, cwd=None, env=None):
    return subprocess.run(args, cwd=cwd, env=env or fixture_environment(), check=True, text=True,
                          stdout=subprocess.PIPE).stdout


def browse(work, directory, client, dist, editable):
    env = fixture_environment()
    report = directory / "browser.json"
    env.update(FLINT_TEST_STARTER_BIN=str(work / "starter"), FLINT_TEST_CLIENTS=client,
               FLINT_TEST_STOCK_DIST=str(dist), FLINT_STARTER_VIDEO="false",
               PLAYWRIGHT_JSON_OUTPUT_NAME=str(report))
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
               FLINT_INDEPENDENT_AUTH=str(editable).lower(), FLINT_CLIENT=client, FLINT_CLIENT_DIR=str(dist),
               FLINT_DEMO_CATALOG="true", FLINT_ACCESS="true", FLINT_DEMO_MESSAGES="false", FLINT_DEMO_POSTS="false",
               FLINT_STARTER_VIDEO="false", FLINT_BACKGROUND_OPERATIONS="false", SESSION_DRIVER="database")
    starter = work / "starter"
    if label == "previous" and editable:
        # Registration must fail before Laravel can even dispatch an Artisan command.
        result = subprocess.run([starter, "route:list"], cwd=directory, env=env, capture_output=True, text=True)
        expected = ("resource demo-sellers field slug", "slugEditor", f"flint-ui -client {client}")
        if result.returncode == 0 or not all(s in result.stderr + result.stdout for s in expected):
            raise SystemExit(f"{case}: expected a specific SDK rebuild diagnostic, got {result.stderr}")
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
    count = browse(work, directory, client, dist, editable)
    print(f"PASS {case} strict doctor, browser checks: {count}", flush=True)


def recover(work, client):
    # Start with the real previous scaffold and stale lockfile. No host command
    # can run when an installed client blocks registration.
    ui = work / "flint-ui" / client
    shutil.copytree(work / "ui/scaffold" / client, ui)
    shutil.copyfile(work / f"ui/sdk/flint-{client}.tgz", ui / "flint-sdk.tgz")
    run(work / "prepare", "-client", client, cwd=work)
    # The host owns package.json. Follow the same upgrade steps as the guide.
    sdk = archive(ui, Path("."), "recovery")
    if version := vite_update(ui, Path(".")):
        run(NPM, "pkg", "set", "devDependencies.vite=" + version, cwd=ui)
    run(NPM, "install", "--package-lock-only", "./flint-sdk.tgz", "--no-fund", "--no-audit", cwd=ui)
    check_integrity(ui, sdk, "recovery")
    run(NPM, "ci", "--no-fund", "--no-audit", cwd=ui)
    run(NPM, "run", "typecheck", cwd=ui)
    run(NPM, "run", "build", cwd=ui)
    return ui / "dist"


with tempfile.TemporaryDirectory(prefix="flint-clients-") as temp:
    work = Path(temp).resolve()
    previous = work / "previous.tar"
    run("git", "archive", "--output=" + str(previous), BASE, "ui/dist", "ui/sdk", "ui/scaffold")
    run("tar", "-xf", previous, "-C", work)
    run(GO, "-C", "examples/starter", "build", "-o", work / "starter", ".")
    run(GO, "build", "-o", work / "prepare", "./cmd/flint-ui")
    for client in ("react", "vue"):
        for editable in (False, True):
            scenario(work, client, "previous", work / "ui/dist" / client, editable)
        rebuilt = recover(work, client)
        for editable in (False, True):
            scenario(work, client, "rebuilt", rebuilt, editable)
