# Admin migration roadmap

Move one staff workflow at a time. Start with the existing route, the people
who use it, the data they can see and the operation they need to finish.
Keep business tables, legacy identifiers and staff policies in the application.
Use a small example in the [Starter](../examples/starter) to demonstrate a
reusable capability on both embedded clients.

## Available in this checkout

| Priority | Staff workflow | Flint support | Acceptance check |
| --- | --- | --- | --- |
| P0 | Edit a record held outside the panel database | [Resource connection](resource-forms.md#use-a-separate-database-for-ordinary-forms) | Give both databases a row with the same ID and revision. A scope that switches pools must fail before returning the other row in the list, form or export. |
| P1 | Update personal details alongside the display name | [Profile editor](admin-auth.md#add-fields-to-the-current-users-profile) | In both login modes, save and clear an optional field, reload, then verify a second account stayed unchanged. Reject a submitted account ID. |
| P1 | Refine a saved search without rebuilding it | [Individual filters](datagrid.md#remove-one-active-filter) | Remove one condition with the keyboard. Keep search, remaining conditions and sort. Back restores the previous selection. |
| P1 | Open a catalogue in the right context and act on the selected parent | [List defaults and scope](datagrid.md#defaults-and-context-for-model-lists) and [heading action](resource-actions.md#add-an-action-to-the-list-heading) | Check list, count and export against the same permitted rows. Open the target directly and verify its own authorization. |
| P2 | Find related screens in a large menu | [Resource navigation](navigation-dashboard.md#place-resources-in-the-sidebar) | Check group order, hidden detail pages, breadcrumbs and an inaccessible parent under a custom prefix. |
| P2 | Remove or restore one business record | [Explicit delete and restore](resource-forms.md#use-a-separate-database-for-ordinary-forms) | Check stale revisions, separate permissions, rollback after a failed hook and unchanged panel data. Bulk writes remain unavailable on this connection. |
| P2 | Apply existing employee rights | [External staff example](access.md#share-one-employee-lookup-per-http-request) | Reuse an employee lookup within one request. Revoke a grant and deny the next request. A directory outage must not grant access. |

## Further work

**P2 · Editing someone else's profile.** Treat this as a separate directory
operation. Establish which fields a manager may see and modify, which staff
they may manage and how the host authorizes each target. Keep self-service
bound to the session. Test direct requests after permission revocation, stale
writes and an audit trail that distinguishes actor from target without
recording private values. Changes to roles and credentials keep their own
policies.

**P3 · Additional profile controls and sections.** Start with a real field
that the current single-line editor cannot express. Specify its storage
type, how an operator clears it, localization and validation. Exercise a
stock and a customized client in both React and Vue before expanding the SDK.

For each migration, record the old operation and its expected outcome, add
the smallest reusable example, then verify that disabling the feature keeps
existing accounts, business data and the original panel behavior intact.
