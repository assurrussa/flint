#!/bin/sh
set -eu

workspace="$(CDPATH='' cd -- "$(dirname "$0")/../../.." && pwd)"
temporary="$(mktemp -d "${TMPDIR:-/tmp}/flint-upload-consumer.XXXXXXXX")"
trap 'rm -rf "$temporary"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

shared_mod="$(go env GOMODCACHE)"
app="$temporary/app"
proxy="$temporary/proxy"
mkdir -p "$app" "$proxy"
python3 "$workspace/examples/starter/web/pack-audit-fixture.py" "$workspace" "$proxy"

python3 - "$workspace" "$app" "$proxy" <<'PY'
import json
import os
import shutil
import subprocess
import sys
import zipfile
from pathlib import Path

source, app, proxy = map(Path, sys.argv[1:])
flint = "github.com/assurrussa/flint"
uploads = flint + "/integrations/gouploads"
native = "github.com/assurrussa/gouploads"
candidate = "v0.0.1-flint.uploads"
integration = source / "integrations/gouploads"


def pack(root, module, version):
    # Walking only this module's versioned and new source files excludes
    # node_modules, test output, and other nested Go modules.
    files = subprocess.check_output(
        ["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"], cwd=root,
    ).decode().split("\0")
    output = proxy / module / "@v"
    output.mkdir(parents=True, exist_ok=True)
    (output / (version + ".info")).write_text(
        json.dumps({"Version": version, "Time": "2026-12-11T00:00:00Z"}), encoding="utf-8",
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


flint_version = os.environ.get("FLINT_UPLOAD_TEST_FLINT_VERSION")
uploads_version = os.environ.get("FLINT_UPLOAD_TEST_INTEGRATION_VERSION")
if bool(flint_version) != bool(uploads_version):
    raise SystemExit("supply both published versions or omit both for local candidate archives")
if not flint_version:
    flint_version = uploads_version = candidate
    pack(source, flint, flint_version)
    pack(integration, uploads, uploads_version)
    pack(source / "integrations/mediaresizer", flint + "/integrations/mediaresizer", candidate)

    # A consumer installing just one adapter must get compatible dependencies
    # from that module's own requirements. Dependency replace directives do
    # not propagate and no sibling checkout or extra core pin is available.
    for name in ("gouploads", "mediaresizer"):
        standalone = app.parent / name
        standalone.mkdir()
        module = flint + "/integrations/" + name
        (standalone / "go.mod").write_text(
            f"module example.test/{name}\n\ngo 1.27.4\n\nrequire {module} {candidate}\n", encoding="utf-8",
        )
        (standalone / "main.go").write_text(
            f'package main\n\nimport _ "{module}"\n\nfunc main() {{}}\n', encoding="utf-8",
        )

requirements = [(flint, flint_version), (uploads, uploads_version)]
if native_checkout := os.environ.get("FLINT_UPLOAD_TEST_GOUPLOADS_SOURCE"):
    version = "v0.17.1-flint.uploads"
    pack(Path(native_checkout), native, version)
    requirements.append((native, version))
(app / "go.mod").write_text(
    "module example.test/flint-upload-consumer\n\ngo 1.27.4\n\nrequire (\n"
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
export GONOSUMDB="github.com/assurrussa/laravel-go-audit,github.com/assurrussa/flint,github.com/assurrussa/gouploads"
export GONOPROXY=none
export GOMODCACHE="$temporary/mod"
export GOFLAGS="${GOFLAGS:-} -modcacherw"
for name in gouploads mediaresizer; do
    if [ -d "$temporary/$name" ]; then
        printf 'Building standalone %s consumer\n' "$name"
        go -C "$temporary/$name" build -mod=mod -o "$temporary/$name.bin" .
    fi
done
go mod tidy
go test -count=1 -v .
