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
cp "$consumer"/ActionDesk.* "$consumer"/SessionTitle.* "$consumer"/ConsumerBanner.* "$stage/consumer/"
cp "$consumer"/TrainingDesk.* "$consumer"/trainingSchedule.ts "$stage/consumer/"
cp -R "$consumer"/pages/. "$stage/consumer/pages/"
cp -R "$consumer/../catalog/ui" "$stage/consumer/catalog"
# Never resolve the samples through local source aliases in the SDK consumer.
cp -R "$ui/src/shared/examples" "$stage/consumer/examples"
for client in react vue; do
  case "$client" in
    react) extension=tsx ;;
    vue) extension=vue ;;
  esac
  package="$stage/consumer/node_modules/@assurrussa/flint-$client"
  mkdir -p "$package"
  tar -xzf "$stage/sdk/flint-$client.tgz" -C "$package" --strip-components=1
  cat > "$stage/consumer/$client-public.ts" <<TS
import type {
  FormGroup, FormLayout, When, GridView, ProfilePageProps, FieldChoice,
} from '@assurrussa/flint-$client'
import type * as Published from '@assurrussa/flint-$client'
import type * as Source from '../src/$client/index'
import type { FlintExtension } from '@assurrussa/flint-$client/build'
import { Form, type FormProps, type FormValues } from '@assurrussa/flint-$client/form'
const values: FormValues = { title: 'Draft', published: false }
const form: FormProps = { fields: [{ kind: 'text', key: 'title', label: 'Title' }], values }
type FormComponent = typeof Form
import { catalog } from './catalog/$client/index.mjs'
const extension: FlintExtension = catalog
type AssertNever<T extends never> = T
type Missing = AssertNever<Exclude<keyof typeof Source, keyof typeof Published>>
type Extra = AssertNever<Exclude<keyof typeof Published, keyof typeof Source>>
TS
  # Each SDK must supply its own virtual module declarations. Loading both
  # entry points together would let one client mask omissions in the other.
  cat > "$stage/consumer/tsconfig.json" <<JSON
{
  "extends": "../tsconfig.json",
  "compilerOptions": { "paths": {} },
  "include": ["$client-public.ts", "*.$extension", "examples/*.$extension", "pages/**/*.$extension", "catalog/$client"]
}
JSON
  "$ui/node_modules/.bin/vue-tsc" --project "$stage/consumer" --noEmit
done
