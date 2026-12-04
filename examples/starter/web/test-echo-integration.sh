#!/bin/sh
set -eu

flint="$(CDPATH='' cd -- "$(dirname "$0")/../../.." && pwd)"
ws="$(CDPATH='' cd -- "${1:?Pass the gowebsocket checkout path}" && pwd)"
work="$(mktemp -d "${TMPDIR:-/tmp}/flint-echo.XXXXXXXX")"
trap 'rm -rf "$work"' EXIT
cp "$flint"/examples/starter/web/testdata/realtime/* "$work/"
cd "$work"
export GOWORK=off
go mod init example.test/echo-fixture
go mod edit -go=1.27.4 \
    -require=github.com/assurrussa/flint@v0.0.0 \
    -require=github.com/assurrussa/gowebsocket@v0.0.0 \
    -replace="github.com/assurrussa/flint=$flint" \
    -replace="github.com/assurrussa/gowebsocket=$ws"
go mod tidy
go build -o "$work/gowebsocket" github.com/assurrussa/gowebsocket/cmd/gowebsocket
npm ci --no-audit --no-fund
go test -race -v -count=1 -timeout=5m .
