#!/bin/sh
set -eu

ui="$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)"
npm_command="${1:-npm}"
stage=$(mktemp -d "${TMPDIR:-/tmp}/flint-generated.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

cp -R "$ui/src" "$ui/tools" "$ui/scaffold" "$stage/"
cp "$ui/package.json" "$ui/package-lock.json" "$ui/vite.config.ts" "$stage/"
ln -s "$ui/node_modules" "$stage/node_modules"
"$npm_command" --prefix "$stage" run build
"$npm_command" --prefix "$stage" run pack-sdk

stale=0
diff -qr "$ui/dist" "$stage/dist" || stale=1
diff -qr "$ui/sdk" "$stage/sdk" || stale=1
for client in react vue; do
  diff -q "$ui/scaffold/$client/package-lock.json" "$stage/scaffold/$client/package-lock.json" || stale=1
done
if [ "$stale" = 1 ]; then
  printf '%s\n' 'Generated Flint assets differ. Run make ui-build.' >&2
  exit 1
fi
