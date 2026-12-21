package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/models"
)

func TestStarterManagedMediaSurvivesEndpointMove(t *testing.T) {
	processor := newManagedTestProcessor(t)
	originalEngine := httptest.NewServer(http.HandlerFunc(processor.handler))
	t.Cleanup(originalEngine.Close)
	newEngine := httptest.NewServer(http.HandlerFunc(processor.handler))
	t.Cleanup(newEngine.Close)

	var active atomic.Pointer[laravel.App]
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if app := active.Load(); app != nil {
			app.ServeHTTP(w, r)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)
	origin := "http://" + server.Listener.Addr().String()
	env := videoBrowserEnv(t.TempDir(), origin, "").With(map[string]string{
		"FLINT_MEDIA_RESIZER_TOKEN": processor.token,
	})

	var browser managedTestBrowser
	var pending, failed models.DemoProduct
	var pendingJob, failedJob managedTestJob
	source := managedPNG(t, 9, 71)
	if !t.Run("before move", func(t *testing.T) {
		configured := env.With(map[string]string{"FLINT_MEDIA_RESIZER_URL": originalEngine.URL + "/jobs"})
		seedVideoBrowser(t, configured, "products")
		ctx := startManagedMediaFixture(t, configured, &active)
		browser = signInManagedBrowser(t, ctx, server, origin)

		pending = submitManagedProduct(t, ctx, browser, "Pending before move", source)
		pendingJob = processor.nextJob(t, origin)
		failed = submitManagedProduct(t, ctx, browser, "Failed before move", source)
		failedJob = processor.nextJob(t, origin)
		processor.finish(ctx, t, failedJob, "failed", false)

		waitManagedMedia(t, "pending job remote ID was not persisted", func() bool {
			return managedOperationExists(ctx, pendingJob, "queued")
		})
		waitManagedMedia(t, "failed job state was not persisted", func() bool {
			return managedOperationExists(ctx, failedJob, "failed")
		})
	}) {
		return
	}
	originalEngine.Close()

	t.Run("after move", func(t *testing.T) {
		configured := env.With(map[string]string{"FLINT_MEDIA_RESIZER_URL": newEngine.URL + "/jobs"})
		ctx := startManagedMediaFixture(t, configured, &active)

		managedImageBytes(ctx, t, browser, pendingJob.input.Source.URL, source)
		finishManagedProductAfterRestart(ctx, t, browser, processor, pending, pendingJob)

		failedPath := fmt.Sprintf("%s/%d", managedProductsPath, failed.ID)
		csrf := browser.csrf(ctx, t, failedPath+"/edit")
		browser.request(ctx, t, http.MethodPost, failedPath+"/files/photo/processing-retry",
			strings.NewReader("{}"), "application/json", csrf, http.StatusAccepted)
		retry := processor.nextJob(t, origin)
		if retry.input.ID == failedJob.input.ID {
			t.Fatal("retry must create a fresh Media Resizer attempt")
		}
		finishManagedProductAfterRestart(ctx, t, browser, processor, failed, retry)

		current := submitManagedProduct(t, ctx, browser, "Created after move", source)
		finishManagedProductAfterRestart(ctx, t, browser, processor, current, processor.nextJob(t, origin))
	})
}

func startManagedMediaFixture(t *testing.T, env *config.Env, active *atomic.Pointer[laravel.App]) context.Context {
	t.Helper()
	runtime, err := optionalVideo(env)
	if err != nil || runtime == nil {
		t.Fatalf("starter did not enable managed media: %v", err)
	}
	return startManagedRuntime(t, env, active, runtime)
}

func startManagedRuntime(
	t *testing.T, env *config.Env, active *atomic.Pointer[laravel.App], runtime *videoRuntime,
) context.Context {
	t.Helper()
	app, err := laravel.New(runtime.starterOptions(env))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	startManagedPanelRuntime(ctx, t, runtime.panel)
	active.Store(app)
	t.Cleanup(func() { active.Store(nil) })
	return ctx
}

func managedOperationExists(ctx context.Context, job managedTestJob, state string) bool {
	found, err := db.Table("gouploads_media_operations").WhereEq("attempt_id", job.input.ID).
		WhereEq("remote_id", job.id).WhereEq("state", state).Exists(ctx)
	return err == nil && found
}

func finishManagedProductAfterRestart(
	ctx context.Context, t *testing.T, browser managedTestBrowser, processor *managedTestProcessor,
	product models.DemoProduct, job managedTestJob,
) {
	t.Helper()
	processor.finish(ctx, t, job, "done", false)
	waitManagedMedia(t, "media was not promoted after the endpoint move", func() bool {
		current, err := model.Find[models.DemoProduct](ctx, product.ID)
		return err == nil && current.PhotoKey != product.PhotoKey && current.Revision == product.Revision+1
	})
	link := fmt.Sprintf("%s/%d/files/photo", managedProductsPath, product.ID)
	managedImageBytes(ctx, t, browser, link, processor.artifacts["display"])
}
