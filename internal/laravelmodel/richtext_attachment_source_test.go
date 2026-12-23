//go:build !flintfast

package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type mediaPost struct {
	ID   string
	Body string
}

func (mediaPost) TableName() string { return "media_posts" }

type articleMedia struct {
	ID        int64
	ArticleID string
	Article   *mediaPost `model:"belongs_to"`
	FileKey   string
	Label     string
}

func (articleMedia) TableName() string { return "article_media" }

func TestAttachmentResourceUsesRelatedRowsAndCurrentReadPolicy(t *testing.T) {
	t.Parallel()
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}},
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "media.sqlite")}))
	ctx := client.Context()
	const parentID = "8ecd719f-56ec-444f-a363-bf0eedd881fb"
	var related articleMedia
	model.Associate(&related, &mediaPost{ID: parentID}, "article")
	if related.ArticleID != parentID {
		t.Fatalf("Laravel string foreign key = %q", related.ArticleID)
	}
	for _, sql := range []string{
		"CREATE TABLE media_posts (id TEXT PRIMARY KEY, body TEXT)",
		"CREATE TABLE article_media (id INTEGER PRIMARY KEY, article_id TEXT, file_key TEXT, label TEXT)",
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(ctx, "INSERT INTO media_posts VALUES (?,''), ('another-record','')", parentID); err != nil {
		t.Fatal(err)
	}
	const seed = `INSERT INTO article_media VALUES (1,?,'media/a.mp4','Clip'),
		(2,'another-record','media/b.mp4','Second post'), (3,?,'media/c.mp4','Hidden')`
	if _, err := db.Exec(ctx, seed, parentID, parentID); err != nil {
		t.Fatal(err)
	}
	scope := func(_ context.Context, q *model.Builder[mediaPost]) *model.Builder[mediaPost] {
		return q.WhereRaw("1 = 1")
	}
	links := resource.RichTextAttachmentUpload{Resource: "media", ParentField: "article", FileField: "file", IDPrefix: "clip-"}
	parent, err := laravelmodel.Compile(resource.Definition[mediaPost]{
		Key: "posts", Title: "Posts", Concurrency: resource.Concurrency{LastWriteWins: true},
		Fields: []resource.Field{fields.RichText("body", "Body", fields.Editable(), fields.WithRichTextAttachmentResource(links))},
	}, laravelmodel.Options[mediaPost]{
		Scope: scope, Authorize: func(context.Context, resource.Operation, *mediaPost) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	allow := true
	target, err := laravelmodel.Compile(resource.Definition[articleMedia]{
		Key: "media", Title: "Media", Concurrency: resource.Concurrency{LastWriteWins: true},
		Fields: []resource.Field{
			fields.Text("label", "Label", fields.Editable()),
			fields.File("file", "File", resource.Upload{
				MaxBytes: 2048, Directory: "media", Disk: "local",
				MediaTypes: []string{"video/mp4"}, FilenameField: "label",
			}, fields.Column("file_key")),
		},
	}, laravelmodel.Options[articleMedia]{
		Scope: func(_ context.Context, q *model.Builder[articleMedia]) *model.Builder[articleMedia] { return q },
		Authorize: func(_ context.Context, op resource.Operation, row *articleMedia) error {
			if op == resource.List && (!allow || row != nil && row.ID == 3) {
				return resource.ErrForbidden
			}
			return nil
		},
		Relations: []laravelmodel.Relation[articleMedia]{
			laravelmodel.BelongsTo[articleMedia]("article", "Article", "article", scope, func(row mediaPost) string {
				return row.Body
			}, fields.Editable()),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	media := asCap[laravelmodel.MediaResource](t, parent)
	media.BindRichTextAttachmentResource("body", target)
	list, err := media.RichTextImageOptions(ctx, parentID, "body")
	if err != nil || len(list) != 1 || list[0].ID != "clip-1" || list[0].Label != "Clip" || list[0].Kind != resource.RichTextVideo {
		t.Fatalf("related picker = %+v, %v", list, err)
	}
	for _, id := range []string{"clip-2", "clip-3"} {
		if _, err := media.RichTextImage(ctx, parentID, "body", id); !errors.Is(err, resource.ErrNotFound) {
			t.Fatalf("outside picker %s = %v", id, err)
		}
	}
	encodedID, err := json.Marshal(parentID)
	if err != nil {
		t.Fatal(err)
	}
	created, err := target.Create(ctx, resource.Mutation{
		Values:      map[string]json.RawMessage{"article": encodedID, "label": json.RawMessage(`"New clip"`)},
		StoredFiles: map[string]string{"file": "media/new.mp4"},
	})
	if err != nil {
		t.Fatal(err)
	}
	added, err := media.RichTextImage(ctx, parentID, "body", "clip-"+created.ID)
	if err != nil || added.Label != "New clip" {
		t.Fatalf("created related media = %+v, %v", added, err)
	}
	allow = false
	if _, err := media.RichTextImage(ctx, parentID, "body", "clip-1"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("lookup after policy change = %v", err)
	}
}
