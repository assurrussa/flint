# Contributing to Flint

Flint is an optional admin panel for Laravel Go. The host application owns
its models, authentication, and business policies. Flint renders the actions
the server allows; React and Vue should not duplicate authorization.

## Run locally

Use the Go version in [go.mod](go.mod). The minimal demo needs no separate
frontend build:

```sh
make minimal-react
# Or use Vue:
make minimal-vue
```

Open the local URL printed in the terminal. Use the
[resource example](examples/laravel-resource) for model-backed tables and forms,
or the [full starter](examples/starter) for independent accounts and workflows.
The [standalone DataGrid example](examples/datagrid-crud) runs without the panel.

## Submit a change

1. Keep each PR focused. Explain the user-visible behavior, how to reproduce it,
   and the compatibility impact. Discuss new public APIs before large changes.
2. Add a regression test for a fix or a user-flow test for a new feature.
   Check both React and Vue for UI changes. For storage changes, check SQLite,
   PostgreSQL and MySQL using disposable databases.
3. Follow the [build and check instructions](README.md#build-and-check-flint).
   Run `make ui-build` after frontend changes and `make check` before review.
   List what actually passed, and disclose skipped checks.

Check the [release guide](docs/releasing.md) for versioned installs and recovery
rehearsals. [Report potential security vulnerabilities privately](SECURITY.md).
