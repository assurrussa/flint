## Summary

- What changed and why?
- Link related issues (e.g. `Closes #123`).

## Compatibility & Security

- [ ] Public Go / SDK API changes are backward-compatible or documented in `CHANGELOG.md`.
- [ ] Authorization, record scoping, and direct-URL checks remain fail-closed.
- [ ] Disabled optional modules expose no routes and keep stored data intact.

## Verification

List the checks actually run and note any skipped checks:

- [ ] `make check-fast`
- [ ] `make vet fmt-check lint`
- [ ] `make test`
- [ ] `make ui-build && make ui-check-generated` (if UI changed)
- [ ] Browser / accessibility / SQL checks (specify which)

## Screenshots (for visible UI changes)

Attach English light/dark or before/after screenshots where applicable.
