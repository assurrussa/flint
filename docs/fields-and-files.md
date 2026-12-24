# Resource fields, translations and scopes


This chapter covers: [Resource fields](#resource-fields-and-presentation), [Translations](#translated-resource-fields), [Native scopes](#use-laravel-go-scopes-as-list-filters), [Resource links](#link-to-a-filtered-resource).


## Resource fields and presentation

Set up [a model-backed resource](resources.md) first. Choose the field
for each value and use `fields.Editable()` to include the control on a form.
The server checks the resource's policy and write rules on every save.

| What you want to change | Use |
| --- | --- |
| Length, placeholders and help | [Text options](#text-length-and-help) |
| Initial values on create | [`fields.Initial`](#create-form-suggestions) |
| A fixed set of values | [Select or MultiSelect](#select-and-multiselect-fields) |
| A choice backed by a model | [BelongsTo or BelongsToMany](relations.md) |
| The text or link shown on a list | [DisplayUsing](#format-the-list-value-of-an-existing-field) or [LinkUsing](#links-from-a-resource-field) |
| A photo, avatar or document | [Image, Avatar or File](files-and-richtext.md) |
| An article or HTML source | [RichText or HTML](files-and-richtext.md) |
| Per-role or per-record field visibility | [AuthorizeFields and AuthorizeRecordFields](organization-fields.md) |
| Create-only or update-only fields | `fields.CreateOnly()` / `fields.UpdateOnly()` |
| Where to open a record | [Page, modal or drawer](#resource-presentation) |

Use `fields.CreateOnly()` for fields editable only when creating a record (such
as an initial SKU or slug) and `fields.UpdateOnly()` for fields shown only on
edit forms. Flint enforces both flags fail-closed on the server across form
schemas, writes and independent sections. Embedded Go structs tagged with
`db:",embed"` map nested value-object columns using `<prefix>_<column>`.

### Text length and help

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
See also [translated fields](fields-and-files.md) and
[standalone forms](forms.md).

### Create form suggestions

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

### Select and MultiSelect fields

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
supplied labels. For a large catalog, use [a scoped relationship](relations.md)
with `fields.SearchChoicesBy("name")`. Fixed choices need no endpoints or draft store.

Use a string for Select and Laravel's `db.JSON[[]string]` backed by a JSON
column for MultiSelect. Use pointer fields for nullable columns. The table
shows labels; the form and model use the stored keys. An empty selection
saves an empty array for an optional MultiSelect. Submitted values must be
configured keys and cannot contain duplicates. A retired key already in
storage remains readable and is preserved when the field is omitted from an
update; to change the selection, remove retired keys before saving. Choice
filtering is unavailable for these field types. Use [BelongsToMany](relations.md) for a join table. Inline editing supports single-select fields. Use matching Flint server and client SDK versions.

### Format the list value of an existing field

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

### Links from a resource field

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

### Resource presentation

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
Save, delete and cancel use the same [return link](datagrid-advanced.md#returning-from-a-resource-form)
as a full page. Rebuild custom React and Vue clients with the matching SDK to
use the optional `ResourcePresentation`, `FormSurface` and `FormTab` types.

### Structured fields, lazy editors and custom cells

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


## Translated resource fields

An employee can use the panel in English while editing both Russian and
English product names. Configure the interface language once per panel.
Choose the stored languages separately for each model resource.

### Translate interface labels

Add `flint.Locale()` to the shell and run the host migrations to store
each employee's preference. Flint includes English and Russian. To choose
the default and translate application labels, pass
[`flint.LocaleOptions`](datagrid-advanced.md#switch-language-and-choose-light-or-dark-mode)
to the same module. Use the exact strings as keys in `Messages`. For a
regional code, Flint merges the base language messages first and then
applies any regional overrides.

On [Laravel Go v0.5.0](../go.mod), Flint integrates with the native
`go.laravel.com/lang` package so application JSON catalogs (`lang/ru.json`,
`lang/en.json`, and other locales) resolve resource titles, field labels,
tabs, sections, and navigation items automatically. Explicit keys in
`flint.LocaleOptions.Messages` take precedence over both `lang/*.json` and the
built-in English/Russian catalogs, and neither requires an external translation
provider.

### Store a second product name

The host owns the database migration and the Laravel model. In the
editable Starter catalog, the model has `Name` and `NameEnglish` string
fields. The [migration](../examples/starter/database/migrations/migrations.go)
adds `name_english` with an empty default. Existing names remain in `name`.

For the same setup in [your own product resource](resources.md), import
`github.com/assurrussa/flint` and `github.com/assurrussa/flint/resource/fields`.
Declare the field before constructing the resource and use `name` in its
`Fields` list in place of the previous name declaration.

```go
name := fields.Text("name", "Product", fields.Editable(),
    fields.Required(), fields.FallbackLocale("ru"))
```

Set `Translations` on the existing `flint.Resource[Product]` before
passing it to `flint.Model`. Keep the application's scope and policy.

```go
res.Translations = flint.Translations(func(key, locale string) string {
    if key == "name" && locale == "en" {
        return "name_english"
    }
    return ""
}, "ru", "en")
```

The first locale uses the original field and column. For each additional
locale, Flint calls the mapping with the public field key and locale.
The resource requires at least two distinct locale codes and a mapped
column for each additional language. In this example the form submits
`name` and `name_en`. The server maps `name_en` to `name_english`.
For a regional code such as `pt-BR`, the form suffix is `_pt_br`.

Choose a readable `fields.Text` or `fields.Textarea` without a custom
component, slug, upload or conditional presentation rule. The extra inputs
inherit the field's create and update settings and length limit. The list
and detail preview show one value in the original column. Both respect its
visibility. Without the model's `Translations` mapping, the resource keeps
its original field list.

### Switch the content language

Use **Record language** on the list, in a preview or in an editor. The
first configured language is selected when you open the page. The list and
preview share a selection. Switching the content language keeps unsaved
edits in the form and leaves the panel language unchanged. Shared fields
such as price stay visible. Switching languages never calls a provider.

![Editing the English name of a product in React with a separate price section](record-language-react.png)

The list still uses the host's original filters and sort order. Inline
editing of a source column is available in the original language only.
Use the editor to change another language. When defining a custom layout,
put the language keys together, for example `[]string{"name", "name_en"}`
in the same independently saved section. The server checks that section's
snapshot, including both language versions. A competing edit requires an
explicit decision before retrying.

### Choose how to handle missing text

Use one of these options on each translated field. Each option enables
translations for that field.

| Option | Behavior |
| --- | --- |
| `fields.ShowMissing()` or `fields.Translatable()` | An empty translation shows **Translation missing**. |
| `fields.FallbackLocale("ru")` | The list and preview label an available Russian original with **· RU**. The empty English input shows it as a hint. If the original is unavailable, the translation appears missing. Saving leaves the English value empty. |
| `fields.RequiredLocales("ru", "en")` | The server requires a value in both languages on a full save, including edits to older records. The editor opens the language with the first error. List only the languages that must be filled in. |

`fields.Required()` on the original field still applies to the first
language. An independent price patch does not fill or require an unrelated
translation. The host's validation rules still apply to the resulting row.
Fallback text never satisfies a required input. For an optional
[AI translation draft](ai.md), allow the provider to read the original
field and select the target language in the assistant.

### Check the Starter

Run the Starter migrations and open an editable product in the
[demo catalog](../examples/starter/bootstrap/catalog.go). Select **EN**
in **Record language**. Clear **Product (EN)**
and verify the original appears as a hint. Save, reopen and check that
English remains empty. Enter a different English name and save the name
section. Change only the price and save that section. Reopening the product
should show both stored names unchanged. The [browser scenario](../examples/starter/web/tests/sections.spec.js)
also checks that a price update omits `name_en`. With the test databases
configured, `make test-browser-sections-matrix` exercises both clients
against all three databases. Separate temporary SQLite runs cover each
missing-translation rule with AI disabled.


## Use Laravel Go scopes as list filters

An application can reuse the same [Laravel Go scopes](https://laravel.com/go/docs/models#scopes)
in a public catalogue and a Flint resource. Keep the functions beside the model.
The model package only needs `go.laravel.com/model` for these functions.

```go
func ByCity(id int64) func(*model.Builder[Product]) *model.Builder[Product] {
    return func(q *model.Builder[Product]) *model.Builder[Product] {
        return q.WhereEq("city_id", id)
    }
}

func Showcase(q *model.Builder[Product]) *model.Builder[Product] {
    return q.WhereEq("active", true).OrWhereEq("featured", true)
}
```

In the catalogue, call `q.Scope(models.ByCity(id)).Scope(models.Showcase)`
on the query allowed for the current reader. In the panel, register the same
functions on your existing `flint.Resource[models.Product]`.

```go
const (
    city     crud.Key[int64] = "city_id"
    showcase crud.Key[bool]  = "showcase"
)

res.Filters = []crud.Option[models.Product]{
    crud.WithFilters(
        crud.ScopeValue(city, "City", models.ByCity),
        crud.ScopeToggle(showcase, "Showcase", models.Showcase).
            WithLabels(map[string]string{"ru": "На витрине"}),
    ),
}
```

Both adapters also accept string literals, such as
`crud.ScopeToggle("showcase", "Showcase", models.Showcase)`. Filter keys share
one namespace with inherited filters. Use `crud.ExcludeFilters[models.Product]`
to remove an inherited key before replacing it.

### Bind a mandatory model scope

For a resource that always shows the showcase selection, set the mandatory
scope in its registration. A user cannot remove it by changing the URL.

```go
res.Scope = crud.ModelScope(models.Showcase)
```

The adapter uses the registered connection and groups the model predicate
once. A missing function fails registration. A returned nil builder matches
no records. Keep a context-aware `Scope` when visibility depends on the
current actor or tenant. An independent `Authorize` policy is still required.
See the [orders registration](../examples/starter/bootstrap/orders.go).

Declare both policies on the resource itself. An extension can narrow
them with `NarrowScope` and `AuthorizeAdd`. Registration fails if either
base policy is missing, even when an extension provides its own checks.
A context-aware scope that returns a nil builder also matches no records.

### How the filters apply

With `filter.city_id=7&filter.showcase=true`, Flint selects visible products
in city 7 that are active or featured. Each condition group is combined with
the others using `AND`. An `OrWhere` in `Showcase` stays inside its group.
The page total and an authorized export use the same filters. A separate
`Records().Count` call uses the default list settings.

Keep mandatory row restrictions in `flint.Resource[T].Scope` and operation permissions
in `Authorize` and the panel's access policy. Anyone can remove a list filter
from the URL. Direct record reads check the resource's own access rules.
Use the supplied builder to add predicates. Flint controls the connection,
ordering and pagination of the list.

- `ScopeValue` parses input before invoking the factory. Both `0` and `false`
  are values. A boolean factory supports filtering for either state.
- `ScopeToggle` invokes the scope only for `true`. Explicit `false` skips it.
  With `res.DefaultFilters = map[string]string{"showcase": "true"}`, the
  list starts with the checkbox selected. Flint sets `defaultChecked` on that
  control so clearing it sends `filter.showcase=false`. Resetting the filters
  restores the checked state. An ordinary `crud.Toggle` still passes explicit
  `false` to its callback.
- Missing and empty named filters follow [list defaults](datagrid-advanced.md#defaults-and-context-for-model-lists).
  Flint validates all filter values before running a scope factory.
  A nil callback fails registration. A factory that returns a nil function,
  or a scope that returns a nil builder, matches no rows.

### Typed filter values

`city.Set(7)` creates a `crud.Argument`. Passing a string to this integer key
fails at compile time. `Argument.Encode()` returns the public key, the raw
value and an error. It preserves empty strings, zero and false. Apply URL
escaping once when encoding the complete query. The destination resource
checks that the filter is registered.

| Go value | Encoded value |
| --- | --- |
| `string` | Original UTF-8 text |
| `bool` | `true` or `false` |
| `int64` | Signed base-10 integer |
| `float64` | Finite number with round-trip precision |
| `date.Date` | Calendar date in `YYYY-MM-DD` |
| `time.Time` | UTC timestamp in RFC 3339 with up to nine fractional digits |
| `numeric.Decimal` | Exact decimal with trailing fractional zeros preserved |

`Argument.Kind()` reports the value type. For invalid arguments it returns an
empty string and `Encode()` returns `resource.ErrInvalidQuery`.


## Link to a filtered resource

Use the same [typed keys and native scopes](fields-and-files.md) in a resource and in the links to its index. The starter's [attachment list](../examples/starter/bootstrap/message_attachments.go) uses the post ID on an edit form. The same selection can be shared between modules.

```go
const city crud.Key[int64] = "city_id"
const showcase crud.Key[bool] = "showcase"

selection := flint.ResourceLink("products").Filters(city.Set(7), showcase.Set(true))
href, err := selection.URL(r) // inside an authorized panel request
```

With the panel mounted at `/office`, the result is `/office/products?filter.city_id=7&filter.showcase=true`. The server supplies the current panel prefix, including any read-only role preview. Pass the request context through field and module callbacks. Outside the panel request, even a context with an explicit principal cannot resolve a link.

### Keep each selection independent

```go
recent := selection.Sort(resource.Sort{Key: "created", Direction: resource.Descending})
second := recent.PerPage(25).Page(2)
```

Each method returns a new value. Filtering, sorting or changing the page size resets the position. Use registered sortable fields and page sizes. On cursor lists pass `Cursor(page.Navigation.NextCursor)` only for a nonempty cursor from the same resource, filters and order. A cursor contains boundary values, not a signed description of the selection. Flint checks its shape and column names. Changing the direction or the data can still change what the user sees. Do not combine a cursor and a page number.

### Handle a link that cannot be resolved

- Omit a link on `resource.ErrForbidden` or `resource.ErrNotFound`. For a `fields.LinkUsing` callback return an empty URL to retain the field's text.
- Report `resource.ErrInvalidQuery` and unexpected failures to the host. Never substitute an unfiltered link. Repeated filter keys, unknown fields, mismatched types and invalid page parameters fail validation.
- The request checks access to each target once, then validates each link separately. Building a URL neither loads rows nor runs the model scope factory. The destination checks access again and applies the viewer's own row restrictions when opened.
- Put permanent restrictions in the server's authorization policy and `flint.Resource[T].Scope`. A user can edit or remove any filter in a URL.
