#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
# Isolate the TLS trust root in each test process and never load a developer's .env.
for client in react vue; do
    FLINT_TEST_SSO_BROWSER="$client" GODEBUG=x509usefallbackroots=1 \
        go test -v -count=1 -run '^TestAuthHubBrowser$' .
done
