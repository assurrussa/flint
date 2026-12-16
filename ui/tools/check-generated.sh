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

# Vite removes type imports. Check the consumer against the actual package
# declarations as well, so a missing public type cannot pass the browser build.
consumer="$ui/../examples/starter/web/testdata/consumer"
mkdir -p "$stage/consumer/pages"
cp "$consumer"/ActionDesk.* "$consumer"/SessionTitle.* "$stage/consumer/"
cp "$consumer"/TrainingDesk.* "$consumer"/trainingSchedule.ts "$stage/consumer/"
cp "$consumer"/pages/*Desk.* "$stage/consumer/pages/"
for client in react vue; do
  package="$stage/consumer/node_modules/@assurrussa/flint-$client"
  mkdir -p "$package"
  tar -xzf "$stage/sdk/flint-$client.tgz" -C "$package" --strip-components=1
done
cp "$ui/tsconfig.json" "$stage/tsconfig.json"
cat > "$stage/consumer/tsconfig.json" <<'JSON'
{
  "extends": "../tsconfig.json",
  "include": ["*.tsx", "*.vue", "pages", "../src/shared/virtual.d.ts"]
}
JSON
"$ui/node_modules/.bin/vue-tsc" --project "$stage/consumer" --noEmit
