package gouploads //nolint:testpackage // Exercises the transactional claim shared by foreground and background completion.

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/assurrussa/gouploads/host"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/resource"
)

func TestInlineAttachmentRollsBackAndReplaysOnce(t *testing.T) {
	writer, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	ctx := writer.Context(t.Context())
	if err := inlineMigrations()[0].Run(ctx); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(ctx, "test_attachment", func(table *schema.Blueprint) { table.ID(); table.String("name") }); err != nil {
		t.Fatal(err)
	}
	binding := Binding{ObjectType: "demo_posts", ObjectID: 9, UserID: 3}
	file := host.File{
		ID: 42, ObjectType: binding.ObjectType, ObjectID: host.ObjectIDPtr(binding.ObjectID),
		UserID: &binding.UserID, OriginalFileName: "clip.mp4",
	}
	create := func(tx context.Context, name string) (string, error) {
		if name != "clip.mp4" {
			t.Fatalf("original filename lost: %q", name)
		}
		return "attachment-1", db.Table("test_attachment").Insert(tx, db.Values{"name": name})
	}
	retry := errors.New("temporary failure")
	if _, err := claimInline(ctx, binding, file, time.Hour, func(tx context.Context, name string) (string, error) {
		if _, err := create(tx, name); err != nil {
			return "", err
		}
		return "", retry
	}); !errors.Is(err, retry) {
		t.Fatalf("claim error = %v", err)
	}
	for range 2 {
		if id, err := claimInline(ctx, binding, file, time.Hour, create); err != nil || id != "attachment-1" {
			t.Fatalf("claim = %q, %v", id, err)
		}
	}
	if count, err := db.Table("test_attachment").Count(ctx); err != nil || count != 1 {
		t.Fatalf("attachment count = %d, %v", count, err)
	}
	// Expiry only applies while the upload has never had a committed link.
	file.ID++
	if err := recordInline(ctx, file, time.Hour); err != nil {
		t.Fatal(err)
	}
	expires, err := db.Table(inlineClaims).WhereEq("file_id", file.ID).Value[int64](ctx, "expires_at")
	if err != nil || time.Until(time.Unix(expires, 0)) > time.Hour || time.Until(time.Unix(expires, 0)) < 59*time.Minute {
		t.Fatalf("custom confirmation TTL did not apply: expires=%d, %v", expires, err)
	}
	if _, err := db.Table(inlineClaims).Update(ctx, db.Values{"expires_at": 0}); err != nil {
		t.Fatal(err)
	}
	if err := recordInline(ctx, file, time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := claimInline(ctx, binding, file, time.Hour, create); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("expired claim error = %v", err)
	}
	file.ID--
	if id, err := claimInline(ctx, binding, file, time.Hour, create); err != nil || id != "attachment-1" {
		t.Fatalf("previously attached claim after expiry = %q, %v", id, err)
	}
}

func TestConcurrentInlineClaimKeepsCommittedLinkAtExpiry(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	dsn := "sqlite:" + filepath.Join(t.TempDir(), "inline.sqlite")
	open := func() context.Context {
		writer, err := db.Open(db.Config{URL: dsn}, sqlite.Driver)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = writer.Close() })
		return writer.Context(t.Context())
	}
	request, worker := open(), open()
	if err := inlineMigrations()[0].Run(request); err != nil {
		t.Fatal(err)
	}
	binding := Binding{ObjectType: "demo_posts", ObjectID: 9, UserID: 3}
	file := host.File{ID: 42, UserID: &binding.UserID, ObjectType: binding.ObjectType, ObjectID: host.ObjectIDPtr(binding.ObjectID)}
	var creates atomic.Int32
	create := func(ctx context.Context, _ string) (string, error) {
		creates.Add(1)
		// The winning transaction crosses the expiry boundary while it holds the claim.
		_, err := db.Table(inlineClaims).WhereEq("file_id", file.ID).Update(ctx, db.Values{"expires_at": 0})
		return "attached", err
	}
	type result struct {
		id  string
		err error
	}
	start, done := make(chan struct{}), make(chan result, 2)
	for _, ctx := range []context.Context{request, worker} {
		go func() {
			<-start
			id, err := claimInline(ctx, binding, file, time.Hour, create)
			done <- result{id: id, err: err}
		}()
	}
	close(start)
	for range 2 {
		outcome := <-done
		if outcome.err != nil || outcome.id != "attached" {
			t.Errorf("concurrent claim = %q, %v", outcome.id, outcome.err)
		}
	}
	if creates.Load() != 1 {
		t.Fatalf("attachment created %d times", creates.Load())
	}
	other := binding
	other.UserID++
	if id, err := claimInline(request, other, file, time.Hour, create); !db.IsNotFound(err) || id != "" {
		t.Fatalf("other actor replay = %q, %v", id, err)
	}
}
