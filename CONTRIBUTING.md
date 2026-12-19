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

## Check the documentation

Use Node 24, Go from `go.mod` and Python 3. From the repository root, run
`make deps docs-deps browser-install` once, followed by `make docs-check`.
This runs the same guide and example checks as the pull request workflow.

| Check | What it covers |
| --- | --- |
| `make docs-check-links` | Navigation, local files, Markdown fragments, source line ranges, image descriptions, Context7 coverage, code syntax, command names and referenced Go and SDK exports |
| `make docs-check-api` | Regeneration in memory from Go, TypeScript and the SDK archives |
| `make docs-test-examples` | Go page, policy, resource and CLI tests, type checking, production builds and Chromium interactions on both clients |
| `make docs-test-site` | Build the current and archived manuals, check internal links and exercise the website in Chromium |
| `make docs-test-install` | Published Go module, independent and host sign-in, permissions, integration modules and SDK builds in a clean consumer |
| `make test-first-login` | The same login scenarios from the local Git commit, including changes awaiting publication |

The last two checks need Docker with `docker pull postgres:17-alpine`,
Chromium and network access. The publication workflow runs the public
consumer on `main` and on manual runs. A pull request can test a proposed
installation revision locally before changing the guide.

### Preview the site

Run `make docs-preview` and follow the local link ending in `/flint/`.
The build uses `docs/index.md` and the public Go package list as its
navigation. It serves local search, a working React and Vue example,
one Markdown download per page, `llms.txt` and `llms-full.txt`.
The panel and its consumers have no dependency on the site toolchain.

Run `make docs-test-site` before submitting site changes. Set
`FLINT_REPORT_DIR` to an empty output directory to keep English screenshots.
For WebKit, install its Playwright browser from `examples/starter/web`
and run `npm --prefix site test -- --webkit` after a build.
The Documentation workflow publishes the checked site from `main` to
[GitHub Pages](https://assurrussa.github.io/flint/). To compare a published
build with the same local commit, run `npm --prefix site test -- --published`.

### Add a documentation version

`Main` follows the current checkout. Each entry in `site/versions.json`
adds a separate edition under `/flint/<key>/`. Use a short unique URL key,
the label readers should see, and the full 40-character Git commit of
the **manual**. The installation guide at that commit determines the
**package** version. The initial preview is a pre-release, without a tag.

Use a full clone or fetch the listed revisions before building. The site
reads each edition from `git archive`, including its own examples and SDKs.
The current build scripts render both editions. Keep published revisions
fixed so that older links and copyable installation commands stay useful.
Review the version picker, search, examples and the archive's `manual.json`
when adding an edition.

### Keep working examples in sync

Place a marker immediately before a fenced block to compare it with a
whole file or named top-level Go declarations. Use a path from the
repository root and separate declarations with ` | ` in display order.
Close each selected declaration with an unindented `}`. The checker
converts leading Go tabs to four spaces.

```md
<!-- source: testdata/docs/office/posts.go | func Posts -->
```

See [the grid example](docs/grids.md) and [the two client examples](docs/components.md).
The markers guard against editing the guide without changing its runnable
fixture. Add the fixture's test to `docs-test-examples`. A fragment without
a marker may depend on the surrounding guide. The checker looks up known
package names and named SDK imports in these fragments. It cannot infer
host types or verify an application's business rules.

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
