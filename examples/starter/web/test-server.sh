#!/bin/sh
set -eu

sandbox="$(mktemp -d "${TMPDIR:-/tmp}/flint-browser.XXXXXXXX")"
pid=
cleanup() {
    if [ -n "$pid" ]; then
        kill "$pid" 2>/dev/null || true
        wait "$pid" 2>/dev/null || true
    fi
    rm -rf "$sandbox"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

export DATABASE_URL="sqlite:$sandbox/starter.sqlite"
if [ -n "${FLINT_TEST_STARTER_BIN:-}" ]; then
    app="$FLINT_TEST_STARTER_BIN"
else
    app="$sandbox/starter"
    go build -o "$app" .
fi
"$app" migrate --force
"$app" db:seed --force
"$app" serve --host=127.0.0.1 --port="$FLINT_TEST_PORT" &
pid=$!
wait "$pid"
