#!/bin/sh
set -eu

# Both host modules resolve the same two panel releases, with no workspace,
# checkout replacements or stale copies of the local test artifacts.
root="$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)"
fixtures="$root/testdata/backoffice"
work="$(mktemp -d "${TMPDIR:-/tmp}/flint-backoffice.XXXXXXXX")"
trap 'rm -rf "$work"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

export GOWORK=off
toolchain="$(go env GOROOT)"
shared="$(go env GOMODCACHE)"
export PATH="$toolchain/bin:$PATH"
export GOPROXY="file://$work/proxy,file://$shared/cache/download,${GOPROXY:-https://proxy.golang.org}"
export GONOPROXY=none
export GONOSUMDB="github.com/assurrussa/flint,github.com/assurrussa/flint-assets,example.test/backoffice"
export GOMODCACHE="$work/mod"
export GOFLAGS="${GOFLAGS:-} -modcacherw -trimpath"

python3 - "$root" "$work/proxy" "$work/flint-assets" <<'PY'
import json
import sys
import zipfile
from pathlib import Path

root, proxy, assets_dir = map(Path, sys.argv[1:4])
sys.path.insert(0, str(root / "scripts"))
from build_flint_assets import build_assets_module

fixtures = root / "testdata/backoffice"


def publish(module, version, manifest, source, files):
    release = proxy / module / "@v"
    release.mkdir(parents=True, exist_ok=True)
    (release / (version + ".mod")).write_bytes(manifest)
    info = {"Version": version, "Time": "2026-12-17T00:00:00Z"}
    (release / (version + ".info")).write_text(json.dumps(info))
    with (release / "list").open("a") as versions:
        print(version, file=versions)
    with zipfile.ZipFile(release / (version + ".zip"), "w", zipfile.ZIP_DEFLATED) as archive:
        prefix = f"{module}@{version}/"
        archive.writestr(prefix + "go.mod", manifest)
        for path in sorted(files):
            if path.is_file() and not path.name.endswith("_test.go"):
                archive.write(path, prefix + path.relative_to(source).as_posix())


# Ship the library and its embedded templates/scaffolds (never prebuilt ui/dist or ui/sdk).
files = list(root.glob("*.go")) + [root / "go.sum"]
for name in (
    "access", "adminauth", "ai", "appearance", "authmail", "cmd", "crud", "dashboard", "datagrid", "ext", "form",
    "history", "inbox", "inspector", "internal", "locks", "mcp", "monitor", "notifyhub", "operations", "otp",
    "profile", "realtime", "resource", "sociallogin", "tags", "telemetry", "workflows",
    "views", "ui/scaffold", "ui/src/native",
):
    files.extend((root / name).rglob("*"))
publish("github.com/assurrussa/flint", "v0.0.0-flint.0", (root / "go.mod").read_bytes(), root, files)
build_assets_module(root / "ui" / "dist", assets_dir)
publish("github.com/assurrussa/flint-assets", "v0.0.0-flint.0", (assets_dir / "go.mod").read_bytes(),
        assets_dir, (p for p in assets_dir.rglob("*") if p.name != "go.mod"))
for version, directory in (("v1.0.0", "previous"), ("v1.1.0", "panel")):
    source = fixtures / directory
    publish("example.test/backoffice", version, (source / "go.mod").read_bytes(), source, source.glob("*.go"))
PY

pids=""
for host in shop warehouse; do
    mkdir "$work/$host"
    cp "$root/go.sum" "$fixtures/$host/"*.go "$fixtures/contract_test.go" "$work/$host"
    (
        cd "$work/$host"
        go mod init "example.test/$host"
        go mod edit -require=github.com/assurrussa/flint-assets@v0.0.0-flint.0
        for stage in install upgrade; do
            version=v1.0.0
            if [ "$stage" = upgrade ]; then version=v1.1.0; fi
            printf '%s: %s backoffice %s (React and Vue)\n' "$host" "$stage" "$version"
            go mod edit "-require=example.test/backoffice@$version"
            BACKOFFICE_STAGE="$stage" go test -buildvcs=false -trimpath -mod=mod -count=1 .
            test "$(go list -m example.test/backoffice)" = "example.test/backoffice $version"
            test "$(go list -m github.com/assurrussa/flint)" = "github.com/assurrussa/flint v0.0.0-flint.0"
            test "$(go list -m github.com/assurrussa/flint-assets)" = "github.com/assurrussa/flint-assets v0.0.0-flint.0"
        done
    ) >"$work/$host.log" 2>&1 &
    pids="$pids $!:$host"
done
rc=0
for entry in $pids; do
    pid="${entry%%:*}"
    host="${entry#*:}"
    if ! wait "$pid"; then
        rc=1
    fi
    cat "$work/$host.log"
done
exit "$rc"
