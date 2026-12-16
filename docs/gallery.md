# Ordered Media Gallery

`fields.Gallery` binds an ordered collection of saved attachment records onto an existing parent resource edit form, without creating a global media library or exposing public disks.

## Declaring a gallery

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

## Staged uploads and atomic versioned saves

- **Edit-only**: galleries attach to an existing saved parent record; `create` forms do not upload into an unsaved parent.
- **Staged receipts**: uploading a file stores bytes onto the attachment resource's private disk and returns an HMAC-SHA256 signed receipt (`resource`, `parent_id`, `field`, `actor`, `disk`, `key`, `size`, `mime`, `label`, `exp`). Receipts expire after 1 hour and cannot be replayed across actors, parents, or fields.
- **Atomic two-phase save**: `PATCH /{resource}/{id}/gallery/{field}` verifies the parent revision and every referenced child revision inside a single transaction, moves retained rows to unoccupied positions beyond the final range to respect `UNIQUE(parent_id, sort_order)`, creates rows for newly staged receipts, updates order and `CoverColumn`, removes unlinked rows, and bumps the parent revision.
- **Retention**: removing an item from a gallery deletes the attachment row only; the underlying private disk bytes are never deleted by panel mutations.
- **Conflicts**: a stale parent or child revision returns `409 Conflict` (`code: "record_changed"`) with the fresh gallery state so the editor can reload without silent overwrites.

## Security and read-only previews

- **Private previews**: `GET /{resource}/{id}/gallery/{field}/{item}` (and `?download=1`) checks read authorization on both the parent and attachment record and serves bytes with `Cache-Control: private, no-store` and `X-Content-Type-Options: nosniff`. Readers without edit permissions can view and download gallery items.
- **Role preview**: under read-only Role Preview, `saveUrl` and `uploadUrl` are omitted and direct writes are rejected on the server.
- **Shared SDK v2**: React (`GalleryEditor`) and Vue (`GalleryEditor`) share `createGalleryEditor` and `@layer flint.components` styles, including keyboard reorder buttons (`←` / `→`), drag-and-drop, explicit `"Uploaded, unsaved"` badges, and live region announcements.

## Business database

Leave both resources on the application connection or set `ModelOptions.Connection` on both to handles sharing one Laravel writer pool. Flint checks this when binding the catalogue and permits only file fields referenced by a gallery on an explicit connection. Parent revisions and attachment changes commit together on that pool. An explicit connection requires an explicit attachment deletion policy such as `ModelOptions.Delete` for removal. The gallery refuses to reorder a collection when the editor can see only some of its rows. Authorization continues to use the application database. Staging bytes on private storage happens separately from the database transaction.

With soft deletion, enforce position uniqueness only among active attachments.
An unconditional unique key on `(parent_id, sort_order)` reserves positions
even after deletion. Such a schema requires physical removal of the link
row or the database will reject a reorder and roll back the transaction.
If a delete callback changes another photo, Flint rechecks the remaining
rows and revisions before applying the new order. A later write cannot
silently replace a sibling's private file, even when the replacement has
the same display label and MIME type. A conflicting change rolls back the
gallery transaction. Storage keys stay on the server.

## Resumable staging

Select `resource.TUS` on the attachment file. The server resolves the private
disk, directory, media types and byte limit from that binding. The target is
the parent resource, saved record and gallery key. Authorization requires
both parent update access and attachment creation access.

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
