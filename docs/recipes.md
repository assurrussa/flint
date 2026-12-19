# Recipes for host applications

Choose the smallest integration that satisfies the screen. A panel can
mix any of these approaches under the same login, menu and layout.

## Publish posts in a blog

Keep the existing post model, request validation and publishing use cases.
Give authors an index and a form. Offer trash and restore as separate
commands with their own grants.

1. [Declare routes](standalone-forms.md#mount-a-module) for the four write operations.
2. [Scope the query](grids.md#page-a-laravel-query) to the current author before pagination.
3. [Validate requests](requests.md) and compare revisions before changing a row.
4. [Test the complete journey](standalone-forms.md#verify-the-post-lifecycle) with another author and a stale draft.

Use [formatted messages](../examples/starter/README.md#edit-a-formatted-message)
if the content needs the model-backed article editor and private attachments.
They are a separate use case from personal posts.

## Build a CRM contact screen

Start with the application's contact model and migrations. Use a resource
for ordinary fields, record views and lists. Keep account changes and
other commands that require special policies in their authoritative service.

1. Declare the readable and editable fields and [scope the list](native-scopes.md) to the organization.
2. Use [related records](relation-forms.md) to pick assigned staff. When a legacy join table has no revision, check [the snapshot approach](relation-forms.md#edit-without-a-revision-column).
3. Use a [delegated profile](staff-profiles.md) when staff can edit only specific profile fields.
4. Verify that a different organization cannot read a record, resolve its label or submit a change by ID.

## Manage a shop catalog

The [Laravel resource app](../examples/laravel-resource/README.md) owns
the schema. Trace the [product model](../examples/laravel-resource/models/product.go)
to its [resource definition](../examples/laravel-resource/admin/products.go).
Use native relationships for the category and the server policy for each
operation.

- [Assign a seller and several products](../examples/starter/README.md#build-a-product-collection).
- [Build an order](../examples/starter/README.md#build-an-order) with reactive line items.
- [Save one section](resource-forms.md#save-one-section-at-a-time) while keeping other edits in draft.
- [Review history](resource-history.md) before restoring a previous value.

## Add an operations dashboard

A dashboard can live in an existing site with no resource registrations.
[Install the shell](first-panel.md) and add [authorized metrics](dashboard.md).
Keep queue execution and workflow state with Laravel. The [queue monitor](queue-monitor.md)
and [workflow monitor](workflow-monitor.md) expose what operators can inspect.

## Reuse a feature in another application

Begin with a [module](modules.md#choose-what-a-module-owns) and give each
host control over its dependencies. The [catalog package](catalog-package.md)
shares one feature. The [back office example](backoffice.md) shares a
larger panel while leaving both sites in control of their own lifecycle.
Test a disabled feature with retained database rows before shipping.
