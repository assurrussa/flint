# Images and file uploads

If you already have a URL, [display an image or avatar](#image-and-avatar-fields).
To accept a file, [choose a Laravel disk](#file-fields) and store its key
on the model. [Share an upload profile](#shared-upload-profiles) across
resources when they use the same rules.

## Image and avatar fields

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

## File fields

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

### Shared upload profiles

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
