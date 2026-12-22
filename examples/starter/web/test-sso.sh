#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
# Isolate the TLS trust root in each test process and never load a developer's .env.
work="$(mktemp -d "${TMPDIR:-/tmp}/flint-sso.XXXXXXXX")"
trap 'rm -rf "$work"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
go test -c -o "$work/sso.test" .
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
