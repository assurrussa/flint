#!/bin/sh
set -eu

starter=$(pwd -P)
sandbox="$(mktemp -d "${TMPDIR:-/tmp}/flint-browser.XXXXXXXX")"
pid=
worker=
cleanup() {
    if [ -n "$worker" ]; then
        kill "$worker" 2>/dev/null || true
        wait "$worker" 2>/dev/null || true
    fi
    if [ -n "$pid" ]; then
        kill "$pid" 2>/dev/null || true
        wait "$pid" 2>/dev/null || true
    fi
    rm -rf "$sandbox"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

if [ -n "${FLINT_TEST_STARTER_BIN:-}" ]; then
    app="$FLINT_TEST_STARTER_BIN"
else
    app="$sandbox/starter"
    go build -o "$app" .
fi
# Do not load the developer's .env or write uploads into the local starter.
# Preserve paths supplied relative to the original starter working directory.
case "$app" in /*) ;; *) app="$starter/$app" ;; esac
case "${FLINT_CLIENT_DIR:-}" in ''|/*) ;; *) export FLINT_CLIENT_DIR="$starter/$FLINT_CLIENT_DIR" ;; esac
mkdir "$sandbox/web"
ln -s "$starter/web/dist" "$sandbox/web/dist"
cd "$sandbox"
export APP_BASE_PATH="$sandbox" DATABASE_URL="sqlite:$sandbox/starter.sqlite" DB_WRITE_URL= DB_READ_HOSTS= BCRYPT_ROUNDS="${BCRYPT_ROUNDS:-4}"
# Only the executable is reusable. Every call starts a new test process with
# the current server's environment, in the package directory as with go test.
fixture_process() (
    cd "$starter" || exit 1
    # Always check an external SQL database against the current package
    # before migration, even when a caller supplies a fixture executable.
    if [ "$1" != TestCheckBrowserDatabase ] && [ -n "${FLINT_TEST_FIXTURE_BIN:-}" ]; then
        "$FLINT_TEST_FIXTURE_BIN" -test.count=1 -test.timeout=10m -test.v -test.run="^$1\$"
    else
        go test -count=1 -v -run "^$1\$" .
    fi
)

# A missing or skipped fixture must fail even when the process exits zero.
run_browser_fixture() {
    if ! fixture_process "$1" >"$sandbox/fixture.log" 2>&1 ||
       ! grep -q "^--- PASS: $1 (" "$sandbox/fixture.log"; then
        cat "$sandbox/fixture.log" >&2
        echo "Browser fixture $1 did not pass" >&2
        exit 1
    fi
}
case "${FLINT_TEST_SQL_FIXTURE:-}" in
    '') ;;
    FLINT_TEST_SECTIONS_REACT_POSTGRES_URL|FLINT_TEST_SECTIONS_VUE_POSTGRES_URL|\
    FLINT_TEST_SECTIONS_REACT_MYSQL_URL|FLINT_TEST_SECTIONS_VUE_MYSQL_URL|\
    FLINT_TEST_ACTION_FORMS_REACT_POSTGRES_URL|FLINT_TEST_ACTION_FORMS_VUE_POSTGRES_URL|\
    FLINT_TEST_ACTION_FORMS_REACT_MYSQL_URL|FLINT_TEST_ACTION_FORMS_VUE_MYSQL_URL|\
    FLINT_TEST_BATCH_EDIT_REACT_POSTGRES_URL|FLINT_TEST_BATCH_EDIT_VUE_POSTGRES_URL|\
    FLINT_TEST_BATCH_EDIT_REACT_MYSQL_URL|FLINT_TEST_BATCH_EDIT_VUE_MYSQL_URL)
        DATABASE_URL="$(printenv "$FLINT_TEST_SQL_FIXTURE")"
        FLINT_TEST_CHECK_BROWSER_DB=1 run_browser_fixture TestCheckBrowserDatabase
        ;;
    *) echo 'Invalid SQL browser fixture' >&2; exit 1 ;;
esac
"$app" migrate --force
"$app" db:seed --force
if [ "${FLINT_MONITOR_DEMO:-false}" = true ]; then
    "$app" db:seed demo-monitoring --force
    FLINT_TEST_QUEUE_BROWSER_DIR="$sandbox" run_browser_fixture TestSeedQueueJobBrowserFixture
fi
if [ "${FLINT_TEST_ADMIN_DIRECTORY:-0}" = 1 ]; then
    FLINT_TEST_DIRECTORY_FIXTURE="$sandbox" run_browser_fixture TestSeedAdministratorDirectoryBrowserFixture
fi
if [ "${FLINT_MCP_PROPOSALS:-false}" = true ] || [ "${FLINT_MCP_REMOTE_PROPOSALS:-false}" = true ]; then
    FLINT_TEST_MCP_FIXTURE="$sandbox" FLINT_TEST_STARTER_BIN="$app" run_browser_fixture TestSeedMCPBrowserProposals
fi
"$app" serve --host=127.0.0.1 --port="$FLINT_TEST_PORT" &
pid=$!
if [ "${FLINT_TEST_OPERATIONS:-0}" = 1 ]; then
    # Replace the real worker after its first job. Subsequent requests must
    # recover state using the same SQLite database and private storage.
    if [ -z "${FLINT_TEST_TELEMETRY:-}" ]; then
        "$app" queue:work --sleep=1 --max-jobs=1 &
        worker=$!
        wait "$worker"
    fi
    "$app" queue:work --sleep=1 &
    worker=$!
fi
wait "$pid"
