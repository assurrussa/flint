# Share a Flint extension between applications

The [Catalog module](../examples/starter/web/testdata/catalog/module.go) is
a complete example. Its Go package declares two resources, a confirmed
publish action, a header shortcut and a page. Its [UI package](../examples/starter/web/testdata/catalog/ui)
supplies two editors and the page content for each client. All package names
under `example.test` and `@example` belong to the test fixture.

[React desktop](catalog-react.png) · [Vue at 390 px](catalog-vue-mobile.png)

## Start with an existing Laravel application

Keep the host's routes, Laravel login, session and staff admission policy.
[The minimal application](../examples/minimal/main.go) registers the panel in
`laravel.Options.Packages`. A standard resource, an Info page and built-in
components use the embedded client. Register `flint.CRUD(...)` once for
model-backed resources, or use the CRUD module included in
`flint.StandardModules()`.

When adding a resource for an existing Laravel model, use the host project
root and the full Go import path.

```sh
go run . flint:make:resource Product --model example.com/shop/models.Product
go run . flint:make:module Catalog --auth host
```

The generated registration takes the field list, concurrency settings and
model options. An example host with a revision column can use the following
declarations. The application supplies both policies.

```go
products := resources.ProductResource(
    []flint.Field{fields.Text("title", "Title", fields.Editable(), fields.Required())},
    flint.Concurrency{RevisionColumn: "revision"},
    flint.ModelOptions[models.Product]{
        Scope: crud.ModelScope((models.Product{}).Active),
        Authorize: policies.Product,
    },
)
admin := flint.New(cfg, flint.CRUD(products), modules.CatalogModule(
    flint.AuthorizeAbility(policies.ViewCatalog),
))
```

This module generator produces a starter Info route. Its host policy guards
both the route and its navigation item. A nil policy denies access.
The default `--auth rbac` mode still declares a permission and expects
Flint Access. The model controls its table, so `--model` excludes `--table`.
The application owns migrations. Use a context-aware scope for tenant checks
and a separate [filter](native-scopes.md) for optional list selections.

## Reuse a field and a section

Generate the two clients at once when maintaining a shared package.

```sh
go run . flint:make:field StockCode --client both --component catalog.code
```

The existing zero-argument `StockCodeField()` uses the generated defaults.
The new factory accepts a binding, label and ordinary Flint field options.
The [Catalog Go package](../examples/starter/web/testdata/catalog/module.go)
uses this pattern for both registrations.

```go
sku := catalog.StockCodeFieldFor("sku", "SKU", fields.Required(), fields.Sortable())
vendor := catalog.StockCodeFieldFor("vendor_code", "Vendor code", fields.Required())
```

Use the generated files as the starting point for your package's components.
Keep transformations and constraints that protect business data in Laravel.
A custom MultiSelect edits a `db.JSON[[]string]` field. React receives
`value` and `onChange`, Vue receives `modelValue` and emits `update:modelValue`.
Both receive the authorized `choices` when available. Preserve the distinction
between an empty array and a missing selection. See the [React](../examples/starter/web/testdata/catalog/ui/react/Tags.tsx)
and [Vue](../examples/starter/web/testdata/catalog/ui/vue/Tags.vue) implementations.

The desk lists scoped products through `Records().List`. It requests two
[automatic section forms](custom-pages.md#save-a-resource-section) for the
first visible product. The general section reuses the SKU editor. Pricing
saves separately. The tags control belongs to the full CRUD form. The module
uses the built-in row action for publication, with the authoritative policy,
revision and confirmation checks on the server.

## Package and install

Version the Go package as a Go module. Keep the app's models and connection
in the host. The [shop](../examples/starter/web/testdata/catalog-hosts/shop/main.go)
registers a Product and restricts edits to the owner. The
[warehouse](../examples/starter/web/testdata/catalog-hosts/warehouse/main.go)
uses a StockItem with different property names and admits authorized staff.
The shared [test bootstrap](../examples/starter/web/testdata/catalog-hosts/host/host.go)
creates a private fixture database. Real hosts pass their existing connection.

```go
modules := append(flint.StandardModules(), catalog.Module(catalog.Config[Product, Supplier]{
    Connection: business,
    ProductScope: (Product{}).Active,
    SupplierScope: (Supplier{}).ActiveOnly,
    Authorize: policies.AppearancePrincipal,
    Published: func(p Product) bool { return p.Published },
}))
admin := flint.New(cfg, modules...)
```

The example expects the product fields `sku`, `title`, `tags`, `price` and
`published`, the supplier field `vendor_code` and numeric revisions.
Adapt this contract in your own package before distribution.

Build a tarball with `npm pack` in the UI directory. Install that archive in
the prepared Flint client with `npm install /path/to/archive.tgz`.
The [package exports](../examples/starter/web/testdata/catalog/ui/package.json)
provide separate entries for each framework. The entry contains component
import paths, so Vite can load pages lazily.

```ts
import { defineConfig } from 'vite'
import { flintBuild } from '@assurrussa/flint-vue/build'
import { catalog } from '@example/flint-catalog/vue'

export default defineConfig(() => flintBuild('vue', {
  pagesDir: './pages',
  extensions: [catalog],
}))
```

For React use the React build helper, the `/react` entry and
`flintBuild('react', ...)`. Preserve the existing local maps. Run
`npm run typecheck:extensions && npm run build` and point `ClientFS` at the result. A second host installs
the same two packages and supplies its own configuration.

Each `FlintExtension` has a unique `id` and optional `fields`, `pages` and
`slots` maps. Use package subpaths or absolute paths with default exports.
Namespace each component key. Duplicate IDs, duplicate keys within one
registry, collisions with local entries and reserved `Flint/` pages fail
the build. Existing app overrides and exclusions for stock entries retain
their behavior. Extension pages receive the standard Shell automatically.
A missing component required by the Go panel fails startup.

## Check installed extensions

Run the check from the generated client directory before deploying a bundle.
In a fresh project with the packages already locked, use

```sh
npm ci
npm run typecheck:extensions && npm run build
```

The regular `npm run typecheck` follows TypeScript imports. Vite creates some
imports at build time, including the lazy `Catalog/Desk` page. The extension
check loads the project's Vite configuration and resolves the registered
fields, pages and slots, including local replacements and their package
originals. It adds these files to the application's own TypeScript roots.
Only the selected client and its imports enter the check. An unrelated file
in another dependency stays out. React uses `tsc` and Vue uses `vue-tsc`.

For a custom client, update `@assurrussa/flint-react` or `@assurrussa/flint-vue`
(or run `go run . flint:upgrade --apply` if migrating from a legacy `flint-sdk.tgz`).
Keep the existing Vite configuration, aliases and `overrides`. Merge the missing
development dependencies and scripts from the
[React](../ui/scaffold/react/package.json) or [Vue](../ui/scaffold/vue/package.json)
template into the host's `package.json`. For example, add this entry to
`scripts` for React, substituting `flint-vue` for Vue.

```json
{
  "scripts": {
    "typecheck:extensions": "node ./node_modules/@assurrussa/flint-react/typecheck.mjs"
  }
}
```

Keep the application's `tsconfig.json`. For a client without one, start with
the [React](../ui/scaffold/react/tsconfig.json) or [Vue](../ui/scaffold/vue/tsconfig.json)
config. [Match the Vite peer and refresh the SDK lockfile](upgrading.md#refresh-an-existing-custom-client), then repeat
the clean install and check above. Supply custom paths and the build mode
when needed, for example
`npm run typecheck:extensions -- --project tsconfig.app.json --config vite.admin.ts --mode staging`.
The check runs without emitting JavaScript, enables type checking even if
the build uses `noCheck`, and uses a temporary configuration and separate
incremental cache beside the project's config. That directory must be writable.

### Separate configuration for older SDKs

If you keep an earlier SDK, you can maintain an explicit list instead.
Save this example as `tsconfig.catalog.json` beside the original config
for a React application with both example packages and the local editor.

```json
{
  "extends": "./tsconfig.json",
  "compilerOptions": { "noEmit": true, "rootDir": "." },
  "files": [
    "app.ts", "vite.config.ts", "LocalCode.tsx",
    "node_modules/@example/flint-catalog/react/index.d.mts",
    "node_modules/@example/flint-catalog/react/Code.tsx",
    "node_modules/@example/flint-catalog/react/Tags.tsx",
    "node_modules/@example/flint-catalog/react/Desk.tsx",
    "node_modules/@example/flint-catalog-hints/index.d.mts",
    "node_modules/@example/flint-catalog-hints/Guide.tsx",
    "node_modules/@example/flint-catalog-hints/Hint.tsx"
  ]
}
```

For Vue, change the Catalog directory from `react/` to `vue/` and every
`.tsx` suffix to `.vue`. Keep your own `include` patterns and copy any
existing explicit `files` entries into this list. Add or remove entries as
you change the registrations. Use `npx tsc -p tsconfig.catalog.json` for
React or `npx vue-tsc -p tsconfig.catalog.json` for Vue.

## Combine packages and replace one editor

The [second package](../examples/starter/web/testdata/catalog-hints)
provides a guide page, a hint slot and localized hints. The host wraps the original
editor in [Vue](../examples/starter/web/testdata/catalog-local/LocalCode.vue)
or [React](../examples/starter/web/testdata/catalog-local/LocalCode.tsx).
The guide and field use the same translation key.

```ts
import { hints } from '@example/flint-catalog-hints'

export default defineConfig(() => flintBuild('vue', {
  extensions: [catalog, hints('vue')],
  overrides: {
    fields: { 'catalog.code': './LocalCode.vue' },
    messages: { en: { 'catalog.codeHint': 'Enter a code in uppercase.' } },
  },
}))
```

Use `overrides` to replace existing package fields, pages, slots or translations.
A missing target fails the build. Packages cannot claim the IDs `application`
or `Flint`. The build reports both package IDs for a duplicate contribution,
even if the host also replaces it. A package declares `messages` by locale
using dotted keys such as `catalog.codeHint`. Locale matching ignores case.
Flint reserves `error.*` and `recordCount.*`. The English replacement above
leaves the Russian text intact. The manifest lists `extensions` and records
the active source of each custom component and locale/key pair in `owners`.
These diagnostics grant no permissions.

Register the guide on the server with `flint.Page` as in
[the host](../examples/starter/web/testdata/catalog-hosts/host/host.go).
To remove it, drop the module and its package and overrides, rebuild the
client and restart. The original Catalog editor remains installed.

## Ship a prebuilt client

A Go package can distribute the complete build alongside its modules.
Build once when the package changes. Include the manifest and lazy assets
in the same release. For example, the package can expose this helper.

```go
//go:embed all:dist
var client embed.FS

func ConfigureClient(cfg *flint.Config) error {
    files, err := fs.Sub(client, "dist")
    if err != nil {
        return err
    }
    cfg.Client, cfg.ClientFS = flint.Vue, files
    return nil
}
```

Import `embed`, `io/fs` and `github.com/assurrussa/flint`. Call the helper
before `flint.New`. Consumers need no Node toolchain until they customize
the client. A single `ClientFS` supplies one complete build. Combining
different UI packages requires building their shared registry together.

## Verify and upgrade

Run `make test-extensions` from Flint. The clean consumer resolves Catalog
from a private Go proxy and installs the same npm archive for React and
Vue. Each client bundle is exercised on both hosts. The
[Playwright scenarios](../examples/starter/web/tests/catalog-package.spec.js)
cover restricted records, different policies, the two code bindings, empty
and populated selections, independent edits, publication and mobile width.
The two-tab scenario [compares the draft SKU with the server value at
390 px](catalog-conflict-react.png). Accepting the newer SKU updates the
grid while the unsaved price remains in its own editor.

For existing hosts, see [upgrading the extension SDK](extensions.md#upgrade-an-existing-client).
To exercise the upgrade with a previous version of Catalog, run the
[existing consumer check](../maintainers/consumer-upgrade.md).
