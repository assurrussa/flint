#!/bin/sh
set -eu

flint="$(CDPATH='' cd -- "$(dirname "$0")/../../.." && pwd)"
gateway="${1:?Pass a gowebsocket checkout path or published version}"
shift
gateway_module=github.com/assurrussa/gowebsocket
ws=
if [ -d "$gateway" ]; then
    ws="$(CDPATH='' cd -- "$gateway" && pwd)"
fi
work="$(mktemp -d "${TMPDIR:-/tmp}/flint-echo.XXXXXXXX")"
trap 'rm -rf "$work"' EXIT
cp "$flint"/examples/starter/web/testdata/realtime/* "$work/"
cd "$work"
export GOWORK=off
go mod init example.test/echo-fixture
go mod edit -go=1.27.4
if [ -n "$ws" ]; then
    go mod edit \
        -require=github.com/assurrussa/flint@v0.0.0 \
        -require="$gateway_module@v0.0.0" \
        -replace="github.com/assurrussa/flint=$flint" \
        -replace="$gateway_module=$ws"
    go mod tidy
else
    export GOWORK="$work/go.work"
    export GOPRIVATE= GONOPROXY= GONOSUMDB= GOPROXY=https://proxy.golang.org GOSUMDB=sum.golang.org
    go work init . "$flint"
    go mod edit -require="$gateway_module@$gateway"
    resolved="$(go list -m -f '{{.Version}}{{if .Replace}} (replaced){{end}}' "$gateway_module")"
    if [ "$resolved" != "$gateway" ]; then
        printf 'Expected published gateway %s, resolved %s\n' "$gateway" "$resolved" >&2
        exit 1
    fi
fi
go build -o "$work/gowebsocket" github.com/assurrussa/gowebsocket/cmd/gowebsocket
npm ci --no-audit --no-fund
go test -race -v -count=1 -timeout=5m "$@" .
