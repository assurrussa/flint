//go:build !flintfast

package laravelmodel_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type embeddedSoftDeletes struct {
	DeletedAt *time.Time `db:"deleted_at"`
}

type p3Invoice struct {
	ID          int64           `db:"id,pk"`
	Title       string          `db:"title"`
	Amount      numeric.Decimal `db:"amount"`
	Units       int64           `db:"units"`
	PublishedAt *time.Time      `db:"published_at"`
	Revision    int64           `db:"revision"`
	embeddedSoftDeletes
}

func (p3Invoice) TableName() string { return "p3_invoices" }

type p3SnapshotNote struct {
	ID    int64  `db:"id,pk"`
	Title string `db:"title"`
	embeddedSoftDeletes
}

func (p3SnapshotNote) TableName() string { return "p3_snapshot_notes" }

type p3SendInput struct {
	Recipient  string                   `db:"recipient"`
	DueDate    date.Date                `db:"due_date"`
	Surcharge  numeric.Decimal          `db:"surcharge"`
	Color      string                   `db:"color"`
	Template   string                   `db:"template"`
	Attachment resource.ActionFileValue `db:"attachment"`
}

func setupPhase3DB(t *testing.T) context.Context {
	t.Helper()
	app := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Morphs:  []any{p3Article{}, p3Video{}},
	}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "phase3.sqlite"),
	}))
	ctx := app.Context()
	if err := schema.Create(ctx, "p3_invoices", func(b *schema.Blueprint) {
		b.ID()
		b.String("title")
		b.Decimal("amount", 10, 2).Default("0.00")
		b.BigInteger("units").Default(0)
		b.DateTime("published_at").Nullable()
		b.BigInteger("revision").Default(1)
		b.SoftDeletes()
	}); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(ctx, "p3_snapshot_notes", func(b *schema.Blueprint) {
		b.ID()
		b.String("title")
		b.SoftDeletes()
	}); err != nil {
		t.Fatal(err)
	}
	return ctx
}

func mustDecimal(t *testing.T, s string) numeric.Decimal {
	t.Helper()
	v, err := numeric.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestPhase3EffectActionRichInputsAndSummaries(t *testing.T) {
	t.Parallel()
	ctx := setupPhase3DB(t)

	for _, row := range []p3Invoice{
		{Title: "Inv A", Amount: mustDecimal(t, "100.50"), Units: 10, Revision: 1},
		{Title: "Inv B", Amount: mustDecimal(t, "200.25"), Units: 20, Revision: 1},
	} {
		if err := model.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
	}

	var capturedInput p3SendInput
	sendEffect := laravelmodel.FormEffectAction[p3Invoice, p3SendInput]("send-pdf", "Send PDF").
		Authorize(func(context.Context, p3Invoice) error { return nil }).
		Fields(
			fields.Text("recipient", "Recipient", fields.Required()),
			fields.Date("due_date", "Due Date", fields.Required()),
			fields.Decimal("surcharge", "Surcharge"),
			fields.Color("color", "Brand Color"),
			fields.DynamicSelect("template", "Template", fields.Required()),
			fields.ActionFile("attachment", "Attachment", 1024, []string{"text/plain"}, fields.Required()),
		).
		ChoiceLoader("template", func(_ context.Context, term string) ([]resource.Choice, error) {
			return []resource.Choice{{Value: "modern", Label: "Modern (" + term + ")"}}, nil
		}).
		Handle(func(_ context.Context, inv p3Invoice, in p3SendInput) (resource.ActionEffect, error) {
			capturedInput = in
			return resource.ActionEffect{
				Notice: "Sent invoice " + inv.Title,
				Download: &resource.ActionDownload{
					Filename:    "invoice.txt",
					ContentType: "text/plain",
					Data:        []byte("pdf:" + inv.Title),
				},
			}, nil
		})

	publishMutation := laravelmodel.Action[p3Invoice]("publish", "Publish").
		Authorize(func(context.Context, p3Invoice) error { return nil }).
		Writes("published_at", "amount").
		Handle(func(_ context.Context, _ p3Invoice) (map[string]any, error) {
			return map[string]any{
				"published_at": time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC),
				"amount":       mustDecimal(t, "150.00"),
			}, nil
		})

	compiled, err := laravelmodel.Compile(resource.Definition[p3Invoice]{
		Key:         "invoices",
		Title:       "Invoices",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		SoftDelete:  true,
		ForceDelete: true,
		Fields: []resource.Field{
			fields.Text("title", "Title", fields.Editable()),
			fields.Decimal("amount", "Amount", fields.Editable(), fields.Summarize(
				resource.SummarySum, resource.SummaryAvg, resource.SummaryMin, resource.SummaryMax,
			)),
			fields.Integer("units", "Units", fields.Editable(), fields.Summarize(
				resource.SummarySum, resource.SummaryCount,
			)),
			fields.DateTime("published_at", "Published"),
		},
	}, laravelmodel.Options[p3Invoice]{
		Scope:     func(_ context.Context, q *model.Builder[p3Invoice]) *model.Builder[p3Invoice] { return q },
		Authorize: func(context.Context, resource.Operation, *p3Invoice) error { return nil },
		Actions:   []laravelmodel.RecordAction[p3Invoice]{sendEffect, publishMutation},
	})
	if err != nil {
		t.Fatalf("compile invoices: %v", err)
	}

	// 1. Summaries computed on List.
	page, err := compiled.List(ctx, resource.Query{})
	if err != nil {
		t.Fatalf("list invoices: %v", err)
	}
	if len(page.Summaries["amount"]) != 4 || page.Summaries["amount"][0].Value != "300.75" {
		t.Fatalf("unexpected amount summaries: %+v", page.Summaries["amount"])
	}
	if len(page.Summaries["units"]) != 2 || page.Summaries["units"][0].Value != "30" || page.Summaries["units"][1].Value != "2" {
		t.Fatalf("unexpected units summaries: %+v", page.Summaries["units"])
	}

	// 2. Dynamic ChoiceLoader on action.
	actCap, ok := compiled.(laravelmodel.ActionExecutable)
	if !ok {
		t.Fatal("compiled resource does not implement ActionExecutable")
	}
	choices, err := actCap.ActionChoices(ctx, "send-pdf", "template", "inv")
	if err != nil || len(choices) != 1 || choices[0].Value != "modern" {
		t.Fatalf("ActionChoices = %+v, %v", choices, err)
	}

	// 3. Execute EffectAction with rich inputs including ActionFile.
	filePayload, err := json.Marshal(struct {
		Name        string `json:"name"`
		ContentType string `json:"contentType"`
		DataBase64  string `json:"dataBase64"`
	}{
		Name:        "note.txt",
		ContentType: "text/plain",
		DataBase64:  base64.StdEncoding.EncodeToString([]byte("hello")),
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err := actCap.ExecuteAction(ctx, laravelmodel.ActionRequest{
		Key:     "send-pdf",
		Records: []resource.RevisionedID{{ID: "1", Revision: "1"}},
		Raw: map[string]json.RawMessage{
			"recipient":  json.RawMessage(`"ops@example.test"`),
			"due_date":   json.RawMessage(`"2026-12-31"`),
			"surcharge":  json.RawMessage(`"12.50"`),
			"color":      json.RawMessage(`"#1a2b3c"`),
			"template":   json.RawMessage(`"modern"`),
			"attachment": filePayload,
		},
	})
	if err != nil {
		t.Fatalf("ExecuteAction send_pdf: %v", err)
	}
	if out.Effect == nil || out.Effect.Notice != "Sent invoice Inv A" || out.Effect.Download == nil ||
		string(out.Effect.Download.Data) != "pdf:Inv A" {
		t.Fatalf("unexpected effect outcome: %+v", out)
	}
	if capturedInput.DueDate.String() != "2026-12-31" || capturedInput.Surcharge.String() != "12.50" ||
		string(capturedInput.Attachment.Data) != "hello" || capturedInput.Color != "#1a2b3c" {
		t.Fatalf("unexpected decoded rich input: %+v", capturedInput)
	}

	assertPhase3ActionRejections(t, ctx, actCap, filePayload)

	// 4. Mutating action writing DateTime and Decimal columns.
	pubOut, err := actCap.ExecuteAction(ctx, laravelmodel.ActionRequest{
		Key:     "publish",
		Records: []resource.RevisionedID{{ID: "1", Revision: "1"}},
	})
	if err != nil || pubOut.Changed != 1 {
		t.Fatalf("publish action failed: %+v, %v", pubOut, err)
	}
}

func assertPhase3ActionRejections(
	t *testing.T, ctx context.Context, actCap laravelmodel.ActionExecutable, validFile json.RawMessage,
) {
	t.Helper()
	// 3b. Reject MIME-spoofed HTML claiming text/plain, forged dynamic choice, and dot-dot filename.
	spoofedFile, err := json.Marshal(struct {
		Name        string `json:"name"`
		ContentType string `json:"contentType"`
		DataBase64  string `json:"dataBase64"`
	}{
		Name:        "evil.txt",
		ContentType: "text/plain",
		DataBase64:  base64.StdEncoding.EncodeToString([]byte("<!DOCTYPE html><script>alert(1)</script>")),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actCap.ExecuteAction(ctx, laravelmodel.ActionRequest{
		Key:     "send-pdf",
		Records: []resource.RevisionedID{{ID: "1", Revision: "1"}},
		Raw: map[string]json.RawMessage{
			"recipient":  json.RawMessage(`"ops@example.test"`),
			"due_date":   json.RawMessage(`"2026-12-31"`),
			"template":   json.RawMessage(`"modern"`),
			"attachment": spoofedFile,
		},
	}); err == nil {
		t.Fatal("expected MIME-spoofed HTML attachment to be rejected")
	}
	if _, err := actCap.ExecuteAction(ctx, laravelmodel.ActionRequest{
		Key:     "send-pdf",
		Records: []resource.RevisionedID{{ID: "1", Revision: "1"}},
		Raw: map[string]json.RawMessage{
			"recipient":  json.RawMessage(`"ops@example.test"`),
			"due_date":   json.RawMessage(`"2026-12-31"`),
			"template":   json.RawMessage(`"forged-choice"`),
			"attachment": validFile,
		},
	}); err == nil {
		t.Fatal("expected forged dynamic choice value to be rejected on submit")
	}
	dotDotFile, err := json.Marshal(struct {
		Name       string `json:"name"`
		DataBase64 string `json:"dataBase64"`
	}{
		Name:       "..",
		DataBase64: base64.StdEncoding.EncodeToString([]byte("ok")),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actCap.ExecuteAction(ctx, laravelmodel.ActionRequest{
		Key:     "send-pdf",
		Records: []resource.RevisionedID{{ID: "1", Revision: "1"}},
		Raw: map[string]json.RawMessage{
			"recipient":  json.RawMessage(`"ops@example.test"`),
			"due_date":   json.RawMessage(`"2026-12-31"`),
			"template":   json.RawMessage(`"modern"`),
			"attachment": dotDotFile,
		},
	}); err == nil {
		t.Fatal("expected '..' attachment filename to be rejected")
	}
}

func TestPhase3SoftDeleteThreeModesEmbeddedSnapshotAndForceDelete(t *testing.T) {
	t.Parallel()
	ctx := setupPhase3DB(t)

	now := time.Now().UTC()
	active := p3SnapshotNote{Title: "Active"}
	trashed := p3SnapshotNote{Title: "Trashed", embeddedSoftDeletes: embeddedSoftDeletes{DeletedAt: &now}}
	for _, row := range []*p3SnapshotNote{&active, &trashed} {
		if err := model.Create(ctx, row); err != nil {
			t.Fatal(err)
		}
	}

	allowForce := false
	compiled, err := laravelmodel.Compile(resource.Definition[p3SnapshotNote]{
		Key:             "notes",
		Title:           "Notes",
		Concurrency:     resource.Concurrency{Snapshot: true},
		SoftDelete:      true,
		ForceDelete:     true,
		BulkForceDelete: true,
		Fields:          []resource.Field{fields.Text("title", "Title", fields.Editable())},
	}, laravelmodel.Options[p3SnapshotNote]{
		Scope: func(_ context.Context, q *model.Builder[p3SnapshotNote]) *model.Builder[p3SnapshotNote] { return q },
		Authorize: func(_ context.Context, op resource.Operation, _ *p3SnapshotNote) error {
			if op == resource.ForceDelete && !allowForce {
				return resource.ErrForbidden
			}
			return nil
		},
	})
	if err != nil {
		t.Fatalf("compile embedded soft delete with snapshot: %v", err)
	}

	// Without (default) -> 1 active row.
	pWithout, err := compiled.List(ctx, resource.Query{})
	if err != nil || len(pWithout.Records) != 1 || pWithout.Records[0].Trashed {
		t.Fatalf("without trashed = %+v, %v", pWithout, err)
	}
	// With -> 2 rows (1 active + 1 trashed).
	pWith, err := compiled.List(ctx, resource.Query{Filters: map[string]string{"deleted": "with"}})
	if err != nil || len(pWith.Records) != 2 {
		t.Fatalf("with trashed = %+v, %v", pWith, err)
	}
	// Only -> 1 trashed row (ForceDelete denied when allowForce=false).
	pOnly, err := compiled.List(ctx, resource.Query{Filters: map[string]string{"deleted": "only"}})
	if err != nil || len(pOnly.Records) != 1 || !pOnly.Records[0].Trashed || pOnly.Records[0].CanForceDelete {
		t.Fatalf("only trashed = %+v, %v", pOnly, err)
	}

	fd, ok := compiled.(laravelmodel.ForceDeletable)
	if !ok {
		t.Fatal("compiled resource does not implement ForceDeletable")
	}
	if err := fd.ForceDelete(ctx, "2", pOnly.Records[0].Snapshot); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("expected ErrForbidden on denied ForceDelete, got %v", err)
	}
	allowForce = true
	// SnapshotConcurrency requires a valid snapshot token on ForceDelete, Delete, and Restore.
	if err := fd.ForceDelete(ctx, "2", ""); err == nil {
		t.Fatal("expected empty snapshot to be rejected on ForceDelete")
	}
	// Cannot ForceDelete an active row.
	if err := fd.ForceDelete(ctx, "1", pWithout.Records[0].Snapshot); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("expected ErrNotFound when ForceDeleting live row, got %v", err)
	}
	// Permanently delete trashed row with its valid snapshot.
	if err := fd.ForceDelete(ctx, "2", pOnly.Records[0].Snapshot); err != nil {
		t.Fatalf("ForceDelete trashed row failed: %v", err)
	}
	// Soft-delete active row using SnapshotConcurrency (rejecting empty snapshot first).
	if err := compiled.Delete(ctx, "1", ""); err == nil {
		t.Fatal("expected empty snapshot to be rejected on Delete")
	}
	if err := compiled.Delete(ctx, "1", pWithout.Records[0].Snapshot); err != nil {
		t.Fatalf("soft delete on snapshot resource failed: %v", err)
	}
	// Restore it back cleanly with the refreshed trashed row snapshot.
	pTrashedAgain, err := compiled.List(ctx, resource.Query{Filters: map[string]string{"deleted": "only"}})
	if err != nil || len(pTrashedAgain.Records) != 1 || pTrashedAgain.Records[0].Snapshot == "" {
		t.Fatalf("expected trashed row with snapshot, got %+v, %v", pTrashedAgain, err)
	}
	if err := compiled.Restore(ctx, "1", pTrashedAgain.Records[0].Snapshot); err != nil {
		t.Fatalf("restore on snapshot resource failed: %v", err)
	}
}

type p3Commentable interface{ p3CommentableMarker() }

type p3Article struct {
	ID       int64       `db:"id,pk"`
	Title    string      `db:"title"`
	Revision int64       `db:"revision"`
	Comments []p3Comment `model:"morph_many,name=commentable"`
}

func (p3Article) TableName() string     { return "p3_articles" }
func (*p3Article) p3CommentableMarker() {}
func (p3Article) MorphName() string     { return "article" }

type p3Video struct {
	ID       int64  `db:"id,pk"`
	Title    string `db:"title"`
	Revision int64  `db:"revision"`
}

func (p3Video) TableName() string     { return "p3_videos" }
func (*p3Video) p3CommentableMarker() {}
func (p3Video) MorphName() string     { return "video" }

type p3Comment struct {
	ID              int64         `db:"id,pk"`
	Body            string        `db:"body"`
	CommentableType string        `db:"commentable_type"`
	CommentableID   int64         `db:"commentable_id"`
	Commentable     p3Commentable `model:"morph_to"`
	Revision        int64         `db:"revision"`
}

func (p3Comment) TableName() string { return "p3_comments" }

func TestPhase3MorphToSelectAndMorphManyManager(t *testing.T) {
	t.Parallel()
	ctx := setupPhase3DB(t)
	for _, fn := range []func() error{
		func() error {
			return schema.Create(ctx, "p3_articles", func(b *schema.Blueprint) {
				b.ID()
				b.String("title")
				b.BigInteger("revision").Default(1)
			})
		},
		func() error {
			return schema.Create(ctx, "p3_videos", func(b *schema.Blueprint) {
				b.ID()
				b.String("title")
				b.BigInteger("revision").Default(1)
			})
		},
		func() error {
			return schema.Create(ctx, "p3_comments", func(b *schema.Blueprint) {
				b.ID()
				b.String("body")
				b.String("commentable_type")
				b.BigInteger("commentable_id")
				b.BigInteger("revision").Default(1)
			})
		},
	} {
		if err := fn(); err != nil {
			t.Fatal(err)
		}
	}

	art := p3Article{Title: "Go Generics", Revision: 1}
	vid := p3Video{Title: "Flint Demo", Revision: 1}
	if err := model.Create(ctx, &art); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &vid); err != nil {
		t.Fatal(err)
	}

	commentsRes, err := laravelmodel.Compile(resource.Definition[p3Comment]{
		Key:         "comments",
		Title:       "Comments",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields:      []resource.Field{fields.Text("body", "Body", fields.Editable(), fields.Required())},
	}, laravelmodel.Options[p3Comment]{
		Scope:     func(_ context.Context, q *model.Builder[p3Comment]) *model.Builder[p3Comment] { return q },
		Authorize: func(context.Context, resource.Operation, *p3Comment) error { return nil },
		Relations: []laravelmodel.Relation[p3Comment]{
			laravelmodel.MorphToSelect[p3Comment]("target", "Target", "commentable", []laravelmodel.MorphTarget{
				laravelmodel.MorphOption[p3Article]("article", "Article",
					func(_ context.Context, q *model.Builder[p3Article]) *model.Builder[p3Article] {
						return q.Where("id", ">", 0)
					},
					func(a p3Article) string { return a.Title }),
				laravelmodel.MorphOption[p3Video]("video", "Video",
					func(_ context.Context, q *model.Builder[p3Video]) *model.Builder[p3Video] {
						return q.Where("id", ">", 0)
					},
					func(v p3Video) string { return v.Title }),
			}, fields.Editable()),
		},
	})
	if err != nil {
		t.Fatalf("compile comments with MorphToSelect: %v", err)
	}

	articlesRes, err := laravelmodel.Compile(resource.Definition[p3Article]{
		Key:         "articles",
		Title:       "Articles",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields:      []resource.Field{fields.Text("title", "Title", fields.Editable())},
	}, laravelmodel.Options[p3Article]{
		Scope:     func(_ context.Context, q *model.Builder[p3Article]) *model.Builder[p3Article] { return q },
		Authorize: func(context.Context, resource.Operation, *p3Article) error { return nil },
		RelationManagers: []laravelmodel.RelationManager[p3Article]{
			laravelmodel.Related[p3Article, p3Comment]("comments", "comments").AllowCreate().AllowEdit(),
		},
	})
	if err != nil {
		t.Fatalf("compile articles with morph_many manager: %v", err)
	}
	if err := laravelmodel.BindManagers(map[string]laravelmodel.Compiled{
		"articles": articlesRes,
		"comments": commentsRes,
	}); err != nil {
		t.Fatalf("BindManagers morph_many: %v", err)
	}

	// 1. Create via MorphToSelect targeting video:1.
	created, err := commentsRes.Create(ctx, resource.Mutation{
		Values: map[string]json.RawMessage{
			"body":   json.RawMessage(`"Great video!"`),
			"target": json.RawMessage(`"video:1"`),
		},
	})
	if err != nil {
		t.Fatalf("create MorphToSelect comment: %v", err)
	}
	if created.Values["target"] != "video:1" {
		t.Fatalf("expected composite target value video:1, got %v", created.Values["target"])
	}

	// Reject unknown morph type or nonexistent target ID.
	if _, err := commentsRes.Create(ctx, resource.Mutation{
		Values: map[string]json.RawMessage{
			"body":   json.RawMessage(`"Bad"`),
			"target": json.RawMessage(`"unknown:1"`),
		},
	}); err == nil {
		t.Fatal("expected unknown morph type to fail validation")
	}

	// 2. List displays human-readable polymorphic label.
	list, err := commentsRes.List(ctx, resource.Query{})
	if err != nil || len(list.Records) != 1 || list.Records[0].Values["target"] != "Video: Flint Demo" {
		t.Fatalf("unexpected MorphToSelect list display: %+v, %v", list, err)
	}

	// 3. Create child comment via MorphMany RelationManager on article:1.
	mgrHost, ok := articlesRes.(laravelmodel.ManagerHost)
	if !ok {
		t.Fatal("articles resource does not implement ManagerHost")
	}
	mgr := mgrHost.Managers()[0]
	// Nested morph_many form must strip the parent MorphToSelect ("target") and reject reparenting.
	if nestedForm, err := mgr.Form(ctx, "1", ""); err != nil {
		t.Fatalf("morph_many Form failed: %v", err)
	} else if _, hasTarget := nestedForm.Choices["target"]; hasTarget {
		t.Fatalf("expected morph_many Form to strip parent target choices, got %+v", nestedForm.Choices)
	}
	if _, err := mgr.Create(ctx, "1", resource.Mutation{
		Values: map[string]json.RawMessage{
			"body":   json.RawMessage(`"Reparent attempt"`),
			"target": json.RawMessage(`"video:1"`),
		},
	}); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("expected ErrForbidden when reparenting via morph_many, got %v", err)
	}
	childRec, err := mgr.Create(ctx, "1", resource.Mutation{
		Values: map[string]json.RawMessage{"body": json.RawMessage(`"Attached to article"`)},
	})
	if err != nil {
		t.Fatalf("morph_many manager Create failed: %v", err)
	}
	if childRec.Values["target"] != "article:1" {
		t.Fatalf("expected morph_many child to bind article:1, got %v", childRec.Values["target"])
	}
	page, err := mgr.List(ctx, "1", resource.Query{}, false)
	if err != nil || len(page.Records) != 1 || page.Records[0].Values["body"] != "Attached to article" {
		t.Fatalf("unexpected morph_many manager list: %+v, %v", page, err)
	}

	assertMorphIDORAndUpdateRecord(t, ctx, vid.ID, commentsRes)
}

func assertMorphIDORAndUpdateRecord(t *testing.T, ctx context.Context, allowedVidID int64, commentsRes laravelmodel.Compiled) {
	t.Helper()
	// 4. MorphToSelect read-side IDOR check: out-of-scope target must render as nil, never leak title or raw type:id.
	secretVid := p3Video{Title: "Secret Video", Revision: 1}
	if err := model.Create(ctx, &secretVid); err != nil {
		t.Fatal(err)
	}
	secretComment := p3Comment{
		Body:            "Linked to secret video",
		CommentableType: "video",
		CommentableID:   secretVid.ID,
		Revision:        1,
	}
	if err := model.Create(ctx, &secretComment); err != nil {
		t.Fatal(err)
	}
	narrowComments, err := laravelmodel.Compile(resource.Definition[p3Comment]{
		Key:         "comments",
		Title:       "Comments",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields:      []resource.Field{fields.Text("body", "Body", fields.Editable(), fields.Required())},
	}, laravelmodel.Options[p3Comment]{
		Scope:     func(_ context.Context, q *model.Builder[p3Comment]) *model.Builder[p3Comment] { return q },
		Authorize: func(context.Context, resource.Operation, *p3Comment) error { return nil },
		Relations: []laravelmodel.Relation[p3Comment]{
			laravelmodel.MorphToSelect[p3Comment]("target", "Target", "commentable", []laravelmodel.MorphTarget{
				laravelmodel.MorphOption[p3Video]("video", "Video",
					func(_ context.Context, q *model.Builder[p3Video]) *model.Builder[p3Video] {
						return q.WhereEq("id", allowedVidID)
					},
					func(v p3Video) string { return v.Title }),
			}, fields.Editable()),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	narrowDetail, err := narrowComments.ReadRecord(ctx, "3")
	if err != nil {
		t.Fatalf("ReadRecord secret comment: %v", err)
	}
	if narrowDetail.Values["target"] != nil {
		t.Fatalf("IDOR leak: out-of-scope morph target exposed %v", narrowDetail.Values["target"])
	}
	narrowEdit, err := narrowComments.Form(ctx, "3", resource.Update)
	if err != nil {
		t.Fatalf("Form secret comment: %v", err)
	}
	if _, leaked := narrowEdit.Values["target"]; leaked {
		t.Fatalf("IDOR leak: out-of-scope morph target exposed in edit form: %v", narrowEdit.Values["target"])
	}

	// 5. UpdateRecord supports updating MorphToSelect fields.
	updOut, err := commentsRes.UpdateRecord(ctx, "1", resource.UpdateCommand{
		Revision: "1",
		Values:   map[string]any{"target": "article:1"},
	})
	if err != nil || !updOut.Changed || updOut.Record.Values["target"] != "article:1" {
		t.Fatalf("UpdateRecord MorphToSelect failed: %+v, %v", updOut, err)
	}
}
