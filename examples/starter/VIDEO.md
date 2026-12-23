# Flint Starter media uploads

The same Flint Starter runs locally and on Dokploy. Enable Media Resizer to
resize photos and compress MP4 uploads. WebSocket status updates are optional.
The reusable Flint library and the minimal embedding example do not depend on
GoUploads.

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
for GoUploads finalization. It does not change the server default. The
resumable fields accept saved records. Previously attached objects follow the
host's retention policy.

## Try video on a saved demo post

**Demo messages** has a separate **Message video** field on the same
starter. The standalone field is available while editing the saved record. The
same TUS endpoint handles videos added to the RichText editor. Once the
server receives every byte, the upload can finish after the editor closes.
Reopen the post to see its video attachments and choose where to insert a
video. The publication body changes when the author saves it.

Open **Demo messages → A morning by the coast → Edit**. Select an MP4, wait
for the upload to finish, save and reopen the same record to play it. The named seeder
does not overwrite changes to the post or its sample images. Use the same
starter account and database; video does not require a second application.

Products, posts and sellers share one authenticated TUS endpoint and one
finalizer. **Demo sellers → Northwind Works → Edit** uses the same video
profile under a different field name (`clip`), with a 2 MiB limit and the
`seller-clips` subdirectory. Adding a video field to another Resource does
not require editing the upload transport. The host's Resource policy still
controls access to the individual row. The underlying GoUploads original
runtime requires an existing record with a positive numeric ID.

## Receive upload status over WebSocket

Set `FLINT_REALTIME=true` and build the starter web assets. The flag defaults
to false and applies to the web process. Independent Flint mode uses a private
channel for upload status. The host-login category demo uses the same gateway
with its own channel and access policy. `FLINT_UPLOAD_REALTIME` remains an
alias for enabling upload updates.

The embedded gateway is the default. Serve WebSocket upgrades under `/app/`
on the browser-facing `APP_URL` origin, with WSS behind HTTPS. The gateway
derives its signing key from Laravel's `APP_KEY` unless you set
`REVERB_APP_SECRET`. The public `REVERB_APP_ID` and `REVERB_APP_KEY` default to
`starter` and `starter-live`.

The private channel signals that the browser should check its authenticated
upload receipt. If the socket is disabled, interrupted or loses a hint, the
form continues checking the receipt over HTTP.

The upload form shows the connection while checking finalization or compression.
The Insert video dialog shows it while open. **WebSocket connected** means the
private channel accepted the subscription. **Checking status over HTTP** means
the browser is polling the same authorized receipt.

### Use a separate GoWebSockets process

In independent Flint mode, configure the web process to use an existing
protected GoWebSockets gateway.

```dotenv
FLINT_REALTIME=true
FLINT_UPLOAD_REALTIME_EXTERNAL=true
REVERB_SCHEME=https
REVERB_HOST=socket.example.test
REVERB_PORT=443
FLINT_UPLOAD_REALTIME_CONTROL_URL=https://socket-control.internal.example.test
```

The browser and Laravel publisher both use the Reverb-compatible public
endpoint. Use HTTPS for remote endpoints. HTTP is available for local loopback
tests. Set `REVERB_APP_ID`, `REVERB_APP_KEY` and an explicit
`REVERB_APP_SECRET` to match the protected gateway app.

Allow the starter's `APP_URL` on the gateway and set its `authorizerOrigin` to
reach Flint's `POST /_gowebsocket/v1/apps/{appID}/authorize` route. Give the
gateway separate random `controlToken` and `authorizerToken` credentials,
distinct from the app secret. Supply them to Flint as
`FLINT_UPLOAD_REALTIME_CONTROL_TOKEN` and `FLINT_UPLOAD_REALTIME_AUTH_TOKEN`,
respectively. Restrict the authorization route and the gateway control endpoint
to the corresponding services through private ingress. Browser subscription
authorization stays on the Flint origin and service tokens stay server-side.
See the [protected GoWebSockets configuration](https://github.com/assurrussa/gowebsocket/tree/master/cmd/gowebsocket#connect-a-host-that-can-revoke-protected-subscriptions).
The Dokploy compose file passes these settings to the admin web process.

To exercise the same upload form against a separate process locally, build
the Starter web assets, set `FLINT_PLAYWRIGHT_PACKAGE` and point
`FLINT_TEST_UPLOAD_GATEWAY_BIN` at the standalone GoWebSockets executable.
Run the following from `examples/starter` with a disposable local SQLite
database per test. For PostgreSQL or MySQL, use the isolated database
setup below and run one client and mode per fresh database.

```sh
go test -race -count=1 -v -run '^TestExternalUploadRealtimeAfterSignIn$' .
```

React and Vue each exercise delivery, a lost notification, a blocked
WebSocket, cross-user subscription denial and native logout. A second
administrator must successfully subscribe to their own channel before
their request for the owner's channel receives HTTP 403. Blocking every
WebSocket attempt must still allow the HTTP receipt to progress from
202 to 200 and the saved file to match the original bytes.

In the delivery, lost-hint and cross-user scenarios, the browser test holds
the real HTTP 200 receipt until the original socket receives the upload event.
Otherwise a fast poll can close the connection between the database commit
and event delivery. Pending responses and HTTP-only fallback run normally.

The Go test passes a single scenario name to Playwright. To verify the
logout assertion before the matrix, run the separate negative control on
SQLite with the same Playwright module and gateway executable.

```sh
go test -tags=uploadcontrol -race -count=1 -v -run '^TestExternalUploadRevocationControl$' .
```

The control keeps the React session active. It must fail with
`The gateway delivered a private hint after logout.` and `2 !== 1`.
A setup error or timeout does not count. Ordinary test builds exclude this
control. With logout enabled, the original socket must answer ping and
receive only the first hint.

## Connect Media Resizer

Create an API token in Media Resizer's **API Access** section. The starter
enables processing when both settings are present. The Dokploy stack forwards
these settings to the admin process.

```sh
export FLINT_MEDIA_RESIZER_URL=https://media.example.test/jobs
# Supply FLINT_MEDIA_RESIZER_TOKEN from the environment.
```

Use a Media Resizer instance with durable admission available and an `APP_URL`
that the instance can reach. Flint submits its source URL and
`notify_webhook_url` for each job. The callback wakes a status check.
Flint uses the token to confirm the job and fetch its result through the API.
A scheduled check covers missed callbacks. The job identifier and callback
address are generated by Flint. The browser only reads Flint's authorized
status and file routes. Save results on the private Laravel disk before the
Resizer artifact expires, normally after 24 hours.

The starter declares reusable profiles in [processing.go](processing.go):

- **Photo.** New photos automatically get PNG `preview` (320 × 320) and PNG
  `display` (1280 × 1280), each fitting inside its size limit. `display` is
  the main version.
- **Video.** Select **Create a compressed copy** for an MP4 to produce a
  `compressed` version. Leave the checkbox clear to keep the uploaded MP4
  without processing. Configure the shared video profile as automatic when
  its fields should compress every new MP4. Existing WebM attachments
  remain playable.

Each version is stored separately on the same private disk. The default
`KeepOriginal=false` promotes the primary version after all configured output
has been saved. The worker removes the source after the new key is committed.
If processing fails or the artifact expires, the uploaded source stays
available for playback and retry. Use the edit form for the product or file
to retry a failed job. With `KeepOriginal=true`, the field keeps
the original and stores the resized versions alongside it. Existing saved
links and older uploads retain their behavior.

`FLINT_VIDEO_PROCESSING_ALL` remains a transition alias for the starter's
automatic video profile. Hosts upgrading a previously configured integration
can keep the old variables until pending legacy jobs have drained. Use the
new address and token variables for a fresh installation.

## Enable MP4 in the Dokploy starter

Keep the existing [Dokploy Compose starter](README.md#deploy-the-starter-on-dokploy).
Video is enabled by default in the full Dokploy starter. To disable it, set
`FLINT_STARTER_VIDEO=false` and recreate the services with the updated
environment. No video-specific image build is needed. The opt-out removes TUS
routes and resumable video fields. It preserves files, pending finalization
tickets and upload metadata.

With `FLINT_MEDIA_RESIZER_URL` and `FLINT_MEDIA_RESIZER_TOKEN` configured,
product and post photos still get their preview and display versions. The
shared worker handles these jobs without opening the video spool or cleaning
TUS sessions. It defers pending managed video jobs without spending retries
until video is enabled again. Remote processing deadlines still apply.
Run the normal Laravel migrations when changing modes. To stop
new processing as well, unset both Media Resizer settings. Saved photo and
video versions remain readable through authorized records.

The same `flint-starter` executable runs migrations, web and
Laravel `queue:work` with the same module configuration. The web process
starts the GoUploads finalizer by default. An explicit upload worker can
consume the queue instead.
The same starter enables MP4 by default for independent local development.
The Flint library and `examples/minimal` do not depend on GoUploads.

- Saved products, posts and sellers demonstrate resumable video by default.
  Disabling product photos does not disable video. Run the relevant starter
  seeder if its sample record does not exist. Finish pending uploads before
  changing a field's disk or directory, or changing the base path.
- Keep the admin and its upload worker on one VPS. Mount the same persistent
  `video_spool` through process replacement, including when the final disk is S3.
  Preserve the database, Laravel application key and final disk. For an explicit
  worker process, set `FLINT_UPLOAD_EXTERNAL_WORKER=true` and run
  `flint-starter flint:uploads:work` with the same config and mounts.
  In Dokploy this command needs its own service. The default `queue:work`
  service runs Laravel jobs.
- The starter reclaims expired uncommitted private originals from new
  original-only sessions. The 30-day deadline applies to ready replacements
  and video awaiting inline confirmation. Saved files and media sent for
  compression follow the host's retention policy.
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

Products store the photo and video keys in `demo_products.photo_key` and
`demo_products.video_key`. Removing or replacing a saved file changes the key
when the form is saved. Moving the product to the trash hides its file routes
until restore. Previously saved objects follow host retention.

The **Files** resource uses the separate `demo_message_attachments` table. Each
row belongs to a single publication through `post_id` and points to one private
file. The list shows the format and a direct file action. Open a row to see its
size from the protected file response. Removing a file from the publication's
text, detaching the file row, and removing the underlying bytes are separate
operations.

To confirm a deployment, upload an MP4 into a saved record and interrupt a
transfer. Stop and replace the admin container without deleting volumes. Open
the same record as the same administrator and select the unchanged file. The
upload should continue from the saved offset. Save the form and reopen it to
play the video and check its processing status. Removing the attached file
on save disables its record URL. The host's retention policy covers detached
saved versions. Repeat on S3 separately if that is the deployed final disk.

## Verify

From the Flint repository root, with Playwright and Chromium installed:

```sh
FLINT_PLAYWRIGHT_PACKAGE=/absolute/path/to/playwright/index.mjs make test-starter-video
```

The Make target builds the starter web assets used by the realtime browser
fixture. The default browser test uses disposable SQLite and local disk. Set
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

Run these commands from `examples/starter`; the same optional database
and S3 fixture variables apply. With PostgreSQL or MySQL, run one subtest at a
time against a distinct empty database, for example
`-run '^TestVideoAcrossProcessRestart/products/react$'`.

With video, independent Flint login and queue monitoring enabled, **Queues**
shows **Outbox / Upload finalization** alongside Laravel Queue. It reads the
existing worker’s Outbox statistics, without starting another worker or adding
controls to the Outbox rows. Turning off video leaves the native queue monitor.

### Verify a real Media Resizer

The local release gate runs this check. To reproduce it separately, run
the commands below from the Flint root on an isolated development machine.
It requires a local Media Resizer checkout containing the pinned object
`1bf91178204ccd1430c487203da27b60bf998f4c` (`v0.0.12`), Go, Node,
Python 3.12+, Chromium, Docker with `postgres:17-alpine` already present,
FFmpeg and libvips command-line tools. Install the browser with
`make browser-install`. Use a clean working tree when recording evidence.

```sh
export FLINT_TEST_MEDIA_RESIZER_SOURCE=../media-resizer
export FLINT_REPORT_DIR="$(mktemp -d)"
make test-real-media
```

The runner builds the pinned Git archive and the Starter test binary once.
Each client and retention policy gets its own processor, PostgreSQL database,
login, queue, storage, API token and signing keys. Up to four recovery
cases run at once. Use `FLINT_TEST_SERIAL=1` for sequential execution. Only loopback addresses are used. The test discards them
when it exits. If native libvips is unavailable, set
`FLINT_TEST_VIPS_IMAGE` to a trusted local image ID (`sha256:…`) containing
`vips`, `vipsthumbnail` and `vipsheader`. The runner disables the container
network, mounts only the processor work directory and never pulls the image.

The report in `$FLINT_REPORT_DIR/real-media.json` records the two revisions,
tool versions and explicit passes. A missing or skipped client fails the run.
Without `FLINT_REPORT_DIR` the same checks run without saving evidence.

| Run | Evidence |
| --- | --- |
| Managed, per-attempt proof | React and Vue open the editor, save and reopen a private MP4 and a two-colour PNG, check byte ranges, image dimensions, colours, stable placement and guest denial. A signed-in staff member without access to the post receives 403 for the post, photo and variants. |
| Legacy signed callback | Each client exercises the signed video path for draining existing jobs. |
| Managed recovery | Starter HTTP tests for each client configuration run both photo policies. The real worker receives a damaged copy, exhausts its attempts and accepts a new retry. The private original remains readable during failure. |
| Restart and opt-out | The supervisor kills its test worker during an authorized source download. After restart the worker fetches the source again without a second admission. A relay rejects a callback, then acknowledges a redelivery without forwarding it. Another restart and reconciliation recover the variants. Repeated and stale wakeups cannot promote twice. Disabling the integration keeps saved data and adds no jobs. |

The recovery fixture deliberately blocks status requests during delivery,
shortens the queue reservation for damaged input and replays callback URLs.
The real worker supplies job states and artifacts. Allow several minutes
for its retry policy. The separate B2.3 check in `make test-integrations`
uses an HTTP simulator and needs no processor.

#### Use an existing disposable loopback service

After `make starter-assets`, set `FLINT_PLAYWRIGHT_PACKAGE` to the absolute
path of `examples/starter/web/node_modules/playwright/index.mjs`.
Provide `FLINT_TEST_MEDIA_RESIZER_URL` (service origin or jobs endpoint),
`FLINT_TEST_MEDIA_RESIZER_TOKEN` and `FLINT_TEST_MANAGED_MEDIA=true`.
Supply `FLINT_TEST_MEDIA_RESIZER_WEBHOOK_SECRET` only when the processor
signs its notifications. For the legacy signed video check set
`FLINT_TEST_MANAGED_MEDIA=false` and provide that signing secret. A legacy
run without a secret exercises polling and cannot prove signed delivery.

```sh
go -C examples/starter test -race -count=1 -v -run '^TestBrowserRealMediaProcessing$' .
```

For PostgreSQL or MySQL and a private S3-compatible bucket, use the
fixture variables above and one browser subtest per fresh disposable
database and bucket, e.g. `-run '^TestBrowserRealMediaProcessing$/^react$'`.
Keep both storage and processor endpoints on loopback. Do not use production
data or credentials. This browser command never stops the service.
