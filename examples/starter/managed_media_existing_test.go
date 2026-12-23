package main

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
)

func TestStarterSavedVideoAfterDisablingTUS(t *testing.T) {
	t.Run("offline", func(t *testing.T) { checkSavedVideoAfterDisablingTUS(t, false) })
	t.Run("photo worker", func(t *testing.T) { checkSavedVideoAfterDisablingTUS(t, true) })
}

func checkSavedVideoAfterDisablingTUS(t *testing.T, photos bool) {
	t.Helper()
	var app *laravel.App
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { app.ServeHTTP(w, r) }))
	t.Cleanup(server.Close)
	origin := "http://" + server.Listener.Addr().String()
	root := t.TempDir()
	env := videoBrowserEnv(root, origin, "").With(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(root, "saved.sqlite"), "FILESYSTEM_DISK": "local",
		"FLINT_MEDIA_RESIZER_URL": origin + "/jobs", "FLINT_MEDIA_RESIZER_TOKEN": "fixture-token",
	})
	seedVideoBrowser(t, env, "messages")
	env = env.With(map[string]string{"FLINT_STARTER_VIDEO": "false"})
	if !photos {
		env = env.With(map[string]string{"FLINT_MEDIA_RESIZER_URL": "", "FLINT_MEDIA_RESIZER_TOKEN": ""})
	}
	active, err := optionalVideo(env)
	if err != nil || (active != nil) != photos {
		t.Fatalf("unexpected upload runtime for photos=%t: %v", photos, err)
	}
	options, panel := bootstrap.Build(env, savedStarterMedia())
	if active != nil {
		options = active.starterOptions(env)
		panel = active.panel
		laraveltest.New(t, options).Command("migrate --force").AssertSuccessful()
	}
	app, err = laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	startManagedPanelRuntime(ctx, t, panel)
	post, err := model.Query[models.DemoMessage]().WhereEq("seed_key", seeders.DemoMessageSeedKey).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	const sourceKey = "demo-message-media/attachments/original.mp4"
	const outputKey = "demo-message-media/attachments/saved-compressed.mp4"
	video, err := os.ReadFile(writeVideoFixture(t, root))
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.From(ctx).Disk(seeders.DemoMessageMediaDisk).Put(ctx, outputKey, video); err != nil {
		t.Fatal(err)
	}
	attachment := models.DemoMessageAttachment{PostID: post.ID, Label: "Saved video", FileKey: outputKey, Revision: 1}
	if err := model.Create(ctx, &attachment); err != nil {
		t.Fatal(err)
	}
	identity := fmt.Sprintf("demo-message-attachments\x00%d\x00file\x00", attachment.ID)
	manifest := fmt.Sprintf(`{"SourceKey":%q,"Primary":"compressed",`+
		`"Variants":{"compressed":{"relativePath":%q}}}`, sourceKey, outputKey)
	if err := db.Table("flint_media_files").Insert(ctx, db.Values{
		"actor": 1, "notify_actor": false, "resource_key": "demo-message-attachments", "record_key": attachment.ID,
		"field_key": "file", "profile_version": "saved-video", "profile_definition": "{}", "disk": seeders.DemoMessageMediaDisk,
		"source_key": sourceKey, "current_key": outputKey, "mime": "video/mp4", "file_data": "{}", "renditions": manifest,
		"source_identity":  fmt.Sprintf("%x", sha256.Sum256([]byte(identity+sourceKey))),
		"current_identity": fmt.Sprintf("%x", sha256.Sum256([]byte(identity+outputKey))),
		"keep_original":    false, "discarded": false, "created_at": 1,
	}); err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("/admin/demo-messages/%d/richtext-images/body/attachment-%d?variant=compressed", post.ID, attachment.ID)
	browser := signInManagedBrowser(t, ctx, server, origin)
	managedImageBytes(ctx, t, browser, url, video)
	browser.request(ctx, t, http.MethodOptions, "/admin/media/tus", nil, "", "", http.StatusNotFound)
}

func TestStarterPhotoWorkerEnablesVideoLater(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	env := videoBrowserEnv(root, "http://127.0.0.1", "").With(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(root, "switch.sqlite"), "FILESYSTEM_DISK": "local",
		"FLINT_STARTER_VIDEO": "false", "FLINT_MEDIA_RESIZER_URL": "http://127.0.0.1/jobs",
		"FLINT_MEDIA_RESIZER_TOKEN": "fixture-token",
	})
	for _, mode := range []string{"false", "true"} {
		client := laraveltest.New(t, browserVideoOptions(t, env.With(map[string]string{"FLINT_STARTER_VIDEO": mode})))
		client.Command("migrate --force").AssertSuccessful()
		if exists, err := schema.HasTable(client.Context(), videoFiles); err != nil || exists != (mode == "true") {
			t.Fatalf("mode %s installed unexpected video storage: %t, %v", mode, exists, err)
		}
		if exists, err := schema.HasTable(client.Context(), videoJobs); err != nil || !exists {
			t.Fatalf("missing shared outbox in mode %s: %v", mode, err)
		}
	}
}
