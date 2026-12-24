# Files, galleries and rich text


This chapter covers: [Resource files](#images-and-file-uploads), [Gallery](#ordered-media-gallery), [Rich text](#rich-text-and-html).


## Images and file uploads

If you already have a URL, [display an image or avatar](#image-and-avatar-fields).
To accept a file, [choose a Laravel disk](#file-fields) and store its key
on the model. [Share an upload profile](#shared-upload-profiles) across
resources when they use the same rules.

### Image and avatar fields

Use `fields.Image("image_url", "Product image", fields.Editable())` or
`fields.Avatar("avatar_url", "Avatar")` for a readable string URL. Set
`fields.Column(...)` to point the declaration at a differently named model
column. Both are presentation options: editable fields accept the URL as text.
Uploads, resizing and storage drivers are not part of this feature.

Standalone renderers accept `image: 'image'` or `image: 'avatar'` on a column,
with optional `imageAlt`. The browser loads a same-origin absolute path or an
HTTPS URL, lazily and without a referrer. A missing or failed URL gets a
placeholder. Hosts should restrict which HTTPS origins their users may supply
where required by their privacy policy.

### File fields

`fields.File` is an opt-in Flint Resource field, not a standalone
DataGrid transport. Declare it against a mapped string or nullable string
model column. Laravel's normal multipart parser enforces application request
limits; each field further restricts size and the MIME type detected from
the uploaded bytes. Files are stored under newly generated disk-relative
keys. A record's normal write policy and revision checks still apply, and
a JSON client cannot substitute a storage key for a file upload.
Rebuild a custom React or Vue client with the matching Flint SDK before
enabling file fields. Older SDKs do not have the upload control.

```go
fields.File("photo", "Product photo", resource.Upload{
    Directory: "product-photos",
    Preview:   resource.Image,
    MaxBytes:  2 << 20,
    MediaTypes: []string{"image/jpeg", "image/png", "image/webp"},
}, fields.Column("photo_key"))
```

The disk defaults to Laravel's configured default; set `Disk` to select a
named disk. `Preview` can also be `video` or `audio`; omit it for a download
link. This does not transcode media: preview requires a format supported by
the browser. Existing files are delivered through a record-authorized route
with range support. For public sites use Laravel's own disk API with the site's
permission rules. Saved objects follow the host's retention policy.

Use `Preview: resource.PreviewMedia` on a mixed file field to show the format
in the list and open supported raster images and videos. Images also receive
the standard thumbnail and enlargement control. The original file URL remains
available for download. Flint reads the file size through the same authorized
route when a record is opened, without a disk request for each list row.

Multipart is the default. To enable resumable upload for a field on an
existing row, opt in to `resource.TUS` and supply a host provider. See the
[optional GoUploads bridge](../integrations/gouploads/README.md).
The [unified starter](../examples/starter/VIDEO.md) runs both modes
in one Products form. Choose multipart for ordinary images, audio or
documents, and configure TUS on specific fields that need resumption.
With TUS, a pending worker response stays **Finalizing file** while the edit
form is open. Status checks become less frequent; elapsed time alone does not
mean failure. **Uploaded, not yet attached** means the worker has finalized the
object. Only saving the record attaches it. **Do not attach** clears the pending
selection without changing a saved file or deleting the uploaded object.
Leaving the form without saving also leaves the record unchanged.

On an existing revision-checked record, choose **Remove file** on an optional
file field and save. You can undo the change before saving. This detaches the
reference and stops serving that file through the record URL; it does not
delete the stored bytes. A Resource form mutation expresses removal with
`null` in `values` for that field, never combined with a new upload for the same
field. A stale revision must be resolved through the usual edit flow.

A mixed upload field can opt into `ShowSizeOnIndex` to display the original
object's size. This reads storage metadata for visible files on the current
page, so enable it deliberately for remote disks. Missing metadata does not
block the list or replace an unknown size with zero.

#### Shared upload profiles

The host can name reusable upload settings in `flint.Config.UploadProfiles`.
Laravel still owns the disks; omit `Disk` to use Laravel's default.

```go
cfg := flint.Config{
    UploadProfiles: map[string]resource.Upload{
        "image": {
            Preview: resource.Image, MaxBytes: 2 << 20,
            MediaTypes: []string{"image/jpeg", "image/png", "image/webp"},
        },
    },
}
```

Select the profile in a resource, and declare the common directory once:

```go
products := flint.Resource[Product]{
    Key: "products", Title: "Products", UploadDirectory: "product-photos",
    Fields: []flint.Field{
        fields.FileFromProfile("photo", "Product photo", "image", fields.Column("photo_key")),
    },
    // Other resource settings omitted.
}
```

`UploadDirectory` applies when a file field or its named profile does not
choose a directory. Use `fields.ConfigureUpload` to change `u.Directory` on
a profiled field only when it needs a different prefix. The override runs
last and changes neither the profile nor other fields. Setting
`u.Directory = ""` in the callback uses the disk root for multipart; TUS
requires a non-empty final-object prefix.

When adopting a profile on a field that already has files, keep the
effective disk and directory unchanged. Reads check the current disk and
directory, so moving to another prefix or disk requires migrating the
existing objects and updating their saved keys if those keys change.

Profiles and overrides are resolved at panel startup. Unknown names or
invalid effective settings fail registration. `fields.File` still supports
a completely inline declaration. To share TUS settings, give a separate
profile `Mode: resource.TUS` and the application's `Resumable` provider;
the effective configuration must include a final-object directory. TUS fields
remain edit-only. If a new record needs a large upload, the host can create
and authorize a draft row, then use its ordinary resource edit form. Flint
does not create, publish, or clean up drafts automatically.


## Ordered Media Gallery

`fields.Gallery` binds an ordered collection of saved attachment records onto an existing parent resource edit form, without creating a global media library or exposing public disks.

### Declaring a gallery

A gallery connects two standard Laravel Go model resources:

1. A **versioned parent resource** (`Concurrency{RevisionColumn: "revision"}`) declaring `fields.Gallery(...)`.
2. A **versioned attachment resource** with a `belongs_to` relation pointing to the parent, a readable `fields.File` on a **private** disk, a non-null signed integer `sort_order` column, and an optional boolean `CoverColumn`.

```go
fields.Gallery("gallery", "Product photos", resource.GalleryUpload{
	Resource:    "product-photos",
	ParentField: "product",
	FileField:   "file",
	SortColumn:  "sort_order",
	CoverColumn: "is_cover", // optional
	MinItems:    0,
	MaxItems:    12,         // default 20, max 100
}, fields.Editable())
```

The attachment resource owns its own disk, directory, MIME allowlist, size limit, upload mode (`Multipart` or `TUS`), and create/delete policies. Adding a gallery to a second resource requires only declaring its `fields.Gallery` and attachment resource—never editing a transport allowlist.

### Staged uploads and atomic versioned saves

- **Edit-only**: galleries attach to an existing saved parent record; `create` forms do not upload into an unsaved parent.
- **Staged receipts** expire after 30 minutes. The server stores each file on the attachment resource's private disk and encrypts its metadata and transport receipt with [Laravel Go encryption](https://laravel.com/go/docs/encryption). A gallery-specific signature binds the receipt to this use. Flint checks the actor, panel partition, resource, parent and field before saving. Pass the opaque string through unchanged. Signed v1 receipts remain valid until their original expiry. Deploy readers that support v2 together with the new issuers.
- **Atomic two-phase save**: `PATCH /{resource}/{id}/gallery/{field}` verifies the parent revision and every referenced child revision inside a single transaction, moves retained rows to unoccupied positions beyond the final range to respect `UNIQUE(parent_id, sort_order)`, creates rows for newly staged receipts, updates order and `CoverColumn`, removes unlinked rows, and bumps the parent revision.
- **Retention**: removing an item from a gallery deletes the attachment row only; the underlying private disk bytes are never deleted by panel mutations.
- **Conflicts**: a stale parent or child revision returns `409 Conflict` (`code: "record_changed"`) with the fresh gallery state so the editor can reload without silent overwrites.

### Security and read-only previews

- **Private previews**: `GET /{resource}/{id}/gallery/{field}/{item}` (and `?download=1`) checks read authorization on both the parent and attachment record and serves bytes with `Cache-Control: private, no-store` and `X-Content-Type-Options: nosniff`. Readers without edit permissions can view and download gallery items.
- **Role preview**: under read-only Role Preview, `saveUrl` and `uploadUrl` are omitted and direct writes are rejected on the server.
- **Shared SDK v2**: React (`GalleryEditor`) and Vue (`GalleryEditor`) from `@assurrussa/flint-react` and `@assurrussa/flint-vue` share `createGalleryEditor` (exported from `@assurrussa/flint-react/controllers` and `@assurrussa/flint-vue/controllers`) and `@layer flint.components` styles, including keyboard reorder buttons (`←` / `→`), drag-and-drop, explicit `"Uploaded, unsaved"` badges, and live region announcements.

### Business database

Leave both resources on the application connection or set `flint.Resource[T].Connection` on both to handles sharing one Laravel writer pool. Flint checks this when binding the catalogue and permits only file fields referenced by a gallery on an explicit connection. Parent revisions and attachment changes commit together on that pool. An explicit connection requires an explicit attachment deletion policy such as `flint.Resource[T].Delete` for removal. The gallery refuses to reorder a collection when the editor can see only some of its rows. Authorization continues to use the application database. Staging bytes on private storage happens separately from the database transaction.

With soft deletion, enforce position uniqueness only among active attachments.
An unconditional unique key on `(parent_id, sort_order)` reserves positions
even after deletion. Such a schema requires physical removal of the link
row or the database will reject a reorder and roll back the transaction.
If a delete callback changes another photo, Flint rechecks the remaining
rows and revisions before applying the new order. A later write cannot
silently replace a sibling's private file, even when the replacement has
the same display label and MIME type. A conflicting change rolls back the
gallery transaction. Storage keys stay on the server.

### Resumable staging

Select `resource.TUS` on the attachment file. The server resolves the private
disk, directory, media types and byte limit from that binding. The target is
the parent resource, saved record and gallery key. Authorization requires
parent update access, attachment creation access and visibility of the complete gallery.

For multipart files the projected maximum is the smallest of the field limit, the route's 32 MiB cap and the host's request limit after reserving 64 KiB for form headers. A request with no file budget disables uploading. File validation errors return HTTP 422. The host can reject an oversized request before the form reaches Flint. TUS transfers use the field's own limit.

Use `uploadUrl` from the gallery projection. A multipart gallery accepts the
file there. A resumable one supplies `upload.tus` for transferring bytes and
accepts the transport receipt at `uploadUrl`. A pending transfer returns HTTP
202. A completed transfer returns the signed staging receipt with
`ready: true`. Only a versioned gallery save changes the attachment rows.

When the provider tracks replacements, Flint claims the original inside
that transaction. This requires a shared writer with the claim store.
On a separate business pool, use multipart or a compatible untracked
provider. A tracked upload is unavailable there. Existing attachments
remain readable under their normal policies.


## Rich text and HTML

Choose the editor that matches the stored content. Use
[`fields.RichText`](#formatted-text) for a structured article with
headings, tables or attachments. Use [`fields.HTML`](#html-source-and-visual-editing)
for a string that must remain editable as HTML source. Switching field
types requires an explicit conversion of existing data.

### Formatted text

`fields.RichText("body", "Message", fields.Editable(), fields.Required())`
binds the form editor to a Laravel model's `string` (or nullable `*string`)
column. Use a text column. The field stores a Tiptap JSON document, not HTML.
The compact toolbar is the default: bold, italic, H2, flat bullet/numbered
lists and undo/redo. Use `fields.WithRichTextPreset(resource.RichTextArticle)`
for an H2–H6 heading selector, block quotes, tables and code blocks, as in
the starter's Demo messages. Choose the initial rows and columns when inserting a table, then
open the table controls from a cell to add or remove rows and columns.
Tables are rectangular, with no merged cells, and share the document limits
below. Code blocks preserve plain text, including indentation
and line breaks; scripts are never executed. Use Ctrl+Enter (Cmd+Enter on Mac)
to continue below a code block or table. Both presets
show live word and character counts, using visible text rather than JSON or
image labels. The preset only changes the toolbar; the shared editor preserves
supported saved content if the preset changes. Paste inserts plain text. Safe `link` marks accept `https://` URLs
(no userinfo), `mailto:` addresses (no query string) and local `/...` paths
(never `//` or `\`); arbitrary attributes, `javascript:`, `data:`, `vbscript:`,
`http://` and links inside `codeBlock` are rejected with a validation error on
both client and server. Read-only detail views render safe AST links with
`rel="noopener noreferrer"` (plus `target="_blank"` for `https://`). The server
validates the structure and limits it to 32 KiB and
1,000 nodes, including marks. An empty document does not satisfy `Required`.

The grid and its quick-view dialog show an escaped plain-text excerpt
(up to 120 characters), never the editor document. For filtering or searching a
message, declare a separate text field such as its subject.

For a saved record, connect an editable RichText field to your existing
attachment resource:

```go
fields.RichText("body", "Message", fields.Editable(),
    fields.WithRichTextAttachmentResource(resource.RichTextAttachmentUpload{
        Resource: "post-attachments", ParentField: "post",
        FileField: "file", IDPrefix: "attachment-",
    }))
```

The attachment resource declares its Laravel belongs-to field and its usual
multipart file field. Define disk, MIME types and size on that field once.
The relation must point to the editor's model. The attachment resource's
normal list and create policies apply. The inline form supplies the parent
and file; give any other required fields a server-side default. Flint reuses
Laravel upload handling. The picker reads recent media through the attachment
resource's relation, scope and per-row read policy. Saved references use
their stable IDs even after they leave the recent list. To also include
host-provided media, add `fields.WithRichTextImages(source)` using IDs outside
the attachment prefix. Existing custom pickers can continue to supply their
own list and lookup through `fields.WithRichTextAttachments(binding, source, lookup)`.

For resumable MP4 uploads, set the attachment file's `InlineVideoProfile` to
the name of an installed TUS video profile. The same attachment binding then
serves both multipart photos and resumable videos. Set `BackgroundCreate`
on the binding when the host's create policy and hook support a verified
operator outside an HTTP request. Otherwise the operator confirms a completed
upload in the picker. Attaching a file and inserting it into the text are
separate actions. Saving the post commits the selected placement.

The same attachment binding powers the record's read-only **View** dialog,
without an extra host setting. It loads the related files only
when opened, using the declared Laravel relation and the current read
policies of both resources. Readers do not need edit access. Photos and
videos can be previewed while the record is open. Clicking a photo opens
the image viewer over the record. Set `OpenDetailImagesInNewTab: true` on the
attachment binding if photos should open via their authorized file link in a
new tab. Other files are downloads. The editor's own media lookup still
requires edit access.

Flint checks document structure and verifies each submitted image/video ID and
its kind against the record. The browser gets private panel URLs, not disk
names or object keys. Removing a placement does not detach the file. A newly
uploaded attachment belongs to the saved record; save the document to persist
its placement.

## The image dialog lets authors drag or resize the frame, select a fixed aspect
ratio or crop freely, and use arrow keys to adjust a focused frame or corner.
**Insert original** leaves the file untouched. Crop output uses the selected
pixels and an allowed browser encoding. If a frame is too large to encode
safely in the browser, choose a smaller frame or insert the full original.
Uploading still uses the attachment resource's disk, policies and validation.

### HTML source and visual editing

See [HTML source in React](starter-html-source-react.png) and
[the visual editor in Vue](starter-html-visual-vue.png). Both clients offer both modes.

Use `fields.HTML("html_annotation", "HTML annotation", fields.Editable())`
for a string or nullable string containing HTML. The React and Vue clients
start in source mode. The visual editor supports paragraphs, line breaks,
bold, italic, underline, flat ordered and unordered lists, and clearing
formatting. It accepts plain text from the clipboard. Switching modes without
editing preserves the original string. Undoing the full edit restores
the original value, including the distinction between a missing field,
`null` and an empty string. Equivalent nesting of bold, italic and underline
is accepted. A visual edit serializes the result as HTML and can normalize
whitespace, tag aliases and list structure.

If the visual editor cannot represent the markup, such as a table or a
paragraph with attributes, a full HTML document or unbalanced tags, it keeps the source open and explains why.
Source mode remains available for the full document. Read-only views show
escaped text. The field provides no HTML sanitization policy. Validate
submissions on the server and enforce the host's HTML policy before
rendering saved content on another page.

Custom pages can import `HtmlEditor` from `@assurrussa/flint-vue` or
`@assurrussa/flint-react`. Pass `id`, `label`, `value` and a `change`
callback (Vue event `@change`). A nullable input can emit `null` on undo.
Rebuild custom bundles with the matching SDK before enabling this field.

The starter's Demo messages form stores HTML and RichText independently.
It limits the HTML annotation to 128 KiB (131,072 UTF-8 bytes) on create
and update. Run the starter migrations to widen existing MySQL and MariaDB
columns to nullable `MEDIUMTEXT`. Other hosts choose a limit and column
type appropriate to their content.
