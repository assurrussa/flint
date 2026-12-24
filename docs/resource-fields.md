# Resource fields and presentation

Set up [a model-backed resource](resources.md) first. Choose the field
for each value and use `fields.Editable()` to include the control on a form.
The server checks the resource's policy and write rules on every save.

| What you want to change | Use |
| --- | --- |
| Length, placeholders and help | [Text options](#text-length-and-help) |
| Initial values on create | [`fields.Initial`](#create-form-suggestions) |
| A fixed set of values | [Select or MultiSelect](#select-and-multiselect-fields) |
| A choice backed by a model | [BelongsTo or BelongsToMany](relation-forms.md) |
| The text or link shown on a list | [DisplayUsing](#format-the-list-value-of-an-existing-field) or [LinkUsing](#links-from-a-resource-field) |
| A photo, avatar or document | [Image, Avatar or File](resource-files.md) |
| An article or HTML source | [RichText or HTML](rich-text.md) |
| Per-role or per-record field visibility | [AuthorizeFields and AuthorizeRecordFields](organization-fields.md) |
| Where to open a record | [Page, modal or drawer](#resource-presentation) |

## Text length and help

For an editable string column, declare its limit once. The server checks
the submitted text in Unicode code points. Spaces count and a combined
emoji can use several code points. Choose how editors handle excess input.

```go
summary := fields.Textarea("summary", "Annotation", fields.Editable(),
    fields.Placeholder("Describe the product"),
    fields.MaxLength(300, fields.SoftLimit), fields.Counter(),
    fields.Tooltip("Shown in the product list"))
```

`fields.SoftLimit` keeps an overlong draft visible and tells the editor
how much to remove. `fields.StrictLimit` rejects an overlong paste as a
whole. An existing value over the limit can still be shortened. Omit
`fields.Counter()` to hide the remaining count while keeping validation.
Omit `fields.MaxLength` for an unrestricted field. Zero is invalid.

Use `fields.Tooltip("View")` for shared help or compute a label for the
authorized row. Supply plain text the viewer may read. A tooltip travels
to the browser even when the user never opens it.

```go
price := fields.Integer("price", "Price",
    fields.TooltipUsing(func(row models.Product) string {
        return row.PublicTariffLabel
    }))
```

The callback here uses a host-defined public label. Keep confidential
attributes out of it. The same declaration works in React and Vue.
See also [translated fields](translations.md) and
[standalone forms](standalone-forms.md).

## Create form suggestions

Use `fields.Initial` to suggest an editable value when someone opens a new
record. The [starter category](../examples/starter/bootstrap/app.go) starts
with [**Enabled** checked](starter-category-create-react.png).

```go
fields.Boolean("enabled", "Enabled", fields.Editable(), fields.Initial(true))
fields.Select("size", "Size", sizes, fields.Editable(), fields.Initial("M"))
fields.MultiSelect("sizes", "Available sizes", sizes, fields.Editable(),
    fields.Initial([]string{"S", "M"}))
```

Text and Textarea accept strings, Boolean accepts booleans, and Integer
accepts signed integers that fit the mapped column. Select takes a declared
choice key and MultiSelect takes a slice of distinct keys. Flint checks the
declaration when it registers the resource. Only fields writable on create
can specify suggestions. Uploads, RichText and custom scalar decoders are
unsupported.

The form submits its displayed values, including a user's explicit `false`,
`0` or cleared selection. An untouched suggestion does not mark the form as
modified. Opening an edit form still reads the stored record. A direct create
request that omits a field retains the application's usual validation and
write behavior.

For a native relation, use `fields.InitialFromFilter("post-id")` on the
`flint.BelongsTo` declaration. The [starter attachment resource](../examples/starter/bootstrap/message_attachments.go)
declares an integer `post-id` filter. Opening **Attach a file** from a filtered
list [preselects the post](starter-attachment-create-vue.png). The named filter must
exist and match the relation key's type. Only the declared filter supplies
a candidate. The same scoped query supplies the choices and, when necessary,
fetches the selected post beyond the first 50. An unavailable post is left
unselected. The writer checks the chosen relation again on save.

## Select and MultiSelect fields

Declare the choices once on a resource field, in the order they should appear:

```go
sizes := []resource.Choice{
    {Value: "S", Label: "Small"},
    {Value: "M", Label: "Medium"},
    {Value: "L", Label: "Large"},
}
fields.Select("size", "Default size", sizes, fields.Editable())
fields.MultiSelect("sizes", "Available sizes", sizes, fields.Editable())
```

MultiSelect shows removable selections and a **Clear all** button. Use the
plain list for a few values. Add `fields.LocalChoices()` to search the
supplied labels. For a large catalog, use [a scoped relationship](relation-forms.md)
with `fields.SearchChoicesBy("name")`. Fixed choices need no endpoints or draft store.

Use a string for Select and Laravel's `db.JSON[[]string]` backed by a JSON
column for MultiSelect. Use pointer fields for nullable columns. The table
shows labels; the form and model use the stored keys. An empty selection
saves an empty array for an optional MultiSelect. Submitted values must be
configured keys and cannot contain duplicates. A retired key already in
storage remains readable and is preserved when the field is omitted from an
update; to change the selection, remove retired keys before saving. Choice
filtering is unavailable for these field types. Use [BelongsToMany](relation-forms.md) for a join table. Inline editing supports single-select fields. Use matching Flint server and client SDK versions.

## Format the list value of an existing field

Use `fields.DisplayUsing` on a readable field. For example, the product
model can provide an ordinary Go method that combines its name and its loaded
category. Configure the same field that the form already uses:

```go
fields.Text("name", "Name", fields.Editable(), fields.Sortable(),
    fields.DisplayUsing(Product.NameWithCategory))
```

Flint calls the method with the model after Laravel has loaded the page and
its configured relationships. It does not initiate another load. The method
should handle a nil relation, which may be missing or outside the allowed
scope. The returned string replaces the displayed value in the list. For an
image or avatar, return an image URL. The form, writes, sorting and filtering
still use the original mapped column.

For example, a boolean field can show a label in the list and still use a
checkbox in the form:

```go
fields.Boolean("active", "Active", fields.Editable(), fields.Filterable(),
    fields.DisplayUsing(func(product Product) string {
        if product.Active {
            return "Published"
        }
        return "Draft"
    }))
```

## Links from a resource field

Use `fields.LinkUsing` to turn an existing scalar label into a link on the
resource list and in the stock record preview. Return a site-relative path only
after the host has authorized the destination; an empty path leaves the label
as text. When linking to a read-only record, opt the target resource into
`DirectView` and link to its `/{id}/view` document. The document rechecks the
target resource's normal read policy and scope. Use the request's panel base
for links that also appear in role preview.

For a field such as a company's website, explicitly choose
`fields.ExternalLinkUsing` instead. It accepts absolute HTTPS URLs only,
without credentials. Invalid or empty values stay plain text. An opted-in
link works on both the list and the stock preview, preserves its query and
fragment, and navigates in the same tab without sending the panel referrer.
`LinkUsing` remains same-origin; existing declarations do not change. The
host decides whether the reader may see the destination.

## Resource presentation

See [resource form layouts](resource-forms.md) for operation-specific tabs
and sections, conditional fields, inline editing and creating a copy.

Set `Presentation` on a `flint.Resource[T]` to choose how its actions open.
With no configuration, View opens a modal and Create and Edit open full pages.
View also supports `resource.Drawer`. Create and Edit each accept
`resource.FullPage`, `resource.Modal` or `resource.Drawer`.

For long notes or article bodies, opt in to loading a live record's detail
when it opens. Declare a version column and keep the heavy fields off the
index. All writers must advance that version on every change.

```go
Concurrency: resource.Concurrency{RevisionColumn: "revision"},
Fields: []flint.Field{
    fields.Text("name", "Name"),
    fields.Textarea("note", "Note", fields.HideOnIndex()),
},
Presentation: resource.Presentation{LazyDetail: true},
```

The web list omits detail-only values and links. **View** fetches a fresh
projection on each opening, including direct views and custom detail slots.
The server reads from the resource writer, reapplies the scope and policies,
and checks the viewer and revision against the list. An obsolete snapshot
requires refreshing the list. Transient failures offer a retry. Attachments
and repeaters retain their own loading rules. The trash list, standalone
grid and public Go list API retain their normal behavior. The model query
still reads and formats the full row. This reduces transferred HTML and JSON. Keep the default eager detail for small records.
Fields also required for editing or bulk actions may be present as separate
inputs. Use field read permissions for confidentiality.

Rebuild older custom clients before enabling this option. Try it with
`FLINT_DEMO_LAZY_ORDERS=true` on the independent Starter.
See the [retry state on React](starter-order-retry-react.png) and
[loaded order on Vue](starter-order-detail-vue.png).
To compare sizes and local handler times for 25 records with 4 KiB notes,
run `go test -count=1 -v ./internal/modules/crud -run TestDetailPayload`.

See the starter's [product drawer](starter-product-drawer-react.png),
[creation dialog](starter-product-create-vue.png) and
[full-page editor](starter-product-edit-react.png). The photo in these
examples was uploaded through the form. The seed data has no product images.

The [starter catalog](../examples/starter/bootstrap/catalog.go) groups the
product fields separately from the seller picker. For a resource with a
text field, an image upload and a `BelongsTo` picker, the configuration can
look like this.

```go
products.Presentation = resource.Presentation{
    View: resource.Drawer, Create: resource.Modal, Edit: resource.FullPage,
    TitleField: "name", PreviewField: "photo",
    Tabs: []resource.FormTab{
        {Key: "product", Title: "Product", Titles: map[string]string{"ru": "Товар"},
            Fields: []string{"name", "photo"}},
        {Key: "relations", Title: "Relations", Titles: map[string]string{"ru": "Связи"},
            Fields: []string{"seller"}},
    },
}
```

Tab names and groups belong to the host. Each key must be unique and each
tab needs a title and at least one declared field. Unknown or repeated fields
fail registration. Use public field keys, including the key of an editable
relationship. Omit optional fields from this declaration when the host disables
them. A title must refer to readable text and a preview to a readable image
upload, both visible in the record detail.

React and Vue group the controls available for the current operation. Unassigned
controls appear first under General. Empty groups disappear, and a single group
needs no tab bar. Switching tabs preserves the draft and file selections. Save
validates the whole form and brings the first invalid field into view. Tabs
use the existing relationship operations and write policy.

Opening a modal or drawer from the list visits the normal form URL. Following
that URL directly or reloading it opens a full page. On small screens dialogs
fill the viewport. Closing a changed form prompts before discarding the draft.
Save, delete and cancel use the same [return link](datagrid.md#returning-from-a-resource-form)
as a full page. Rebuild custom React and Vue clients with the matching SDK to
use the optional `ResourcePresentation`, `FormSurface` and `FormTab` types.

## Structured fields, lazy editors and custom cells

Flint includes built-in Go builders and matching React/Vue controls for common
structured fields:

- **Key-value pairs (`fields.KeyValue`)** — edit flat `map[string]string` maps
  with optional `fields.MaxPairs`, `fields.KeyValueLabels` and `fields.KeyValuePlaceholders`.
- **Hex colors (`fields.Color`)** — normalized `#rrggbb` swatch picker with
  server-side hex validation.
- **Markdown (`fields.Markdown`) and Code (`fields.Code`)** — lazy-loaded
  editors (0 KB added to cold list/form bundles until rendered) with
  `fields.CodeLanguage`, `fields.CodeLineNumbers` and `fields.CodeRows`.
- **JSON arrays (`fields.JSONRepeater`)** — edit structured sub-objects stored
  in a single JSON column with `fields.MinItems`, `fields.MaxItems` and
  `fields.RepeaterReorderable`.
- **Inline tags (`fields.Tags`)** — free-form string chips stored as JSON arrays
  with `fields.TagSuggestions` and `fields.MaxTagLength`.

```go
extraFields := []flint.Field{
    fields.Color("accent", "Brand color", fields.Editable()),
    fields.KeyValue("meta", "Metadata", fields.Editable(), fields.MaxPairs(20)),
    fields.Markdown("notes", "Release notes", fields.Editable()),
    fields.Code("template", "HTML template", fields.Editable(), fields.CodeLanguage("html")),
    fields.Tags("labels", "Labels", fields.Editable(), fields.TagSuggestions("urgent", "vip")),
}
```

To customize how a column renders in the index table or detail view with a
React/Vue component instead of plain text, declare `fields.IndexComponent("app.cell.status")`
or `fields.DisplayComponent("app.cell.status")` (auto-discovered from `cells/`).
For multi-value list filtering over SQL `WHERE IN`, combine `fields.FilterMultiSelect()`
or `crud.In("status", ...)` on your resource filters. Conditional visibility via
`resource.When` supports `Equals`, `NotEqual`, `In`, `NotIn`, `Empty` and `NotEmpty`.
