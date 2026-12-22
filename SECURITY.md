# Security Policy

## Supported versions

| Version | Supported |
| --- | --- |
| `v1.0.x` (and `v1.0.0-rc.2` release candidate) | Yes |
| Earlier development snapshots | No |

## Reporting a vulnerability

Please keep technical details private until a fix is released.

1. Preferred: open a private advisory on the [GitHub Security Advisories page](https://github.com/assurrussa/flint/security/advisories/new) using **Report a vulnerability**.
2. Alternative: if GitHub Advisories are unavailable, open a minimal issue titled `Private security reporting channel request` with no vulnerability details and wait for a private email/channel from the maintainer.

Never include affected endpoints, reproduction steps, credentials, tokens, connection strings or production data in a public issue or pull request.

### What to include in your private report

- Flint commit or version tag, Go version and client (`react` or `vue`).
- Enabled modules, login mode (host login vs `IndependentAuth`), and optional adapters.
- Required permissions/roles, expected vs observed behavior, and a minimal synthetic reproduction.

We aim to acknowledge reports within 48 hours and coordinate disclosure once a patch is verified. See the [version matrix and release process](maintainers/releasing.md) for core and separately versioned integration modules.
