# Resumable uploads for Flint Resources

An existing Laravel Go application can install the optional GoUploads module once. The module discovers the installed file fields, mounts TUS under the panel base, and runs original finalization against the Laravel writer. The application's resource policies govern uploads.

```go
uploads := gouploads.NewModule(gouploads.Options{})
video := uploads.Video()
video.Disk = "private-media" // optional Laravel disk override
video.MaxBytes = 64 << 20    // optional per-field limit

lessons := flint.Model(flint.Resource[Lesson]{
    Key: "lessons", Title: "Lessons",
    Concurrency: flint.Concurrency{RevisionColumn: "revision"},
    Fields: []flint.Field{
        fields.File("recording", "Recording", video, fields.Column("recording_key")),
    },
    Scope:     lessonScope,
    Authorize: authorizeLesson,
})

panel := flint.New(panelConfig, flint.CRUD(), uploads.Module(),
    flint.Module{ID: "courses", Resources: []flint.Registration{lessons}},
)
return panel.Run(options)
```

`Lesson`, its migration, `lessonPolicy`, host sign-in, and `panelConfig` belong to the application. The example uses a nullable scalar column and a saved row. An application with several video fields can use the same `uploads.Video()` as a named Flint upload profile. The default accepts MP4s up to 100 MiB and stores them below `flint-uploads` on the configured private disk. Existing multipart fields keep their own transport. Embedded React and Vue clients support the TUS flow.

Run the host's Laravel `migrate` command, then its usual HTTP command. Use `panel.Run(options)` at the host's normal entry point to start and drain services. For an application that already drives Laravel itself, wrap the server with `panel.RunServerRuntime(app.Context(ctx), app.Run)`. Laravel's SQLite driver uses WAL for file databases and a busy timeout. On MySQL, configure the Laravel writer with `SET SESSION TRANSACTION ISOLATION LEVEL READ COMMITTED` in its connection initializers. The optional helper `gouploads.ConfigureDatabase(cfg)` applies the initializer in the host's `Configure` callback.

### Storage and worker processes

For multipart media profiles alone, set `ProcessingOnly: true` alongside
`Processing` in `gouploads.Options`. Install the module once and attach the
processor to ordinary file fields. This mode shares the job queue and worker
lifecycle with resumable uploads. It skips the TUS routes, file staging,
finalization jobs and cleanup. The processor must have no legacy TUS strategy.
Run the application's migrations again when enabling resumable fields later.

The single-process default runs the worker with HTTP. For a separate worker set `Options.ExternalWorker` and run the same host binary with `flint:uploads:work`. Both processes use the same database, configuration, application key, and persistent local spool on the same node. The default spool is `storage/app/flint-upload-spool`, configurable via `Options.SpoolDirectory`. Laravel owns the final Local or S3 disk. Distinct filesystem roots on different HTTP replicas cannot resume each other's partial transfers.

The last chunk queues finalization before the server acknowledges it. A worker can finish the private original through an HTTP restart or a lost completion response. Attaching the file still requires the original actor, the same field and record, and the host's current policy. A stable database mapping supports namespaced string principals and string record IDs. `Options.LegacyStarter` keeps the previous starter's numeric administrator and record IDs, spool path, and strategy for existing deployments.

For an ordinary model-backed field, the edit form can offer the author's most recent ready replacement for 30 days (`Options.PendingTTL`). Saving the record consumes its receipt in the same writer transaction as the model change. If the save rolls back, the replacement remains available. Expired or previously consumed receipts cannot replace a saved value. The host owns retention of final objects, including files used outside Flint.

An application can grant the integration exclusive ownership of unclaimed private originals with `Options.OwnUnclaimedOriginals`. Enable it only when every use of a key begins with a committed model replacement or a confirmed inline attachment, and generated keys are never reused. The setting applies to new original-only TUS sessions. After the pending deadline the worker can remove an unclaimed replacement or unconfirmed inline upload from the exact private disk that accepted it. It commits a terminal decision before deleting bytes and resumes unfinished deletion after a restart. A saved replacement, a confirmed attachment, an original submitted for processing, and an original on a changed disk stay under host retention. Old sessions and receipts keep their prior retention policy.

The worker reclaims expired TUS session data after seven idle days by default. A queued handoff protects its source during worker downtime. Uploaded originals and derivatives follow host retention after file-transport cleanup. On shutdown, the worker stops taking new jobs and drains active work up to `Options.DrainTimeout` (default 30 seconds). `Options.CopyTimeout` defaults to ten minutes for the last-chunk recovery job and the streaming original copy. The finalizer holds a process lock on the shared spool during the copy and commits the completed file in a short writer transaction.

A host that enables Media Resizer supplies a `Processor` to `Options.Processing`. The integration advertises its processing strategy to eligible video fields and registers jobs on the same worker. `Options.Events` and `Options.Live` connect optional realtime notifications. The original transfer and authorized status checks work with these options omitted.

### External module test

The nested module currently uses the checkout through a local Go replacement. Run `go test -run '^TestModuleResumesExternalResourceAndFinalizesAfterLastPatch$' -count=1` in this directory to exercise a Laravel host using public Flint APIs. It resumes an existing MP4 after replacing the HTTP runtime, restarts again immediately after the final PATCH, checks the private object's bytes and replays completion.

SQLite and a temporary local disk are the defaults. Run the same test with `FLINT_MODULE_TEST_DB_URL` pointing to a new, empty loopback PostgreSQL or MySQL database. For an S3 final disk set `FLINT_MODULE_TEST_DISK=s3` together with `FLINT_TUS_S3_TEST_ENDPOINT`, `FLINT_TUS_S3_TEST_BUCKET`, `FLINT_TUS_S3_TEST_KEY` and `FLINT_TUS_S3_TEST_SECRET`. Use a disposable private bucket and a separate empty database per invocation.

`TestOwnedOriginalCleanupRetainsClaimedFilesAndRetriesInterruptedDeletion` runs on a temporary SQLite database by default. Set `FLINT_GC_TEST_DB_URL` to a separate empty loopback PostgreSQL or MySQL database to verify claim and cleanup transactions there. With the S3 fixture configured, `TestOwnedOriginalCleanupOnS3` also checks physical deletion in the private bucket.

## Low-level bridge for an existing GoUploads installation

An application that already owns the runtime and worker can continue to use the lower-level bridge.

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

For the real panel login and form, use the [starter video guide](../../examples/starter/VIDEO.md).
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
