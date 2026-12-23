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


def pack(root, module, version, files=None, timestamp="2026-12-11T00:00:00Z", rewrites=None):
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
    if rewrites:
        lines = []
        for line in mod.splitlines():
            if line.strip().startswith("replace "):
                continue
            for target_mod, target_ver in rewrites.items():
                line = re.sub(rf"(\s*{re.escape(target_mod)}\s+)\S+", rf"\g<1>{target_ver}", line)
            lines.append(line)
        mod = "\n".join(lines) + "\n"
    (output / (version + ".mod")).write_text(mod, encoding="utf-8")
    with zipfile.ZipFile(output / (version + ".zip"), "w", compression=zipfile.ZIP_DEFLATED) as archive:
        for name in sorted(set(files)):
            if not name or not (root / name).is_file():
                continue
            if any((parent / "go.mod").is_file() for parent in (root / name).parents if parent != root and root in parent.parents):
                continue
            if name == "go.mod" and rewrites:
                archive.writestr(f"{module}@{version}/go.mod", mod)
            else:
                archive.write(root / name, f"{module}@{version}/{name}")


flint_version = os.environ.get("FLINT_UPLOAD_TEST_FLINT_VERSION")
uploads_version = os.environ.get("FLINT_UPLOAD_TEST_INTEGRATION_VERSION")
if bool(flint_version) != bool(uploads_version):
    raise SystemExit("supply both published versions or omit both for local candidate archives")
if not flint_version:
    flint_version = uploads_version = candidate
    local_pins = {flint: candidate, uploads: candidate}
    pack(source, flint, flint_version)
    pack(integration, uploads, uploads_version, rewrites={flint: candidate})
    pack(source / "integrations/mediaresizer", flint + "/integrations/mediaresizer", candidate, rewrites=local_pins)
    pack(source / "integrations/mcp", flint + "/integrations/mcp", candidate, rewrites={flint: candidate})
    pack(source / "integrations/analytics", flint + "/integrations/analytics", candidate, rewrites={flint: candidate})
    for name in ("gouploads", "mediaresizer", "mcp", "analytics"):
        (app.parent / (name + "-core-version")).write_text(candidate, encoding="utf-8")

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
export FLINT_UI_DIST="$workspace/ui/dist"
export GOPROXY="file://$proxy,file://$shared_mod/cache/download,${GOPROXY:-https://proxy.golang.org}"
export GONOSUMDB="github.com/assurrussa/flint,github.com/assurrussa/gouploads"
export GONOPROXY=none
export GOMODCACHE="$temporary/mod"
export GOFLAGS="${GOFLAGS:-} -modcacherw"
pids=""
for name in gouploads mediaresizer mcp analytics; do
    if [ -d "$temporary/$name" ]; then
        (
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
        ) >"$temporary/$name.log" 2>&1 &
        pids="$pids $!:$name"
    fi
done
standalone_rc=0
for entry in $pids; do
    pid="${entry%%:*}"
    name="${entry#*:}"
    if ! wait "$pid"; then
        standalone_rc=1
    fi
    cat "$temporary/$name.log"
done
if [ "$standalone_rc" -ne 0 ]; then
    exit "$standalone_rc"
fi
go mod tidy
go test -count=1 -v .
