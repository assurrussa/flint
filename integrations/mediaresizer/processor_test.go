package mediaresizer_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	laraveloutbox "github.com/assurrussa/laravel-go-uploads/drivers/outbox"
	media "github.com/assurrussa/laravel-go-uploads/integrations/mediaresizer"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/integrations/gouploads"
	"github.com/assurrussa/flint/integrations/mediaresizer"
	"github.com/assurrussa/flint/resource"
)

func imageConfig() mediaresizer.Config {
	return mediaresizer.Config{
		Endpoint: "http://127.0.0.1:12345/jobs", Token: "fixture",
		Profiles: []mediaresizer.Profile{{
			Name: "article", MediaType: "image", Primary: "preview", Automatic: true,
			Presets: []media.Preset{{Name: "preview", Format: "png", Width: 320, Height: 320, Fit: "inside"}},
		}},
	}
}

func TestImageProfileOnlyAdmitsEligibleUploads(t *testing.T) {
	p, err := mediaresizer.New(imageConfig())
	if err != nil {
		t.Fatal(err)
	}
	if p.LegacyStrategy() || p.Field("video") != nil || p.AttachmentField("article", "video") != nil {
		t.Fatal("image-only processor must not expose undeclared video profiles")
	}
	photo := p.Field("article")
	if photo == nil {
		t.Fatal("missing image processor")
	}
	for _, file := range []resource.CommittedFile{
		{Key: "sample.mp4", Process: true},
		{Key: "document.pdf"},
		{Key: "image.png", Resumable: true},
	} {
		if err := photo.Admit(t.Context(), file); err != nil {
			t.Errorf("unexpected processing for %+v: %v", file, err)
		}
	}
	if err := photo.Admit(t.Context(), resource.CommittedFile{Key: "image.png"}); err == nil {
		t.Fatal("automatic image admission silently succeeded without the configured worker")
	}
}

func TestProfileNamesMustBeUnique(t *testing.T) {
	cfg := imageConfig()
	cfg.Profiles = append(cfg.Profiles, cfg.Profiles[0])
	if _, err := mediaresizer.New(cfg); err == nil {
		t.Fatal("duplicate processing profiles accepted")
	}
}

func TestManagedAdmissionRequiresResourceTransactionOnWorkerWriter(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	processor, err := mediaresizer.New(imageConfig())
	if err != nil {
		t.Fatal(err)
	}
	uploads := gouploads.NewModule(gouploads.Options{Processing: processor, ProcessingOnly: true, ExternalWorker: true})
	panel := flint.New(flint.Config{
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}, uploads.Module())
	dir := t.TempDir()
	app, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{panel}, Drivers: []db.Driver{sqlite.Driver},
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "testing", "APP_BASE_PATH": dir, "APP_URL": "http://127.0.0.1",
			"APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "DATABASE_URL": "sqlite:" + filepath.Join(dir, "worker.sqlite"),
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	if err := app.Call(t.Context(), console.New(nil, t.Output(), t.Output()), "migrate", "--force"); err != nil {
		t.Fatal(err)
	}
	other, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(dir, "business.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Close() })
	file := resource.CommittedFile{
		Target: resource.UploadTarget{Resource: "posts", RecordID: "1", Field: "photo"},
		Disk:   "local", Key: "posts/image.png",
	}
	ctx := app.Context(t.Context())
	if err := storage.From(ctx).Disk(file.Disk).Put(ctx, file.Key, []byte("photo")); err != nil {
		t.Fatal(err)
	}
	admit := func(tx context.Context) error { return processor.Field("article").Admit(tx, file) }
	checkRows := func(ctx context.Context, want int) {
		t.Helper()
		for _, table := range []string{"flint_media_files", "gouploads_jobs"} {
			if got, err := db.Table(table).Count(ctx); err != nil || got != want {
				t.Fatalf("%s: got %d rows, want %d, error %v", table, got, want, err)
			}
		}
	}
	err = panel.RunServerRuntime(ctx, func(ctx context.Context) error {
		if err := db.Transaction(other.Context(ctx), admit); !errors.Is(err, laraveloutbox.ErrTransactionRequired) {
			t.Fatalf("admission on a separate business pool: %v", err)
		}
		if err := admit(ctx); !errors.Is(err, laraveloutbox.ErrTransactionRequired) {
			t.Fatalf("admission outside a transaction: %v", err)
		}
		checkRows(ctx, 0)
		rollback := errors.New("reject resource write")
		err := db.Transaction(ctx, func(tx context.Context) error {
			if err := admit(tx); err != nil {
				return err
			}
			checkRows(tx, 1)
			return rollback
		})
		if !errors.Is(err, rollback) {
			t.Fatalf("expected resource rollback, got %v", err)
		}
		checkRows(ctx, 0)
		return db.Transaction(ctx, admit)
	})
	if err != nil {
		t.Fatal(err)
	}
	checkRows(ctx, 1)
}
