# Resource form layouts

Use `resource.Presentation` to choose the container, tabs, field groups and
sizes independently for each action. The [starter products](../examples/starter/bootstrap/catalog.go)
show a record in a drawer, create it in a large dialog, and group media
in a collapsible section on the edit page. See [resource presentation](fields-and-files.md#resource-presentation)
for direct links and return navigation.

## Stable URL segments

Try the built-in editor in the Starter under **Sellers**. Create a seller,
edit its name, then use **Generate from ID** to change the address explicitly.
The [seller resource](../examples/starter/bootstrap/catalog.go) demonstrates
an optional, indexed segment. The Starter migration leaves existing sellers
unassigned. The **Component gallery** also has a local example with title,
UID and code. The gallery uses fixed public suggestions and writes nothing.

[Component gallery in React](starter-slug-gallery-react.png) ·
[Mobile seller editor in Vue](starter-slug-seller-mobile-vue.png)

Use a normal text column for a slug. The example offers three existing
fields as alternative sources. No client plug-in or separate endpoint is
required.

```go
Fields: []flint.Field{
    fields.Text("title", "Title", fields.Editable(), fields.Required()),
    fields.Integer("uid", "UID", fields.Editable()),
    fields.Text("code", "Code", fields.Editable()),
    fields.Slug("slug", "Slug", fields.Editable(), fields.Required(),
        fields.SlugFrom("title", "uid", "code"),
        fields.SlugPrefix("/products/")),
},
```

On creation Flint uses the first nonempty suggestion when the field is
omitted. An explicit empty string clears an optional field and fails
required validation. Flint reads the supplied, writable sources in
order. A database-generated ID can first be used after saving. On update,
omitting the slug preserves the published address. To change it, enter a
new value or choose **Generate from** with the desired source. A manual
value takes precedence over late form previews. For an optional `*string`
field, use JSON `null` to clear it explicitly.

The prefix is a local display hint. It is never stored, opened or registered
as a route. The segment uses Laravel Go's `str.Slug(str.ASCII(value))`.
For example, `Привет мир!` becomes `privet-mir`. Add
`fields.SlugUnicode()` to keep `привет-мир`. An explicit noncanonical
segment produces a field validation error, including in batch edits.
Use `resource.SlugOptions{}.Suggest(text)` to preview the same spelling
in application code.

Use readable, direct text or integer fields as sources. A source cannot
be a projected relationship, another slug, a custom control, a formatted
list value, a type with custom serialization or a field with conditional
visibility or editability. Use the slug on a regular resource field with
unconditional visibility and editability. A nested editor supplies the parent
key on the server, so that key cannot be a slug or a source. Read-only
collections are unaffected. Repeater rows do not support generation. Suggestions are part of
the existing authorized form preview. A suggestion never reserves a URL.
The application owns length limits, tenant scope, redirects and the unique
index. Map a collision on that index to `resource.ValidationError` for
the field in your write hook. Avoid reporting another unique constraint
as a slug error. Flint never chooses a random suffix.

For an import, omit the slug from `Fields` to derive it for new records
and retain it for matched records. Include at least one writable source
in the mapping. `Unique("slug")` checks generated values against the
file and the scoped database. `MaxLength(255, "slug")` limits generated
segments. The confirmation includes the resolved segment. To import
explicit addresses instead, map the slug column and supply a canonical,
nonempty value on every row. A generated column cannot be a match key.

## Layouts

For an article with title, publication status and summary fields, an edit
layout might look like this.

```go
definition.Presentation = resource.Presentation{
    Create: resource.Modal, Edit: resource.Drawer,
    CreateLayout: &resource.FormLayout{Size: "lg", Columns: 2},
    EditLayout: &resource.FormLayout{
        Size: "lg",
        Tabs: []resource.FormTab{{
            Key: "article", Title: "Article", Fields: []string{"title"},
            Sections: []resource.FormSection{{
                Title: "Publication", Fields: []string{"published", "summary"},
                Columns: 2, Collapsible: true, Collapsed: true,
            }},
        }},
    },
    ViewLayout: &resource.FormLayout{Columns: 2, Size: "md"},
}
```

Create and edit use the common `Presentation.Tabs` when an operation omits
its own tabs. The built-in record viewer uses `ViewLayout` independently.
A tab displays its direct fields before the sections. Both tabs and sections
support localized `Titles`. Each layout accepts one to three columns and
`sm`, `md`, `lg`, `xl` or `full` dialog sizes. Narrow groups reduce their
column count. Phone dialogs fill the viewport. A full page keeps its normal
width.

Only controls available for the current operation are arranged. Unassigned
fields appear under General. Duplicate keys, unknown fields and invalid
sizes fail registration. Closing a section or switching tabs retains the
draft, editor history and selected files. Validation opens the section
containing the first invalid control.

## Create records in steps

In the independent Starter with Access and the demo catalogue enabled,
open **Venues** at `/admin/demo-venues/create` under the default prefix.
Select a seller or choose **Skip** to clear the owner. Enter the venue name
and address. Clearing **Add contact details** removes the contact step
and excludes its values from the submission. Go back to change an answer,
then check the summary and choose **Confirm**. Only confirmation creates a
venue. The owner list follows the current seller policy.

[React venue form](wizard-react.png) · [Vue on a phone](wizard-vue.png)

The [venue resource](../examples/starter/bootstrap/venues.go) sets
`flint.Resource[Venue].Wizard` to `&flint.Wizard[Venue]{Optional: []string{"owner"}, ValidateStep: validateVenueStep}`.
Define one keyed tab per step in `Presentation.CreateLayout.Tabs` and
assign every create field to a tab or a section within one. Flint adds
the final review. Omit `Wizard` to keep ordinary tabs. Edit and view
layouts are independent. For a custom page see the
[controlled Wizard](forms.md#control-a-wizard).

- Use ordinary fields and single selections. Keep file uploads on a saved
  record. Reactive calculations, repeaters and to-many editors need the
  ordinary form. A skippable step cannot contain required fields.
- Use field rules whose inputs belong to the current or an earlier step.
  Flint hides a step when all its fields are hidden. **Back** keeps input
  in memory. **Next** checks access, active fields, choices and dependencies
  through the current step, using the server's layout.
- Keep `ValidateStep` free of writes. It receives the step key and a
  partially filled model. Return Laravel validation errors keyed by field.
  The client opens the first affected step and focuses the field.
  On create, Flint checks active steps again and runs the ordinary full
  model validation, policy and write hooks, even for a direct POST.
  Keep whole-record invariants in `ValidateCreate`.

### Save and resume a draft

By default, leaving a changed form prompts the user to discard edits.
Closing it discards the input. There is no draft table, browser storage or
automatic draft save. The normal step checks still send input to the server.

To try **Save draft**, set `FLINT_DEMO_VENUE_DRAFTS=true` before running
`go run . migrate` in `examples/starter` and restart the Starter.
The [application migration](../examples/starter/database/migrations/demo_venues.go)
adds `demo_venue_drafts`. Turn the flag off to remove the save and resume
routes. Set `FLINT_DEMO_VENUES=false` to remove the venue example. Both
switches preserve stored rows.

The [Starter store](../examples/starter/bootstrap/venue_drafts.go) supplies
`Wizard.Drafts` with a form version, allowed field keys, a scope function
and a `flint.WizardStore`. Choose a stable business scope on the server.
Flint combines it with the panel storage prefix, partition, staff identity
and resource. Allow only readable scalar input. For each saved field include
the inputs that control its visibility and editability in the allowlist.
For example, saving `phone` in Venues also requires `contacts`. Flint rejects
an incomplete list at registration. Never include secrets,
confirmation data, files, upload receipts or editor internals. Bump the
version when saved answers become incompatible. Migrate or retire old
drafts in the application before accepting the new version.

Use the supplied transaction on the resource writer. `Load` returns an
empty draft for a new key. `CompareAndSwap` checks the previous revision
atomically, including the first insert. On completion keep the new revision
and discard the payload. The example expires saved values after 24 hours
and clears them on the next read. Schedule application cleanup if you need
physical deletion at a fixed deadline.

A fresh authorized request restores allowed values and rechecks visibility
and relationships. After saving, the form reads the draft again. It keeps
unconfirmed edits in memory and returns to the affected step if a choice
has become unavailable. Select a permitted choice or skip the optional step.
A version or revision conflict stops the write. A failed create leaves the
saved draft intact. A successful create and draft retirement commit together.
After a lost response the client checks the draft when possible and stops
automatic submission. Check the list before trying to create another record.

Run `make test-browser-wizard` to exercise both modes in React and Vue.

## Save one section at a time

Open a draft [starter order](../examples/starter/bootstrap/orders.go), edit
its billing address, change a quantity and choose delivery. Enter a shipping
address and click **Save Shipping**. The shipping details are now stored.
The billing address, quantity and recalculated total remain in the open
form. Cancelling the form discards those drafts and keeps the saved address.
On [products](../examples/starter/bootstrap/catalog.go), save the name or
price separately while a photo is selected for the next full save. See
the [React order editor](starter-sections-react.png) and the
[Vue product conflict](starter-sections-vue.png).

For an existing resource, put a unique, stable `Key` and
`SaveIndependently: true` on each group that needs a separate save button.
The order already declares the fields, conditional rules and row policy.

```go
definition.Concurrency = flint.Concurrency{RevisionColumn: "revision"}
definition.Presentation.EditLayout = &resource.FormLayout{
    Tabs: []resource.FormTab{{
        Key: "order", Title: "Order",
        Fields: []string{"seller", "items", "total"},
        Sections: []resource.FormSection{
            {
                Key: "shipping", Title: "Shipping",
                Fields: []string{"fulfillment", "address"},
                SaveIndependently: true,
            },
            {
                Key: "billing", Title: "Billing",
                Fields: []string{"billing_address"},
                SaveIndependently: true,
            },
        },
    }},
}
```

- Declare independent groups in `EditLayout`. Creating a record and editing a
  child through a Relation Manager still use a single save. The regular
  **Save all changes** button checks the whole record. Remove the opt-in to return to
  ordinary editing. No Flint table or section column is needed.
- In a drawer, **Close** changes to **Cancel** when leaving would discard a draft.
  Hiding an edited field with a condition keeps its draft locally and excludes
  it from the save request. Show the field again to review the value.
- Use readable, updatable built-in text, textarea, boolean, integer or
  fixed-choice single-select fields. A text field may use a registered client editor
  via `fields.Component`. Other custom controls, custom Go JSON or text
  codecs, display formatters and list text callbacks cannot participate.
  A field that drives a condition must also use a built-in editor.
  A group can also include [searchable relationships](#edit-a-client-card)
  with all their parent choices in that group. Keep files, other relationships,
  computed controls, repeaters and fields that drive reactive calculations
  outside the group. Flint rejects incompatible
  declarations during registration.
- Use either a numeric revision or [snapshot mode](relations.md#edit-without-a-revision-column).
  Last-write-wins resources cannot opt in. A verified panel principal and
  a stable Laravel `APP_KEY` shared by all replicas are required.
- Rebuild custom React and Vue clients with the bundled SDK. Flint checks
  the `independentSections` manifest flag only for resources that opt in.
  Use named fields in Go `resource.FormSection` literals when upgrading.

### Edit a client card

`flint.Inline` creates an independently saved section that starts in display
mode. The [Starter client card](../examples/starter/bootstrap/clients.go)
places three editors and several ratings on the same resource edit page.
The host declares the fields and policies as usual.

```go
car := flint.Inline("car", "Car", "make", "model", "year")
car.Columns = 3
definition.Presentation.EditLayout = &resource.FormLayout{
    Tabs: []resource.FormTab{{
        Key: "client", Title: "Client",
        Sections: []resource.FormSection{
            flint.Inline("name", "Name", "name"),
            car,
            flint.Inline("note", "Note", "note"),
            flint.Inline("quality", "Quality", "quality"),
        },
    }},
}
```

Open **Name**, **Car** and **Note** with their pencil buttons. Changing the
make clears the model. **Save Car** submits only changes in that section.
The server checks the complete make, model and year together before writing.
The other two drafts stay open, even if the note exceeds its length limit.
Cancel or press Escape to discard just one editor. You can keep typing
while a save runs. The resource editor allows one save request at a time.

Declare the make and model as editable `flint.BelongsTo` fields with
`fields.SearchChoicesBy("name")`. Give each relationship its own visibility
scope. Use `flint.DependentRelation("model", []string{"make"}, modelsForMake)`
to restrict models to the chosen make. This supports one level of dependent
choices. Keep the group unconditional and all parent relationships inside it.
The server checks the relationship scopes on lookup and again on save.

The independent Starter enables **Demo clients** with Access by default.
Run the Starter migrations and seed `demo-clients` explicitly to create the
sample customer. Set `FLINT_DEMO_CLIENTS=false` to remove the module and its
routes while retaining existing data. The customer is a business record
with no login credentials.

### Collect a star rating

Use a host-owned integer column for each rating. A zero or null value
represents an unrated record. The default scale has five stars.

```go
fields.Rating("quality", "Quality",
    fields.Editable(), fields.Stars(5), fields.Confirm(), fields.RateOnce(),
)
```

As the only field of an inline section, selecting a star saves the rating.
`fields.Confirm()` asks first. Cancelling leaves the stored value unchanged.
In a regular form the selection stays in the draft until the form is saved.
Use `fields.Stars(n)` for a scale from 1 to n, with n between 1 and 100.
The server rejects zero, null and out-of-range submissions.

`fields.RateOnce()` locks the first non-zero rating for this record. Omit
it to allow changes. Add `fields.CanRateUsing(func(ctx context.Context, c Client) bool { ... })`
to restrict the field further. For example, check `flint.Can(ctx, "clients.review")`
or compare the time with a deadline stored on the client. The callback runs
when preparing the editor and again on write. Updates check the locked
original record, so changing the deadline in the same request cannot unlock
the rating. The ordinary resource and row policies still apply. Confirmation
is a UI choice. Enforce all mandatory conditions on the server.

### What happens if another editor saves first?

Two people can start with the same order and save **Shipping** and
**Billing** in either order. Flint checks the original values of the
requested section and its conditional dependencies under the record lock.
The server evaluates the submitted fields against the latest stored model.
A draft in another group never reaches the validator. The host's
`ValidateUpdate` still checks the complete candidate, so a business rule
can prevent an individual save.

Keep a condition and its driver together if users need to change both in
one step. For an external driver, the server checks its **stored** value.
Save the driver first or use a full save to submit both changes together.

If both editors change **Shipping**, the second sees the current values
beside their draft. **Use current values** replaces only that section.
**Keep my changes** keeps the edits for review. Press **Save Shipping**
again to submit them. A second concurrent change can cause another
conflict. An edit made while a request is in flight stays in draft.

The editor also checks for changes to other drafts before advancing the
version used by the full form. Resolve outstanding section conflicts
before saving or deleting the whole record. If data outside those sections
changed on the server, reopen the record and review it before a full save.
After an unconfirmed request, check the stored state before retrying.

A section snapshot compares contents, even on a resource with a revision
column. It cannot detect a change followed by a return to the original
values. Use the ordinary revision-checked save when every intervening
write must cause a conflict.

See [saving from a custom page](custom-pages.md#save-a-resource-section)
for the HTTP contract and working examples in both SDKs.

### Independent drafts on a custom page

For a standard field layout, give `SectionEditor` its section and fields.
Pass a `save` callback to use your own endpoint. The
[component gallery](ui-components.md) shows a complete example in both clients.

For a custom layout, create a separate `useSectionEditor` for each section.
In both clients
the default save sends `PATCH` with `{ snapshot, values }` to the
descriptor’s `saveUrl`. Only changed fields travel in that request.

For a host endpoint, pass optional `load` and `save` handlers. Each
receives the section key, opaque version (initially `snapshot`), immutable
full `values`, changed fields and an abort signal. The host decides which
fields to send, checks access and version on the server, and returns
`{ status, data }`. For example, a React page can adapt its own API.

```ts
const details = useSectionEditor(section, {
  load: ({ key, signal }) => api.read(key, signal),
  save: ({ key, changes, version, signal }) =>
    api.update(key, { changes, version }, signal),
})
useDraftGuard(details.state.dirty || details.state.saving || other.state.dirty || other.state.saving)
```

Vue uses the same handlers with a reactive guard.

```ts
useDraftGuard(() => [details, other].some(({ state }) => state.value.dirty || state.value.saving))
```

Call `load()` explicitly on a clean section. A successful load or save
and a 409 conflict must return the complete original field set in
`data.values` and a nonempty string in `data.version`. New edits made
while saving survive the response. On conflict, show the current values
and call `resolveConflict(false)` to adopt them or `resolveConflict(true)`
to keep local changes for another explicit save. Use `data.errors` for
422 field messages. A denied or unconfirmed save stops further writes.
Reopen the record or call `sync(freshDescriptor)` after checking the
server state. This replaces the draft. Keep the page guard mounted for
all unsaved sections, including hidden tabs.

## Related records

### Full-page detail view (`flint.ModeFullPage`)

Set `Presentation: resource.Presentation{View: flint.ModeFullPage}` on a
resource to render its detail screen as a dedicated Inertia page
(`Flint/Resources/Show` at `GET /{key}/{id}/view`) instead of a drawer or
modal dialog. Table rows navigate via `viewUrl` and preserve list query
parameters (`KeepQuery`) on the **Back to list** link in `PageHeader`.

The full-page view renders tabs, sections, `ColSpan` grids, custom
`DisplayComponent` cells, `RelationManagers`, `Gallery` and `History` at full
content width. If a custom `flint.resource.<key>.detail` slot is registered,
the page renders that slot inside the standard chrome.

Add [relation tabs](relations.md) through `flint.Resource[T].RelationManagers`.
They follow the field tabs in the standard viewer and editor. On a new record,
choose **Save and continue editing** to assign the parent an ID first.
Each change to a collection is saved immediately. Cancelling the parent
discards its pending form changes and keeps committed changes to the collection.

For a single draft containing the parent and all its items, use a
[repeater](reactive-and-precognition.md#save-children-with-the-parent). A repeater key
can appear in a tab or section alongside ordinary controls.

## Conditional fields

```go
published := &resource.When{Field: "published", Equals: "true"}
definition.Presentation.Rules = map[string]resource.FieldRules{
    "summary": {VisibleWhen: published, RequiredWhen: published},
}
```

`EditableWhen` keeps the control visible and disables it when the condition
fails. Conditions use the current draft. Hidden or disabled values remain
in memory and are omitted on submit. An update retains the original saved
value. The server checks the candidate model in the ordinary writer. A
changed field that is unavailable under the new conditions fails validation.

Use an unconditional, readable text, integer, boolean or single-select
control available in the same operation. Compare against its public value,
using lowercase `true` or `false`, a decimal integer or the actual choice key.
A null value does not match a string. Conditions may target editable,
readable fields other than file uploads. Use `RequiredWhen` to make a
conditionally displayed field mandatory while active. Statically required
fields cannot be hidden or disabled via these rules.

Combine conditions with `resource.All` and `resource.Any`. Each group needs
at least one test. Use the same public keys as the form.

```go
needsAddress := resource.All(
    resource.Equal("fulfillment", "delivery"),
    resource.Any(resource.Equal("region", "north"), resource.Equal("region", "south")),
)
definition.Presentation.Rules = map[string]resource.FieldRules{
    "address": {VisibleWhen: needsAddress, RequiredWhen: needsAddress},
}
```

Use [reactive fields](reactive-and-precognition.md) to filter choices or preview a
calculation in Go. The rules control editing. Continue to use field read
permissions and the host's policies for disclosure and authorization.

## Quick edits and copies

```go
definition.Presentation.Inline = []string{"title", "published"}
definition.Presentation.Duplicate = []string{"title", "summary"}
```

Inline editing requires a versioned resource and a readable, updatable list
column with a built-in text, integer, boolean or single-select editor. The
row receives the original value separately from its formatted display.
Click the pencil to edit, confirm with Enter or the check mark, or press
Escape to cancel. Saving submits one field and the displayed revision through
the usual update handler. A stale revision or a validation failure preserves
the draft and shows an error.

**Create from record** opens a new form. Only keys explicitly listed in
`Duplicate` are copied, using their source values ahead of initial defaults.
The source must be in the authorized live list scope and the viewer must be
allowed to create records. Each copied field must be readable and creatable.
For a select or multiselect, only choices that are still available carry over.
If all selected options were retired, the field keeps its create default.
An explicitly empty selection stays empty.
An explicitly listed belongs-to field is preselected only if the related
record remains available under its current scope. The host must omit unique
business identifiers and other application-owned keys. File fields, upload
receipts and RichText documents are excluded to avoid copying record-bound media. The
source is never modified. Only submitting the create form writes the new row.

Rebuild custom React and Vue clients with the matching SDK before enabling
these options.

## Use a separate database for ordinary forms

Set `flint.Resource[T].Connection` to a host-owned Laravel Go
`*db.DB` when a list and its create/edit forms belong to a separate
business database. Leave it nil to keep normal app-connection behaviour.
The application opens, migrates and closes the business connection.

On a resource without `Connection`, an existing `Scope` can still select a
different pool for reads. Native create, update and delete use the calling
transaction and reject a scope on a different pool. If the scope selects the
same pool, Flint uses the active transaction. Legacy custom writers continue
to own their database selection unless you specify `Connection`.

```go
res := flint.Resource[Tariff]{
    Connection: businessDB,
    Scope:      tariffScope, // Keep tenant and visibility predicates here.
    Authorize:  authorizeTariff,
}
```

Use the supplied scoped builder. If an existing scope calls
`On(businessDB)`, Flint keeps its predicates and rebinds the write
query to the transaction on that pool. Locking, validation, the model
write, `AfterWrite` and the result read run on that transaction. A
scope that selects another pool fails for reads and writes, including
counts, navigation searches, record forms and exports. A call already
inside a transaction on another pool is also rejected, not committed
separately. Authentication and sessions stay on the application database.
For ordinary list, form and write checks, `Authorize`, `AuthorizeEdit`,
`AccessScopes` and `AccessScopeQuery` use the caller's original connection
for authority lookups. The `EXISTS` predicate returned by `AccessScopeQuery`
is still part of the business query and must use tables available there.

An explicit connection supports ordinary create and edit, including
`BelongsTo`, `BelongsToMany` and `DependentRelation` selectors. Their
search, preview and membership checks use the business database. Attach
and detach policies receive the caller's authority context. See
[relation forms and snapshots](relations.md) for examples.

Deletion stays
disabled until you opt in separately. Choose one of the following.

- For trash and restore, declare `SoftDelete: true` on the resource and a
  revision column. The model must include a nullable `deleted_at` timestamp.
- For permanent deletion, set `flint.Resource[T].Delete` to your delete callback
  (for example, `model.Delete[Tariff]`). Use the supplied transaction context.

Grant delete and restore separately through the resource policy. An individual
delete or restore locks the scoped record, checks its revision when configured
and runs `AfterWrite` in the business transaction. A failed hook rolls back
the transition. A revision column alone never enables deletion on this connection.

[Batch editing](actions-and-data.md), bulk updates, bulk trash and restore,
row and record actions, and repeaters can use the business connection.
Keep every write in a given transaction on one pool. The
[two-database tests](../internal/laravelmodel/connection_batch_test.go)
check rollback, row isolation and permissions with overlapping record IDs.

[Built-in history](actions-and-data.md#business-databases-and-selective-recording)
uses the resource connection. Install the journal migrations there only if
history is enabled. [Gallery uploads](files-and-richtext.md) require the parent and
photo resource to share a pool. [Spreadsheet import](actions-and-data.md#use-a-business-database)
supports preview and confirmed synchronous writes on the resource connection.
Other file uploads remain unavailable. Reactive rules on an explicit connection are limited
to dependent relations.

Normal reads and Resource exports can use the resource connection;
the panel journal and other panel tables are not moved. If the host
needs a durable change notice, persist it in the business database
from `AfterWrite` using the supplied transaction. There is no shared
transaction between the panel and business databases.

Relation Manager tabs require the parent and target to use the same pool.
When either declares an explicit connection, both must declare it and
point to the same pool, including for read-only tabs. Flint checks this
when binding the resources.

When another resource looks up a related record during an import or an
MCP proposal, its query must use both the target's configured database and
the caller's connection. Cross-database lookups fail before reading the row.

### Read replicas

Flint reuses the supplied Laravel Go pool, including its configured
writer, read replicas and sticky setting. Transactional reads and writes
use its primary. Outside a transaction, Laravel's normal read routing
applies. Within a request, sticky routing applies to that connection if
enabled. Laravel Go's `PreventStaleDatabaseReads` applies across
requests only to the app's default connection, not to a separate resource
connection. A redirected list may briefly display replica data. If this
resource must always display primary data, supply `businessDB.Writer()`
as its connection and let the scope use the supplied builder.
