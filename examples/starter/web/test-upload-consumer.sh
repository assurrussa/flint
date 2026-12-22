#!/bin/sh
set -eu

workspace="$(CDPATH='' cd -- "$(dirname "$0")/../../.." && pwd)"
temporary="$(mktemp -d "${TMPDIR:-/tmp}/flint-upload-consumer.XXXXXXXX")"
trap 'rm -rf "$temporary"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
export GOCACHE="$temporary/build"

# Reuse the toolchain selected by the repository. Otherwise Go can install
# a second, read-only toolchain under the disposable module cache.
toolchain="$(go env GOROOT)"
export PATH="$toolchain/bin:$PATH"
shared_mod="$(go env GOMODCACHE)"
app="$temporary/app"
proxy="$temporary/proxy"
mkdir -p "$app" "$proxy"

python3 - "$workspace" "$app" "$proxy" <<'PY'
import json
import os
import re
import shutil
import subprocess
import sys
import zipfile
from datetime import datetime, timezone
from pathlib import Path

source, app, proxy = map(Path, sys.argv[1:])
flint = "github.com/assurrussa/flint"
uploads = flint + "/integrations/gouploads"
native = "github.com/assurrussa/gouploads"
candidate = "v0.0.1-flint.uploads"
integration = source / "integrations/gouploads"


def pack(root, module, version, files=None, timestamp="2026-12-11T00:00:00Z"):
    # Walking only this module's versioned and new source files excludes
    # node_modules, test output, and other nested Go modules.
    if files is None:
        files = subprocess.check_output(
            ["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"], cwd=root,
        ).decode().split("\0")
    output = proxy / module / "@v"
    output.mkdir(parents=True, exist_ok=True)
    (output / (version + ".info")).write_text(
        json.dumps({"Version": version, "Time": timestamp}), encoding="utf-8",
    )
    mod = (root / "go.mod").read_text(encoding="utf-8")
    (output / (version + ".mod")).write_text(mod, encoding="utf-8")
    with zipfile.ZipFile(output / (version + ".zip"), "w", compression=zipfile.ZIP_DEFLATED) as archive:
        for name in sorted(set(files)):
            if not name or not (root / name).is_file():
                continue
            if any((parent / "go.mod").is_file() for parent in (root / name).parents if parent != root and root in parent.parents):
                continue
            archive.write(root / name, f"{module}@{version}/{name}")


def pack_core(adapter):
    # A local core commit may not be available from a remote proxy yet.
    # Use the exact revision required by the adapter, never the working tree.
    manifest = json.loads(subprocess.check_output(
        ["go", "mod", "edit", "-json"], cwd=source / "integrations" / adapter,
    ))
    pinned = next((m["Version"] for m in manifest["Require"] if m["Path"] == flint), None)
    if not pinned:
        raise SystemExit(f"{adapter} must require the Flint core module")
    (app.parent / (adapter + "-core-version")).write_text(pinned, encoding="utf-8")
    match = re.fullmatch(r"v\d+\.\d+\.\d+-(?:(?:rc\.\d+\.)?0\.)?(\d{14})-([a-f0-9]{12})", pinned)
    if not match:
        return  # Resolve releases normally.
    stamp, short = match.groups()
    revision = subprocess.run(
        ["git", "rev-parse", "--verify", "--quiet", short + "^{commit}"],
        cwd=source, stdout=subprocess.PIPE, text=True,
    )
    if revision.returncode:
        if subprocess.check_output(["git", "rev-parse", "--is-shallow-repository"], cwd=source).strip() == b"true":
            return  # The normal module proxy can supply missing history.
        raise SystemExit(f"Missing {adapter} core commit {short}")
    commit = revision.stdout.strip()
    epoch = subprocess.check_output(["git", "show", "-s", "--format=%ct", commit], cwd=source)
    when = datetime.fromtimestamp(int(epoch), timezone.utc)
    if not commit.startswith(short) or when.strftime("%Y%m%d%H%M%S") != stamp:
        raise SystemExit(f"{adapter} core version {pinned} does not match commit {commit}")
    root = app.parent / (adapter + "-core")
    archive = app.parent / (adapter + "-core.zip")
    subprocess.run(["git", "archive", "--format=zip", "-o", archive, commit], cwd=source, check=True)
    with zipfile.ZipFile(archive) as snapshot:
        snapshot.extractall(root)
        pack(root, flint, pinned, snapshot.namelist(), when.strftime("%Y-%m-%dT%H:%M:%SZ"))


flint_version = os.environ.get("FLINT_UPLOAD_TEST_FLINT_VERSION")
uploads_version = os.environ.get("FLINT_UPLOAD_TEST_INTEGRATION_VERSION")
if bool(flint_version) != bool(uploads_version):
    raise SystemExit("supply both published versions or omit both for local candidate archives")
if not flint_version:
    flint_version = uploads_version = candidate
    pack(source, flint, flint_version)
    pack(integration, uploads, uploads_version)
    pack(source / "integrations/mediaresizer", flint + "/integrations/mediaresizer", candidate)
    pack(source / "integrations/mcp", flint + "/integrations/mcp", candidate)
    pack(source / "integrations/analytics", flint + "/integrations/analytics", candidate)
    pack_core("mcp")
    pack_core("analytics")

    # A consumer installing just one adapter must get compatible dependencies
    # from that module's own requirements. Dependency replace directives do
    # not propagate and no sibling checkout or extra core pin is available.
    for name in ("gouploads", "mediaresizer", "mcp", "analytics"):
        standalone = app.parent / name
        standalone.mkdir()
        module = flint + "/integrations/" + name
        (standalone / "go.mod").write_text(
            f"module example.test/{name}\n\ngo 1.27.5\n\nrequire {module} {candidate}\n", encoding="utf-8",
        )
        program = f'package main\n\nimport _ "{module}"\n\nfunc main() {{}}\n'
        if name == "mcp":
            program = f'''package main

import (
    "context"
    "github.com/assurrussa/flint"
    flintmcp "{module}"
)

func main() {{
    orders := flintmcp.Resource("orders").List("id").Detail("id", "status").Sorts("id").PageSize(25)
    products := flintmcp.Resource("products").Detail("id", "name", "price").
        ProposeCreate("name", "price").ProposeUpdate("price")
    if flintmcp.New(flintmcp.Config{{}}, orders, products).ID != "flint.mcp" {{
        panic("missing MCP module")
    }}
    remote := flintmcp.Remote("https://panel.example.com/mcp").
        OAuth("https://auth.example.com", func(context.Context, string) (flintmcp.Identity, error) {{
            return flintmcp.Identity{{}}, flintmcp.ErrInvalidToken
        }}).
        Accounts(func(context.Context, flint.Principal) (string, error) {{ return "", flint.ErrAccessDenied }}).
        Clients(flintmcp.Client("inventory", "Inventory assistant").Read("products"))
    if remote.New(flintmcp.Config{{}}, products).ID != "flint.mcp" ||
        remote.WithStdio().New(flintmcp.Config{{}}, orders, products).ID != "flint.mcp" {{
        panic("missing remote MCP module")
    }}
    developer := flintmcp.Developer().Authorize(func(context.Context, string) (flintmcp.DeveloperAccess, error) {{
        return flintmcp.DeveloperAccess{{}}, flintmcp.ErrInvalidToken
    }}).Resources("products").ClientContract().New()
    if developer.ID != "flint.mcp-dev" || developer.Package == nil ||
        len(developer.Migrations) != 0 || len(developer.Routes) != 0 {{
        panic("invalid developer MCP module")
    }}
}}
'''
        (standalone / "main.go").write_text(program, encoding="utf-8")

requirements = [(flint, flint_version), (uploads, uploads_version)]
if native_checkout := os.environ.get("FLINT_UPLOAD_TEST_GOUPLOADS_SOURCE"):
    version = "v0.17.1-flint.uploads"
    pack(Path(native_checkout), native, version)
    requirements.append((native, version))
(app / "go.mod").write_text(
    "module example.test/flint-upload-consumer\n\ngo 1.27.5\n\nrequire (\n"
    + "".join(f"\t{module} {version}\n" for module, version in requirements)
    + ")\n",
    encoding="utf-8",
)
shutil.copyfile(integration / "module_test.go", app / "uploads_test.go")
shutil.copytree(integration / "testdata", app / "testdata")
PY

cd "$app"
export GOWORK=off
export GOPROXY="file://$proxy,file://$shared_mod/cache/download,${GOPROXY:-https://proxy.golang.org}"
export GONOSUMDB="github.com/assurrussa/flint,github.com/assurrussa/gouploads"
export GONOPROXY=none
export GOMODCACHE="$temporary/mod"
export GOFLAGS="${GOFLAGS:-} -modcacherw"
for name in gouploads mediaresizer mcp analytics; do
    if [ -d "$temporary/$name" ]; then
        printf 'Building standalone %s consumer\n' "$name"
        go -C "$temporary/$name" build -mod=mod -o "$temporary/$name.bin" .
        if [ -f "$temporary/$name-core-version" ]; then
            selected="$(go -C "$temporary/$name" list -m -f '{{.Version}}{{if .Replace}} replaced{{end}}' github.com/assurrussa/flint)"
            test "$selected" = "$(cat "$temporary/$name-core-version")" || {
                printf 'Unexpected adapter core selection: %s\n' "$selected" >&2
                exit 1
            }
            "$temporary/$name.bin"
        fi
    fi
done
go mod tidy
go test -count=1 -v .
