//go:build !flintfast

package laravelmodel_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

type ScopedDetails struct {
	Name string
}

type ScopedFields struct {
	Team string
	*ScopedDetails
}

type scopedEntry struct {
	ID int64
	*ScopedFields
	Revision int64
}

type scopedEntryDecision struct{}

func (scopedEntryDecision) Grants(context.Context, string) ([]rbac.ScopeRef, error) {
	return []rbac.ScopeRef{{}}, nil
}

func (scopedEntryDecision) Check(_ context.Context, _ string, scopes ...rbac.ScopeRef) error {
	if scopes[0].ID == "denied" {
		return resource.ErrForbidden
	}
	return nil
}

func TestScopedUpdateDetachesEmbeddedFields(t *testing.T) {
	for _, customWriter := range []bool{false, true} {
		name := "default writer"
		if customWriter {
			name = "custom writer"
		}
		t.Run(name, func(t *testing.T) {
			checkScopedUpdate(t, customWriter)
		})
	}
}

func checkScopedUpdate(t *testing.T, customWriter bool) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "scoped.sqlite"),
	}))
	ctx := accesscheck.Bind(client.Context(), scopedEntryDecision{})
	if err := schema.Create(ctx, "scoped_entries", func(table *schema.Blueprint) {
		table.ID()
		table.String("team")
		table.String("name")
		table.BigInteger("revision")
	}); err != nil {
		t.Fatal(err)
	}
	row := scopedEntry{ScopedFields: &ScopedFields{Team: "first", ScopedDetails: &ScopedDetails{Name: "before"}}, Revision: 1}
	if err := model.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}
	options := laravelmodel.Options[scopedEntry]{
		Scope:     func(_ context.Context, query *model.Builder[scopedEntry]) *model.Builder[scopedEntry] { return query },
		Authorize: func(context.Context, resource.Operation, *scopedEntry) error { return nil },
		AccessScopes: func(_ context.Context, row scopedEntry) ([]rbac.ScopeRef, error) {
			return []rbac.ScopeRef{{Kind: "team", ID: row.Team}}, nil
		},
		AccessScopeQuery: func(context.Context, []rbac.ScopeRef) (*db.Query, error) { return nil, resource.ErrForbidden },
	}
	if customWriter {
		options.Update = func(ctx context.Context, row *scopedEntry, values db.Values) error {
			if row.Team != "first" || row.Name != "before" || row.Revision != 1 {
				t.Errorf("writer received a modified locked row: team=%q name=%q revision=%d", row.Team, row.Name, row.Revision)
			}
			return model.Update(ctx, row, values)
		}
	}
	compiled, err := laravelmodel.Compile(resource.Definition[scopedEntry]{
		Key: "scoped-entries", Title: "Scoped entries", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			{Key: "team", Kind: resource.Text, Update: true, Read: true},
			{Key: "name", Kind: resource.Text, Update: true, Read: true},
		},
	}, options)
	if err != nil {
		t.Fatal(err)
	}
	update := func(team, revision string) (resource.UpdateOutcome, error) {
		return compiled.UpdateRecord(ctx, "1", resource.UpdateCommand{Revision: revision, Values: map[string]any{
			"team": team, "name": "after",
		}})
	}
	if _, err := update("denied", "1"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("update into a denied scope: %v", err)
	}
	outcome, err := update("second", "1")
	if err != nil || !outcome.Changed || outcome.Record.Revision != "2" {
		t.Fatalf("scoped update: %+v, %v", outcome, err)
	}
	current, err := db.Table("scoped_entries").WhereEq("id", row.ID).First[scopedEntry](ctx)
	if err != nil || current.Team != "second" || current.Name != "after" || current.Revision != 2 {
		t.Fatalf("unexpected stored row: %+v, %v", current, err)
	}
	outcome, err = update("second", "2")
	if err != nil || outcome.Changed || outcome.Record.Revision != "2" {
		t.Fatalf("repeating same values: %+v, %v", outcome, err)
	}
}
