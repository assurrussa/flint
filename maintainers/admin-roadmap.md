# Admin migration roadmap

Start with an operation a member of staff needs to finish. Identify the
records they can read, the changes they can make and the effects that must
survive a retry. Keep business rules, existing identifiers, staff policies,
publishing and cache invalidation in the application.

## Available in this checkout

| Priority | Staff workflow | Flint support | Acceptance check |
| --- | --- | --- | --- |
| P0 | Work in a business database | [Resource connection](../docs/resource-forms.md#use-a-separate-database-for-ordinary-forms) | Give both databases the same IDs. Verify that lookups and writes use the selected pool, permissions use the calling app and a failed hook rolls back every change. |
| P1 | Sign in and edit personal details | [Independent or host login and profile fields](../docs/admin-auth.md#add-fields-to-the-current-users-profile) | Clear an optional field and reopen the form in both login modes. Protect a second account against a submitted ID or a stale session. |
| P1 | Apply external staff rights | [Request-scoped employee lookup](../docs/access.md#share-one-employee-lookup-per-http-request) | Revoke access between requests. A failed lookup must deny admission. |
| P1 | Remove one filter from a saved search | [Individual filters](../docs/datagrid-advanced.md#remove-one-active-filter), [defaults and context](../docs/datagrid-advanced.md#defaults-and-context-for-model-lists) | Remove one condition with the keyboard and keep the other filters, search and sort. Compare displayed rows, counts and exports. |
| P1 | Navigate between catalogs | [Resource groups](../docs/navigation.md#place-resources-in-the-sidebar) and [heading actions](../docs/actions-and-data.md#add-an-action-to-the-list-heading) | Check order, breadcrumbs and direct access to restricted destinations under a custom prefix. |
| P1 | Save a record and its links together | [Product collections](../examples/starter/README.md#build-a-product-collection) | Choose a seller and products, change the seller, correct selections, save and reopen. An invalid link must prevent the entire save. |
| P1 | Edit an existing table without adding a version column | [Training sessions and snapshots](../docs/relations.md#edit-without-a-revision-column) | Change only the instructors in a second tab. Keep the first draft and reject its stale save. |
| P1 | Search and select records on a custom page | [ChoicePicker for React and Vue](../docs/relations.md#use-the-picker-on-a-custom-page) | Resolve initial labels outside the first page. Check keyboard selection, limits and out-of-order responses using the packaged SDKs. |
| P1.5.1 | Build an application screen | [Pages and automatic registration](../docs/custom-pages.md) | Open a nested detail page under a custom prefix and verify the authorized parent link in React and Vue. |
| P1.5.2 | Refresh data or run an action | [Panel requests](../docs/custom-pages.md#connect-actions-to-the-shell) | Change an analytics period, publish a review and refresh a menu count. Reject direct calls after permission loss. |
| P1.5.3 | Follow up on important events | [Notification center](../docs/background-operations.md) | Retry delivery, restart the app and mark a snapshot read while another message arrives. Verify isolation by account and scope. |
| P1.5.4 | Build a panel without resources | [Independent consumer](../examples/starter/web/testdata/consumer/custom_pages.go) | Run `make test-consumer` against the packaged Go module and both SDKs. |
| P2 | Remove or restore an individual record | [Explicit delete and restore](../docs/resource-forms.md#use-a-separate-database-for-ordinary-forms) | Test stale revisions, separate grants and transaction rollback. |
| P2.1 | Save part of an existing form | [Independent sections](../docs/resource-forms.md#save-one-section-at-a-time) | Save shipping while keeping billing and order items in draft. Resolve a same-section conflict without replacing another editor's changes. |
| P2.2 | Run a resource action from a custom table | [Action forms in React and Vue](../docs/actions-and-data.md#use-an-action-on-a-custom-page) | Move three of five tickets and cancel an order in the packaged clients. Revoke a permission before submission. After a conflict, preserve the draft and confirm the refreshed set manually. |
| P2.3 | Edit a group of prices or shift limits | [BatchEdit](../docs/actions-and-data.md) | Correct an invalid cell, preview the changed rows, then change one revision in another session. A failed apply must leave every row untouched. |
| P2.3b | Run batch and record actions in a business database | [Single-pool writes](../docs/resource-forms.md#use-a-separate-database-for-ordinary-forms) | Give both databases the same IDs. Test a failing hook, bulk restore, a related record and a repeater. Verify that only the business database changes. |
| P2.4 | Delegate staff edits | [StaffProfiles](../docs/admin-invitations-and-profiles.md) | Switch the target or revoke the grant before submission. Check that the audit entry contains only the changed keys and identifying metadata. |
| P3.1 | Choose a category or department | [TreePicker](../docs/relations.md) | Search a scoped tree, hide an inaccessible ancestor and reject a cycle on a direct write. |
| P3.2 | Manage an ordered gallery | [Gallery](../docs/files-and-richtext.md) | Stage a file, change the cover and reopen the record. Reject stale revisions and retain the private bytes of removed items. |
| P3.3 | Display an existing event history | [External history](../docs/actions-and-data.md#external-history-source) | Page through authorized events. Check masked fields and prevent restoration from partial snapshots. |
| P3.4 | Edit typed personal or staff details | [Profile fields and sections](../docs/admin-invitations-and-profiles.md#typed-fields-sections-and-profilevalues) | Distinguish an omitted key, a cleared date, an empty string and a false checkbox in both clients. |

## Current extension work

| Use case | Implementation | Acceptance check |
| --- | --- | --- |
| Check a field before saving | [Native Precognition](../docs/reactive-and-precognition.md) | A successful check returns 204, a failed check returns 422, and neither writes a record. |
| Compose an editor outside CRUD | [Training desk](../docs/modules-and-slots.md#compose-a-work-page) | Save two sections independently and confirm publication against the previewed version. |
| Extend a list without owning its records | [Review module](../docs/modules-and-slots.md#extend-an-existing-module) | Recheck the host policy, scope and action with both SDKs. |
| Persist a standalone layout | [Workspace](../docs/datagrid-advanced.md#standalone-tables-on-custom-pages) | Deny unregistered keys and edits after losing page access. |
| Recover an invitation | [Laravel services](../docs/background-operations.md) | Verify lock release and a second isolated worker with the same table prefix. |

The [built-in importer](../docs/actions-and-data.md#use-a-business-database) keeps a
receipt in the business database. Run `make test-import-restart` to stop the
worker on either side of the business commit and verify that a retry
[publishes one result](../docs/background-operations.md#recovery-and-retention)
without applying the rows twice. A custom importer needs its own recovery
and load tests. The [bulk history study](bulk-audit-study.md) is experimental.
Keep specialist editors in the host until a second use case establishes
which behavior belongs in a shared component.

## Before migrating an application

1. Verify the host login, staff policy, resource scope and custom base path with a read-only list.
2. Enable one versioned write. Exercise a revoked grant, two editors and rollback from a failing hook on the application's database.
3. Enable optional modules individually. Verify the [module contracts](walkthrough.md) with the deployed client and exercise queue jobs across the upgrade. Disable each module and check that its routes disappear while stored data survives.

## How to evaluate a reusable change

Demonstrate it with two independent data models. Use ordinary Laravel Go
relationships and the public SDK. A change of business vocabulary or table
names should require only application configuration and policies. Exercise
React and Vue, unauthorized requests, cancellation, retries, rollback and
disabling the feature without deleting data. Use English for examples and
[public screenshots](screenshots.md). Keep localized checks separate.
