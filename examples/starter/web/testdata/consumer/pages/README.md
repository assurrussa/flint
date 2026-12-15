# Build a panel from application pages

The [consumer](../custom_pages.go) keeps the starter's site and host login.
It replaces the panel module list with a sidebar, breadcrumbs, personal
notifications, menu badges and three application pages under `/office`.
No resource or grid registration is required.

- [Analytics](Analytics.tsx) ([Vue](Analytics.vue)) renders initial metrics,
  a chart and a list. Changing the period calls a protected JSON endpoint
  and cancels any outstanding request.
- [Reviews](Reviews/Index.tsx) ([Vue](Reviews/Index.vue)) renders the
  application's own moderation table. The [host model and handlers](../reviews.go)
  restrict access by role and team. Publishing a review and creating its
  personal notification share one database transaction.
- [Review details](Reviews/Show.tsx) ([Vue](Reviews/Show.vue)) uses the
  server's authorized parent link. The inbox resolves record links against
  the current viewer's permissions.

To use the client examples with an installed Flint application, prepare the
React or Vue client and copy this directory's `reports.ts`, `reports.css`
and matching `.tsx` or `.vue` files into its `pages/` directory, preserving
the `Reviews/` subdirectory. Use the generated Vite configuration with
`pagesDir: './pages'`. Rebuild the client and serve its `dist` via
`Config.ClientFS`. Adapt the Go declarations and model to your own host.

Run `make test-consumer` at the repository root to exercise both packaged
SDKs. The [browser tests](../../../tests/custom-pages.spec.js) run these
pages with the original generated scaffold before the consumer adds any
custom fields, slots or explicitly registered pages.
