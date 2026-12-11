package gouploads //nolint:testpackage // Checks stored expiry without a live transport.

import (
	"errors"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	"github.com/assurrussa/flint/resource"
)

type nilProcessor struct{ Processor }

func TestModuleRejectsUninitializedProcessor(t *testing.T) {
	var processor *nilProcessor
	if err := NewModule(Options{Processing: processor}).validate(); err == nil {
		t.Fatal("expected startup to reject a nil processor")
	}
	if err := NewModule(Options{ProcessAllVideos: true}).validate(); err == nil {
		t.Fatal("expected startup to reject automatic processing without a processor")
	}
}

func TestObservingReadyDoesNotReviveExpiredReplacement(t *testing.T) {
	writer, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	ctx := writer.Context(t.Context())
	if err := replacementMigration().Run(ctx); err != nil {
		t.Fatal(err)
	}
	expires := time.Now().Add(-time.Hour).Unix()
	err = db.Table(replacements).Insert(ctx, db.Values{
		"file_id": 1, "object_type": "video", "object_id": 3, "actor": 2, "original_name": "clip.mp4",
		"object_key": "private/clip.mp4", "expires_at": expires, "claimed": false,
	})
	if err != nil {
		t.Fatal(err)
	}
	v := moduleRuntime{writer: writer}
	for range 2 {
		if err := v.observeReplacement(ctx, "1"); !errors.Is(err, resource.ErrNotFound) {
			t.Fatalf("expired ready replacement = %v", err)
		}
	}
	stored, err := db.Table(replacements).WhereEq("file_id", 1).Value[int64](ctx, "expires_at")
	if stored != expires || err != nil {
		t.Fatalf("ready poll moved the deadline from %d to %d, %v", expires, stored, err)
	}
}
