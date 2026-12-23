#!/bin/sh
set -eu

workspace="$(CDPATH='' cd -- "$(dirname "$0")/../../.." && pwd)"
temporary="$(mktemp -d "${TMPDIR:-/tmp}/flint-upload-consumer.XXXXXXXX")"
trap 'rm -rf "$temporary"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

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
    pack(source, flint, flint_version)
    pack(integration, uploads, uploads_version, rewrites={flint: candidate})
    (app.parent / "gouploads-core-version").write_text(candidate, encoding="utf-8")

    # A consumer installing just gouploads must get compatible dependencies
    # from that module's own requirements without any replace directive.
    standalone = app.parent / "gouploads"
    standalone.mkdir()
    (standalone / "go.mod").write_text(
        f"module example.test/gouploads\n\ngo 1.27.5\n\nrequire {uploads} {candidate}\n", encoding="utf-8",
    )
    (standalone / "main.go").write_text(
        f'package main\n\nimport _ "{uploads}"\n\nfunc main() {{}}\n', encoding="utf-8",
    )
    seed_sums = sorted({
        line for path in (source / "go.sum", integration / "go.sum") if path.is_file()
        for line in path.read_text(encoding="utf-8").splitlines()
        if line and not line.startswith(flint)
    })
    (standalone / "go.sum").write_text("\n".join(seed_sums) + "\n", encoding="utf-8")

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
seed_sums = sorted({
    line for path in (source / "go.sum", integration / "go.sum") if path.is_file()
    for line in path.read_text(encoding="utf-8").splitlines()
    if line and not line.startswith(flint)
})
(app / "go.sum").write_text("\n".join(seed_sums) + "\n", encoding="utf-8")
shutil.copyfile(integration / "module_test.go", app / "uploads_test.go")
shutil.copytree(integration / "testdata", app / "testdata")
PY

cd "$app"
export GOWORK=off
export GOPROXY="file://$proxy,file://$shared_mod/cache/download,${GOPROXY:-https://proxy.golang.org}"
export GONOSUMDB="github.com/assurrussa/flint,github.com/assurrussa/gouploads"
export GONOPROXY=none
export GOMODCACHE="$temporary/mod"
export GOFLAGS="${GOFLAGS:-} -modcacherw -trimpath"
if [ -d "$temporary/gouploads" ]; then
    printf 'Building standalone gouploads consumer\n'
    go -C "$temporary/gouploads" build -buildvcs=false -mod=mod -o "$temporary/gouploads.bin" .
    if [ -f "$temporary/gouploads-core-version" ]; then
        selected="$(go -C "$temporary/gouploads" list -m -f '{{.Version}}{{if .Replace}} replaced{{end}}' github.com/assurrussa/flint)"
        test "$selected" = "$(cat "$temporary/gouploads-core-version")" || {
            printf 'Unexpected adapter core selection: %s\n' "$selected" >&2
            exit 1
        }
        "$temporary/gouploads.bin"
    fi
fi
go mod tidy
go test -buildvcs=false -count=1 -v .
