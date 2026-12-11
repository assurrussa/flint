package main

import (
	"context"
	"os"
	"testing"
	"time"

	laraveloutbox "github.com/assurrussa/laravel-go-uploads/drivers/outbox"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func TestUploadFinalizationUsesRealOutboxStats(t *testing.T) {
	for _, fixture := range []struct{ name, env string }{
		{"sqlite", ""},
		{"postgres", "FLINT_TEST_VIDEO_OUTBOX_POSTGRES_URL"},
		{"mysql", "FLINT_TEST_VIDEO_OUTBOX_MYSQL_URL"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			env := videoBrowserEnv(t.TempDir(), "http://127.0.0.1", "")
			if fixture.env != "" {
				dsn := os.Getenv(fixture.env)
				if dsn == "" {
					t.Skip("requires a dedicated disposable database")
				}
				env = env.With(map[string]string{"DATABASE_URL": dsn})
			}
			verifyVideoOutboxSnapshot(t, env)
		})
	}
}

func verifyVideoOutboxSnapshot(t *testing.T, env *config.Env) {
	t.Helper()
	video, err := newVideo(env)
	if err != nil {
		t.Fatal(err)
	}
	video.externalWorker = true
	opts := video.starterOptions(env)
	if video.panel != videoPanel(t, opts) {
		t.Fatal("video runtime must use the panel registered with Laravel")
	}
	setup := laraveltest.New(t, opts)
	setup.Command("migrate --force").AssertSuccessful()
	app, err := laravel.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	err = video.panel.RunServerRuntime(ctx, func(ctx context.Context) error {
		writer := db.From(ctx).Writer()
		producer, err := laraveloutbox.NewProducer(writer, videoJobs)
		if err != nil {
			return err
		}
		now := time.Now().UTC().Truncate(time.Second)
		oldest := now.Add(-time.Minute)
		for _, due := range []time.Time{now, oldest, now.Add(time.Hour)} {
			err := db.Transaction(writer.Context(ctx), func(ctx context.Context) error {
				_, err := producer.Put(ctx, "fixture.no-worker", `{}`, due)
				return err
			})
			if err != nil {
				return err
			}
		}
		snapshot, err := video.readQueueSnapshot(ctx)
		if err != nil {
			return err
		}
		if snapshot.Ready == nil || *snapshot.Ready != 2 || snapshot.Active == nil || *snapshot.Active != 0 ||
			!snapshot.OldestEligibleAt.Equal(oldest) {
			t.Errorf("unexpected Outbox stats: %+v", snapshot)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
