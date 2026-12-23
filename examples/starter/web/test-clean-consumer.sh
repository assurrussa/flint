#!/bin/sh
set -eu

# Install a release-shaped Flint module into an independent consumer. The
# fixture version and its cache are private to this run.
# Each invocation below selects its own suite. An inherited selector can
# otherwise run action forms on SQLite in a BatchEdit database cell.
unset FLINT_TEST_ACTION_FORMS FLINT_TEST_BATCH_EDIT FLINT_TEST_SECTIONS
clients="react vue"
matrix_suite="action-forms"
case "${1:-}" in
    '') engines=sqlite ;;
    extensions|catalog|ui-features) engines="" ;;
    action-forms) engines=sqlite ;;
    action-forms-sql) engines="postgres mysql" ;;
    batch-edit) engines=sqlite; matrix_suite="batch-edit" ;;
    action-forms-matrix|batch-edit-matrix)
        if [ "$1" = "batch-edit-matrix" ]; then matrix_suite="batch-edit"; fi
        engines="${FLINT_CONSUMER_ENGINES:-sqlite postgres mysql}"
        clients="${FLINT_CONSUMER_CLIENTS:-react vue}"
        for e in $engines; do
            case "$e" in sqlite|postgres|mysql) ;; *) echo "Unsupported engine: $e" >&2; exit 1 ;; esac
        done
        for c in $clients; do
            case "$c" in react|vue) ;; *) echo "Unsupported client: $c" >&2; exit 1 ;; esac
        done
        ;;
    *) echo "Unknown consumer suite: $1" >&2; exit 1 ;;
esac
workspace="$(CDPATH='' cd -- "$(dirname "$0")/../../.." && pwd)"
temporary="$(mktemp -d "${TMPDIR:-/tmp}/flint-consumer.XXXXXXXX")"
trap 'rm -rf "$temporary"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
export BCRYPT_ROUNDS="${BCRYPT_ROUNDS:-4}"
serial="${FLINT_TEST_SERIAL:-0}"
profile_prefix="${FLINT_CHECK_PROFILE:-consumer}"

# Keep Go itself outside the disposable module cache. Automatic toolchain
# downloads are read-only even when test dependencies use -modcacherw.
toolchain="$(go env GOROOT)"
export PATH="$toolchain/bin:$PATH"

module=github.com/assurrussa/flint
fixture=v0.0.0-flint.0
consumer="$temporary/consumer"
proxy="$temporary/proxy"
shared_mod="$(go env GOMODCACHE)"

# An upgrade starts with the actual host models, Go package, npm package and
# SDKs from a trusted local commit. Normal runs also work in a source archive.
catalog_source="$consumer"
if [ -n "${FLINT_TEST_CATALOG_UPGRADE_FROM:-}" ]; then
    case "${1:-}" in
        ''|extensions|catalog) ;;
        *) echo 'Select catalog or extensions to test a Catalog upgrade.' >&2; exit 1 ;;
    esac
    prior="$(git -C "$workspace" rev-parse --verify --end-of-options "$FLINT_TEST_CATALOG_UPGRADE_FROM^{commit}")"
    printf 'Upgrading the Catalog consumer from %s to working tree at %s\n' "$prior" "$(git -C "$workspace" rev-parse HEAD)"
    catalog_source="$temporary/prior"
    git -C "$workspace" archive --output="$temporary/prior.tar" "$prior" -- ui/scaffold \
        examples/starter/web/testdata/catalog examples/starter/web/testdata/catalog-hosts
    mkdir "$catalog_source"
    tar -C "$catalog_source" -xf "$temporary/prior.tar"
    if git -C "$workspace" cat-file -e "$prior:ui/sdk/flint-react.tgz" 2>/dev/null; then
        git -C "$workspace" archive --output="$temporary/prior-sdk.tar" "$prior" -- ui/sdk
        tar -C "$catalog_source" -xf "$temporary/prior-sdk.tar"
    elif [ "$(git -C "$workspace" rev-parse "$prior:ui")" = "$(git -C "$workspace" rev-parse HEAD:ui)" ] \
        && [ -z "$(git -C "$workspace" status --porcelain -- ui)" ] \
        && [ -f "$workspace/ui/sdk/flint-react.tgz" ]; then
        mkdir -p "$catalog_source/ui"
        cp -R "$workspace/ui/sdk" "$catalog_source/ui/sdk"
    else
        git -C "$workspace" archive --output="$temporary/prior-ui.tar" "$prior" -- ui LICENSE
        tar -C "$catalog_source" -xf "$temporary/prior-ui.tar"
        ln -s "$workspace/ui/node_modules" "$catalog_source/ui/node_modules"
        npm --prefix "$catalog_source/ui" run build
        npm --prefix "$catalog_source/ui" run pack-sdk
    fi
    catalog_source="$catalog_source/examples/starter"
fi

python3 - "$workspace" "$consumer" "$proxy" "$module" "$fixture" "${1:-}" "$catalog_source" "$temporary/flint-assets" <<'PY'
import json
import re
import shutil
import sys
import zipfile
from pathlib import Path

source, consumer, proxy = map(Path, sys.argv[1:4])
module, version, suite, catalog_source, assets_dir = sys.argv[4:9]
assets_dir = Path(assets_dir)
sys.path.insert(0, str(source / "scripts"))
from build_flint_assets import build_assets_module

versions = proxy / module / "@v"
versions.mkdir(parents=True)
(versions / (version + ".info")).write_text(
    json.dumps({"Version": version, "Time": "2026-12-03T00:00:00Z"}), encoding="utf-8"
)
shutil.copyfile(source / "go.mod", versions / (version + ".mod"))
# Pack only what the v1.0.0 Go module ships (never untracked ui/dist or ui/sdk).
release_directories = (
    "telemetry", "inspector", "workflows",
    "access", "adminauth", "appearance", "authmail", "cmd", "crud", "dashboard", "ext", "history", "inbox",
    "mcp", "monitor", "operations", "otp", "profile", "realtime", "resource", "sociallogin",
    "internal", "views", "ui/scaffold", "ui/src/native",
    "ai", "dashboard", "datagrid", "form", "tags",
)
with zipfile.ZipFile(versions / (version + ".zip"), "w", compression=zipfile.ZIP_DEFLATED) as archive:
    files = list(source.glob("*.go")) + [source / "go.mod", source / "go.sum"]
    for directory in release_directories:
        files.extend(path for path in (source / directory).rglob("*") if path.is_file())
    for path in files:
        archive.write(path, f"{module}@{version}/{path.relative_to(source).as_posix()}")

assets_module = "github.com/assurrussa/flint-assets"
build_assets_module(source / "ui" / "dist", assets_dir)
assets_ver = proxy / assets_module / "@v"
assets_ver.mkdir(parents=True)
(assets_ver / (version + ".info")).write_text(
    json.dumps({"Version": version, "Time": "2026-12-03T00:00:00Z"}), encoding="utf-8"
)
shutil.copyfile(assets_dir / "go.mod", assets_ver / (version + ".mod"))
with zipfile.ZipFile(assets_ver / (version + ".zip"), "w", compression=zipfile.ZIP_DEFLATED) as archive:
    for path in sorted(assets_dir.rglob("*")):
        if path.is_file():
            archive.write(path, f"{assets_module}@{version}/{path.relative_to(assets_dir).as_posix()}")

starter_integrations = ("authhub", "notifyhub", "oidc")
for name in starter_integrations:
    submod = f"{module}/integrations/{name}"
    subdir = source / "integrations" / name
    subver = proxy / submod / "@v"
    subver.mkdir(parents=True)
    raw_mod = (subdir / "go.mod").read_text(encoding="utf-8")
    clean_lines = [
        re.sub(rf"^(\s*(?:require\s+)?{re.escape(module)}\s+)\S+", rf"\g<1>{version}", line)
        for line in raw_mod.splitlines()
        if not line.strip().startswith("replace ")
    ]
    submod_bytes = ("\n".join(clean_lines) + "\n").encode("utf-8")
    (subver / (version + ".mod")).write_bytes(submod_bytes)
    (subver / (version + ".info")).write_text(
        json.dumps({"Version": version, "Time": "2026-12-03T00:00:00Z"}), encoding="utf-8"
    )
    with zipfile.ZipFile(subver / (version + ".zip"), "w", compression=zipfile.ZIP_DEFLATED) as archive:
        archive.writestr(f"{submod}@{version}/go.mod", submod_bytes)
        for path in sorted(subdir.rglob("*")):
            if path.is_file() and path.name != "go.mod":
                archive.write(path, f"{submod}@{version}/{path.relative_to(subdir).as_posix()}")

# The application compiles against the downloaded module. Only its own
# package imports change when it moves out of the Flint module.
example = source / "examples" / "starter"
shutil.copytree(
    example, consumer,
    ignore=shutil.ignore_patterns("node_modules", "dist", "flint-ui", "playwright-report", "test-results",
                                 "storage", ".env", "starter.sqlite*", "*_test.go"),
)
# Exercise the handoff without importing optional demo integrations. The fixture
# embeds the public module exactly as a host app would.
for path in consumer.glob("*.go"):
    path.unlink()
# This one test fixture owns both the empty-database check and staff setup.
shutil.copyfile(example / "administrator_directory_fixture_test.go", consumer / "administrator_directory_fixture_test.go")
(consumer / "main.go").write_text("""package main

import (
    "fmt"
    "os"
    "go.laravel.com/config"
    "github.com/assurrussa/flint/examples/starter/bootstrap"
)

func main() {
    env := config.ReadEnv(".")
    if env.Bool("FLINT_TEST_ACTION_DESKS", false) {
        if err := runActionForms(env); err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }
        return
    }
    if env.Bool("FLINT_TEST_BATCH_EDIT_APP", false) {
        if err := runBatchEdit(env); err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }
        return
    }
    if env.Bool("FLINT_TEST_STAFF_PROFILES_APP", false) {
        if err := runStaffProfilesDemo(env); err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }
        return
    }
    if env.Bool("FLINT_TEST_TREE_PICKER_APP", false) {
        if err := runTreePickerDemo(env); err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }
        return
    }
    if env.Bool("FLINT_TEST_GALLERY_APP", false) {
        if err := runGalleryDemo(env); err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }
        return
    }
    if env.Bool("FLINT_TEST_CUSTOM_PAGES", false) {
        if err := runCustomPages(env); err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }
        return
    }
    if env.Bool("FLINT_TEST_MODULE_COMPOSITION", false) {
        if err := runComposition(env); err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }
        return
    }
    os.Exit(bootstrap.Run(env))
}
""", encoding="utf-8")
original = f"{module}/examples/starter"
for path in consumer.rglob("*.go"):
    path.write_text(path.read_text(encoding="utf-8").replace(original, "example.test/flint-consumer"), encoding="utf-8")
# GoWebSocket belongs to the starter. Pin the same version in this host,
# including when the Flint root module has no dependency on it.
starter_mod = (example / "go.mod").read_text(encoding="utf-8").splitlines()
def starter_dependency(path):
    return next(line.strip() for line in starter_mod if line.strip().startswith(path + " "))

gateway = starter_dependency("github.com/assurrussa/gowebsocket")
compression = starter_dependency("github.com/klauspost/compress")
integration_reqs = "".join(f"\t{module}/integrations/{name} {version}\n" for name in starter_integrations)
(consumer / "go.mod").write_text(
    f"module example.test/flint-consumer\n\ngo 1.27.5\n\n"
    f"require (\n\t{module} {version}\n\t{assets_module} {version}\n{integration_reqs}\t{gateway}\n\t{compression}\n\tgithub.com/gorilla/websocket v1.5.3\n)\n",
    encoding="utf-8",
)
sums = set((source / "go.sum").read_text().splitlines())
sums.update((example / "go.sum").read_text().splitlines())
(consumer / "go.sum").write_text("\n".join(sorted(sums)) + "\n", encoding="utf-8")

# Resolve the same versioned Go package in both hosts. Neither host has
# a replace directive or a copy of the package in its source tree.
if suite in ("", "extensions", "catalog"):
    catalog = "example.test/flint-catalog"
    release = proxy / catalog / "@v"
    release.mkdir(parents=True)
    mod = f"module {catalog}\n\ngo 1.27.5\n\nrequire {module} {version}\n"
    (release / "v1.0.0.mod").write_text(mod)
    (release / "v1.0.0.info").write_text(json.dumps({"Version": "v1.0.0", "Time": "2026-12-03T00:00:00Z"}))
    (release / "list").write_text("v1.0.0\n")
    fixtures = Path(catalog_source) / "web/testdata"
    with zipfile.ZipFile(release / "v1.0.0.zip", "w") as archive:
        archive.writestr(f"{catalog}@v1.0.0/go.mod", mod)
        for file in (fixtures / "catalog").glob("*.go"):
            archive.write(file, f"{catalog}@v1.0.0/{file.name}")
    shutil.copytree(fixtures / "catalog-hosts", consumer / "catalog-hosts")
    with (consumer / "go.mod").open("a") as hostmod:
        hostmod.write(f"\nrequire {catalog} v1.0.0\n")
PY

cd "$consumer"
cp "$workspace"/examples/starter/web/testdata/consumer/*.go .
cp -R "$workspace/examples/starter/web/testdata/consumer/extensions" .
cat > flint_contract.go <<'GO'
package main

import (
	"context"
	"io/fs"

	"example.test/flint-consumer/bootstrap"
	"github.com/assurrussa/flint"
	flintreact "github.com/assurrussa/flint-assets/react"
	flintvue "github.com/assurrussa/flint-assets/vue"
	"github.com/assurrussa/flint/authmail"
	"github.com/assurrussa/flint/otp"
	"github.com/assurrussa/flint/workflows/admininvite"
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/web"
)

func consumerClientFS(client flint.Client) fs.FS {
	if client == flint.Vue {
		return flintvue.FS()
	}
	return flintreact.FS()
}

func init() {
	bootstrap.DefaultClientFS = consumerClientFS
}

// The confirmation API and its mail adapter are available to a consumer.
var _ otp.Outbox = (*authmail.OTPOutbox)(nil)
var _ laravel.Package = (*admininvite.Package)(nil)

// Compile the public extension contract from outside the Flint module.
func extension(resolve func(*web.Request) (flint.Principal, bool, error)) *flint.Panel {
	return flint.New(flint.Config{
		ClientFS:         consumerClientFS(flint.React),
		ResolvePrincipal: resolve,
		Authorize: func(ctx context.Context, _ flint.Principal) error {
			if _, ok := flint.PrincipalFrom(ctx); !ok {
				return auth.ErrUnauthenticated
			}
			return nil
		},
	}, flint.Module{
		ID: "consumer.extension",
		Routes: []flint.Route{{Method: "GET", Path: "/external", Handler: func(*web.Request) *web.Response {
			return web.JSON(map[string]bool{"enabled": true})
		}}},
		Share: func(_ *web.Request, state *flint.PanelState) error {
			var navigation []flint.NavigationItem = state.Navigation
			state.Props["externalNavigation"] = navigation
			return nil
		},
	})
}
GO
export GOWORK=off
export GOPROXY="file://$proxy,file://$shared_mod/cache/download,${GOPROXY:-https://proxy.golang.org}"
export GONOSUMDB="$module,github.com/assurrussa/flint-assets,example.test/flint-catalog"
export GONOPROXY=none
export GOMODCACHE="$temporary/mod"
export GOFLAGS="${GOFLAGS:-} -modcacherw -trimpath"
go mod tidy
# Save the test executable built from this installed consumer. Never seed
# its databases with a fixture compiled against the checkout's module.
export FLINT_TEST_FIXTURE_BIN="$temporary/consumer.test"
# Reuse the checkout's Playwright/Vite web/node_modules (contains zero Flint packages)
# to avoid unpacking 200MB of Playwright binaries on every consumer run.
prepare_web_runner() {
    if [ -d "$workspace/examples/starter/web/node_modules" ]; then
        ln -s "$workspace/examples/starter/web/node_modules" "$consumer/web/node_modules"
    else
        npm --prefix web ci --no-audit --no-fund --prefer-offline
    fi
    npm --prefix web run build
}
# The consumer is generated from a released module, not a VCS checkout.
# Do not stamp a parent checkout or any inherited Git metadata.
if [ "$serial" = 1 ]; then
    if [ "${1:-}" = ui-features ]; then
        go test -buildvcs=false -c -o "$FLINT_TEST_FIXTURE_BIN" .
    else
        go test -buildvcs=false -count=1 -o "$FLINT_TEST_FIXTURE_BIN" -run '^TestConsumer' .
    fi
    go build -buildvcs=false -o "$temporary/starter" .
    if [ -d catalog-hosts ]; then
        for host in shop warehouse; do
            go build -buildvcs=false -o "$temporary/$host" "./catalog-hosts/$host"
        done
        (cd "$catalog_source/web/testdata/catalog/ui" && npm pack --ignore-scripts --silent --pack-destination "$temporary")
        (cd web/testdata/catalog-hints && npm pack --ignore-scripts --silent --pack-destination "$temporary")
    fi
    prepare_web_runner
else
    prepare_web_runner >"$temporary/web-build.log" 2>&1 &
    pid_web=$!
    if [ "${1:-}" = ui-features ]; then
        go test -buildvcs=false -c -o "$FLINT_TEST_FIXTURE_BIN" . >"$temporary/go-fixture.log" 2>&1 &
    else
        go test -buildvcs=false -count=1 -o "$FLINT_TEST_FIXTURE_BIN" -run '^TestConsumer' . >"$temporary/go-fixture.log" 2>&1 &
    fi
    pid_fixture=$!
    go build -buildvcs=false -o "$temporary/starter" . >"$temporary/go-starter.log" 2>&1 &
    pid_starter=$!
    pid_shop=""
    pid_warehouse=""
    pid_pack1=""
    pid_pack2=""
    if [ -d catalog-hosts ]; then
        go build -buildvcs=false -o "$temporary/shop" "./catalog-hosts/shop" >"$temporary/go-shop.log" 2>&1 &
        pid_shop=$!
        go build -buildvcs=false -o "$temporary/warehouse" "./catalog-hosts/warehouse" >"$temporary/go-warehouse.log" 2>&1 &
        pid_warehouse=$!
        (cd "$catalog_source/web/testdata/catalog/ui" && npm pack --ignore-scripts --silent --pack-destination "$temporary") >"$temporary/pack-catalog.log" 2>&1 &
        pid_pack1=$!
        (cd web/testdata/catalog-hints && npm pack --ignore-scripts --silent --pack-destination "$temporary") >"$temporary/pack-hints.log" 2>&1 &
        pid_pack2=$!
    fi
    build_rc=0
    for item in "go-fixture:$pid_fixture" "go-starter:$pid_starter" "go-shop:$pid_shop" "go-warehouse:$pid_warehouse" "pack-catalog:$pid_pack1" "pack-hints:$pid_pack2" "web-build:$pid_web"; do
        name="${item%%:*}"
        pid="${item#*:}"
        if [ -z "$pid" ]; then continue; fi
        if ! wait "$pid"; then build_rc=1; fi
        cat "$temporary/$name.log"
    done
    if [ "$build_rc" != 0 ]; then exit 1; fi
fi
if [ -z "${1:-}" ]; then
    echo 'Browser profile composition'
    FLINT_CHECK_PROFILE="${profile_prefix}_composition" \
    FLINT_TEST_MODULE_COMPOSITION=1 FLINT_TEST_STARTER_BIN="$temporary/starter" \
        npm --prefix web run test:browser -- --grep 'external module composition'
fi

# Pre-allocate disjoint loopback ports per client so concurrent Playwright runs never collide.
python3 - "$temporary" $clients <<'PY'
import socket
import sys
from pathlib import Path

temp = Path(sys.argv[1])
clients = sys.argv[2:]
sockets = []
ports = []
try:
    for _ in range(len(clients) * 24):
        s = socket.socket()
        s.bind(("127.0.0.1", 0))
        sockets.append(s)
        ports.append(s.getsockname()[1])
finally:
    for s in sockets:
        s.close()
for idx, client in enumerate(clients):
    chunk = ports[idx * 24 : (idx + 1) * 24]
    (temp / f"ports-{client}.txt").write_text("\n".join(map(str, chunk[:16])) + "\n", encoding="utf-8")
    (temp / f"ports-catalog-{client}.txt").write_text("\n".join(map(str, chunk[16:])) + "\n", encoding="utf-8")
PY

alloc_port() {
    port_file="${PORT_FILE:-$temporary/ports-$client.txt}"
    port="$(head -n 1 "$port_file")"
    tail -n +2 "$port_file" >"$port_file.tmp" && mv "$port_file.tmp" "$port_file"
    printf '%s' "$port"
}

mkdir -p flint-ui catalog-client/flint-ui

prepare_extensions() {
    cp "web/custom/DescriptionField.$extension" "web/custom/Sidebar.$extension" "web/custom/AppearanceSetting.$extension" "web/custom/GuestLayout.$extension" "web/custom/CategoryDetail.$extension" "$output/"
    cp "web/testdata/consumer/TrainingPlanner.$extension" "web/testdata/consumer/ConsumerBanner.$extension" "web/testdata/consumer/ConsumerWidget.$extension" web/testdata/consumer/instructors.ts "$output/"
    mkdir -p "$output/training"
    cp "web/testdata/consumer/SessionTitle.$extension" "web/testdata/consumer/TrainingDesk.$extension" \
        web/testdata/consumer/trainingSchedule.ts "$output/training/"
    cat >"$output/vite.config.ts" <<VITE
import { defineConfig } from 'vite'
import { flintBuild } from '@assurrussa/flint-$client/build'

export default defineConfig(() => flintBuild('$client', {
  gallery: true,
  pagesDir: './training',
  pages: { 'Training/Planner': './TrainingPlanner.$extension' },
  fields: { 'demo.description': './DescriptionField.$extension' },
  slots: {
    'starter.sidebar': './Sidebar.$extension',
    'flint.settings.appearance': './AppearanceSetting.$extension',
    'flint.guest.layout': './GuestLayout.$extension',
    'flint.resource.categories.detail': './CategoryDetail.$extension',
    'consumer.dash.before': './ConsumerBanner.$extension',
    'consumer.review.before': './ConsumerBanner.$extension',
    'consumer.review.actions': './ConsumerBanner.$extension',
    'consumer.review.detail': './ConsumerBanner.$extension',
    'consumer.review.aside': './ConsumerBanner.$extension',
    'consumer.widget': './ConsumerWidget.$extension',
  },
}))
VITE
}

test_extensions() {
    p_ext="${1:-$(alloc_port)}"
    FLINT_CUSTOM_VUE_PORT="$p_ext" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_extensions" \
    FLINT_TEST_MODULE_COMPOSITION=1 FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
        FLINT_TEST_STARTER_BIN="$temporary/starter" npm --prefix web run test:browser -- --grep 'external module composition' --project="custom-$client"
}

check_catalog_config() {
    cmp "$output/vite.config.ts" "$temporary/catalog-vite-$client.ts"
    cmp "$output/tsconfig.json" "$temporary/catalog-tsconfig-$client.json"
    if [ -n "${FLINT_TEST_CATALOG_UPGRADE_FROM:-}" ]; then
        printf 'Host compiler cache\n' | cmp - "$output/host.tsbuildinfo"
    fi
    for file in "$output"/.flint-typecheck-* "$output"/*.tsbuildinfo; do
        if [ -e "$file" ] && [ "$file" != "$output/host.tsbuildinfo" ]; then
            echo "Typecheck left a temporary file: $file" >&2
            exit 1
        fi
    done
}

build_catalog_client() {
    diff -r "$catalog_source/web/testdata/catalog/ui" "$output/node_modules/@example/flint-catalog"
    npm --prefix "$output" run typecheck:extensions
    check_catalog_config
    npm --prefix "$output" run build
}

test_catalog_editor() {
    node --input-type=module - "$output" <<'JS'
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
const manifest = JSON.parse(readFileSync(process.argv[2] + '/dist/flint-manifest.json'));
assert.deepEqual(manifest.extensions, ['catalog']);
assert.equal(manifest.owners.fields['catalog.code'], 'catalog');
assert.ok(!manifest.pages.includes('Catalog/Guide'));
JS
    p_ed="$(alloc_port)"
    FLINT_CUSTOM_VUE_PORT="$p_ed" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_catalog_editor" \
    FLINT_TEST_CATALOG_HINTS=false FLINT_TEST_CATALOG_HOST=shop FLINT_TEST_CUSTOM_CLIENT="$client" \
        FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" FLINT_TEST_STARTER_BIN="$temporary/shop" \
        npm --prefix web run test:browser -- tests/catalog-package.spec.js --project="custom-$client" --grep 'without hints'
}

# Both apps consume the same installed bundle, including its lazy Catalog/Desk page.
# The separate client directory keeps its custom configuration out of other suites.
test_catalog() (
    PORT_FILE="$temporary/ports-catalog-$client.txt"
    output="catalog-client/flint-ui/$client"
    if [ -n "${FLINT_TEST_CATALOG_UPGRADE_FROM:-}" ]; then
        cp -R "$temporary/prior/ui/scaffold/$client" "$output"
        cp "$temporary/prior/ui/sdk/flint-$client.tgz" "$output/flint-sdk.tgz"
        if [ ! -f "$output/package-lock.json" ]; then
            node --input-type=module - "$output/package.json" "$workspace/ui/package.json" "@assurrussa/flint-$client" <<'JS'
import { readFileSync, writeFileSync } from 'node:fs';
const [file, uiFile, pkgName] = process.argv.slice(2);
const pkg = JSON.parse(readFileSync(file, 'utf8'));
const uiPkg = JSON.parse(readFileSync(uiFile, 'utf8'));
const exact = { ...uiPkg.dependencies, ...uiPkg.devDependencies };
for (const section of ['dependencies', 'devDependencies']) {
  if (!pkg[section]) continue;
  for (const dep of Object.keys(pkg[section])) {
    if (exact[dep]) pkg[section][dep] = exact[dep];
  }
}
pkg.dependencies = { ...pkg.dependencies, [pkgName]: 'file:flint-sdk.tgz' };
writeFileSync(file, JSON.stringify(pkg, null, 2) + '\n');
JS
            npm --prefix "$output" install --package-lock-only --ignore-scripts --no-audit --no-fund --prefer-offline
        fi
        python3 -B "$workspace/scripts/upgrade_client.py" "$output" "$temporary/prior" "Catalog install"
        npm --prefix "$output" install --ignore-scripts --no-audit --no-fund --prefer-offline \
            "$temporary/example-flint-catalog-1.0.0.tgz"
    else
        if [ ! -d "catalog-client/flint-ui/$client" ]; then
            cp -R "flint-ui/$client" "$output"
        fi
        npm --prefix "$output" install --ignore-scripts --no-audit --no-fund --prefer-offline \
            "$temporary/example-flint-catalog-1.0.0.tgz" "$temporary/example-flint-catalog-hints-1.0.0.tgz"
    fi
    # Keep the host's Vite rules separate from its list of installed extensions.
    cat > "$output/vite.config.ts" <<VITE
import { defineConfig } from 'vite'
import { flintBuild } from '@assurrussa/flint-$client/build'
import { options } from './catalog'

export default defineConfig(async () => ({
  ...await flintBuild('$client', options),
  resolve: { alias: { '@host': decodeURIComponent(new URL('./host.ts', import.meta.url).pathname) } },
}))
VITE
    cat > "$output/catalog.ts" <<VITE
import type { FlintBuildOptions } from '@assurrussa/flint-$client/build'
import { catalog } from '@example/flint-catalog/$client'

export const options = { extensions: [catalog] } satisfies FlintBuildOptions
VITE
    cp "$output/vite.config.ts" "$temporary/catalog-vite-$client.ts"
    if [ ! -f "$output/tsconfig.json" ]; then
        # Releases before the typecheck script shipped without tsconfig.json.
        cp "flint-ui/$client/tsconfig.json" "$output/"
    fi
    if [ -n "${FLINT_TEST_CATALOG_UPGRADE_FROM:-}" ]; then
        # Exercise the alias through TypeScript, the actual build and the browser.
        node --input-type=module - "$output/tsconfig.json" <<'JS'
import { readFileSync, writeFileSync } from 'node:fs';
const file = process.argv[2];
const config = JSON.parse(readFileSync(file));
config.compilerOptions.paths = { '@host': ['./host.ts'] };
// A host may skip types during transpilation. The dedicated check must still run.
config.compilerOptions.noCheck = true;
config.compilerOptions.incremental = true;
config.compilerOptions.tsBuildInfoFile = './host.tsbuildinfo';
config.exclude = ['node_modules', 'ignored.ts'];
writeFileSync(file, JSON.stringify(config, null, 2) + '\n');
JS
        printf 'Host compiler cache\n' > "$output/host.tsbuildinfo"
        printf "export const catalogHost = 'existing'\n" > "$output/host.ts"
        printf "const ignored: string = 123\n" > "$output/ignored.ts"
        cat >> "$output/app.ts" <<'TS'

import { catalogHost } from '@host'
document.documentElement.dataset.catalogHost = catalogHost
TS
    fi
    cp "$output/tsconfig.json" "$temporary/catalog-tsconfig-$client.json"
    if [ -n "${FLINT_TEST_CATALOG_UPGRADE_FROM:-}" ]; then
        npm --prefix "$output" run build
        before="$temporary/before-$client"
        mkdir "$before"
        host_files='app.ts catalog.ts host.ts vite.config.ts tsconfig.json package.json package-lock.json'
        for file in $host_files; do
            cp "$output/$file" "$before/$file"
        done
        same_sdk=false
        if cmp -s "$output/flint-sdk.tgz" "flint-ui/$client/flint-sdk.tgz"; then
            same_sdk=true
            cp -R "$output/dist" "$before/dist"
        else
            # Do not allow a stale chunk to satisfy a changed SDK build.
            mv "$output/dist" "$before/dist"
        fi
        (cd catalog-client && FLINT_CLIENT="$client" "$temporary/starter" flint:prepare-ui)
        for file in $host_files; do
            cmp "$output/$file" "$before/$file"
        done
        # cmd/flint-ui must also preserve application-owned files without starting the host.
        (cd catalog-client && go run github.com/assurrussa/flint/cmd/flint-ui -client "$client")
        for file in $host_files; do
            cmp "$output/$file" "$before/$file"
        done
        cp "flint-ui/$client/flint-sdk.tgz" "$output/flint-sdk.tgz"
        cmp "$output/flint-sdk.tgz" "flint-ui/$client/flint-sdk.tgz"
        if [ "$same_sdk" = true ]; then
            python3 -B "$workspace/scripts/upgrade_client.py" "$output" "$workspace" "Catalog upgrade"
            diff -r "$before/dist" "$output/dist"
            printf 'Catalog %s: testing retained SDK, lockfile and dist\n' "$client"
        else
            printf 'Catalog %s: refreshing changed SDK\n' "$client"
            # Existing applications explicitly adopt the typecheck script and
            # any new development dependencies. prepare-ui never edits their JSON.
            node --input-type=module - "$output" "flint-ui/$client" <<'JS'
import { readFileSync, writeFileSync } from 'node:fs';
const [output, scaffold] = process.argv.slice(2);
const pkg = JSON.parse(readFileSync(output + '/package.json'));
const fresh = JSON.parse(readFileSync(scaffold + '/package.json'));
pkg.scripts.typecheck ??= fresh.scripts.typecheck;
pkg.scripts['typecheck:extensions'] = fresh.scripts['typecheck:extensions'];
pkg.devDependencies = { ...fresh.devDependencies, ...pkg.devDependencies };
pkg.devDependencies.vite = fresh.devDependencies.vite;
writeFileSync(output + '/package.json', JSON.stringify(pkg, null, 2) + '\n');
JS
            (cd "$output" && npm install --package-lock-only --no-audit --no-fund --prefer-offline ./flint-sdk.tgz)
            python3 -B "$workspace/scripts/upgrade_client.py" "$output" "$workspace" "Catalog upgrade"
            npm --prefix "$output" ci --no-audit --no-fund --prefer-offline
            build_catalog_client
        fi
        # Check the original registration before the local field override takes over.
        test_catalog_editor
        npm --prefix "$output" install --package-lock-only --ignore-scripts --no-audit --no-fund --prefer-offline \
            "$temporary/example-flint-catalog-hints-1.0.0.tgz"
        npm --prefix "$output" ci --no-audit --no-fund --prefer-offline
    fi
    cp "$output/catalog.ts" "$temporary/catalog-only-$client.ts"
    cp "web/testdata/catalog-local/LocalCode.$extension" "$output/"
    cat > "$output/catalog.ts" <<VITE
import type { FlintBuildOptions } from '@assurrussa/flint-$client/build'
import { catalog } from '@example/flint-catalog/$client'
import { hints } from '@example/flint-catalog-hints'

export const options = {
  extensions: [catalog, hints('$client')],
  overrides: {
    fields: { 'catalog.code': './LocalCode.$extension' },
    messages: { en: { 'catalog.codeHint': 'Enter a code in uppercase.' } },
  },
} satisfies FlintBuildOptions
VITE
    # Verify the installed declarations in strict consumer code. The negative
    # assertions would become unused if an entry point silently degraded to any.
    cat > "$output/contracts.ts" <<TS
import type { FlintExtension } from '@assurrussa/flint-$client/build'
import type { GridColumn } from '@assurrussa/flint-$client/datagrid'
import { catalog } from '@example/flint-catalog/$client'
import { hints } from '@example/flint-catalog-hints'

const guide = hints('$client')
const installed: FlintExtension[] = [catalog, guide]
const column: GridColumn = { key: catalog.id, label: guide.id }
// @ts-expect-error Catalog declares a string ID.
const invalidID: number = catalog.id
// @ts-expect-error Hints declares string slot paths.
const invalidSlot: number = guide.slots['catalog.hint']
// @ts-expect-error The SDK requires an extension ID.
installed.push({})
// @ts-expect-error Column keys are strings.
column.key = 123
TS
    python3 -B "$workspace/scripts/upgrade_client.py" "$output" "$workspace" "Catalog extensions" \
        "@example/flint-catalog=$temporary/example-flint-catalog-1.0.0.tgz" \
        "@example/flint-catalog-hints=$temporary/example-flint-catalog-hints-1.0.0.tgz"
    node web/testdata/catalog-local/check-types.mjs "$output" "$client"
    check_catalog_config
    diff -r web/testdata/catalog-hints "$output/node_modules/@example/flint-catalog-hints"
    build_catalog_client
    cp "$workspace/ui/tools/bundleSizes.mjs" "$output/"
    (cd "$output" && node bundleSizes.mjs)
    node --input-type=module - "$output" <<'JS'
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
const manifest = JSON.parse(readFileSync(process.argv[2] + '/dist/flint-manifest.json'));
assert.deepEqual(manifest.extensions, ['catalog', 'catalog-hints']);
assert.equal(manifest.owners.fields['catalog.code'], 'application');
assert.equal(manifest.owners.fields['catalog.tags'], 'catalog');
assert.equal(manifest.owners.pages['Catalog/Guide'], 'catalog-hints');
assert.equal(manifest.owners.slots['catalog.hint'], 'catalog-hints');
assert.equal(manifest.owners.messages['en:catalog.codeHint'], 'application');
assert.equal(manifest.owners.messages['ru:catalog.codeHint'], 'catalog-hints');
JS
    if [ "$serial" = 1 ]; then
        for host in shop warehouse; do
            p_host="$(alloc_port)"
            FLINT_CUSTOM_VUE_PORT="$p_host" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_catalog_${host}" \
            FLINT_TEST_CATALOG_HINTS=true FLINT_TEST_CATALOG_HOST="$host" FLINT_TEST_CUSTOM_CLIENT="$client" \
                FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" FLINT_TEST_STARTER_BIN="$temporary/$host" \
                npm --prefix web run test:browser -- tests/catalog-package.spec.js --project="custom-$client"
        done
    else
        p_shop="$(alloc_port)"
        p_wh="$(alloc_port)"
        FLINT_CUSTOM_VUE_PORT="$p_shop" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_catalog_shop" \
        FLINT_TEST_CATALOG_HINTS=true FLINT_TEST_CATALOG_HOST=shop FLINT_TEST_CUSTOM_CLIENT="$client" \
            FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" FLINT_TEST_STARTER_BIN="$temporary/shop" \
            npm --prefix web run test:browser -- tests/catalog-package.spec.js --project="custom-$client" \
            >"$temporary/catalog-$client-shop.log" 2>&1 &
        pid_c_shop=$!
        FLINT_CUSTOM_VUE_PORT="$p_wh" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_catalog_warehouse" \
        FLINT_TEST_CATALOG_HINTS=true FLINT_TEST_CATALOG_HOST=warehouse FLINT_TEST_CUSTOM_CLIENT="$client" \
            FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" FLINT_TEST_STARTER_BIN="$temporary/warehouse" \
            npm --prefix web run test:browser -- tests/catalog-package.spec.js --project="custom-$client" \
            >"$temporary/catalog-$client-warehouse.log" 2>&1 &
        pid_c_wh=$!
        c_rc=0
        wait "$pid_c_shop" || c_rc=1
        wait "$pid_c_wh" || c_rc=1
        cat "$temporary/catalog-$client-shop.log"
        cat "$temporary/catalog-$client-warehouse.log"
        if [ "$c_rc" != 0 ]; then exit 1; fi
    fi
    if [ -z "${FLINT_TEST_CATALOG_UPGRADE_FROM:-}" ]; then
        # Restart a host without the package route, translations or local
        # replacement. The original Catalog editor must remain operational.
        cp "$temporary/catalog-only-$client.ts" "$output/catalog.ts"
        npm --prefix "$output" run build
        test_catalog_editor
    fi
)

run_engine_cell() {
    engine="$1"
    p_eng="$2"
    suite_env="FLINT_TEST_ACTION_FORMS"
    if [ "$matrix_suite" = "batch-edit" ]; then suite_env="FLINT_TEST_BATCH_EDIT"; fi
    printf 'Testing packaged %s %s on %s\n' "$client" "$matrix_suite" "$engine"
    if [ -n "${FLINT_MATRIX_RESULTS_FILE:-}" ]; then
        report="$temporary/$matrix_suite-$client-$engine.json"
        row_file="$temporary/matrix-row-$matrix_suite-$client-$engine.tsv"
        rm -f "$report" "$row_file"
        rc=0
        env "$suite_env=$engine" FLINT_TEST_CLIENTS="$client" \
            FLINT_CUSTOM_VUE_PORT="$p_eng" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_${matrix_suite}_${engine}" \
            FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
            FLINT_TEST_STARTER_BIN="$temporary/starter" PLAYWRIGHT_JSON_OUTPUT_NAME="$report" \
            npm --prefix web run test:browser -- --project="custom-$client" --reporter=list,json || rc=$?
        if ! python3 - "$report" "$engine" "$client" "$rc" "$row_file" "$matrix_suite" <<'PY'
import json
import sys
from pathlib import Path

report_path, engine, client, rc_raw, results_path, expected_suite = sys.argv[1:7]
rc = int(rc_raw)
passed = failed = skipped = 0
parsed = False

def walk(suite):
    global passed, failed, skipped
    for spec in suite.get("specs", []):
        for test in spec.get("tests", []):
            if Path(spec.get("file", "")).name != f"{expected_suite}.spec.js" or test.get("projectName") != f"custom-{client}":
                failed += 1
                continue
            status = test.get("status", "")
            if status in ("expected", "flaky"):
                passed += 1
            elif status == "skipped":
                skipped += 1
            else:
                failed += 1
    for child in suite.get("suites", []):
        walk(child)

p = Path(report_path)
if p.is_file() and p.stat().st_size > 0:
    try:
        for root_suite in json.loads(p.read_text(encoding="utf-8")).get("suites", []):
            walk(root_suite)
        parsed = True
    except Exception:
        parsed = False

ok = parsed and rc == 0 and failed == 0 and passed > 0 and skipped == 0
status = "PASS" if ok else "FAIL"
with Path(results_path).open("a", encoding="utf-8") as out:
    out.write(f"{engine}\t{client}\t{status}\t{passed}\t{failed}\t{skipped}\n")
sys.exit(0 if ok else 1)
PY
        then
            : >"$temporary/matrix-failed"
            if [ "${FLINT_MATRIX_KEEP_GOING:-0}" != 1 ]; then
                return 1
            fi
        fi
    else
        env "$suite_env=$engine" FLINT_CUSTOM_VUE_PORT="$p_eng" \
            FLINT_CHECK_PROFILE="${profile_prefix}_${client}_${matrix_suite}_${engine}" \
            FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
            FLINT_TEST_STARTER_BIN="$temporary/starter" npm --prefix web run test:browser -- --project="custom-$client"
    fi
}

run_client() {
    client="$1"
    suite_arg="$2"
    go run github.com/assurrussa/flint/cmd/flint-ui -client "$client"
    output="flint-ui/$client"
    # Reference the candidate npm SDK tarball directly and pin peer ranges to the
    # workspace's exact cached versions so offline consumer builds stay deterministic.
    sdk_ref="file:$workspace/ui/sdk/flint-$client.tgz"
    if [ -n "${FLINT_TEST_CATALOG_UPGRADE_FROM:-}" ]; then
        cp "$workspace/ui/sdk/flint-$client.tgz" "$output/flint-sdk.tgz"
        sdk_ref="file:flint-sdk.tgz"
    fi
    node --input-type=module - "$output/package.json" "$workspace/ui/package.json" "@assurrussa/flint-$client" "$sdk_ref" <<'JS'
import { readFileSync, writeFileSync } from 'node:fs';
const [file, uiFile, pkgName, sdkRef] = process.argv.slice(2);
const pkg = JSON.parse(readFileSync(file, 'utf8'));
const uiPkg = JSON.parse(readFileSync(uiFile, 'utf8'));
const exact = { ...uiPkg.dependencies, ...uiPkg.devDependencies };
for (const section of ['dependencies', 'devDependencies']) {
  if (!pkg[section]) continue;
  for (const dep of Object.keys(pkg[section])) {
    if (exact[dep]) pkg[section][dep] = exact[dep];
  }
}
pkg.dependencies = { ...pkg.dependencies, [pkgName]: sdkRef };
writeFileSync(file, JSON.stringify(pkg, null, 2) + '\n');
JS
    if [ ! -f "$output/package-lock.json" ]; then
        npm --prefix "$output" install --package-lock-only --ignore-scripts --no-audit --no-fund --prefer-offline
    fi
    case "$client" in
        react) extension=tsx ;;
        vue) extension=vue ;;
    esac
    pid_catalog=""
    if [ -d catalog-hosts ]; then
        if [ "$serial" = 1 ] || [ "$suite_arg" = catalog ] || [ -n "${FLINT_TEST_CATALOG_UPGRADE_FROM:-}" ]; then
            test_catalog
            if [ "$suite_arg" = catalog ]; then return 0; fi
        else
            cp -R "flint-ui/$client" "catalog-client/flint-ui/$client"
            ( test_catalog ) >"$temporary/catalog-$client-all.log" 2>&1 &
            pid_catalog=$!
        fi
    fi
    wait_catalog() {
        if [ -z "$pid_catalog" ]; then return 0; fi
        cat_rc=0
        wait "$pid_catalog" || cat_rc=1
        cat "$temporary/catalog-$client-all.log"
        pid_catalog=""
        return "$cat_rc"
    }
    if [ "$suite_arg" = extensions ]; then
        prepare_extensions
        npm --prefix "$output" ci --no-audit --no-fund --prefer-offline
        npm --prefix "$output" run build
        ext_only_rc=0
        test_extensions || ext_only_rc=1
        wait_catalog || ext_only_rc=1
        return "$ext_only_rc"
    fi
    # Use the generated client exactly as shipped. These pages need neither a
    # Vite registration per page nor any DataGrid import in the application.
    mkdir -p "$output/pages/Reviews"
    cp "web/testdata/consumer/ActionDesk.$extension" "$output/"
    cp web/testdata/consumer/pages/*."$extension" web/testdata/consumer/pages/*.css web/testdata/consumer/pages/*.ts "$output/pages/"
    cp web/testdata/consumer/pages/Reviews/*."$extension" "$output/pages/Reviews/"
    npm --prefix "$output" ci --no-audit --no-fund --prefer-offline
    npm --prefix "$output" run build
    if [ "$serial" = 1 ] || [ "${FLINT_TEST_ACTION_SCREENSHOTS:-0}" = 1 ]; then
        for engine in $engines; do
            p_eng="$(alloc_port)"
            run_engine_cell "$engine" "$p_eng"
        done
    else
        # Overlap sqlite with the first external SQL engine, then run remaining
        # external SQL engines sequentially per client so TestCheckBrowserDatabase
        # never triggers four simultaneous Go test links across react+vue.
        eng_rc=0
        set -- $engines
        if [ "$#" -ge 2 ] && [ "$1" = sqlite ]; then
            e1="$1"; e2="$2"; shift 2
            p1="$(alloc_port)"; p2="$(alloc_port)"
            ( run_engine_cell "$e1" "$p1" ) >"$temporary/eng-$client-$e1.log" 2>&1 &
            pid1=$!
            ( run_engine_cell "$e2" "$p2" ) >"$temporary/eng-$client-$e2.log" 2>&1 &
            pid2=$!
            wait "$pid1" || eng_rc=1
            wait "$pid2" || eng_rc=1
            cat "$temporary/eng-$client-$e1.log"
            cat "$temporary/eng-$client-$e2.log"
            if [ "$eng_rc" != 0 ] && [ "${FLINT_MATRIX_KEEP_GOING:-0}" != 1 ]; then
                return 1
            fi
        fi
        for engine in "$@"; do
            p_eng="$(alloc_port)"
            run_engine_cell "$engine" "$p_eng" || eng_rc=1
            if [ "$eng_rc" != 0 ] && [ "${FLINT_MATRIX_KEEP_GOING:-0}" != 1 ]; then
                return 1
            fi
        done
    fi
    if [ "${FLINT_TEST_ACTION_SCREENSHOTS:-0}" = 1 ]; then
        cp "docs/starter-actions-$client.png" "$workspace/docs/"
    fi
    if [ "$suite_arg" = ui-features ] || [ "${FLINT_CONSUMER_INCLUDE_UI_FEATURES:-0}" = 1 ]; then
        if [ "$serial" = 1 ]; then
            FLINT_CUSTOM_VUE_PORT="$(alloc_port)" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_batch" \
            FLINT_TEST_BATCH_EDIT=sqlite FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
                FLINT_TEST_STARTER_BIN="$temporary/starter" npm --prefix web run test:browser -- --project="custom-$client"
            FLINT_CUSTOM_VUE_PORT="$(alloc_port)" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_staff" \
            FLINT_TEST_STAFF_PROFILES=1 FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
                FLINT_TEST_STARTER_BIN="$temporary/starter" npm --prefix web run test:browser -- --project="custom-$client"
            FLINT_CUSTOM_VUE_PORT="$(alloc_port)" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_tree" \
            FLINT_TEST_TREE_PICKER=1 FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
                FLINT_TEST_STARTER_BIN="$temporary/starter" npm --prefix web run test:browser -- --project="custom-$client"
            FLINT_CUSTOM_VUE_PORT="$(alloc_port)" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_gallery" \
            FLINT_TEST_GALLERY=1 FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
                FLINT_TEST_STARTER_BIN="$temporary/starter" npm --prefix web run test:browser -- --project="custom-$client"
            FLINT_CUSTOM_VUE_PORT="$(alloc_port)" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_custom_pages" \
            FLINT_TEST_CUSTOM_PAGES=1 FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
                FLINT_TEST_STARTER_BIN="$temporary/starter" npm --prefix web run test:browser -- tests/custom-pages.spec.js --project="custom-$client"
        else
            # Run read-only consumer suites in waves of 2 per client (at most 4 browsers across react+vue).
            p1="$(alloc_port)"; p2="$(alloc_port)"; p3="$(alloc_port)"; p4="$(alloc_port)"; p5="$(alloc_port)"
            wave1_rc=0
            FLINT_CUSTOM_VUE_PORT="$p1" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_batch" \
            FLINT_TEST_BATCH_EDIT=sqlite FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
                FLINT_TEST_STARTER_BIN="$temporary/starter" npm --prefix web run test:browser -- --project="custom-$client" \
                >"$temporary/suite-$client-batch.log" 2>&1 &
            pid1=$!
            FLINT_CUSTOM_VUE_PORT="$p2" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_staff" \
            FLINT_TEST_STAFF_PROFILES=1 FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
                FLINT_TEST_STARTER_BIN="$temporary/starter" npm --prefix web run test:browser -- --project="custom-$client" \
                >"$temporary/suite-$client-staff.log" 2>&1 &
            pid2=$!
            wait "$pid1" || wave1_rc=1
            wait "$pid2" || wave1_rc=1
            cat "$temporary/suite-$client-batch.log"
            cat "$temporary/suite-$client-staff.log"
            if [ "$wave1_rc" != 0 ]; then return 1; fi

            wave2_rc=0
            FLINT_CUSTOM_VUE_PORT="$p3" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_tree" \
            FLINT_TEST_TREE_PICKER=1 FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
                FLINT_TEST_STARTER_BIN="$temporary/starter" npm --prefix web run test:browser -- --project="custom-$client" \
                >"$temporary/suite-$client-tree.log" 2>&1 &
            pid3=$!
            FLINT_CUSTOM_VUE_PORT="$p4" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_gallery" \
            FLINT_TEST_GALLERY=1 FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
                FLINT_TEST_STARTER_BIN="$temporary/starter" npm --prefix web run test:browser -- --project="custom-$client" \
                >"$temporary/suite-$client-gallery.log" 2>&1 &
            pid4=$!
            wait "$pid3" || wave2_rc=1
            wait "$pid4" || wave2_rc=1
            cat "$temporary/suite-$client-tree.log"
            cat "$temporary/suite-$client-gallery.log"
            if [ "$wave2_rc" != 0 ]; then return 1; fi

            FLINT_CUSTOM_VUE_PORT="$p5" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_custom_pages" \
            FLINT_TEST_CUSTOM_PAGES=1 FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
                FLINT_TEST_STARTER_BIN="$temporary/starter" npm --prefix web run test:browser -- tests/custom-pages.spec.js --project="custom-$client"
        fi
    fi
    if [ -n "$suite_arg" ]; then return 0; fi

    prepare_extensions
    cp "$output/vite.config.ts" "$temporary/expected-vite-$client.config.ts"
    cp "$output/package.json" "$temporary/expected-pkg-$client.json"
    FLINT_CLIENT="$client" "$temporary/starter" flint:prepare-ui
    cmp "$temporary/expected-pkg-$client.json" "$output/package.json"
    cmp "$temporary/expected-vite-$client.config.ts" "$output/vite.config.ts"
    cmp "web/custom/DescriptionField.$extension" "$output/DescriptionField.$extension"
    cmp "web/custom/GuestLayout.$extension" "$output/GuestLayout.$extension"
    cmp "web/custom/CategoryDetail.$extension" "$output/CategoryDetail.$extension"
    cat >>"$output/app.ts" <<GRID
import { DataGrid } from '@assurrussa/flint-$client/datagrid'
if (!DataGrid) throw new Error('Grid SDK subpath failed to load')
GRID
    npm --prefix "$output" run build

    cp -R "$output/dist" "$temporary/v8-$client"
    python3 - "$temporary/v8-$client/flint-manifest.json" <<'PYTHON'
import json
import sys
from pathlib import Path

path = Path(sys.argv[1])
manifest = json.loads(path.read_text())
manifest["contract"] = 8
path.write_text(json.dumps(manifest))
PYTHON
    if FLINT_CLIENT="$client" FLINT_CLIENT_DIR="$temporary/v8-$client" "$temporary/starter" route:list >"$temporary/v8-$client.log" 2>&1; then
        printf '%s\n' 'Flint accepted an incompatible v8 bundle.' >&2
        return 1
    fi
    grep -F "expected $client client contract 9, got \"$client\" contract 8" "$temporary/v8-$client.log"

    if [ "$serial" = 1 ]; then
        echo 'Browser profile sdk'
        FLINT_CUSTOM_VUE_PORT="$(alloc_port)" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_sdk" \
        FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
            FLINT_TEST_STARTER_BIN="$temporary/starter" npm --prefix web run test:browser -- --grep 'external SDK' --project="custom-$client"

        test_extensions

        # Independent authentication needs the guest page in the actual consumer bundle.
        # The custom wrapper must render the stock guest forms, including MFA.
        FLINT_CUSTOM_VUE_PORT="$(alloc_port)" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_guest" \
        FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
            FLINT_TEST_STARTER_BIN="$temporary/starter" FLINT_TEST_INDEPENDENT_AUTH=1 FLINT_TEST_CUSTOM_GUEST_LAYOUT=1 \
            npm --prefix web run test:browser -- --grep 'guest Inertia shell' --project="custom-$client"

        echo 'Browser profile guest-mfa'
        FLINT_CUSTOM_VUE_PORT="$(alloc_port)" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_guest_mfa" \
        FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
            FLINT_TEST_STARTER_BIN="$temporary/starter" FLINT_TEST_INDEPENDENT_AUTH=1 FLINT_TEST_CUSTOM_GUEST_LAYOUT=1 \
            FLINT_TEST_GUEST_MFA=1 FLINT_MFA_MODE=required npm --prefix web run test:browser -- --grep 'guest MFA' --project="custom-$client"
    else
        pe1="$(alloc_port)"; pe2="$(alloc_port)"; pe3="$(alloc_port)"; pe4="$(alloc_port)"
        ext_rc1=0
        FLINT_CUSTOM_VUE_PORT="$pe1" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_sdk" \
        FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
            FLINT_TEST_STARTER_BIN="$temporary/starter" npm --prefix web run test:browser -- --grep 'external SDK' --project="custom-$client" \
            >"$temporary/suite-$client-sdk.log" 2>&1 &
        pide1=$!
        ( test_extensions "$pe2" ) >"$temporary/suite-$client-ext.log" 2>&1 &
        pide2=$!
        wait "$pide1" || ext_rc1=1
        wait "$pide2" || ext_rc1=1
        echo 'Browser profile sdk'
        cat "$temporary/suite-$client-sdk.log"
        cat "$temporary/suite-$client-ext.log"
        if [ "$ext_rc1" != 0 ]; then return 1; fi

        ext_rc2=0
        FLINT_CUSTOM_VUE_PORT="$pe3" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_guest" \
        FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
            FLINT_TEST_STARTER_BIN="$temporary/starter" FLINT_TEST_INDEPENDENT_AUTH=1 FLINT_TEST_CUSTOM_GUEST_LAYOUT=1 \
            npm --prefix web run test:browser -- --grep 'guest Inertia shell' --project="custom-$client" \
            >"$temporary/suite-$client-guest.log" 2>&1 &
        pide3=$!
        FLINT_CUSTOM_VUE_PORT="$pe4" FLINT_CHECK_PROFILE="${profile_prefix}_${client}_guest_mfa" \
        FLINT_TEST_CUSTOM_CLIENT="$client" FLINT_TEST_CUSTOM_FIELDDIR="$PWD/$output/dist" \
            FLINT_TEST_STARTER_BIN="$temporary/starter" FLINT_TEST_INDEPENDENT_AUTH=1 FLINT_TEST_CUSTOM_GUEST_LAYOUT=1 \
            FLINT_TEST_GUEST_MFA=1 FLINT_MFA_MODE=required npm --prefix web run test:browser -- --grep 'guest MFA' --project="custom-$client" \
            >"$temporary/suite-$client-guest-mfa.log" 2>&1 &
        pide4=$!
        wait "$pide3" || ext_rc2=1
        wait "$pide4" || ext_rc2=1
        cat "$temporary/suite-$client-guest.log"
        echo 'Browser profile guest-mfa'
        cat "$temporary/suite-$client-guest-mfa.log"
        if [ "$ext_rc2" != 0 ]; then return 1; fi
    fi

    cp -R "$output/dist" "$temporary/no-guest-$client"
    python3 - "$temporary/no-guest-$client/flint-manifest.json" <<'PYTHON'
import json
import sys
from pathlib import Path

path = Path(sys.argv[1])
manifest = json.loads(path.read_text())
manifest["pages"].remove("Flint/Guest")
path.write_text(json.dumps(manifest))
PYTHON
    if FLINT_INDEPENDENT_AUTH=true FLINT_CLIENT="$client" FLINT_CLIENT_DIR="$temporary/no-guest-$client" \
        "$temporary/starter" route:list >"$temporary/no-guest-$client.log" 2>&1; then
        printf '%s\n' 'An independently authenticated panel accepted a bundle missing Flint/Guest.' >&2
        return 1
    fi
    if ! grep -F 'independent authentication requires page "Flint/Guest"' "$temporary/no-guest-$client.log"; then
        cat "$temporary/no-guest-$client.log" >&2
        return 1
    fi
    FLINT_INDEPENDENT_AUTH=false FLINT_CLIENT="$client" FLINT_CLIENT_DIR="$temporary/no-guest-$client" \
        "$temporary/starter" route:list >"$temporary/host-no-guest-$client.log" 2>&1 || {
        cat "$temporary/host-no-guest-$client.log" >&2
        wait_catalog || true
        return 1
    }
    wait_catalog
}

client_rc=0
if [ "$serial" = 1 ] || [ "$clients" = "react" ] || [ "$clients" = "vue" ]; then
    for client in $clients; do
        run_client "$client" "${1:-}" || client_rc=1
    done
else
    client_pids=""
    for client in $clients; do
        ( run_client "$client" "${1:-}" ) >"$temporary/client-$client.log" 2>&1 &
        client_pids="$client_pids $client:$!"
    done
    for item in $client_pids; do
        pid="${item#*:}"
        wait "$pid" || client_rc=1
    done
    for client in $clients; do
        cat "$temporary/client-$client.log"
    done
fi

if [ -n "${FLINT_MATRIX_RESULTS_FILE:-}" ]; then
    for client in $clients; do
        for engine in $engines; do
            row_file="$temporary/matrix-row-$matrix_suite-$client-$engine.tsv"
            if [ -f "$row_file" ]; then
                cat "$row_file" >>"$FLINT_MATRIX_RESULTS_FILE"
            fi
        done
    done
fi

if [ "$client_rc" != 0 ] || [ -f "$temporary/matrix-failed" ]; then exit 1; fi
if [ -n "${1:-}" ]; then exit 0; fi

# Category CRUD and its custom description field are registered in host-login mode.
if FLINT_INDEPENDENT_AUTH=false FLINT_CLIENT=react FLINT_CUSTOM_FIELD=true \
    "$temporary/starter" route:list >"$temporary/mismatch.log" 2>&1; then
    printf '%s\n' 'The embedded React bundle accepted an unregistered field.' >&2
    exit 1
fi
for expected in categories description demo.description; do
    if ! grep -F "$expected" "$temporary/mismatch.log" >/dev/null; then
        cat "$temporary/mismatch.log" >&2
        exit 1
    fi
done
