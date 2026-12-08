# GoUploads integration for Flint Resources

This optional module adapts an application-owned GoUploads runtime. The
ordinary Laravel multipart path does not depend on it. The module currently
uses the Flint checkout through a relative Go module replacement; it is
not a separately published Go module yet.

Use a dedicated GoUploads handler and a private storage prefix for the
resource. Configure original-only processing, a worker and its migrations
as described by GoUploads. The example below assumes those host services
are already configured:

```go
bridge, err := gouploads.New(gouploads.Config{
    Endpoint: "/uploads/tus",
    ChunkSize: chunkBytes, // exact GoUploads S3 part size; choose a bounded size locally
    Strategy: "flint-image",
    FileType: host.FileTypeImage,
    ResolveSlot: authorizeAndMapSlot,
    LookupFile: runtime.Files.GetByID,
    MatchStorage: usesTheConfiguredMediaDisk,
})
// Handle err before mount.
transport, err := host.NewStandardUploadHandler(uploadHandler, "/uploads")
// Handle err before mount. Register the named strategy on uploadHandler.
router.Handle("/uploads/tus", bridge.Transport(transport))
router.Handle("/uploads/tus/{path...}", bridge.Transport(transport)).Limits(web.Limits{Body: chunkBytes})
```

Laravel still caps the raw request body even when it skips automatic parsing.
Set the TUS route and reverse-proxy limits to allow the configured chunk size,
without increasing body limits on unrelated routes.

Mount both routes under the application's existing authentication and CSRF
middleware. Configure GoUploads with an explicit object-level authorizer,
a stable TUS actor, and a matching numeric actor resolver. Bind each
resource/field/tenant to a distinct, authorized namespace and verify the
row on every create, resume and completion. Keep the underlying handler
private; expose only the bridge, with the same origin as Flint. The bridge
rejects old-file replacement metadata and returns just the file ID on
completion. It does not implement authentication itself.

Declare the field against a mapped nullable string:

```go
fields.File("photo", "Photo", resource.Upload{
    Mode: resource.TUS, Resumable: bridge,
    Disk: "media", Directory: "media/v1/product-photos",
    Preview: resource.Image, MaxBytes: 64 << 20,
    MediaTypes: []string{"image/jpeg", "image/png"},
}, fields.Column("photo_key"))
```

The field is editable only on an existing record. Map the directory to the
actual final-object prefix, not the GoUploads staging prefix. For S3,
configure both GoUploads and Laravel against the same intended bucket:
GoUploads handles multipart staging and writes the final object; Laravel
reads that object directly via the configured disk. `MatchStorage` must
verify that this file comes from that authoritative storage mapping. Do not
fall back to a public URL for private media.

A completed TUS transfer is not necessarily a finalized file. Flint waits
for completion and revalidates the receipt against the current actor,
tenant, row, field, MIME and size before updating the record. An attachment
still goes through the normal authorized, revision-checked model write.
A replacement never deletes the old file automatically.

Run the bridge's protocol tests with `go test ./...` from this directory.
For the Chromium tests, first build Flint's embedded clients and set
`FLINT_PLAYWRIGHT_PACKAGE` to the absolute installed Playwright
`index.mjs`; use the normal `PLAYWRIGHT_BROWSERS_PATH` if needed. These tests
exercise real GoUploads local TUS and a controlled finalizer. To run
`TestBrowserResumesTUSOnS3` against a real worker and storage, also set
`FLINT_TUS_S3_TEST_POSTGRES`, `FLINT_TUS_S3_TEST_ENDPOINT`,
`FLINT_TUS_S3_TEST_BUCKET`, `FLINT_TUS_S3_TEST_KEY`, and
`FLINT_TUS_S3_TEST_SECRET`. Use a disposable PostgreSQL database and a
dedicated private bucket in `us-east-1`; the test adds migrations and
objects. It interrupts the first 5 MiB part, resumes with a second full
part and a short tail, and verifies both full bytes and a byte range via
Laravel after the actual GoUploads worker finalizes the object.

## Laravel-owned final storage and metadata

The alternative, opt-in runtime uses
[Laravel Go Uploads](https://github.com/assurrussa/laravel-go-uploads) to stage
GoUploads metadata and its Outbox job in the existing Laravel writer
transaction. Keep Laravel's queues separate. GoUploads still uses a private,
persistent **local** TUS spool; the worker and web app need access to that same
spool. Laravel's configured final disk can be local or S3. This path does not
replace the optional distributed S3 multipart staging described above.

Use `NewLaravelPersistence(writer, uploadConfig, finalDisk, jobsTable)`; it
builds the adapter from the same `uploadConfig.Public.Prefix` used by the
GoUploads runtime. Use that canonical lowercase prefix for the Resource's
upload directory too. The adapter rejects spellings that the GoUploads
finalizer would rewrite (e.g. `Media/Products` or `product--photos`) instead
of allowing completed files to fall back to local staging.
Pass its reader, transaction and Outbox producer to the host-owned GoUploads
SQL runtime and its storage as the final-storage override, as in the
[native Products example](native_browser_test.go). Run versioned migrations and
start the worker explicitly. For MySQL, configure the Laravel writer
connection with `Init: []string{"SET SESSION TRANSACTION ISOLATION LEVEL READ COMMITTED"}`.

Use the Flint bridge around the HTTP transport even for this optional
integration. It validates metadata and returns the receipt as a string;
mounting Laravel Go Uploads' raw TUS routes instead would skip those checks.
For streaming bodies, let the Laravel route cap admit one extra byte while
the GoUploads transport enforces the exact chunk limit and returns HTTP 413.
Authentication, CSRF and object-level policies remain the host's
responsibility. The browser fixture has a synthetic loopback credential and
is not production authentication guidance.

For the real panel login and form, use the [product video starter](../../examples/starter-video/README.md).
It uses the same Resource profiles and private Laravel disk for an ordinary
photo and a resumable MP4. The photo does not need GoUploads; only the MP4
uses the bridge, a persistent spool and the finalization worker.

From the Flint root, set `FLINT_PLAYWRIGHT_PACKAGE` to the installed Playwright
`index.mjs` and run `make test-starter-uploads`. SQLite/local works by default;
set `FLINT_TUS_NATIVE_POSTGRES` and `FLINT_TUS_NATIVE_MYSQL` to disposable
**loopback fixture-server** admin URLs ending in `/postgres` and `/mysql`
respectively for the other engines. The test creates and drops only its own
databases. Set the `FLINT_TUS_S3_TEST_*` variables above (except the legacy
PostgreSQL DSN) for the private loopback S3 final-disk cases; skip messages identify
unconfigured cases. Use a dedicated bucket with its own cleanup policy, as
fixtures leave namespaced final objects behind.
