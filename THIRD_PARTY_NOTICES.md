# Third-Party Notices

Flint's own source code is licensed under the [MIT License](LICENSE).
Embedded client builds, bundled typefaces, and Go/npm dependencies retain their
respective licenses.

## Embedded Frontend Dependencies

Prebuilt client bundles published in `github.com/assurrussa/flint-assets` (built
locally under `ui/dist/`) and the compiled npm SDK packages
(`@assurrussa/flint-{react,vue}{,-components}` under `ui/packages/`) bundle
or depend on the following open-source projects (see each build's generated
`third-party-notices.md` for exact license texts):

- **React & React DOM** — MIT License (Meta Platforms, Inc.)
- **Vue** — MIT License (Evan You and contributors)
- **Inertia.js (`@inertiajs/core`, `@inertiajs/react`, `@inertiajs/vue3`)** — MIT License (Jonathan Reinink / Laravel LLC)
- **TipTap & ProseMirror (`@tiptap/*`)** — MIT License (überdosis / Marijn Haverbeke and contributors)
- **tus-js-client** — MIT License (Transloadit / tus contributors)

## Bundled Typefaces

Self-hosted variable fonts ship under the SIL Open Font License 1.1:

- **Inter** — SIL Open Font License 1.1 ([`ui/src/shared/fonts/inter-OFL.txt`](ui/src/shared/fonts/inter-OFL.txt))
- **Manrope** — SIL Open Font License 1.1 ([`ui/src/shared/fonts/manrope-OFL.txt`](ui/src/shared/fonts/manrope-OFL.txt))
- **Fira Code** — SIL Open Font License 1.1 ([`ui/src/shared/fonts/fira-code-OFL.txt`](ui/src/shared/fonts/fira-code-OFL.txt))

## Go Module Dependencies

Go dependencies and optional integration modules are declared in [go.mod](go.mod)
and `integrations/*/go.mod`, and retain the licenses distributed in their
respective modules.
