# Standalone DataGrid CRUD

From the repository root, run:

```sh
go run ./examples/datagrid-crud
```

Open http://127.0.0.1:8000. Set `DATAGRID_DEMO_PORT` to use another local
port. This example binds to loopback and accepts only its literal host.
Use it with synthetic data, not as a deployable authenticated app.

The demo installs no Flint panel, needs no external database or Node build,
and uses a new SQLite database in memory each time. Search the catalog, sort
by price, filter for Archived status, or create a fourth product to try
pagination. Edit an item, move an active product to Trash, restore it, or use
the separate confirmation to permanently delete it. Archival does not set
`deleted_at`; the example protects archived items from trashing.

- `Product` is an ordinary Laravel Go Active Record. The two DataGrid sources
  scope by `deleted_at IS NULL` or `IS NOT NULL` before filtering and counting.
- Row callbacks project visible actions. Each mutation reloads the record in
  a transaction and checks the same rule. Forms use Laravel's CSRF token.
- Laravel's normal `Created`, `Updated`, and `Deleted` listeners report the
  latest committed model event. Moving to trash and restoring are updates;
  only permanent deletion emits `Deleted`.
- The Go source and action projection are framework-neutral; this host uses
  an HTML template to keep startup to one command. The independent React and
  Vue grid renderers have their own [examples](../../ui/testdata/datagrid).

```sh
go test -count=1 -v ./examples/datagrid-crud
```
