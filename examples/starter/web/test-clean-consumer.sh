#!/bin/sh
set -eu

# Install a release-shaped Flint module into an independent consumer. The
# fixture version and its cache are private to this run.
workspace="$(CDPATH='' cd -- "$(dirname "$0")/../../.." && pwd)"
temporary="$(mktemp -d "${TMPDIR:-/tmp}/flint-consumer.XXXXXXXX")"
trap 'rm -rf "$temporary"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

module=github.com/assurrussa/flint
fixture=v0.0.0-flint.0
consumer="$temporary/consumer"
proxy="$temporary/proxy"
shared_mod="$(go env GOMODCACHE)"

python3 - "$workspace" "$consumer" "$proxy" "$module" "$fixture" <<'PY'
import json
import shutil
import sys
import zipfile
from pathlib import Path

source, consumer, proxy = map(Path, sys.argv[1:4])
module, version = sys.argv[4:]
versions = proxy / module / "@v"
versions.mkdir(parents=True)
(versions / (version + ".info")).write_text(
    json.dumps({"Version": version, "Time": "2026-12-03T00:00:00Z"}), encoding="utf-8"
)
shutil.copyfile(source / "go.mod", versions / (version + ".mod"))
release_directories = ("cmd", "resource", "internal", "views", "ui/dist", "ui/scaffold", "ui/sdk")
with zipfile.ZipFile(versions / (version + ".zip"), "w", compression=zipfile.ZIP_DEFLATED) as archive:
    files = list(source.glob("*.go")) + [source / "go.mod", source / "go.sum"]
    for directory in release_directories:
        files.extend(path for path in (source / directory).rglob("*") if path.is_file())
    for path in files:
        archive.write(path, f"{module}@{version}/{path.relative_to(source).as_posix()}")

# The application compiles against the downloaded module. Only its own
# package imports change when it moves out of the Flint module.
example = source / "examples" / "starter"
shutil.copytree(
    example, consumer,
    ignore=shutil.ignore_patterns("node_modules", "dist", "flint-ui", "playwright-report", "test-results",
                                 "storage", ".env", "starter.sqlite*", "*_test.go"),
)
original = f"{module}/examples/starter"
for path in consumer.rglob("*.go"):
    path.write_text(path.read_text(encoding="utf-8").replace(original, "example.test/flint-consumer"), encoding="utf-8")
(consumer / "go.mod").write_text(
    f"module example.test/flint-consumer\n\ngo 1.27.4\n\nrequire {module} {version}\n",
    encoding="utf-8",
)
shutil.copyfile(source / "go.sum", consumer / "go.sum")
PY

cd "$consumer"
export GOWORK=off
export GOPROXY="file://$proxy,file://$shared_mod/cache/download,${GOPROXY:-https://proxy.golang.org}"
export GONOSUMDB="$module"
export GONOPROXY=none
export GOMODCACHE="$temporary/mod"
export GOFLAGS="${GOFLAGS:-} -modcacherw"
go mod tidy
go build -o "$temporary/starter" .
go run github.com/assurrussa/flint/cmd/flint-ui -client vue

cd flint-ui/vue
cp ../../web/custom/DescriptionField.vue .
cat > vite.config.ts <<'VITE'
import { defineConfig } from 'vite'
import { flintBuild } from '@assurrussa/flint-vue/build'

export default defineConfig(() => flintBuild('vue', { fields: { 'demo.description': './DescriptionField.vue' } }))
VITE
cp vite.config.ts "$temporary/expected-vite.config.ts"
cp flint-sdk.tgz "$temporary/expected-sdk.tgz"
printf "%s\n" "previous SDK" >flint-sdk.tgz
cd ../..
FLINT_CLIENT=vue "$temporary/starter" flint:prepare-ui
cmp "$temporary/expected-sdk.tgz" flint-ui/vue/flint-sdk.tgz
cmp "$temporary/expected-vite.config.ts" flint-ui/vue/vite.config.ts
cmp web/custom/DescriptionField.vue flint-ui/vue/DescriptionField.vue
npm --prefix flint-ui/vue ci --no-audit --no-fund
npm --prefix flint-ui/vue run build

if FLINT_CLIENT=react FLINT_CUSTOM_FIELD=true "$temporary/starter" route:list >"$temporary/mismatch.log" 2>&1; then
    printf '%s\n' 'The React panel accepted a Vue-only component.' >&2
    exit 1
fi
for expected in categories description demo.description; do
    if ! grep -F "$expected" "$temporary/mismatch.log" >/dev/null; then
        cat "$temporary/mismatch.log" >&2
        exit 1
    fi
done

npm --prefix web ci --no-audit --no-fund
FLINT_TEST_CUSTOM_FIELDDIR="$PWD/flint-ui/vue/dist" FLINT_TEST_STARTER_BIN="$temporary/starter" \
    npm --prefix web test -- --project=custom-vue
