# Build and verify a panel extension

Start with the public API. Use a standard field or a Go-only module when
the embedded client already renders what the application needs. Add a
client component when the workflow actually needs a custom control.
The [minimal host](../examples/minimal) is the shortest working example.
For a reusable module, follow [Catalog from a Laravel model to two installed
clients](catalog-package.md). Both applications load one versioned Go
module and the same UI package.

Use the same [SDK controls](components.md) for forms, status badges, keyboard shortcuts and icon buttons as the built-in clients.

## Check the deployed client

Deploy the whole output directory from one build. The client manifest lists
SHA-256 hashes for the application, stylesheet and split assets. Flint verifies
them while computing its asset version and rejects missing or changed files at
startup. Restore the complete directory or rebuild it with the matching SDK.
The manifest is part of the release and must come from a trusted source.

Older compatible clients without an inventory still boot. Run
`flint:doctor --json` and check `info.verifiedAssets`. Zero indicates a
legacy manifest. Refresh the SDK and rebuild to enable these checks.

## Generate a page or dashboard widget

Choose who may see the data before connecting an application query. Both
generators require `--auth`. A missing or unknown value stops generation
before any file is written.

| Mode | Who can open the page or see the widget |
| --- | --- |
| `--auth=host` | Admitted users who pass the supplied `func(*web.Request) error`. A nil function denies access. |
| `--auth=rbac` | Admitted users with the generated permission. Install `flint.Access(...)` before running the generator. |
| `--auth=panel` | Every admitted panel member. The host still owns login and admission. |

For example, in a host with Access, run

```sh
go run . flint:make:page Insights --auth=host --client both
go run . flint:make:widget Stats --auth=rbac --client both
```

Register the resulting Go declarations with your existing modules.
Here `mayReadInsights` is the host's policy and `metrics` is an optional
`flint.Route`. Include `flint.Dashboard()` if your modules do not already
provide it.

```go
modules = append(modules,
    pages.InsightsPage(mayReadInsights, metrics),
    flint.DashboardWidgets(widgets.StatsWidget()),
)
```

The page passes its optional routes to `PageOptions.API`. Navigation, the
page loader and each API endpoint share the page check. Endpoints may
further restrict access. Dashboard checks run before loading widget data.
Scope each query to its viewer even when the screen itself is authorized.

Grant `app.widget.stats.view` to the appropriate roles in Access. RBAC
pages register `<module ID>.view`, such as `app.insights.view`. RBAC widgets
register `app.widget.<key>.view`. Changing a widget's `--key` also changes
its permission. The generator prints the exact key.

New workspaces scaffolded with `flint:install --ui` enable zero-config
auto-discovery in `vite.config.ts`:

- `pagesDir: './pages'` maps `pages/Insights.tsx` (or `.vue`) to `Insights`
- `fieldsDir: './fields'` maps `fields/StockCodeField.tsx` to `app.field.stock-code`
- `widgetsDir: './widgets'` maps `widgets/StatsWidget.tsx` to `app.widget.stats`
- `cellsDir: './cells'` maps `cells/StatusCell.tsx` to `app.cell.status` (used with `fields.DisplayComponent` or `fields.IndexComponent`)

You can still supply explicit `pages`, `fields`, `cells` or `slots` maps when
you need custom IDs or paths. Run `npm install && npm run typecheck:extensions && npm run build`
in each client, then point the panel at that client's `dist` (or use
`npm run dev` with `Config.Vite` in `APP_ENV=local`).

To register custom SVG icons alongside the built-in set, call
`registerIcons({ invoice: { viewBox: '0 0 24 24', paths: ['M6 3h9l4 4v14H6z'] } })`
in your client entry point (or pass validated `flint.IconSpec` path definitions via
`Config.Icons` on the Go side so React and Vue share the exact same icons).

Omit `--client` to use the configured client or select `react` or `vue`.
With `--client both`, each command writes one Go file and both components.
`--dir` selects the Go directory. A custom `--ui-dir` receives separate
`react/` and `vue/` directories in this mode. Check the paths printed by
the generator. A collision stops all writes unless you pass `--force`.
A later write failure restores replaced files and removes new files.

## Make one field

From the root of a Laravel Go host with Flint registered, prepare the
client and generate the field before adding it to a resource. For an
existing custom client, [refresh its SDK](upgrading.md#refresh-an-existing-custom-client).

```sh
go run github.com/assurrussa/flint/cmd/flint prepare-ui --client=vue
go run . flint:make:field StockCode --client vue
```

The field generator writes `internal/panel/fields/stock_code.go` and
`flint-ui/vue/fields/StockCodeField.vue`. For React, use `react` in both
commands to generate `flint-ui/react/fields/StockCodeField.tsx`. Set the
binding with `--key`, the component ID with `--component`, the Go package
with `--pkg` and output directories with `--dir` and `--ui-dir`.
Check existing files before using `--force`. If a generated Go filename
would select a test or a specific target platform, Flint appends
`__flint` to the stem. For example, `AbTest` generates `ab_test__flint.go`.
Use the path printed by the command. If writing the client file fails,
the generator rolls back the Go file, including a file replaced with
`--force`.

Use `--client both` to produce a single Go file and both client editors.
With a custom `--ui-dir`, this mode writes to `react/` and `vue/` beneath
that directory. The generator checks all destinations before writing.
Failing to write the last editor also rolls back the first editor.

If you use auto-discovery (`fieldsDir: './fields'`), `fields/StockCodeField.vue`
is registered automatically as `app.field.stock-code`. To bind a custom ID or
path explicitly, pass it in `flintBuild` inside `flint-ui/vue/vite.config.ts`:

```ts
export default defineConfig(() => flintBuild('vue', {
  pagesDir: './pages',
  fieldsDir: './fields',
  widgetsDir: './widgets',
  cellsDir: './cells',
  fields: { 'app.field.stock-code': './fields/StockCodeField.vue' },
}))
```

For React, use `flintBuild('react', ...)` and the `.tsx` file. Run
`npm install` and `npm run build` in the selected client directory.
For local Vue development, set `Client: flint.Vue` and
`ClientFS: os.DirFS("flint-ui/vue/dist")` in `flint.Config`. Use
`flint.React` and `flint-ui/react/dist` for React. In production, supply
an embedded filesystem rooted at the built `dist` directory.

Import the generated Go package as `catalogfields` and include
`catalogfields.StockCodeField()` in the resource's `Fields`. The model
must map the `stock_code` column. Keep scope, authorization and validation
on the server. Test a denied edit, invalid input and a save followed by
reopening the record.

Use `catalogfields.StockCodeFieldFor("sku", "SKU", fields.Required())`
and `catalogfields.StockCodeFieldFor("vendor_code", "Vendor code")`
to bind the same control to two model fields. Callers can supply ordinary
`fields.Option` values after the generated defaults.

To restore the standard text editor, remove `fields.Component(...)` from
the Go declaration first. Flint checks each declared component at startup.
Then remove the unused client registration and rebuild.

## Compose a work page

The [training resource](../examples/starter/web/testdata/consumer/training.go)
declares a host model, a policy and two sections. Its
[desk](../examples/starter/web/testdata/consumer/training_desk.go) loads
the visible rows through `Records().List`. Selecting one retrieves its two
`SectionForm` values with a single `flint.EditSections` call. Each editor
reuses the server's field declarations, has an independent snapshot and
uses the saved record ID as its target. A 409 in one section leaves the
other draft in place.

The publication preview reads the current record through the update
policy. Confirmation sends its snapshot to `Records().Update`. A competing
edit requires another preview. This example deliberately does not opt
into automatic retries of an unknown publication result.

Compare [React](../examples/starter/web/testdata/consumer/TrainingDesk.tsx)
and [Vue](../examples/starter/web/testdata/consumer/TrainingDesk.vue).
They share [the schedule data and requests](../examples/starter/web/testdata/consumer/trainingSchedule.ts).
The standalone schedule uses the SDK DataGrid. Its personal layout is
saved explicitly under a [registered workspace key](workspace.md#standalone-tables-on-custom-pages).
The table itself needs no second CRUD registration.

## Extend an existing module

The [review extension](../examples/starter/web/testdata/consumer/module_composition.go)
narrows a category list to locked records, adds review notes, an approval
action, a dashboard widget and slots. The server rechecks access on
mutation. The same host supplies its own login and public health route.
Keep the optional registration together with its client components.
When removing it, drop its declarations and keep the underlying resource
and data. The guest layout receives children only.

## Upgrade an existing client

1. Upgrade the Go dependency and [refresh the SDK](upgrading.md#refresh-an-existing-custom-client)
   from that revision. Keep the application's Vite configuration and existing
   component IDs. Embedded clients update with the Go module. No database
   migration is required.
2. Check custom MultiSelect editors. The old client passed `null` for stored lists.
   Expect a string array for saved selections, including `[]` when cleared.
   Read optional `choices` from the editor props. Confirm server validation
   still rejects unknown values.
3. Existing `EditSection` loaders and explicit `fields` still work. To adopt
   automatic editors, return `SectionForm` from `EditSections`, then remove
   the repeated field list. See [supported controls](resource-forms.md#save-one-section-at-a-time).
   If the page mirrors section data in a grid, keep the save handler and
   [also call it on conflict resolution](custom-pages.md#save-a-resource-section)
   using `onRebased` in React or `@rebased` in Vue.
4. [Check installed extensions](catalog-package.md#check-installed-extensions)
   with `npm run typecheck:extensions` before rebuilding each client.
   Both SDKs export `FormGroup`, `FormLayout`, `When`, `GridView` and
   `ProfilePageProps`. Older generated field files can stay in place.
   To obtain a new factory, generate it in a separate directory and port
   any custom editor code before replacing files.

## Reproduce the checks

From the Flint repository, install the UI and starter test dependencies
as described in [Build and check Flint](../CONTRIBUTING.md#build-and-check-flint).
Run `make test-extensions` to package the module, install it in a clean host
and exercise the two custom clients. This uses the SDK archives in the
checkout. Rebuild them with `make ui-build` after changing SDK source.

The [browser scenarios](../examples/starter/web/tests/module-composition.spec.js)
cover guest and denied access, independent drafts, invalid input, conflicts,
preview, confirmation and persisted layout. Use `make test-consumer` for
the complete clean installation including the default embedded clients.
