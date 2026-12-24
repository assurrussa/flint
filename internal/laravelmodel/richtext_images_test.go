//go:build !flintfast

package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type imageArticle struct {
	ID   int64
	Body string
}

func TestRichTextMediaReadsCurrentParentOnWriter(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	replicaURL := "sqlite://" + filepath.Join(dir, "replica.sqlite")
	writerURL := "sqlite://" + filepath.Join(dir, "writer.sqlite")
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}},
		laraveltest.Env(map[string]string{"DATABASE_URL": writerURL}))
	for _, dsn := range []string{writerURL, replicaURL} {
		connection, err := db.Open(db.Config{URL: dsn}, sqlite.Driver)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = connection.Close() })
		ctx := connection.Context(client.Context())
		if _, err := db.Exec(ctx, "CREATE TABLE image_articles (id INTEGER PRIMARY KEY, body TEXT)"); err != nil {
			t.Fatal(err)
		}
		if dsn == replicaURL {
			if _, err := db.Exec(ctx, "INSERT INTO image_articles (id, body) VALUES (1, '')"); err != nil {
				t.Fatal(err)
			}
		}
	}
	split, err := db.Open(db.Config{URL: writerURL, ReadHosts: []string{replicaURL}}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = split.Close() })
	ctx := split.Context(client.Context())
	if _, err := model.Query[imageArticle]().Find(ctx, 1); err != nil {
		t.Fatalf("stale reader should still contain this parent: %v", err)
	}
	source := func(context.Context, resource.UploadTarget) ([]resource.RichTextImage, error) {
		t.Fatal("media source called after parent removal")
		return nil, nil
	}
	compiled, err := laravelmodel.Compile(resource.Definition[imageArticle]{
		Key: "articles", Title: "Articles", Concurrency: resource.Concurrency{LastWriteWins: true},
		Fields: []resource.Field{fields.RichText("body", "Body", fields.Editable(), fields.WithRichTextImages(source))},
	}, laravelmodel.Options[imageArticle]{
		Scope:     func(_ context.Context, q *model.Builder[imageArticle]) *model.Builder[imageArticle] { return q },
		Authorize: func(context.Context, resource.Operation, *imageArticle) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := compiled.Form(ctx, "1", resource.Update); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("edit form for removed parent = %v", err)
	}
	media := asCap[laravelmodel.MediaResource](t, compiled)
	if _, err := media.RichTextImageOptions(ctx, "1", "body"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("picker for removed parent = %v", err)
	}
	if _, err := media.RichTextImage(ctx, "1", "body", "photo"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("private preview for removed parent = %v", err)
	}
}

func TestRichTextImageHonorsHostListPolicy(t *testing.T) {
	t.Parallel()
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "images.sqlite"),
	}))
	ctx := client.Context()
	if err := schema.Create(ctx, "image_articles", func(table *schema.Blueprint) {
		table.ID()
		table.Text("body")
	}); err != nil {
		t.Fatal(err)
	}
	const text = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Hello"}]}]}`
	row := imageArticle{Body: text}
	if err := model.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(row.ID, 10)
	allowList := false
	disk := "local"
	const mediaID = "private-photo"
	source := func(_ context.Context, target resource.UploadTarget) ([]resource.RichTextImage, error) {
		if target.Field != "body" || target.RecordID != id || target.Resource != "image-articles" {
			t.Fatalf("image source got the wrong target: %+v", target)
		}
		return []resource.RichTextImage{{ID: mediaID, Label: "Private photo", Disk: disk, Key: "photo.png"}}, nil
	}
	compiled, err := laravelmodel.Compile(resource.Definition[imageArticle]{
		Key: "image-articles", Title: "Articles", Concurrency: resource.Concurrency{LastWriteWins: true},
		Fields: []resource.Field{fields.RichText("body", "Body", fields.Editable(), fields.WithRichTextImages(source))},
	}, laravelmodel.Options[imageArticle]{
		Scope: func(_ context.Context, query *model.Builder[imageArticle]) *model.Builder[imageArticle] { return query },
		Authorize: func(_ context.Context, operation resource.Operation, _ *imageArticle) error {
			if operation == resource.List && !allowList {
				return resource.ErrForbidden
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	form, err := compiled.Form(ctx, id, resource.Update)
	if err != nil || len(form.RichTextImages) != 0 {
		t.Fatalf("update-only role should open text but not receive images: %+v, %v", form, err)
	}
	media := asCap[laravelmodel.MediaResource](t, compiled)
	if _, err := media.RichTextImage(ctx, id, "body", mediaID); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("direct preview did not respect host List denial: %v", err)
	}
	const image = `{"type":"doc","content":[{"type":"flintImage","attrs":{"id":"private-photo"}}]}`
	raw, err := json.Marshal(image)
	if err != nil {
		t.Fatal(err)
	}
	mutation := resource.Mutation{Values: map[string]json.RawMessage{"body": raw}}
	if _, err := compiled.Update(ctx, id, mutation); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("image write did not respect host List denial: %v", err)
	}

	allowList, disk = true, "public"
	if _, err := compiled.Form(ctx, id, resource.Update); err == nil {
		t.Fatal("form offered a public disk")
	}
	if _, err := media.RichTextImage(ctx, id, "body", mediaID); err == nil {
		t.Fatal("preview exposed a public disk")
	}
	if _, err := compiled.Update(ctx, id, mutation); err == nil {
		t.Fatal("update accepted an image from a public disk")
	}
	disk = "local"
	if _, err := compiled.Create(ctx, mutation); err == nil {
		t.Fatal("create accepted an image before a target record exists")
	}
	if _, err := compiled.Update(ctx, id, mutation); err != nil {
		t.Fatalf("authorized image denied: %v", err)
	}
}
