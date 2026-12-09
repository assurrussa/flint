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
draft product creation, automatic deletion of replaced videos, or Dokploy
rollout in this example.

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
