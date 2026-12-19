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

## Write a guide

Each public guide has one entry in the [documentation contents](docs/index.md).
Use a second-level heading for a section and one Markdown link per list item.
Keep the order you would teach to someone adding Flint to an existing app.
For integration packages, link the package README directly.

- Start with the outcome and prerequisites. Show the smallest working change
  first, then the policy, failure cases and extension points.
- Give each example a descriptive heading. Name the file or enclosing function,
  label the code fence, and identify any application-owned dependencies.
  Include a link to runnable code when a snippet only shows part of it.
- State which work belongs to Laravel, the host and Flint. Explain how to
  check both allowed and denied requests. Test shared screens on both clients.
- Keep prose, examples and reference material in Markdown. Use relative links
  to checked-in files so a guide works on GitHub and in the site build.
  Write new guides in English. Use real versions and mark pre-release APIs.
- Run `make docs-test-install` after changing the installation revision or
  entry point. Review `context7.json` when adding or retiring a guide.
  Historical releases, internal plans and performance reports stay below.

## Update the API reference

Run `make docs-api` with Go and the UI dependencies installed. Commit
the changed Markdown under `reference/`. The generator reads the Go packages
and both SDKs. Edit their source comments to explain behavior. Keep detailed
examples in the [Go](docs/go-api.md) and [SDK](docs/sdk.md) guides.
`make docs-check-api` compares the generated reference with the working tree
without rewriting it. Review changes to the API compatibility baseline
separately.

## Maintainer notes

- [Admin migration roadmap](docs/admin-roadmap.md)
- [API compatibility](docs/api-compatibility.md)
- [Measuring bulk history](docs/bulk-audit-study.md)
- [Profile Flint locally](docs/client-profile.md)
- [Test a consumer upgrade](docs/consumer-upgrade.md)
- [План выпуска Flint v1.0.0](docs/flint-v1-plan.md)
- [Проверка интеграций Flint](docs/integrations-release.md)
- [Verify a Flint release](docs/releasing.md)
- [Capture the Starter screenshots](docs/screenshots.md)
- [Resumable upload settings and authorization](docs/upload-boundary.md)
- [Flint interface acceptance](docs/ux-review.md)
- [Phase 7 module extraction](docs/walkthrough.md)
