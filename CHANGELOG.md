# Flint changelog

## Unreleased

### Breaking changes

- [#264](https://github.com/assurrussa/flint/pull/264) requires an explicit
  `--auth` for `flint:make:page` and `flint:make:widget`. Scripts that omit
  the flag now stop before writing files. For the old panel-wide audience,
  change `flint:make:page Guide` to `flint:make:page Guide --auth=panel`
  and `flint:make:widget Stats` to `flint:make:widget Stats --auth=panel`.
  Choose `--auth=host` for a host policy or `--auth=rbac` for a registered
  Access permission. [Migration examples](docs/api-compatibility.md#page-and-widget-generators-before-v1)
  cover both clients. Existing generated files need no regeneration.

### Added

- Pages and widgets support `--client both`.
  [Resource generators](docs/resource-modules.md) support an existing
  model's `--revision-column` and a module with `--kind=resources`.
- The [installation guide](docs/installation.md) covers independent
  authentication, a host login and the initial Access grant.

### Fixed

- An AuthHub token rotation can finish after a browser disconnect within
  the verification deadline. If verification still fails, Flint logs the
  request ID and offers [sign-in recovery](docs/admin-auth.md#recover-from-an-unavailable-sso-session).
  Custom clients should rebuild with the matching SDK to show the new
  recovery actions. No database migration is required for these changes.
