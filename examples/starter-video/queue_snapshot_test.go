package main

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/assurrussa/outbox/outbox"
	outboxtypes "github.com/assurrussa/outbox/shared/types"
	laravel "go.laravel.com"
	"go.laravel.com/config"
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
	opts := video.starterOptions(env)
	video.panel = videoPanel(t, opts)
	setup := laraveltest.New(t, opts)
	setup.Command("migrate --force").AssertSuccessful()
	app, err := laravel.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	worker, closeRuntime, err := video.start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := closeRuntime(); err != nil {
			t.Error(err)
		}
	})
	now := time.Now().UTC().Truncate(time.Second)
	oldest := now.Add(-time.Minute)
	for _, due := range []time.Time{now, oldest, now.Add(time.Hour)} {
		if _, err := worker.Put(ctx, "fixture.no-worker", `{}`, due); err != nil {
			t.Fatal(err)
		}
	}
	snapshot, err := video.readQueueSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Ready == nil || *snapshot.Ready != 2 || snapshot.Active == nil || *snapshot.Active != 0 ||
		!snapshot.OldestEligibleAt.Equal(oldest) {
		t.Fatalf("unexpected Outbox stats: %+v", snapshot)
	}
	ticket := resizePollTicket{resizeTicket: resizeTicket{
		FileID: 1, Job: outboxtypes.NewJobID(), IdempotencyKey: "fixture-resizer-job", Profile: "output", MediaType: "video",
	}, ReadyAt: now, Deadline: now.Add(time.Hour)}
	for range 2 {
		if err := enqueueResizePoll(ctx, worker, ticket); err != nil {
			t.Fatalf("store or replay resize continuation: %v", err)
		}
	}
	snapshot, err = video.readQueueSnapshot(ctx)
	if err != nil || snapshot.Ready == nil || *snapshot.Ready != 3 {
		t.Fatalf("expected exactly one queued continuation, got %+v: %v", snapshot, err)
	}
	ticket.Job = outboxtypes.NewJobID()
	if err := enqueueResizePoll(ctx, worker, ticket); !errors.Is(err, outbox.ErrIdempotencyConflict) {
		t.Fatalf("changed remote job must not replace the first continuation: %v", err)
	}
}
