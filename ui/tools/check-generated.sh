#!/bin/sh
set -eu

ui="$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)"
npm_command="${1:-npm}"
work=$(mktemp -d "${TMPDIR:-/tmp}/flint-generated.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

stage="$work/ui"
mkdir "$stage"
cp "$ui/../LICENSE" "$work/"
cp -R "$ui/src" "$ui/tools" "$ui/scaffold" "$stage/"
cp "$ui/package.json" "$ui/package-lock.json" "$ui/vite.config.ts" "$ui/tsconfig.json" "$stage/"
ln -s "$ui/node_modules" "$stage/node_modules"
"$npm_command" --prefix "$stage" run build
"$npm_command" --prefix "$stage" run pack-sdk

# When local ui/dist exists, confirm it matches a clean rebuild.
if [ -d "$ui/dist" ]; then
  if ! diff -qr "$ui/dist" "$stage/dist"; then
    printf '%s\n' 'Local ui/dist differs from sources. Run make ui-build.' >&2
    exit 1
  fi
fi

# Verify consumers typecheck cleanly against the compiled npm SDK packages
# WITHOUT allowImportingTsExtensions or local source path aliases.
consumer="$ui/../examples/starter/web/testdata/consumer"
mkdir -p "$stage/consumer/pages"
cp "$consumer"/ActionDesk.* "$consumer"/SessionTitle.* "$consumer"/ConsumerBanner.* "$stage/consumer/"
cp "$consumer"/TrainingDesk.* "$consumer"/trainingSchedule.ts "$stage/consumer/"
cp -R "$consumer"/pages/. "$stage/consumer/pages/"
cp -R "$consumer/../catalog/ui" "$stage/consumer/catalog"
cp -R "$ui/src/shared/examples" "$stage/consumer/examples"
pids=""
for client in react vue; do
  case "$client" in
    react) extension=tsx ;;
    vue) extension=vue ;;
  esac
  package="$stage/consumer/node_modules/@assurrussa/flint-$client"
  mkdir -p "$package"
  tar -xzf "$stage/sdk/flint-$client.tgz" -C "$package" --strip-components=1
  components="$stage/consumer/node_modules/@assurrussa/flint-$client-components"
  mkdir -p "$components"
  tar -xzf "$stage/sdk/flint-$client-components.tgz" -C "$components" --strip-components=1
  cat > "$stage/consumer/$client-public.ts" <<TS
import type {
  AlertProps, BadgeProps, ButtonProps, DialogSurfaceProps, FormFieldProps,
  FormGroup, FormLayout, When, GridView, ProfilePageProps, FieldChoice,
} from '@assurrussa/flint-$client'
import type { FlintExtension } from '@assurrussa/flint-$client/build'
import { Form, type FormProps, type FormValues } from '@assurrussa/flint-$client/form'
import { Button as StandaloneButton, Modal as StandaloneModal } from '@assurrussa/flint-$client-components/ui'
const values: FormValues = { title: 'Draft', published: false }
const form: FormProps = { fields: [{ kind: 'text', key: 'title', label: 'Title' }], values }
type FormComponent = typeof Form
type ButtonComponent = typeof StandaloneButton
type ModalComponent = typeof StandaloneModal
import { catalog } from './catalog/$client/index.mjs'
const extension: FlintExtension = catalog
TS
  # Pass 1: Consumer tsconfig deliberately omits allowImportingTsExtensions to prove compiled ESM .d.ts works cleanly.
  cat > "$stage/consumer/tsconfig.$client.json" <<JSON
{
  "compilerOptions": {
    "target": "ES2022",
    "module": "ESNext",
    "moduleResolution": "Bundler",
    "lib": ["ES2022", "DOM", "DOM.Iterable"],
    "jsx": "react-jsx",
    "strict": true,
    "isolatedModules": true,
    "noEmit": true,
    "skipLibCheck": true,
    "types": ["vite/client"]
  },
  "include": ["$client-public.ts", "*.$extension", "examples/*.$extension", "pages/**/*.$extension", "catalog/$client"]
}
JSON

  # Pass 2: Verify exact export parity between monorepo source and compiled npm package declarations.
  cat > "$stage/consumer/$client-parity.ts" <<TS
import type * as Published from '@assurrussa/flint-$client'
import type * as Source from '../src/$client/index'
type AssertNever<T extends never> = T
type Missing = AssertNever<Exclude<keyof typeof Source, keyof typeof Published>>
type Extra = AssertNever<Exclude<keyof typeof Published, keyof typeof Source>>
TS
  cat > "$stage/consumer/tsconfig.$client.parity.json" <<JSON
{
  "extends": "../tsconfig.json",
  "compilerOptions": { "paths": {} },
  "include": ["$client-parity.ts"]
}
JSON
  if [ "${FLINT_TEST_SERIAL:-0}" = 1 ]; then
    "$ui/node_modules/.bin/vue-tsc" --project "$stage/consumer/tsconfig.$client.json" --noEmit
    "$ui/node_modules/.bin/vue-tsc" --project "$stage/consumer/tsconfig.$client.parity.json" --noEmit
  else
    "$ui/node_modules/.bin/vue-tsc" --project "$stage/consumer/tsconfig.$client.json" --noEmit >"$work/$client-pub.log" 2>&1 &
    pids="$pids $!:$client-pub"
    "$ui/node_modules/.bin/vue-tsc" --project "$stage/consumer/tsconfig.$client.parity.json" --noEmit >"$work/$client-parity.log" 2>&1 &
    pids="$pids $!:$client-parity"
  fi
done
rc=0
for entry in $pids; do
  pid="${entry%%:*}"
  label="${entry#*:}"
  if ! wait "$pid"; then
    rc=1
  fi
  cat "$work/$label.log"
done
exit "$rc"
