# Hierarchical Choice (`TreePicker`)

Flint supports lazy hierarchical relation pickers for both `BelongsTo` and `BelongsToMany` relations using `fields.Tree(parentColumn, opts...)`.

## Go Declaration

```go
flint.BelongsTo[Category, Category](
    "parent", "Parent category", "parent",
    visibleCategories,
    func(c Category) string { return c.Name },
    fields.Editable(),
    fields.Tree("parent_id",
        fields.TreeOrderBy("sort_order"),
        fields.TreeSearchColumn("name"),
        fields.TreeMaxDepth(16),
    ),
)

flint.BelongsToMany[Team, Department](
    "departments", "Departments", "departments",
    visibleDepartments,
    func(d Department) string { return d.Name },
    fields.Editable(),
    fields.Tree("parent_id",
        fields.TreeLeafOnly(),
        fields.TreeOrderBy("sort_order"),
        fields.TreeSearchColumn("name"),
    ),
).AllowAttach(canAttach).AllowDetach(canDetach).Build()
```

## Security and Data Invariants

- **Scope isolation**: Every root, child, `hasChildren`, search, and ancestor-path query runs inside the relation's `Scope`. Requesting `?parent=<hidden>` returns `404 Not Found` and never leaks hidden descendants.
- **Cycle protection**: Ancestor traversal and self-referential `BelongsTo` updates enforce `MaxDepth` (default 16, max 32) and a visited set; selecting self or a descendant returns `422`.
- **`TreeLeafOnly()`**: Enforced both in the UI and inside the write transaction (`LockForUpdate`).
- **Explicit IDs**: Visual `indeterminate` state on a multi-select branch never auto-adds unselected or hidden children on save.
- **RolePreview**: Tree lookup routes are hidden and return `404`/`403` in read-only role preview.

## UI SDK v2

`<TreePicker>` is exported from `@assurrussa/flint-react` and `@assurrussa/flint-vue`, and `createTreePicker` (plus `buildVisibleTreeRows` and `selectedTreeIds`) from `@assurrussa/flint-react/controllers` and `@assurrussa/flint-vue/controllers`, with full WAI-ARIA `tree` keyboard navigation (`ArrowUp`/`ArrowDown`/`ArrowLeft`/`ArrowRight`, `Home`/`End`, `Enter`/`Space`, `Escape`).

For custom sources set `selectable: false` and an optional localized
`disabledReason` on a node. React and Vue render the reason as plain text.
An unavailable branch can still expand. Check submitted IDs on the server
and keep the calculation of automatic selections in the application.
