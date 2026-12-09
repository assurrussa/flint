# Flint Starter: resumable video

This command builds the full Flint Starter used by Dokploy. It keeps the
same Laravel application and independent administrator sessions, with MP4 fields
on saved demo products and posts. The reusable Flint library and lightweight
local starter do not import GoUploads.

Run from this directory. Fill in a **private** Laravel disk and a persistent
application directory for both the final local disk (if used) and the temporary
TUS spool. Do not use a public bucket or distribute the local spool across
independent web replicas.

```sh
export APP_ENV=local
export APP_URL=http://127.0.0.1:8010
export SERVER_HOST=127.0.0.1 SERVER_PORT=8010
export APP_KEY="base64:$(openssl rand -base64 32)"

go run . migrate
go run . db:seed demo-catalog
go run . db:seed demo-message
go run . flint:admin:create editor@example.test
go run . serve
```

Open **Demo products**. Upload a photo when creating or editing a product
through the regular Laravel form. To upload an MP4 up to 100 MiB, open a
saved product and select the video. Save once the upload has finalized; a
finished transfer alone does not attach a file. If you are signed out during the upload,
sign in to the same account, open the same product, and reselect the unchanged
file. The browser obtains the existing offset rather than uploading from zero.
The session can rotate; the server continues to bind the upload to the same
account, field and record. Another account cannot resume it, even if both
accounts can edit that product. The ordinary product revision still protects
the final form save.

Use Laravel's `FILESYSTEM_DISK` for the final private disk. The example starts
one GoUploads finalization worker when serving and initializes only its
namespaced upload tables on the Laravel writer. It does not replace Laravel's
queue worker. For PostgreSQL, put worker-relevant session settings in the writer
DSN, not in Laravel connection initialization statements. For MySQL, this
full starter sets READ COMMITTED on its Laravel connection as required
for GoUploads finalization. It does not change the server default. There is no transcoding,
draft product creation, or automatic deletion of replaced videos.

## Try video on a saved demo post

**Demo messages** has a separate **Message video** field on the same
starter. The video is a field on the saved record, not an inline node in its
formatted body. No per-resource flag or route is required.

Open **Demo messages → A morning by the coast → Edit**. Select an MP4, wait
for processing, save and reopen the same record to play it. The named seeder
does not overwrite changes to the post or its sample images. If you already
use the ordinary starter, stop it and point this process at the same database,
application path and app key before running the commands. Otherwise follow
the setup above to create a local administrator on the video example's database.

Products, posts and sellers share one authenticated TUS endpoint and one
finalizer. **Demo sellers → Northwind Works → Edit** uses the same video
profile under a different field name (`clip`), with a 2 MiB limit and the
`seller-clips` subdirectory. Adding a video field to another Resource does
not require editing the upload transport. The host's Resource policy still
controls access to the individual row. The underlying GoUploads original
runtime requires an existing record with a positive numeric ID.

## Enable MP4 in the Dokploy starter

Keep the existing [Dokploy Compose starter](../starter/README.md#deploy-the-starter-on-dokploy).
Video is enabled by default in the full Dokploy starter. To disable it, set
`FLINT_STARTER_VIDEO=false` and recreate the services with the updated
environment. No video-specific image build is needed. The opt-out removes TUS
routes and the video field and stops the GoUploads finalizer; it does not delete
files or upload metadata. The same `flint-starter` executable runs migrations, web and
Laravel `queue:work` with the same module configuration. Only the web process
starts the GoUploads finalizer, and it does not start when video is disabled.
The standalone video example also enables MP4 by default for local development; the
lightweight `examples/starter` remains independent of GoUploads.

- Saved products, posts and sellers demonstrate resumable video by default.
  Disabling product photos does not disable video. Run the relevant starter
  seeder if its sample record does not exist. Finish pending uploads before
  changing a field's disk or directory, or changing the base path.
- Keep exactly **one admin replica**, with the old process stopped before the
  new one starts. Do not move it to a node without its named volumes. Keep
  `video_spool` even when the final disk is S3: it holds unfinished upload
  bytes. PostgreSQL holds upload metadata and finalization jobs; keep its
  volume, the application key, and the persistent disk through replacements.
- For private local storage, keep `FILESYSTEM_DISK=local` and the
  `demo_product_videos` volume, which stores the default final video directory.
  For private S3, set `FILESYSTEM_DISK=s3`, `AWS_BUCKET`, the region and
  credentials; use `AWS_ENDPOINT` and `AWS_USE_PATH_STYLE_ENDPOINT=true` for
  a compatible provider if required. Do not enable public bucket access.
  The panel reads files through the authorized Laravel route. Changing the
  disk does not move existing objects; migrate them separately before a cutover.
- Keep HTTPS in front of the admin, and forward TUS `OPTIONS`, `POST`,
  `HEAD` and `PATCH` to it without caching. An MP4 can be up to 100 MiB,
  transferred in 1 MiB chunks.

To confirm a deployment, upload an MP4 into a saved record and interrupt a
transfer. Stop and replace the admin container without deleting volumes. Open
the same record as the same administrator and select the unchanged file. The
upload should continue from the saved offset. After processing, save the form
and reopen it to play the video. Remove the field's file and save again; the
record URL stops serving it while the original object stays on the private
disk. Repeat on S3 separately if that is the deployed final disk.

## Upgrade from the standalone video preview

This is the first full Dokploy starter that includes the video module. A
standard earlier Dokploy starter had no TUS uploads to migrate. The earlier
standalone `starter-video` preview used different TUS URLs, owner bindings
and storage object types. There are no legacy routes or aliases. An upload
in progress, a queued finalization, and a completed but unsaved upload do
not carry over across this upgrade. Videos already saved on records retain
their disk keys; keep their database, disk and volumes.

If you already run that preview, use this cutover order:

1. Stop users from starting new uploads on the old version, but leave the
   existing HTTP process, TUS routes and finalizer running.
2. On the old version, finish outstanding transfers, wait for processing,
   then **save each record and reopen it**. A completed transfer or an empty
   worker queue does not mean that the browser has attached the file.
3. Before replacing the process, check both the old upload sessions and its
   Outbox queue: no transfers still to resume, no uploaded files still to
   attach, and no finalization jobs queued, active, retrying, or failed and
   awaiting recovery. If in doubt, keep the old version running rather than
   letting the new version attempt recovery.
4. Upgrade without deleting volumes or changing disks. Confirm one previously
   saved video still plays, then upload and save a new video on the new
   version. If an old upload was intentionally abandoned, start it again
   from the original file under the new version; do not reuse its receipt.

## Verify

From the Flint repository root, with Playwright and Chromium installed:

```sh
FLINT_PLAYWRIGHT_PACKAGE=/absolute/path/to/playwright/index.mjs make test-starter-video
```

The default browser test uses disposable SQLite and local disk. Set
`FLINT_TEST_STARTER_VIDEO_DATABASE_URL` to an isolated, initially empty
PostgreSQL or MySQL database. Give each client a separate empty database
and run one test directly from this directory with
`go test -race -v -run 'TestMessageVideoAfterSignIn/react$' .`.
Use `TestProductVideoAfterSignIn` for the product example or `vue` for the other client. Set
`FLINT_TEST_STARTER_VIDEO_FILESYSTEM_DISK=s3` and the matching
`FLINT_TEST_STARTER_VIDEO_AWS_*` settings for a private disposable test bucket.


To verify a production-mode process replacement locally without Docker, first
build the shared starter executable. The browser fixture starts it behind a
loopback TLS proxy, replaces the process on the same app directory and
database after a committed PATCH, and finishes the same upload. It uses
synthetic owners with MFA off in the fixture only. This does not verify the
container image, volume mounts or public ingress.

```sh
CGO_ENABLED=0 go build -mod=readonly -buildvcs=false -o /tmp/flint-starter .
FLINT_STARTER_VIDEO_BINARY=/tmp/flint-starter \
  FLINT_PLAYWRIGHT_PACKAGE=/absolute/path/to/playwright/index.mjs \
  go test -race -v -count=1 -run '^TestVideo(RuntimeFlagOnSharedBinary|AcrossProcessRestart)$' .
```

Run these commands from `examples/starter-video`; the same optional database
and S3 fixture variables apply. With PostgreSQL or MySQL, run one subtest at a
time against a distinct empty database, for example
`-run '^TestVideoAcrossProcessRestart/products/react$'`.
