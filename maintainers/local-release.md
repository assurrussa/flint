# Publish a verified release from macOS

GitHub Actions builds and tests the SDKs and standalone assets on version tags
and on manual dispatch. Only a maintainer running the local publication command
can publish through this procedure. The regular CI and manual documentation
workflow stay independent.

## Build or verify without credentials

For a local preview, install the UI dependencies and run
`make release-build VERSION=1.0.0-rc.3`. This builds the clients, packs the
four SDKs and tests the generated Go module. The preview requires no release
credentials. Use [the complete verification procedure](releasing.md#before-a-tag)
for release acceptance.

Keep the entire output directory of `make verify-release` in trusted storage,
including the report, verified module set, three patches and real processor
evidence. Use the same clean checkout, exact commit and built client files.
Set `REPORT` to the absolute path of the retained `report.json`. Inspect the
candidate patches and verify the local inputs again without publishing.

```sh
python3 -B scripts/local_release.py --version 1.0.0-rc.3 --report "$REPORT"
```

This checks the release evidence and snapshots the four reviewed archives
and standalone assets in a temporary directory. It does not read Keychain,
contact the registries or create release refs. A modified bundle, different
version or changed checkout requires fresh verification.

For stable promotion, also export `FLINT_RC_REPORT` with the absolute path of
the [published RC report](releasing.md#published-candidate-and-promotion).
Keep its evidence directory available for verification, publication and
every retry. `REPORT` still points to the local stable verification.

## Configure credentials once

1. Give the publishing account write access to `assurrussa/flint` and
   `assurrussa/flint-assets` on GitHub. Configure an HTTPS credential for
   `github.com` in macOS Keychain using [Git's osxkeychain helper](https://git-scm.com/docs/gitcredentials).
   The publisher selects that helper explicitly and disables terminal prompts.
   An empty `flint-assets` repository is supported. An existing repository must
   have a `main` branch for a new version. Reserve that branch for the
   generator. The publisher replaces the entire tree, including both
   client `dist/` directories. It requires the previous release tag at the
   tip of `main`, the matching release commit message and a generated module
   layout. Both the previous Actions message (`Release <tag>`) and the
   local message (`Release <tag> from <commit>`) are accepted. Unexpected
   paths outside the bundles, links, submodules and
   incomplete layouts stop publication before the first remote write. Each
   client needs its manifest, `app.js` and `style.css`.
2. Use an npm account allowed to publish to the `@assurrussa` scope. For the
   first release it must also be allowed to create the four packages. Create a
   [short-lived granular npm token](https://docs.npmjs.com/creating-and-viewing-access-tokens/)
   with the minimum write permissions needed for these packages. Check the
   scope and package policies for non-interactive publication. A policy requiring
   an interactive second factor can prevent token-based publication.
3. In Keychain Access, create a generic password with item name
   `flint.npmjs.org` and account `assurrussa`. Paste the npm token in its
   password field. Keep the value out of shell history, Make arguments,
   project configuration and GitHub Actions.

The script uses `security find-generic-password` to retrieve the token only
when npm uploads remain. Each npm process receives a temporary
[registry-scoped configuration](https://docs.npmjs.com/cli/v11/configuring-npm/npmrc/)
containing an environment variable reference. Only that process receives the
value. The publisher disables lifecycle scripts and
[npm logs](https://docs.npmjs.com/cli/v11/using-npm/logging/).

## Publish only after release approval

The following command writes public, immutable versions. Check the version,
commit, remote permissions and intended npm channel before running it.

```sh
make release-publish VERSION=1.0.0-rc.3 REPORT="$REPORT"
```

The publisher recreates the dependency-only commits in a temporary clone.
Their Git IDs and the three generated patch hashes must match the rehearsal.
The release uses the original core commit. The Starter patch stays with the
evidence for downstream installation. The script leaves the local checkout,
its tags and the main Flint branch untouched.

Before the first write, it checks remote refs and public npm metadata,
runs `npm whoami` if uploads remain, and performs a dry push of the pending
refs at each destination. For stable promotion, the latest remote RC tag
of core and each of the eight adapters must match the corresponding local
tag and resolve to the commit in the verified published RC report. Adapter
RC numbers can differ from core. Missing, moved or superseded RC tags stop
even a retry with all nine stable tags in place.

The Keychain account identifies the stored item.
An authenticated npm session may still lack rights to individual packages.
GitHub can also enforce extra checks on actual writes. Each Git group uses
an [atomic push](https://git-scm.com/docs/git-push#Documentation/git-push.txt---atomic).
The groups and registries can succeed independently. Run a single publisher
at a time, since npm channel checks and uploads are separate requests.

1. Publish core and Locks, then the six adapters depending directly on core,
   then MediaResizer. Verify public Go commit IDs and checksums before moving
   to the next group.
2. Publish the generated `flint-assets` tree to `main` and the exact core tag
   in one transaction. The first publication creates the initial commit.
3. Publish the [verified tarballs](https://docs.npmjs.com/cli/v11/commands/npm-publish/)
   for React, Vue and both component SDKs. RCs use `next`. Stable releases
   require promotion evidence and a matching stable module rehearsal and use
   `latest`. A rehearsal containing RC pins cannot authorize stable tags.

## Recover and verify

If a step fails, keep the same verification directory and checkout. Review
the failing service, permissions or registry propagation and retry the same
command. Any fetched tags must point to the exact rehearsed commits.
Matching tag targets, matching assets and npm versions with the same SHA-512
integrity are reused. Every retry checks for newer remote versions of core
and each adapter, even if all nine source tags already match. Before adding
a missing assets tag, the publisher also checks the tags of `flint-assets`
itself. A newer release there stops the update to `main`. Reusing a matching
assets tag leaves `main` untouched.

A newer npm channel is preserved. A missing package
version that would roll the channel back stops the run. Never force a tag
or republish a divergent version. Prepare and verify a new candidate if
the released bytes need to change.

After all uploads succeed, fetch the published tags and run
[published candidate checks](releasing.md#published-candidate-and-promotion)
on the exact tagged core commit. Local verification alone leaves external
installation unverified.
