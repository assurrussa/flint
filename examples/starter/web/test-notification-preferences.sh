#!/bin/sh
# Run from examples/starter. No external providers, accounts or credentials.
set -eu
sandbox=$(mktemp -d "${TMPDIR:-/tmp}/flint-prefs-browser.XXXXXXXX")
trap 'rm -rf "$sandbox"' EXIT
export FLINT_TEST_STARTER_BIN="$sandbox/server" FLINT_TEST_PREFERENCES=1
go build -o "$FLINT_TEST_STARTER_BIN" ./web/testdata/notificationprefs
cd web
if [ "${FLINT_TEST_BROWSER_ASSETS_READY:-0}" != 1 ]; then
  npm run build
fi
./node_modules/.bin/playwright test tests/notification-preferences.spec.js "$@"
FLINT_TEST_INDEPENDENT_AUTH=1 ./node_modules/.bin/playwright test tests/notification-preferences.spec.js "$@"
