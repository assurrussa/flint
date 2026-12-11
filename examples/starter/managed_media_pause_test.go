package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
)

func TestStarterPausesVideoProcessingWithoutTUS(t *testing.T) {
	processor := newManagedTestProcessor(t)
	remote := httptest.NewServer(http.HandlerFunc(processor.handler))
	t.Cleanup(remote.Close)
	root := t.TempDir()
	env := videoBrowserEnv(root, "http://127.0.0.1", "").With(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(root, "pause.sqlite"), "FILESYSTEM_DISK": "local",
		"FLINT_MEDIA_RESIZER_URL": remote.URL + "/jobs", "FLINT_MEDIA_RESIZER_TOKEN": processor.token,
	})
	seedVideoBrowser(t, env, "products")
	const (
		admission = "mediaresizer.admit.notified"
		reconcile = "mediaresizer.reconcile"
	)
	type ticket struct {
		AvailableAt int64
		Attempts    int
	}
	readTicket := func(ctx context.Context, t *testing.T, name string) ticket {
		t.Helper()
		job, err := db.Table(videoJobs).WhereEq("name", name).First[ticket](ctx)
		if err != nil {
			t.Fatalf("lost pending video job %s: %v", name, err)
		}
		return job
	}
	makeDue := func(ctx context.Context, t *testing.T, name string) {
		t.Helper()
		if _, err := db.Table(videoJobs).WhereEq("name", name).Update(ctx, db.Values{"available_at": 1}); err != nil {
			t.Fatal(err)
		}
	}
	var before ticket
	if !t.Run("queue video", func(t *testing.T) {
		ctx := queueManagedVideo(t, env)
		before = readTicket(ctx, t, admission)
	}) {
		return
	}
	var active atomic.Pointer[laravel.App]
	photos := env.With(map[string]string{"FLINT_STARTER_VIDEO": "false"})
	if !t.Run("photo worker", func(t *testing.T) {
		ctx := startManagedMediaFixture(t, photos, &active)
		waitManagedMedia(t, "photo worker did not defer video admission", func() bool {
			job := readTicket(ctx, t, admission)
			return job.AvailableAt > before.AvailableAt && job.Attempts == before.Attempts
		})
		if len(processor.submitted) > 0 {
			t.Fatal("photo worker submitted a video")
		}
	}) {
		return
	}
	var submitted managedTestJob
	if !t.Run("resume video", func(t *testing.T) {
		ctx := startManagedMediaFixture(t, env, &active)
		makeDue(ctx, t, admission)
		select {
		case submitted = <-processor.submitted:
			if submitted.input.Kind != "video" {
				t.Fatalf("unexpected job type %q", submitted.input.Kind)
			}
		case <-time.After(12 * time.Second):
			t.Fatal("restored video worker did not submit the pending video")
		}
		waitManagedMedia(t, "video submission was not persisted", func() bool {
			return managedOperationExists(ctx, submitted, "queued")
		})
	}) {
		return
	}
	t.Run("pause submitted video", func(t *testing.T) {
		ctx := startManagedMediaFixture(t, photos, &active)
		makeDue(ctx, t, reconcile)
		waitManagedMedia(t, "photo worker did not defer video reconciliation", func() bool {
			job := readTicket(ctx, t, reconcile)
			return job.AvailableAt > 1 && job.Attempts == 0
		})
		if !managedOperationExists(ctx, submitted, "queued") {
			t.Fatal("photo worker discarded the pending remote video")
		}
	})
}

func queueManagedVideo(t *testing.T, env *config.Env) context.Context {
	t.Helper()
	web := env.With(map[string]string{"FLINT_UPLOAD_EXTERNAL_WORKER": "true"})
	runtime, err := optionalVideo(web)
	if err != nil {
		t.Fatal(err)
	}
	app, err := laravel.New(runtime.starterOptions(web))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	startManagedPanelRuntime(ctx, t, runtime.panel)
	product, err := model.Query[models.DemoProduct]().First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	const key = "demo-product-videos/pending.mp4"
	if err := storage.From(ctx).Disk("local").Put(ctx, key, []byte("video")); err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(ctx, func(tx context.Context) error {
		if _, err := db.Table("demo_products").WhereEq("id", product.ID).Update(tx, db.Values{"video_key": key}); err != nil {
			return err
		}
		return runtime.processing.Field("video").Admit(tx, resource.CommittedFile{
			Target: resource.UploadTarget{Resource: "demo-products", Field: "video", RecordID: strconv.FormatInt(product.ID, 10)},
			Disk:   "local", Key: key, Process: true, Resumable: true,
		})
	}); err != nil {
		t.Fatal(err)
	}
	return ctx
}
