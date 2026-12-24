package gouploads_test

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/integrations/gouploads"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

//go:embed testdata/clip.mp4.b64
var clipBase64 string

const lessonTableSQL = "CREATE TABLE lessons (id VARCHAR(96) PRIMARY KEY, source TEXT, revision INTEGER NOT NULL DEFAULT 1)"

const otherEditor = "another-user"

type hostLesson struct {
	ID       string
	Source   *string
	Revision int64
}

type lessonProcessing struct {
	resource.FileProcessor
	automatic bool
}

func (p lessonProcessing) Automatic() bool { return p.automatic }

func (hostLesson) TableName() string { return "lessons" }

func requireUploadFixture(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
}

func TestModuleResumesExternalResourceAndFinalizesAfterLastPatch(t *testing.T) {
	requireUploadFixture(t)
	dir := t.TempDir()
	dsn := os.Getenv("FLINT_MODULE_TEST_DB_URL")
	if dsn == "" {
		dsn = "sqlite:" + filepath.Join(dir, "app.sqlite")
	} else {
		assertFixtureURL(t, dsn)
	}
	disk := fixtureFinalDisk(t, dir)
	record := "a3f78b78-fabf-4269-b096-b298406e32fe"
	subject := "42a90d24-8c20-4404-997d-fce204fc8cb0"
	principal := flint.Principal{Namespace: "customers", Subject: subject}
	slot := resource.UploadTarget{Resource: "lessons", Field: "video", RecordID: record}
	clip, err := base64.StdEncoding.DecodeString(strings.TrimSpace(clipBase64))
	if err != nil {
		t.Fatal(err)
	}
	var sessionPath string
	for phase := range 3 {
		uploads, panel, client := newUploadHost(t, dir, dsn, disk, principal, phase == 2, gouploads.Options{}, lessonProcessing{})
		ctx := client.Context()
		if phase == 0 {
			client.Command("list").AssertSuccessful().AssertOutputContains("flint:uploads:work")
			client.Command("migrate --force").AssertSuccessful()
			if _, err := db.Exec(ctx, lessonTableSQL); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(ctx, "INSERT INTO lessons(id) VALUES (?)", record); err != nil {
				t.Fatal(err)
			}
		}
		err := panel.RunServerRuntime(ctx, func(ctx context.Context) error {
			actor := flint.WithPrincipal(ctx, principal)
			desc, err := uploads.Prepare(actor, slot)
			if err != nil || desc.Endpoint != "/staff/media/tus" {
				t.Fatalf("prepare: %+v, %v", desc, err)
			}
			switch phase {
			case 0:
				desc.Metadata["filename"] = "lesson.mp4"
				if desc.ProcessingRequired || desc.ProcessingMetadata["flint_media_process"] != "true" {
					t.Fatalf("managed file choice not advertised: %+v", desc)
				}
				desc.Metadata["flint_media_process"] = "true"
				create := client.WithHeader("Upload-Length", strconv.Itoa(len(clip))).
					WithHeader("Upload-Metadata", moduleMetadata(desc.Metadata)).Post(desc.Endpoint, nil)
				create.AssertStatus(http.StatusCreated)
				location, err := url.Parse(create.Header.Get("Location"))
				if err != nil {
					t.Fatal(err)
				}
				sessionPath = location.Path
				client.WithHeader("Upload-Offset", "0").
					PatchBody(sessionPath, "application/offset+octet-stream", clip[:1024]).AssertStatus(http.StatusNoContent)
			case 1:
				client.WithHeader("X-Test-Namespace", "other").Head(sessionPath).AssertStatus(http.StatusForbidden)
				client.Head(sessionPath).AssertHeader("Upload-Offset", "1024")
				client.WithHeader("Upload-Offset", "1024").
					PatchBody(sessionPath, "application/offset+octet-stream", clip[1024:]).AssertStatus(http.StatusNoContent)
				// The browser and HTTP process stop immediately without POST /complete.
			case 2:
				verifyFinalTransfer(actor, t, uploads, client, principal, slot, sessionPath, clip)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestManagedTUSChoiceSurvivesHTTPCompletionWithoutWorker(t *testing.T) {
	requireUploadFixture(t)
	for _, tc := range []struct {
		name      string
		processor resource.FileProcessor
		choice    bool
		want      bool
	}{
		{name: "unconfigured field", choice: true},
		{name: "manual omitted", processor: lessonProcessing{}},
		{name: "manual selected", processor: lessonProcessing{}, choice: true, want: true},
		{name: "automatic", processor: lessonProcessing{automatic: true}, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			principal := flint.Principal{Namespace: "customers", Subject: "uploader"}
			options := gouploads.Options{}
			uploads, panel, client := newUploadHost(t, dir, "sqlite:"+filepath.Join(dir, "app.sqlite"),
				config.LocalDisk{Root: filepath.Join(dir, "media")}, principal, false, options, tc.processor)
			client.Command("migrate --force").AssertSuccessful()
			ctx := client.Context()
			if _, err := db.Exec(ctx, lessonTableSQL); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(ctx, "INSERT INTO lessons(id) VALUES (?)", "course"); err != nil {
				t.Fatal(err)
			}
			if err := panel.RunServerRuntime(ctx, func(ctx context.Context) error {
				actor := flint.WithPrincipal(ctx, principal)
				slot := resource.UploadTarget{Resource: "lessons", Field: "video", RecordID: "course"}
				session := uploadProcessingFixture(t, actor, uploads, client, slot, tc.choice)
				for range 2 {
					client.Post(session+"/complete", nil).AssertStatus(http.StatusAccepted).AssertJSONPath("file.id", "1")
				}
				// Native finalization acknowledges the file ID before its
				// durable worker confirms readiness. The choice must already
				// be recoverable from that exact ID without the worker.
				const choices = "flint_gouploads_processing_choices"
				const finalizations = "gouploads_finalizations"
				count, err := db.Table(choices).Join(finalizations, choices+".finalization_key", "=", finalizations+".finalization_key").
					WhereEq(finalizations+".file_id", 1).Count(ctx)
				if err != nil || count > 1 || (count == 1) != tc.want {
					t.Fatalf("unexpected persisted choices: %d, %v", count, err)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func uploadProcessingFixture(
	t *testing.T, actor context.Context, uploads *gouploads.Uploads, client *laraveltest.Client,
	slot resource.UploadTarget, selectCopy bool,
) string {
	t.Helper()
	desc, err := uploads.Prepare(actor, slot)
	if err != nil {
		t.Fatal(err)
	}
	clip, err := base64.StdEncoding.DecodeString(strings.TrimSpace(clipBase64))
	if err != nil {
		t.Fatal(err)
	}
	desc.Metadata["filename"] = "lesson.mp4"
	if selectCopy {
		desc.Metadata["flint_media_process"] = "true"
	}
	created := client.WithHeader("Upload-Length", strconv.Itoa(len(clip))).
		WithHeader("Upload-Metadata", moduleMetadata(desc.Metadata)).Post(desc.Endpoint, nil)
	created.AssertStatus(http.StatusCreated)
	location, err := url.Parse(created.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	client.WithHeader("Upload-Offset", "0").PatchBody(location.Path, "application/offset+octet-stream", clip).
		AssertStatus(http.StatusNoContent)
	return location.Path
}

func newUploadHost(
	t *testing.T, dir, dsn string, disk config.Disk, principal flint.Principal, worker bool, options gouploads.Options,
	processors ...resource.FileProcessor,
) (*gouploads.Uploads, *flint.Panel, *laraveltest.Client) {
	t.Helper()
	options.SpoolDirectory, options.ExternalWorker = filepath.Join(dir, "spool"), !worker
	uploads := gouploads.NewModule(options)
	profile := uploads.Video()
	if len(processors) > 0 {
		profile.Processing = processors[0]
	}
	profile.Disk, profile.Directory, profile.MaxBytes = "lessons", "course-videos", 4096
	panel := flint.New(flint.Config{
		BasePath: "/staff",
		ClientFS: fstest.MapFS{
			"app.js":    {Data: []byte("// stub")},
			"style.css": {Data: []byte("/* stub */")},
			"flint-manifest.json": {Data: []byte(`{"client":"react","contract":9,` +
				`"pages":["Flint/Root","Flint/Error","Flint/Resources/Index","Flint/Resources/Form"],` +
				`"slots":["flint.sidebar"]}`)},
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			ns := r.Header.Get("X-Test-Namespace")
			actor := r.Header.Get("X-Test-Actor")
			return flint.Principal{Namespace: ns, Subject: actor}, actor != "", nil
		},
	}, flint.CRUD(), uploads.Module(), flint.Module{ID: "courses", Resources: []flint.Registration{
		flint.Model(flint.Resource[hostLesson]{
			Key: "lessons", Title: "Lessons", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
			Fields: []flint.Field{fields.File("video", "Recording", profile, fields.Column("source"))},

			Scope: func(_ context.Context, q *model.Builder[hostLesson]) *model.Builder[hostLesson] { return q },
			Authorize: func(ctx context.Context, _ resource.Operation, _ *hostLesson) error {
				p, ok := flint.PrincipalFrom(ctx)
				// Both editors may update the row, but only the uploader may claim the receipt.
				if !ok || (p.Subject != principal.Subject && p.Subject != otherEditor) {
					return resource.ErrForbidden
				}
				return nil
			},
		},
		),
	}})
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{panel}, Drivers: []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
		Configure: func(cfg *config.Config, _ *config.Env) {
			cfg.Filesystems.Disks["lessons"] = disk
			gouploads.ConfigureDatabase(cfg)
		},
	},
		laraveltest.Env(map[string]string{"DATABASE_URL": dsn}))
	return uploads, panel, client.WithHeader("X-Test-Actor", principal.Subject).
		WithHeader("X-Test-Namespace", principal.Namespace).WithHeader("Tus-Resumable", "1.0.0")
}

func verifyFinalTransfer(
	actor context.Context, t *testing.T, uploads *gouploads.Uploads, client *laraveltest.Client, principal flint.Principal,
	slot resource.UploadTarget, sessionPath string, clip []byte,
) {
	t.Helper()
	stop := time.Now().Add(8 * time.Second)
	waitForReplacement(actor, t, uploads, slot, stop)
	done, err := uploads.Resolve(actor, slot, "1")
	if err != nil {
		t.Fatalf("fresh replacement did not resolve: %v", err)
	}
	if !done.Process {
		t.Fatal("chosen processing did not survive worker finalization and restart")
	}
	raw, err := storage.From(actor).Disk("lessons").Get(actor, done.Key)
	if err != nil || !bytes.Equal(raw, clip) {
		t.Fatalf("private original did not round-trip: %v", err)
	}
	verifyReplacement(actor, t, uploads, principal, slot, done.Key)
	client.Post(sessionPath+"/complete", nil).AssertStatus(http.StatusAccepted)
	count, err := db.Table("gouploads_files").Count(actor)
	if err != nil || count != 1 {
		t.Fatalf("duplicate file: %d, %v", count, err)
	}
}

func verifyOtherEditors(
	actor context.Context, t *testing.T, uploads *gouploads.Uploads, principal flint.Principal,
	slot resource.UploadTarget, claim func(context.Context) error,
) {
	t.Helper()
	for name, different := range map[string]flint.Principal{
		"other-namespace": {Namespace: "other", Subject: principal.Subject},
		"other-editor":    {Namespace: principal.Namespace, Subject: otherEditor},
	} {
		t.Run(name, func(t *testing.T) {
			other := flint.WithPrincipal(actor, different)
			if _, err := uploads.Resolve(other, slot, "1"); !errors.Is(err, resource.ErrNotFound) {
				t.Fatalf("another principal resolved a receipt: %v", err)
			}
			if pending, err := uploads.PendingReplacement(other, slot); err != nil || pending.Receipt != "" {
				t.Fatalf("pending replacement leaked to another principal: %+v, %v", pending, err)
			}
			if err := db.Transaction(other, claim); !errors.Is(err, resource.ErrNotFound) {
				t.Fatalf("another principal claimed a replacement: %v", err)
			}
		})
	}
}

func waitForReplacement(
	ctx context.Context, t *testing.T, uploads *gouploads.Uploads, slot resource.UploadTarget, deadline time.Time,
) {
	t.Helper()
	for {
		pending, err := uploads.PendingReplacement(ctx, slot)
		if err != nil {
			t.Fatal(err)
		}
		if pending.Receipt == "1" && pending.Name == "lesson.mp4" && time.Now().Before(pending.ExpiresAt) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("ready replacement not exposed to its author: %+v", pending)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func verifyReplacement(
	actor context.Context, t *testing.T, uploads *gouploads.Uploads, principal flint.Principal,
	slot resource.UploadTarget, key string,
) {
	t.Helper()
	claim := func(ctx context.Context) error { return uploads.ClaimReplacement(ctx, slot, "1", key) }
	verifyOtherEditors(actor, t, uploads, principal, slot, claim)
	rollback := errors.New("host mutation rolled back")
	if err := db.Transaction(actor, func(tx context.Context) error {
		if err := claim(tx); err != nil {
			return err
		}
		return rollback
	}); !errors.Is(err, rollback) {
		t.Fatalf("rolling back a claim: %v", err)
	}
	if err := db.Transaction(actor, claim); err != nil {
		t.Fatalf("retrying a rolled-back claim: %v", err)
	}
	if pending, err := uploads.PendingReplacement(actor, slot); err != nil || pending.Receipt != "" {
		t.Fatalf("claimed file still offered: %+v, %v", pending, err)
	}
	if err := db.Transaction(actor, claim); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("claimed receipt was reusable: %v", err)
	}
}

func moduleMetadata(metadata map[string]string) string {
	parts := make([]string, 0, len(metadata))
	for key, value := range metadata {
		parts = append(parts, key+" "+base64.StdEncoding.EncodeToString([]byte(value)))
	}
	return strings.Join(parts, ",")
}

func assertFixtureURL(t *testing.T, raw string) {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "::1") {
		t.Fatal("module database/storage fixtures require a disposable loopback endpoint")
	}
}

func fixtureFinalDisk(t *testing.T, dir string) config.Disk {
	t.Helper()
	switch os.Getenv("FLINT_MODULE_TEST_DISK") {
	case "", "local":
		return config.LocalDisk{Root: filepath.Join(dir, "media")}
	case "s3":
		endpoint := os.Getenv("FLINT_TUS_S3_TEST_ENDPOINT")
		assertFixtureURL(t, endpoint)
		bucket := os.Getenv("FLINT_TUS_S3_TEST_BUCKET")
		key, secret := os.Getenv("FLINT_TUS_S3_TEST_KEY"), os.Getenv("FLINT_TUS_S3_TEST_SECRET")
		if bucket == "" || key == "" || secret == "" {
			t.Fatal("configure a private disposable S3 fixture")
		}
		return config.S3Disk{
			Endpoint: endpoint, Bucket: bucket, PathStyle: true, Region: "us-east-1",
			Credentials: config.AWSCredentials{AccessKeyID: key, SecretAccessKey: secret},
		}
	default:
		t.Fatal("unknown module test disk")
		return nil
	}
}
