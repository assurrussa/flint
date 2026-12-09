# Add an admin page

This guide adds **Reports** to the sidebar. A click opens a report inside the
same Flint shell. The detail page is hidden from the sidebar, but still shows
**Home → Reports → Report details** and a **Back to reports** link.

Start with a [working Flint installation](installation.md). This example uses
a single sample report visible to admitted staff. It does not require a model
or migrations. For model-backed lists and editing, use [Resources](datagrid.md)
instead of writing the CRUD screens yourself.

## Register the list and detail routes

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
module list you pass to `flint.NewWithModules`, unless the sidebar and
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

Generate a client draft once from the application root:

```sh
go run . flint:prepare-ui
```

The command selects the client in your Flint configuration. If the app
cannot boot because a custom page is not registered yet, use the standalone
generator instead: `go run github.com/assurrussa/flint/cmd/flint-ui -client vue`
(or `-client react`).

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

Start the host, sign in, and click **Reports → Daily report → Back to reports**.
The active sidebar item remains **Reports** on the detail page. With
`BasePath: "/panel"`, the page is `/panel/reports/daily` and Back points to
`/panel/reports`. An unknown report returns 404. If Flint rejects the client
at startup, match the page names in the Go declarations and Vite registry,
then rebuild.

`PanelBack` returns the nearest accessible ancestor **with a link**, not the
browser's previous page. A parameterized ancestor can appear as a breadcrumb
label without an inferred URL. See [Navigation](modules.md#add-a-page) for
the API rules.
