# Flint Starter: resumable video

This optional executable runs the same Flint Starter and its real independent
administrator sessions. It adds an MP4 field to the existing **Demo products**
resource, after a product is saved. It does not change the normal Starter
executable, the public Flint dependency graph, or the standalone GoUploads
adapter module.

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
optional executable sets READ COMMITTED on its Laravel connection as required
for GoUploads finalization. It does not change the server default. There is no transcoding,
draft product creation, or automatic deletion of replaced videos.

## Try video on the saved demo post instead

Run the same executable with `FLINT_STARTER_VIDEO_TARGET=messages` on each
command. This enables **Demo messages** and adds a separate **Message video**
field to the existing editor. The video is an attachment on the record, not
an inline node in its formatted body. The default `products` mode is unchanged.

```sh
export FLINT_STARTER_VIDEO_TARGET=messages
go run . migrate
go run . db:seed demo-message
go run . serve
```

Open **Demo messages → A morning by the coast → Edit**. Select an MP4, wait
for processing, save and reopen the same record to play it. The named seeder
does not overwrite changes to the post or its sample images. If you already
use the ordinary starter, stop it and point this process at the same database,
application path and app key before running the commands. Otherwise follow
the setup above to create a local administrator on the video example's database.

Both targets share the existing private video disk, spool and finalization
worker. The active target exposes only its own TUS routes, with separate
product/message bindings. Finish pending transfers before switching targets.

## Enable MP4 in the Dokploy starter

Keep the existing [Dokploy Compose starter](../starter/README.md#deploy-the-starter-on-dokploy).
Video is off by default. Set `FLINT_STARTER_VIDEO=true` and rebuild the image:
the same flag enables the optional executable at build time and selects it for
the `admin` service at runtime. Startup runs Laravel migrations using the same
executable that will serve, so the enabled target's tables exist. Ordinary
entrypoint commands still use `flint-starter`. The separate `worker` service
runs Laravel `queue:work`; only the web process starts a GoUploads finalizer.

- Select `FLINT_STARTER_VIDEO_TARGET=products` (default) or `messages`.
  Only one target is active. Finish pending uploads before changing the
  target, base path, or disk. Run the relevant demo seeder in the admin
  console if its sample record does not exist.
- Keep exactly **one admin replica**, with the old process stopped before the
  new one starts. Do not move it to a node without its named volumes. Keep
  `video_spool` even when the final disk is S3: it holds unfinished upload
  bytes. PostgreSQL holds upload metadata and finalization jobs; keep its
  volume, the application key, and the persistent disk through replacements.
- For private local storage, keep `FILESYSTEM_DISK=local` and the
  `demo_product_videos` volume, which stores final video for either target.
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
build the optional executable. The browser fixture starts it behind a
loopback TLS proxy, replaces the process on the same app directory and
database after a committed PATCH, and finishes the same upload. It uses
synthetic owners with MFA off in the fixture only. This does not verify the
container image, volume mounts or public ingress.

```sh
CGO_ENABLED=0 go build -mod=readonly -buildvcs=false -o /tmp/flint-starter-video .
FLINT_STARTER_VIDEO_BINARY=/tmp/flint-starter-video \
  FLINT_PLAYWRIGHT_PACKAGE=/absolute/path/to/playwright/index.mjs \
  go test -race -v -count=1 -run '^TestVideoAcrossProcessRestart$' .
```

Run these commands from `examples/starter-video`; the same optional database
and S3 fixture variables apply. With PostgreSQL or MySQL, run one subtest at a
time against a distinct empty database, for example
`-run '^TestVideoAcrossProcessRestart/products/react$'`.
