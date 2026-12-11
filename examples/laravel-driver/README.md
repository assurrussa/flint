# Use a Laravel cache driver in a Flint module

[reports.go](reports.go) adds a shared, read-only report to an existing
Laravel Go v0.3.0 application. The host selects the cache driver and admits
staff. The Flint module owns its page and sidebar link.

Run the example tests from the Flint repository root. They use in-memory
requests and stores, with no database or network service.

```sh
go test -v ./examples/laravel-driver
```

## Register the store and the page

Import the example as `reports "github.com/assurrussa/flint/examples/laravel-driver"`.
In your existing bootstrap, keep the host's panel configuration and staff
policy. Add the module alongside the other modules and register the cache
package once in Laravel's package list.

```go
panel := flint.NewWithModules(panelConfig,
    flint.Sidebar(), flint.Breadcrumbs(), reports.Module(loadSummary),
)
options.Packages = append(options.Packages, reports.Cache{}, panel)
```

Supply `loadSummary` as a `func(context.Context) (string, error)` that returns
plain text safe for every admitted staff member. The page uses one shared
cache key for one minute. Scope the key and the underlying query before
adapting this example to tenant-specific or private data.

Set `CACHE_STORE=reports` and restart the host. Open **Reports** in the
sidebar at `/admin/reports` or under your configured panel prefix. Both
embedded clients render the built-in `Flint/Info` page.

`reports.Cache.Register` calls `Registrar.CacheStore` with Laravel's
`cache.NewMemoryStore()`. Its contents are local to each process and disappear
on restart. `CACHE_STORE` selects the application-wide default. The handler
uses `cache.Remember(r, ...)` so the request carries the host's configured
cache into the module.

## Switch off either piece

- Set `CACHE_STORE=discard` to recompute the summary on each visit. You can
  now remove `reports.Cache{}`. Selecting `reports` without registering its
  package causes Laravel to reject the configuration at startup.
- Remove `reports.Module(loadSummary)` to remove the page and its link.
  Other parts of the application can keep using the cache.

[reports_test.go](reports_test.go) checks both switches, denied access, and
the values observable through Laravel's `client.Context()` after a page visit.
It also combines two pages that use `flint.InfoPage` and registers the store
through `Module.Package` when the report owns the cache installation.
