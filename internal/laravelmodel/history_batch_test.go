package laravelmodel_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	audit "github.com/assurrussa/laravel-go-audit"
	excel "github.com/assurrussa/laravel-go-excel"
	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func versionFixture(
	t *testing.T, batched bool, hook func(context.Context, resource.Operation, queuedItem) error,
) (context.Context, *audit.Journal, laravelmodel.Compiled) {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "versions.sqlite"), "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
	}))
	ctx, journal := journalFixture(t, withBatchConfirmCtx(t, client.Context()))
	if err := importing.Migration().Run(ctx); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(ctx, "queued_items", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.String("label")
		table.BigInteger("revision")
	}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"A", "B"} {
		if err := model.Create(ctx, &queuedItem{Name: name, Label: "old", Revision: 1}); err != nil {
			t.Fatal(err)
		}
	}
	history := laravelmodel.History[queuedItem]().Fields("name", "label").Mask("name").TrackActions().
		When(func(_ context.Context, _, action string) bool { return action != "import" }).
		Scope(func(_ context.Context, row queuedItem) (string, error) {
			if row.Label == "moved" {
				return "shop/2", nil
			}
			return "shop/1", nil
		})
	if batched {
		history.BatchVersions()
	}
	c, err := laravelmodel.Compile(resource.Definition[queuedItem]{
		Key: "items", Title: "Items", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("name", "Name", fields.Editable()), fields.Text("label", "Label", fields.Editable()),
		},
		BatchEdit: []string{"label"},
		BulkUpdates: []resource.BulkUpdate{{
			Key: "rename", Label: "Rename", Values: map[string]any{"label": "bulk"},
		}},
	}, laravelmodel.Options[queuedItem]{
		Scope:     func(_ context.Context, q *model.Builder[queuedItem]) *model.Builder[queuedItem] { return q },
		Authorize: func(context.Context, resource.Operation, *queuedItem) error { return nil },
		History:   history, AfterWrite: hook,
		Import: new(laravelmodel.ImportOptions[queuedItem]).Fields("name", "label").MatchBy("name").
			AllowCreate().AllowUpdate().AllowApply().Authorize(func(context.Context) error { return nil }),
	})
	if err != nil {
		t.Fatal(err)
	}
	return ctx, journal, c
}

func TestBatchVersionsOnlyDelaysHistoryWhenEnabled(t *testing.T) {
	for _, tc := range []struct {
		name    string
		batched bool
		want    []int
	}{
		{"default", false, []int{0, 1, 2, 3}},
		{"batched", true, []int{0, 0, 2, 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var counts []int
			ctx, j, c := versionFixture(t, tc.batched, func(tx context.Context, _ resource.Operation, row queuedItem) error {
				count, err := db.Table("resource_audit_versions").Count(tx)
				if err != nil {
					return err
				}
				counts = append(counts, count)
				if row.Name == "A" && row.Label == "edited" {
					_, err = db.Table("queued_items").WhereEq("id", row.ID).Update(tx, db.Values{"label": "hooked"})
				}
				return err
			})
			batch := asCap[laravelmodel.BatchEditable](t, c)
			input := []resource.BatchEditRecordInput{
				{ID: "1", Revision: "1", Values: map[string]json.RawMessage{"label": rawJSON(t, "edited")}},
				{ID: "2", Revision: "1", Values: map[string]json.RawMessage{"label": rawJSON(t, "moved")}},
			}
			preview, err := batch.PreviewBatchEdit(ctx, input)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := batch.ApplyBatchEdit(ctx, input, preview.Confirmation); err != nil {
				t.Fatal(err)
			}
			bulk := asCap[laravelmodel.ActionExecutable](t, c)
			ids := []resource.RevisionedID{{ID: "1", Revision: "2"}, {ID: "2", Revision: "2"}}
			if err := bulk.UpdateMany(ctx, "rename", ids); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(counts, tc.want) {
				t.Fatalf("history visible in hook = %v, want %v", counts, tc.want)
			}
			entries := historyEvents(t, ctx, j, 4)
			if entries[0].GroupID == "" || entries[0].GroupID != entries[1].GroupID || entries[0].Action != "rename" ||
				entries[2].GroupID == "" || entries[2].GroupID != entries[3].GroupID || entries[2].Action != "batch_edit" ||
				entries[0].GroupID == entries[2].GroupID || entries[2].Scope != "shop/2" || entries[2].Before != nil ||
				entries[3].After["label"] != "hooked" || entries[3].After["name"] != "***" {
				t.Fatalf("changed projection or grouping: %+v", entries)
			}
		})
	}
}

func TestImportBatchVersionsRollbackAndReplay(t *testing.T) {
	t.Parallel()
	ctx, j, c := versionFixture(t, true, nil)
	imp := asCap[laravelmodel.Importable](t, c)
	const csv = "name,label\nA,updated\nB,old\nC,new\n"
	req := importing.Request{Format: excel.CSV, Reader: strings.NewReader(csv), Size: int64(len(csv))}
	preview, err := imp.PrepareImport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	result, err := preview(req)
	if err != nil || result.Confirmation == "" {
		t.Fatalf("preview: %+v %v", result, err)
	}
	req.Mapping = result.Mapping
	input := importing.ApplyRequest{Request: req, Confirmation: result.Confirmation}
	const trigger = "CREATE TRIGGER stop_versions BEFORE INSERT ON resource_audit_versions BEGIN SELECT RAISE(ABORT, 'stop'); END"
	if _, err := db.Exec(ctx, trigger); err != nil {
		t.Fatal(err)
	}
	apply, err := imp.PrepareImportApply(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := apply(input); err == nil {
		t.Fatal("failed version insert accepted")
	}
	historyEvents(t, ctx, j, 0)
	if n, err := db.Table("flint_import_results").Count(ctx); err != nil || n != 0 {
		t.Fatalf("receipt survived rollback: %d, %v", n, err)
	}
	if _, err := db.Exec(ctx, "DROP TRIGGER stop_versions"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		report, err := apply(input)
		if err != nil || report.Created != 1 || report.Updated != 1 || report.Unchanged != 1 {
			t.Fatalf("apply: %+v %v", report, err)
		}
		entries := historyEvents(t, ctx, j, 2)
		if entries[0].GroupID == "" || entries[0].GroupID != entries[1].GroupID || entries[0].Action != "import" ||
			entries[0].After["label"] != "new" || entries[1].Before["label"] != "old" || entries[1].After["label"] != "updated" {
			t.Fatalf("incorrect import events: %+v", entries)
		}
	}
}

func TestBatchVersionsByteBudget(t *testing.T) {
	t.Parallel()
	var seen []int
	ctx, j, c := versionFixture(t, true, func(tx context.Context, _ resource.Operation, _ queuedItem) error {
		count, err := db.Table("resource_audit_versions").Count(tx)
		seen = append(seen, count)
		return err
	})
	// Two large versions cannot share the buffer. One larger than its entire
	// budget must be persisted on its own without truncating the snapshot.
	label := strings.Repeat("v", 600<<10)
	if _, err := db.Table("queued_items").WhereGt("id", 0).Update(ctx, db.Values{"label": label}); err != nil {
		t.Fatal(err)
	}
	oversized := strings.Repeat("z", (1<<20)+1)
	for _, row := range []queuedItem{{Name: "C", Label: oversized, Revision: 1}, {Name: "D", Label: "old", Revision: 1}} {
		if err := model.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
	}
	ids := []resource.RevisionedID{
		{ID: "1", Revision: "1"}, {ID: "2", Revision: "1"}, {ID: "3", Revision: "1"}, {ID: "4", Revision: "1"},
	}
	if err := asCap[laravelmodel.ActionExecutable](t, c).UpdateMany(ctx, "rename", ids); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(seen, []int{0, 0, 1, 3}) {
		t.Fatalf("unexpected flush boundaries: %v", seen)
	}
	entries := historyEvents(t, ctx, j, 4)
	if entries[1].Before["label"] != oversized || entries[2].Before["label"] != label || entries[3].Before["label"] != label {
		t.Fatal("lost a large before value")
	}
}

func TestBatchVersionsNestedCallsKeepTheirOwnHistory(t *testing.T) {
	t.Parallel()
	var action laravelmodel.ActionExecutable
	ctx, j, c := versionFixture(t, true, func(tx context.Context, _ resource.Operation, row queuedItem) error {
		if row.ID == 2 {
			return action.UpdateMany(tx, "rename", []resource.RevisionedID{{ID: "3", Revision: "1"}})
		}
		return nil
	})
	if err := model.Create(ctx, &queuedItem{Name: "C", Label: "old", Revision: 1}); err != nil {
		t.Fatal(err)
	}
	action = asCap[laravelmodel.ActionExecutable](t, c)
	ids := []resource.RevisionedID{{ID: "1", Revision: "1"}, {ID: "2", Revision: "1"}}
	if err := action.UpdateMany(ctx, "rename", ids); err != nil {
		t.Fatal(err)
	}
	entries := historyEvents(t, ctx, j, 3)
	if entries[2].RecordID != "3" || entries[2].GroupID == entries[1].GroupID || entries[1].GroupID != entries[0].GroupID {
		t.Fatalf("history leaked between calls: %+v", entries)
	}
	if err := action.UpdateMany(ctx, "rename", ids); err == nil {
		t.Fatal("accepted stale revisions")
	}
	historyEvents(t, ctx, j, 3)
}
