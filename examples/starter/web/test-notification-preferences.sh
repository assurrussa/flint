#!/bin/sh
# Run from examples/starter. No external providers, accounts or credentials.
set -eu
sandbox=$(mktemp -d "${TMPDIR:-/tmp}/flint-prefs-browser.XXXXXXXX")
trap 'rm -rf "$sandbox"' EXIT
export FLINT_TEST_STARTER_BIN="$sandbox/server" FLINT_TEST_PREFERENCES=1 BCRYPT_ROUNDS=4
go build -o "$FLINT_TEST_STARTER_BIN" ./web/testdata/notificationprefs
cd web
if [ "${FLINT_TEST_BROWSER_ASSETS_READY:-0}" != 1 ]; then
  npm run build
fi
if [ "${FLINT_TEST_SERIAL:-0}" = 1 ]; then
  echo 'Browser profile host'
  FLINT_TEST_INDEPENDENT_AUTH=0 ./node_modules/.bin/playwright test tests/notification-preferences.spec.js "$@"
  echo 'Browser profile independent'
  FLINT_TEST_INDEPENDENT_AUTH=1 ./node_modules/.bin/playwright test tests/notification-preferences.spec.js "$@"
else
  ports="$(python3 -c 'import socket
s=[socket.socket() for _ in range(4)]
[x.bind(("127.0.0.1",0)) for x in s]
print(" ".join(str(x.getsockname()[1]) for x in s))
[x.close() for x in s]')"
  set -- $ports "$@"
  p1="$1"; p2="$2"; p3="$3"; p4="$4"; shift 4
  base_prof="${FLINT_CHECK_PROFILE:-prefs_$$}"
  FLINT_TEST_INDEPENDENT_AUTH=0 FLINT_REACT_PORT="$p1" FLINT_VUE_PORT="$p2" FLINT_CHECK_PROFILE="${base_prof}_host" \
    ./node_modules/.bin/playwright test tests/notification-preferences.spec.js "$@" >"$sandbox/host.log" 2>&1 &
  pid1=$!
  FLINT_REACT_PORT="$p3" FLINT_VUE_PORT="$p4" FLINT_CHECK_PROFILE="${base_prof}_ind" FLINT_TEST_INDEPENDENT_AUTH=1 \
    ./node_modules/.bin/playwright test tests/notification-preferences.spec.js "$@" >"$sandbox/ind.log" 2>&1 &
  pid2=$!
  rc=0
  wait "$pid1" || rc=1
  wait "$pid2" || rc=1
  echo 'Browser profile host'
  cat "$sandbox/host.log"
  echo 'Browser profile independent'
  cat "$sandbox/ind.log"
  exit "$rc"
fi
