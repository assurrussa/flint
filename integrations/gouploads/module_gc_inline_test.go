package gouploads //nolint:testpackage // Exercises the shared janitor and inline SQL claim together.

import (
	"context"
	"errors"
	"log/slog"
	"path"
	"strconv"
	"testing"
	"time"

	"github.com/assurrussa/gouploads/host"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint/resource"
)

type managedTestFiles struct {
	host.OriginalFilePersistence
	writer *db.DB
	files  map[int64]host.File
}

func (s *managedTestFiles) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	return db.Transaction(s.writer.Context(ctx), fn)
}

func (s *managedTestFiles) GetByIDForUpdate(_ context.Context, id int64) (host.File, error) {
	return s.files[id], nil
}

func (s *managedTestFiles) DeleteByID(_ context.Context, id int64) error {
	delete(s.files, id)
	return nil
}

func TestInlineCleanupRequiresExclusiveUnclaimedAndUnprocessedOriginal(t *testing.T) {
	writer, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	ctx := writer.Context(t.Context())
	for _, m := range []db.Migration{inlineMigrations()[0], managedOriginalMigration()} {
		if err := m.Run(ctx); err != nil {
			t.Fatal(err)
		}
	}
	disk, err := storage.New(config.Filesystems{
		Default: "local", Disks: map[string]config.Disk{"local": config.LocalDisk{Root: t.TempDir()}},
	}, "", slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	const kind host.ObjectType = "lesson_body"
	const location = "private-reference"
	f := &managedTestFiles{writer: writer, files: make(map[int64]host.File)}
	v := &moduleRuntime{
		writer: writer, managed: f, targets: map[host.ObjectType]resource.ResumableUploadField{kind: {Inline: true}},
		final: &videoStorage{finals: map[host.ObjectType]videoDestination{kind: {disk: disk, prefix: "clips", identity: location}}},
	}
	b := Binding{ObjectType: kind, ObjectID: 7, UserID: 8}
	keys := make(map[int64]string)
	for id := int64(1); id <= 5; id++ {
		key := "clips/lesson_body/7/" + strconv.FormatInt(id, 10) + "/main.mp4"
		file := host.File{
			ID: id, ObjectType: kind, ObjectID: host.ObjectIDPtr(b.ObjectID), UserID: &b.UserID,
			OriginalFileName: "clip.mp4", FolderPath: path.Dir(key), FileName: path.Base(key),
			Data: &host.FileData{Presets: map[host.PresetName]host.FilePreset{"main": {RelativePath: key, Size: 4}}},
		}
		f.files[id], keys[id] = file, key
		if err := disk.Put(ctx, key, []byte("clip")); err != nil {
			t.Fatal(err)
		}
		if err := recordInline(ctx, file, time.Hour); err != nil {
			t.Fatal(err)
		}
		if id == 4 {
			continue
		} // Legacy admission.
		destination := location
		if id == 5 {
			destination = "previous-bucket"
		}
		if err := v.markOwned(ctx, file, true, destination); err != nil {
			t.Fatal(err)
		}
	}
	save := func(context.Context, string) (string, error) { return "saved", nil }
	if _, err := claimInline(ctx, b, f.files[2], time.Hour, save); err != nil {
		t.Fatal(err)
	}
	if err := v.retainForProcessing(ctx, 3); err != nil {
		t.Fatal(err)
	}
	first := f.files[1]
	expired := db.Values{expiresColumn: time.Now().Add(-time.Hour).Unix()}
	if _, err := db.Table(inlineClaims).WhereEq("actor", b.UserID).Update(ctx, expired); err != nil {
		t.Fatal(err)
	}
	if err := v.cleanPending(ctx, true); err != nil {
		t.Fatal(err)
	}
	for id, key := range keys {
		ok, err := disk.Exists(ctx, key)
		if err != nil || ok != (id != 1) {
			t.Fatalf("original %d exists=%t, %v", id, ok, err)
		}
	}
	_, err = claimInline(ctx, b, first, time.Hour, func(context.Context, string) (string, error) {
		t.Fatal("an expired, reclaimed original created an attachment")
		return "", nil
	})
	if !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("late attachment confirmation = %v", err)
	}
}
