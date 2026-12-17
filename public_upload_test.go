package flint_test

import (
	"context"
	"errors"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type inlineClip struct {
	ID        int64
	ProductID int64
	Product   *historyProduct `model:"belongs_to"`
	FileKey   string
}

func (inlineClip) TableName() string { return "inline_clips" }

type completedClip struct {
	resource.RichTextVideoUpload
	target  resource.UploadTarget
	commits int
}

func (v *completedClip) Resolve(_ context.Context, slot resource.UploadTarget, receipt string) (resource.CompletedUpload, error) {
	if slot != v.target || receipt != "ready" {
		return resource.CompletedUpload{}, resource.ErrNotFound
	}
	return resource.CompletedUpload{Key: "clips/a.mp4", MediaType: "video/mp4", Size: 48}, nil
}

func (v *completedClip) CommitAttachment(
	ctx context.Context, _ resource.UploadTarget, _ string, create func(context.Context, string) (string, error),
) (string, error) {
	v.commits++
	return db.TransactionValue(ctx, func(tx context.Context) (string, error) { return create(tx, "a.mp4") })
}

func TestCompleteRichTextUploadUsesCurrentAccess(t *testing.T) {
	clip := &completedClip{target: resource.UploadTarget{Resource: "products", RecordID: "1", Field: "name"}}
	binding := resource.RichTextAttachmentUpload{
		Resource: "clips", ParentField: "product", FileField: "file", IDPrefix: "clip-", BackgroundCreate: true,
	}
	scope := func(_ context.Context, q *model.Builder[historyProduct]) *model.Builder[historyProduct] {
		return q.WhereEq("team", "north")
	}
	parent := flint.Model(flint.Resource[historyProduct]{
		Key: "products", Title: "Products", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{fields.RichText("name", "Body", fields.Editable(), fields.WithRichTextAttachmentResource(binding))},
	}, flint.ModelOptions[historyProduct]{
		Scope: scope, Authorize: func(context.Context, resource.Operation, *historyProduct) error { return nil },
	})
	revoked := false
	target := flint.Model(flint.Resource[inlineClip]{
		Key: "clips", Title: "Clips", Concurrency: flint.Concurrency{LastWriteWins: true},
		Fields: []flint.Field{fields.File("file", "File", resource.Upload{
			Directory: "clips", Disk: "local", MaxBytes: 1024, MediaTypes: []string{"video/mp4"}, InlineVideo: clip,
		}, fields.Column("file_key"))},
	}, flint.ModelOptions[inlineClip]{
		Scope: func(_ context.Context, q *model.Builder[inlineClip]) *model.Builder[inlineClip] { return q },
		Authorize: func(_ context.Context, op resource.Operation, _ *inlineClip) error {
			if revoked && op == resource.Create {
				return resource.ErrForbidden
			}
			return nil
		},
		Relations: []flint.Relation[inlineClip]{
			flint.BelongsTo[inlineClip]("product", "Product", "product", scope,
				func(row historyProduct) string { return row.Team }, fields.Editable()),
		},
	})
	p := flint.New(panelConfig(), flint.CRUD(parent, target))
	client := laraveltest.New(t, appearanceAppOptions(t, p, "clips_"))
	ctx := flint.WithPrincipal(client.Context(), flint.Principal{Namespace: "staff", Subject: "staff"})
	for _, sql := range []string{
		"CREATE TABLE history_products (id INTEGER PRIMARY KEY, revision INTEGER, price INTEGER, name TEXT, secret TEXT, team TEXT)",
		"INSERT INTO history_products VALUES(1,1,0,'','','north')",
		"CREATE TABLE inline_clips (id INTEGER PRIMARY KEY, product_id INTEGER, file_key TEXT)",
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.CompleteRichTextUpload(ctx, clip.target, "unrelated"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("wrong receipt: %v", err)
	}
	id, err := p.CompleteRichTextUpload(ctx, clip.target, "ready")
	if err != nil || id != "clip-1" {
		t.Fatalf("completion: %q %v", id, err)
	}
	revoked = true
	if _, err := p.CompleteRichTextUpload(ctx, clip.target, "ready"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("revoked: %v", err)
	}
	row, err := model.Query[inlineClip]().Find(ctx, 1)
	if err != nil || row.ProductID != 1 || row.FileKey != "clips/a.mp4" || clip.commits != 1 {
		t.Fatalf("clip %+v, commits %d, error %v", row, clip.commits, err)
	}
	product, err := model.Query[historyProduct]().Find(ctx, 1)
	if err != nil || product.Name != "" || product.Revision != 1 {
		t.Fatalf("edited parent: %+v, %v", product, err)
	}
}
