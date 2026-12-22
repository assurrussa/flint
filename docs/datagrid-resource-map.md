# DataGrid resource map

A model-backed resource declares its fields and server-side policy once. Use
the same DataGrid for a resource index or a standalone page with its own source.

| Area | Flint interface | Implementation status |
| --- | --- | --- |
| Resource registration | `flint.Model` with a typed `flint.Resource[T]`, installed through `flint.CRUD`. | The resource gets an index, a row view and CRUD forms without separate client pages. Define scope and policy explicitly. |
| [Reactive forms](reactive-forms.md) | `ModelOptions.Reactive`, `ModelOptions.Repeaters`, `resource.All` and `resource.Any`. | The [orders scenario](../examples/starter/web/tests/orders.spec.js) covers seller-dependent choices, order totals, editable rows and a nested order editor in React and Vue. |
| Field declarations | `fields.Text`, `fields.Textarea`, `fields.Boolean`, `fields.Integer`. | These helpers emit the existing field contract. Fields are read-only unless declared `Editable()`; editing a field does not grant permission to write. |
| [Create form suggestions](resource-fields.md#create-form-suggestions) | `fields.Initial(value)` for scalar and static choice fields, `fields.InitialFromFilter(key)` on a native belongs-to field. | React and Vue display editable suggestions. A direct request may still omit the field under the original write rules. |
| Validation | `fields.Required()`, `ModelOptions.ValidateCreate` and `ValidateUpdate`. | Run Laravel Go rules on the candidate model before a write. |
| Presentation and sorting | `fields.HideOnIndex()`, `HideOnDetail()`, `Filterable()` and `Sortable()`. | The table and detail can show different subsets of the readable fields. |
| Filters | `ModelOptions.Filters`, with typed `crud.Scope` and `crud.Toggle` callbacks for custom conditions, or `fields.ToggleFilter` for an existing boolean field. | Filter predicates are applied on the server without widening the resource's scope. |
| Search | `SearchColumns` on the standalone Laravel model adapter, `fields.Searchable()` or `crud.Search` on a resource. | Resource search uses declared fields or a host scope. See [list search and relation filters](datagrid.md#list-search-and-relation-filters). |
| Row actions | [`flint.Action` and `flint.FormAction`](resource-actions.md) cover row, detail and selection commands in `ModelOptions.Actions`. A standalone grid uses `datagrid.Action[T].Visible`. | The resource checks update permission and the action policy again on the locked record. Standalone handlers enforce their own policies. |
| Relationships | [Laravel Go model relationships](https://laravel.com/go/docs/model-relationships) and explicit model loading. | A scoped native belongs-to selector supports batched labels and opt-in server-side search with `fields.SearchChoicesBy`. See [native belongs-to fields](relation-forms.md#native-belongs-to-fields). |
| Authorization | `ModelOptions.Scope` and `Authorize`. | The server scopes records and enforces operation-specific policies. UI visibility never grants write access. |
| [List and form navigation](datagrid.md#returning-from-a-resource-form) | `datagrid.Pagination`, list query, scoped create and edit links. | Save, delete and cancel return to a fresh selection, including page size and page or cursor. Appended batches and scroll position are not restored. |
| [Resource presentation](resource-fields.md#resource-presentation) | `resource.Presentation` and `resource.FormTab` on a model resource. | The [starter browser tests](../examples/starter/web/tests/administrator-directory.spec.js) exercise dialogs, drawers, full pages, tab validation and draft files in React and Vue. Each tab uses existing fields and policies. |
| Resource lifecycle | Native model loading and transactional `AfterWrite`. | The host owns domain effects and retention. |

The [starter's Category declaration](../examples/starter/bootstrap/app.go)
uses these field helpers without changing its model, filters, authorization or
transaction hook. See [DataGrid acceptance](datagrid.md#resource-acceptance)
for the expected behavior in React and Vue.

The built-in administrator directory selects the DataGrid page only when
the loaded SDK advertises it. Clients that declare only the base directory page keep the
original read-only directory and its complete list of live accounts until they are rebuilt. The current
page searches and paginates on the server; permissions and assigned scopes
are unchanged. Search treats SQL wildcard characters as ordinary text. Case folding follows
the database; bare SQLite does not fold non-ASCII names.

## Validate a resource and add a row action

A resource can use the application's [Laravel Go validation rules](https://laravel.com/go/docs/validation#validating-data-without-a-request)
without replacing the model writer. In an existing article resource, use a rule
for the title at creation and an additional rule when publishing.

```go
options.ValidateCreate = func(ctx context.Context, article Article) (validation.Errors, error) {
    return validation.Validate(ctx, &article, rule.Field(&article.Title, rule.Required, rule.Max(150)))
}
options.ValidateUpdate = func(ctx context.Context, article Article) (validation.Errors, error) {
    return validation.Validate(ctx, &article,
        rule.Field(&article.Title, rule.Required, rule.Max(150)),
        rule.Field(&article.Summary, rule.When(article.Published, rule.Required)),
    )
}

options.Actions = []flint.RecordAction[Article]{
    flint.Action[Article]("publish", "Publish").
        Authorize(func(ctx context.Context, article Article) error {
            if article.Published {
                return resource.ErrForbidden
            }
            return policies.Publish(ctx, article)
        }).
        Writes("published").
        Handle(func(context.Context, Article) (map[string]any, error) {
            return map[string]any{"published": true}, nil
        }),
}
```

Import `go.laravel.com/validation`, `go.laravel.com/validation/rule` and
`github.com/assurrussa/flint/resource`. A validation error can identify an
editable field by its public key, mapped column, or the JSON name of a direct
model field (its Go name by default). Each hook runs in the write transaction. The
update hook sees the full candidate including existing values for omitted fields.
Flint returns the first message for each editable field and a form error for
unknown keys. A failure to run validation aborts the transaction.

The publish example requires an editable boolean `published`, a revision column
and the standard model writer. The action supplies values by public field key.
The client sends only the displayed revision. Use the same update policy that
guards the underlying fields in an ordinary edit. The action policy restricts
the shortcut itself. Place domain rules that apply to every write in the
model or validation hook. Keep callbacks free of side effects and use
`AfterWrite` for transactional work.

From a trusted host handler with a verified principal, use
`flint.From(ctx).Records().RunAction(ctx, "articles", id, "publish", resource.ActionCommand{Revision: revision})`.
This follows the same scope, update policy, action policy and version check
as the browser. Use `errors.As` with `*resource.ValidationError` to inspect
the same field messages as the HTTP 422 response.

Use `fields.HideOnIndex()` on a long description to show it only in the detail,
or `fields.HideOnDetail()` on a short table-only label. The index and detail
share their response data. These options control presentation. Set `Read` to
false to exclude a field from the read projection. Rebuild custom clients
with the current SDK to display these controls.

## Laravel Go model lifecycle

The default Laravel-backed CRUD persists through the framework's
`model.Create`, `model.Update`, and `model.Delete`. A host can implement the
model hooks and register native `Created[T]`, `Updated[T]`, and `Deleted[T]`
listeners. Unchanged, rejected, or rolled-back writes do not reach ordinary
post-commit listeners. A host-supplied write callback owns its lifecycle;
bulk SQL on a builder is not equivalent to a model write.

Use `laravel.Listen` for work after commit and `laravel.ListenQueued` for
native queue handoff. Neither makes the domain commit and successful handoff
one atomic operation: a crash or queue outage after commit can lose delivery.
When the delivery is mandatory, persist an outbox intent in the same writer
transaction (for example via the resource's transactional `AfterWrite`),
and use a retrying worker and an idempotent consumer. Queue/outbox payloads
should contain only the identifiers and fields actually needed.
