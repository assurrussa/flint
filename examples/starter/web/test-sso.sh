#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
# Isolate the TLS trust root in each test process and never load a developer's .env.
work="$(mktemp -d "${TMPDIR:-/tmp}/flint-sso.XXXXXXXX")"
trap 'rm -rf "$work"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
if [ -n "${FLINT_TEST_FIXTURE_BIN:-}" ]; then
    cp "$FLINT_TEST_FIXTURE_BIN" "$work/sso.test"
else
    go test -c -o "$work/sso.test" .
fi
if [ "${FLINT_TEST_SERIAL:-0}" = 1 ]; then
    for client in react vue; do
        for scenario in TestAuthHubBrowser TestSSOProvidersBrowser TestSSOAvailabilityBrowser; do
            log="$work/$client-$scenario.log"
            if ! FLINT_TEST_SSO_BROWSER="$client" GODEBUG=x509usefallbackroots=1 \
                "$work/sso.test" -test.v -test.count=1 -test.timeout=10m -test.run="^$scenario\$" >"$log" 2>&1 ||
               ! grep -q "^--- PASS: $scenario (" "$log"; then
                cat "$log" >&2
                echo "$scenario did not pass for $client" >&2
                exit 1
            fi
            cat "$log"
        done
    done
else
    pids=""
    for client in react vue; do
        for scenario in TestAuthHubBrowser TestSSOProvidersBrowser TestSSOAvailabilityBrowser; do
            log="$work/$client-$scenario.log"
            FLINT_TEST_SSO_BROWSER="$client" GODEBUG=x509usefallbackroots=1 \
                "$work/sso.test" -test.v -test.count=1 -test.timeout=10m -test.run="^$scenario\$" >"$log" 2>&1 &
            pids="$pids $client:$scenario:$!"
        done
    done
    failed=0
    for item in $pids; do
        client="${item%%:*}"
        rest="${item#*:}"
        scenario="${rest%%:*}"
        pid="${rest#*:}"
        log="$work/$client-$scenario.log"
        if ! wait "$pid" || ! grep -q "^--- PASS: $scenario (" "$log"; then
            cat "$log" >&2
            echo "$scenario did not pass for $client" >&2
            failed=1
        else
            cat "$log"
        fi
    done
    if [ "$failed" != 0 ]; then exit 1; fi
fi
