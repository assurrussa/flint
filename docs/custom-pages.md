# Add an admin page

Use `flint.Page` for a screen whose data and markup belong to your application.
You can build a panel entirely from these pages. No resource registration,
CRUD module or DataGrid is required. A page can contain your own chart,
table, editor or a few lines of text.

For a standard list and a form, follow [My posts](standalone-forms.md).
The embedded clients already include those screens.

![Analytics in the React consumer with a period selector, chart and source list](custom-analytics-react.png)

## Start with one page

Use the [embedded report](first-panel.md#add-a-reports-page-with-the-embedded-inertia-client)
for a short message. When you need a custom layout, pair one server
registration with one client component.

### Register a custom Vue Inertia page

For example, register `pages/Analytics.vue` with `flint.Page` on the
server. Its `flint.PageOptions` must use the same case as the Vue
component name. Use `config.Client = flint.Vue` for this build. The
same registration works for React with its own client build.

Keep the admission policy and authentication from your
[Flint installation](installation.md). First [prepare and build the client](installation.md#choose-how-to-extend-the-panel)
and select the built `dist` in `config.ClientFS`. Then add the page
alongside the sidebar and breadcrumbs.

```go
panel := flint.New(config,
    flint.Sidebar(), flint.Breadcrumbs(),
    flint.Page(flint.PageOptions{
        ID: "analytics", Path: "/analytics",
        Title: "Analytics", Component: "Analytics",
    }),
)
```

New scaffolds set `pagesDir: './pages'` in
`flintBuild`. The SDK discovers components when you build, wraps each in
`Shell` and includes its name in the client manifest. A nested file such as
`pages/Reviews/Show.vue` maps to `Reviews/Show`. Keep reusable components
outside this directory. The `Flint/` namespace is reserved for built-in pages.

For an existing client that boots, run `go run . flint:prepare-ui` from the application
root, then [match the Vite peer and refresh the SDK lockfile](upgrading.md#refresh-an-existing-custom-client) in the client directory.
Preparation preserves the Vite configuration. Add `pagesDir` there to opt in.
Explicit `pages` entries take precedence, including `false` to omit a page.
Explicit components still control their own layout, as in the
[Reports example](#register-the-list-and-detail-routes).

<details lang="ru">
<summary>Как зарегистрировать собственную страницу Inertia для Vue</summary>

Добавьте `pages/Analytics.vue` в клиент Vue. В Go вызовите
`flint.Page(flint.PageOptions{ID: "analytics", Path: "/analytics", Title: "Аналитика", Component: "Analytics"})`.
После сборки проверьте имя `Analytics` в манифесте клиента.

</details>

## Load data and refresh it

Replace the page declaration above with `analyticsPage(visits)`. The
application supplies `visits`, a function that returns daily counts for the
current viewer. It can query a model, call a service or use cached data.
The same function supplies the initial Inertia data and a separate JSON API.

```go
func analyticsPage(visits func(*web.Request) ([]int, error)) flint.Module {
    return flint.Page(flint.PageOptions{
        ID: "analytics", Path: "/analytics",
        Title: "Analytics", Component: "Analytics",
        Load: func(r *web.Request) (any, error) {
            daily, err := visits(r)
            if err != nil {
                return nil, err
            }
            return map[string]any{
                "daily": daily,
                "metricsUrl": flint.PanelURL(r, "/analytics/metrics"),
            }, nil
        },
        API: []flint.Route{{
            Method: http.MethodGet, Path: "/analytics/metrics",
            Handler: func(r *web.Request) *web.Response {
                daily, err := visits(r)
                if err != nil {
                    return web.Fail(err)
                }
                return web.JSON(daily)
            },
        }},
    })
}
```

`PageProps<T>` extends `ShellProps` with `page.title`, optional `page.back`
and `data`. The title uses the active locale and the `Titles` map. The
server resolves the nearest accessible parent for the back link. Without
`Load`, `data` is `null`. Return only browser-safe, authorized values from
the loader. Inertia may preserve them in history.

**React** in `pages/Analytics.tsx`

```tsx
import type { PageProps } from '@assurrussa/flint-react'

export default function Analytics({ page, data }: PageProps<{ daily: number[], metricsUrl: string }>) {
  return <>
    <h1>{page.title}</h1>
    <ol>{data.daily.map((count, day) => <li key={day}>{count}</li>)}</ol>
  </>
}
```

**Vue** in `pages/Analytics.vue`

```vue
<script setup lang="ts">
import type { PageProps } from '@assurrussa/flint-vue'
defineProps<PageProps<{ daily: number[], metricsUrl: string }>>()
</script>

<template>
  <h1>{{ page.title }}</h1>
  <ol><li v-for="(count, day) in data.daily" :key="day">{{ count }}</li></ol>
</template>
```

[Build and serve the client](#build-and-open-the-page), then open
`/admin/analytics` or the same path under your configured panel prefix.
To refresh just the counts, import `panelRequest` from the same SDK.

```ts
async function refresh(metricsUrl: string, signal: AbortSignal) {
  const { response, data } = await panelRequest<number[]>(metricsUrl, { signal })
  if (!response.ok) throw new Error('Could not load the daily counts.')
  return data
}
```

`panelRequest<T>` accepts `method` (default `GET`), `body` and `signal`.
The result contains the HTTP `response` and parsed `data`, including arrays.
Check `response.ok` before using the result. Catch network failures, invalid
JSON and aborts separately from HTTP rejections. Cancel superseded requests
and ignore late responses when the page closes. The helper handles session
and CSRF headers for panel writes and rejects redirects and URLs outside
the current panel. Use your own client for an external service.

For a search box, call `usePanelRequest<T>()` once in the React component or
Vue setup function. Each `execute(url, { signal })` replaces the previous
request. Calling `abort()` or aborting the external signal clears `loading`
immediately and preserves the last response. A cancelled call resolves to
`undefined`. Only the latest request can change `data`, `status` and `error`.
Use `reset()` to clear them too. In Vue, read these refs with `.value` in
script. Cancelling a request cannot undo a write already accepted by the server.

## Connect actions to the shell

`Permission` and `Authorize` protect the page, its menu entry and every
endpoint in `API`. Endpoint policies further restrict access. Each callback
sees the actual request, including that endpoint's route parameters. Check
the record scope in each handler. A separate detail page with `Parent` set
needs its own access policy. A hidden page still accepts direct visits.
API handlers run without document hooks such as `Module.Share`. Resolve the
data needed by the handler from the authorized request and your services.

Share a mutation URL with `flint.PanelMutationURL` only after authorizing
the action. Check the permission again on submission. After a successful
action, update the component's own state and call the SDK helpers that
apply to your panel. For example, this handler expects a JSON success
response from the application.

```ts
async function approve(approveUrl: string) {
  const { response } = await panelRequest(approveUrl, { method: 'POST' })
  if (!response.ok) throw new Error('Approval failed.')
  notify({ type: 'success', message: 'Review approved.' })
  refreshNavigationBadges()
  refreshNotificationCenter()
}
```

Import these functions from `@assurrussa/flint-react` or `@assurrussa/flint-vue`.
`notify` shows a temporary message. Send a persistent notification explicitly
from Go with `panel.Notify` when the [notification center](notification-center.md)
is installed. Use `await confirmAction(options)` to request confirmation.
For custom asynchronous work, call `const finish = beginProgress()` before the
operation and `finish()` in a `finally` block. Refresh
helpers request current server state. For an application-wide control, use
the [header slot](modules.md#share-a-header-control) and its own shared props.

Run `make test-consumer` to exercise an [independent panel](../examples/starter/web/testdata/consumer/custom_pages.go)
under `/office` with both packaged clients. Its [React](../examples/starter/web/testdata/consumer/pages/Analytics.tsx)
and [Vue](../examples/starter/web/testdata/consumer/pages/Analytics.vue) analytics
pages refresh a chart and a list by period. [Review moderation](../examples/starter/web/testdata/consumer/reviews.go)
uses an application model, a hand-written table, a hidden detail page,
an approval endpoint and a personal notification. The [browser scenarios](../examples/starter/web/tests/custom-pages.spec.js)
exercise those screens without a CRUD module.

![The Vue consumer with a review table, menu badge and personal notification](custom-reviews-bell-vue.png)

## Run a resource action

For a registered resource, pass the visible rows and their revisions to
[`flint.DescribeAction`](resource-actions.md#use-an-action-on-a-custom-page).
Both SDKs provide `RecordActionButton` for a single row or a selection on the
current page. The page owns the table and its refresh callback. Flint supplies
the form, localized confirmation, authorized targets and write endpoints.

## Save a resource section

When a page edits an existing resource, use the same
[independent section](resource-forms.md#save-one-section-at-a-time) as
its built-in editor. The [training application](../examples/starter/web/testdata/consumer/training.go)
uses a separate business connection and a table without a revision column.
Its title editor can rename a session while someone else changes the
instructor list.

For a page that renders the resource's controls, request one or more named
forms in the loader. The [Training Desk](extensions.md#compose-a-work-page)
uses this approach.

```go
return flint.EditSections(r, "training-sessions", id, "heading", "venue")
```

The result is a `map[string]resource.SectionForm`. When returned directly
from the page loader, use `<SectionEditor section={data.heading} />` in
React or `<SectionEditor :section="data.heading" />` in Vue. Import
`SectionForm` from the appropriate SDK for the TypeScript data shape.
The section key selects an independent server schema. The server checks
the authenticated request, scope and edit policy, locks one record, and
returns only the requested forms. Every form includes the record's
`targetKey`, ordered fields, static choices when applicable, values,
signed snapshot and save URL. Missing keys, repeated keys, unknown sections
and conditional rules fail the request. Independent saves keep their own
conflict state. Changing one form leaves the other drafts intact.

To keep a grid in sync, pass the same handler to `onSaved` and
`onRebased` in React or `@saved` and `@rebased` in Vue. The first
receives the saved section after a successful write. The second receives
the server section when the user resolves a conflict. Choosing “Keep my
changes” leaves the draft in the editor until the next successful save.

When a save conflicts, the editor compares the current server values
with the draft before asking for a decision. The comparison updates as
the user types. It shows differences for the declared visible scalar
fields and omits manual password and hidden inputs.

For a page that supplies a custom field list, use the original
`EditSection` API with the editor's `fields` prop. This is also the manual
path for conditional sections. Server-side rules still apply.

Register the resource with CRUD and put the `title` field in an independent
section keyed `heading`. Register this hidden page alongside the resource.

```go
flint.Page(flint.PageOptions{
    ID: "training.title", Path: "/session-title/{id}",
    Title: "Rename session", Component: "SessionTitle",
    Parent: flint.ResourceDestination("training-sessions"), Hidden: true,
    Authorize: policies.ProjectAppearance,
    Load: func(r *web.Request) (any, error) {
        return flint.EditSection(r, "training-sessions", r.PathValue("id"), "heading")
    },
})
```

`flint.EditSection` uses the current authorized panel request and returns
a `resource.SectionDescriptor`. The descriptor contains only this section's
key, values, opaque snapshot and save URL. The resource checks its scope
and update policy on both load and save. Keep write restrictions in that
policy. A page-specific `Authorize` callback alone cannot protect a
separately registered resource route.

In the [React page](../examples/starter/web/testdata/consumer/SessionTitle.tsx)
and [Vue page](../examples/starter/web/testdata/consumer/SessionTitle.vue),
the initial descriptor is `data` in `PageProps<SectionDescriptor>`. Both
SDKs export `SectionDescriptor`, `SectionResult` and `SectionState`.

```ts
const { response, data } = await panelRequest<SectionResult>(section.saveUrl, {
  method: 'PATCH',
  body: { snapshot: section.snapshot, values: { title } },
})
const latest = data?.sectionState?.sections[section.key]
```

Use the supplied URL. For example, a session in the external application
might save to `/office/training-sessions/42/sections/heading`. Send only
changed, editable keys in this section. The section snapshot and the
full-record snapshot have different purposes.

| Response | Action |
| --- | --- |
| `200` | Check `changed`, then use the returned descriptor as the new baseline. Keep edits made after submission. If `sectionState` is absent, stop editing because access changed. |
| `409` with `section_changed` | Show the latest values next to the draft. Let the user accept them or keep the draft for a separate manual save. |
| `422` | Show the field errors. Keep the original snapshot while correcting input. Reopen the page for an invalid snapshot. |
| `403` or `404` | Stop editing. The operation or record is unavailable. |

If the result is uncertain, reopen the record before retrying. For several
editable groups on one screen, the built-in editor already handles
reconciliation across sections and drafts outside them.

Run `make test-consumer` to exercise both page implementations against the
packaged SDKs. The [browser scenario](../examples/starter/web/tests/module-composition.spec.js)
opens the title link in **Training sessions**, removes an instructor in
another tab, saves the title and resolves two conflicting renames.

## Register the list and detail routes

Choose `Module.Routes` when you want to render the Inertia response yourself.
This example adds **Reports** to the sidebar and explicitly registers both
components. Its hidden detail page still shows **Home → Reports → Report
details** and a **Back to reports** link.

Add `bootstrap/reports.go` to your application:

```go
package bootstrap

import (
    "net/http"

    "github.com/assurrussa/flint"
    "go.laravel.com/inertia"
    "go.laravel.com/web"
)

func reportsModule() flint.Module {
    const listID = "app.reports"
    const listPage, showPage = "Reports/Index", "Reports/Show"

    return flint.Module{ID: listID, Routes: []flint.Route{
        (flint.Route{
            Method: http.MethodGet, Path: "/reports", Page: listPage,
            Handler: func(r *web.Request) *web.Response {
                return inertia.Render(listPage, inertia.Props{
                    "reportURL": flint.PanelURL(r, "/reports/daily"),
                })
            },
        }).WithNavigation(flint.Navigation{ID: listID, Title: "Reports"}),
        (flint.Route{
            Method: http.MethodGet, Path: "/reports/{report}", Page: showPage,
            Handler: func(r *web.Request) *web.Response {
                if r.PathValue("report") != "daily" {
                    return web.Abort(http.StatusNotFound)
                }
                return inertia.Render(showPage, inertia.Props{
                    "reportTitle": "Daily report",
                    "backURL":     flint.PanelBack(r).URL,
                })
            },
        }).WithNavigation(flint.Navigation{
            ID: "app.reports.show", Title: "Report details", Parent: listID, Hidden: true,
        }),
    }}
}
```

Add `reportsModule()`, `flint.Sidebar()`, and `flint.Breadcrumbs()` to the
module list you pass to `flint.New`, unless the sidebar and
breadcrumbs are already installed. Keep your panel admission policy and
other modules. `WithNavigation` takes the path and component from the GET
route, so do not register them again in `Module.Pages` or `Module.Navigation`.
If a page needs no handler or props, setting `Page` is enough for Flint to
render it.

Navigation is not authorization. For private reports, restrict the list to
records the current principal may see, and use the same scoped lookup in the
detail handler before returning any data. Use the route's `Authorize` or
`Permission` for page-level access. A hidden link is not a security check.

## Add the Inertia components

From your application's Go module, generate the draft before enabling
the routes. Choose `-client vue` for Vue.

```sh
go run github.com/assurrussa/flint/cmd/flint-ui -client react
```

Choose one client below. Put the files beside the generated `vite.config.ts`.
Use the SDK's `Shell` so your custom screen shares the sidebar, breadcrumbs,
theme and layout. Use Inertia `Link` to navigate without replacing the document.

### React

`ReportsIndex.tsx`:

```tsx
import { Link } from '@inertiajs/react'
import { Shell, type ShellProps } from '@assurrussa/flint-react'

export default function ReportsIndex({ reportURL, ...shell }: ShellProps & { reportURL: string }) {
  return <Shell {...shell} title="Reports">
    <h1>Reports</h1>
    <Link href={reportURL}>Daily report</Link>
  </Shell>
}
```

`ReportsShow.tsx`:

```tsx
import { Link } from '@inertiajs/react'
import { Shell, type ShellProps } from '@assurrussa/flint-react'

export default function ReportsShow({ reportTitle, backURL, ...shell }: ShellProps & {
  reportTitle: string
  backURL: string
}) {
  return <Shell {...shell} title={reportTitle}>
    <h1>{reportTitle}</h1>
    {backURL && <Link href={backURL}>Back to reports</Link>}
  </Shell>
}
```

In the React scaffold's `vite.config.ts`, add the `pages` map to the existing
`flintBuild` options:

```ts
import { defineConfig } from 'vite'
import { flintBuild } from '@assurrussa/flint-react/build'

export default defineConfig(() => flintBuild('react', {
  pages: {
    'Reports/Index': './ReportsIndex.tsx',
    'Reports/Show': './ReportsShow.tsx',
  },
}))
```

### Vue

`ReportsIndex.vue`:

```vue
<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { Shell, type ShellProps } from '@assurrussa/flint-vue'

const props = defineProps<ShellProps & { reportURL: string }>()
</script>

<template>
  <Shell v-bind="props" title="Reports">
    <h1>Reports</h1>
    <Link :href="reportURL">Daily report</Link>
  </Shell>
</template>
```

`ReportsShow.vue`:

```vue
<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { Shell, type ShellProps } from '@assurrussa/flint-vue'

const props = defineProps<ShellProps & { reportTitle: string; backURL: string }>()
</script>

<template>
  <Shell v-bind="props" :title="reportTitle">
    <h1>{{ reportTitle }}</h1>
    <Link v-if="backURL" :href="backURL">Back to reports</Link>
  </Shell>
</template>
```

In the Vue scaffold's `vite.config.ts`:

```ts
import { defineConfig } from 'vite'
import { flintBuild } from '@assurrussa/flint-vue/build'

export default defineConfig(() => flintBuild('vue', {
  pages: {
    'Reports/Index': './ReportsIndex.vue',
    'Reports/Show': './ReportsShow.vue',
  },
}))
```

## Build and open the page

In `flint-ui/react` or `flint-ui/vue`, run:

```sh
npm ci
npm run build
```

Serve this bundle instead of the stock bundle. For local development, set
`flint.Config.ClientFS` to `os.DirFS("flint-ui/vue/dist")` (or
`os.DirFS("flint-ui/react/dist")`). The path is relative to the app's working
directory. Set `Client: flint.Vue` when using the Vue bundle. In a deployed app,
prefer embedding the build and passing an `fs.FS` rooted at its `dist` directory.

For the Reports example, start the host, sign in, and click
**Reports → Daily report → Back to reports**.
The active sidebar item remains **Reports** on the detail page. With
`BasePath: "/panel"`, the page is `/panel/reports/daily` and Back points to
`/panel/reports`. An unknown report returns 404. If Flint rejects the client
at startup, match the page names in the Go declarations and Vite registry,
then rebuild.

`PanelBack` returns the nearest accessible ancestor **with a link**, not the
browser's previous page. A parameterized ancestor can appear as a breadcrumb
label without an inferred URL. See [Navigation](modules.md#add-a-page) for
the API rules.
