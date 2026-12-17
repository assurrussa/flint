#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
# Isolate the TLS trust root in each test process and never load a developer's .env.
work="$(mktemp -d "${TMPDIR:-/tmp}/flint-sso.XXXXXXXX")"
trap 'rm -rf "$work"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
for client in react vue; do
    log="$work/$client.log"
    if ! FLINT_TEST_SSO_BROWSER="$client" GODEBUG=x509usefallbackroots=1 \
        go test -v -count=1 -run '^TestAuthHubBrowser$' . >"$log" 2>&1 ||
       ! grep -q '^--- PASS: TestAuthHubBrowser (' "$log"; then
        cat "$log" >&2
        echo "SSO browser test did not pass for $client" >&2
        exit 1
    fi
    cat "$log"
done
