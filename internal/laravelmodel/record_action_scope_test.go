package laravelmodel_test

import (
	"context"
	"errors"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type actionInvoice struct {
	ID       int64
	Team     string
	Settled  bool
	Revision int64
}

const settlePermission = "invoices.settle"

// Ordinary editing is global. Settling is restricted to the original team.
type invoiceDecision struct{}

func (invoiceDecision) Grants(_ context.Context, key string) ([]rbac.ScopeRef, error) {
	if key == settlePermission {
		return []rbac.ScopeRef{{Kind: "team", ID: "first"}}, nil
	}
	return []rbac.ScopeRef{{}}, nil
}

func (invoiceDecision) Check(_ context.Context, key string, scopes ...rbac.ScopeRef) error {
	if key == settlePermission && (len(scopes) != 1 || scopes[0].ID != "first") {
		return resource.ErrForbidden
	}
	return nil
}

func TestRecordActionChecksStoredScope(t *testing.T) {
	t.Run("database trigger", func(t *testing.T) { checkStoredScope(t, true) })
	t.Run("after write hook", func(t *testing.T) { checkStoredScope(t, false) })
}

func checkStoredScope(t *testing.T, beforeHook bool) {
	t.Helper()
	// Both updates and the move must roll back, even though the actor
	// has ordinary Update permission in both teams.
	ctx := accesscheck.Bind(relationDB(t).Context(t.Context()), invoiceDecision{})
	queries := []string{
		"CREATE TABLE action_invoices (id INTEGER PRIMARY KEY, team TEXT, settled BOOLEAN, revision INTEGER)",
		"INSERT INTO action_invoices VALUES (1, 'first', 0, 1), (2, 'first', 0, 1)",
	}
	const move = "UPDATE action_invoices SET team = 'second' WHERE id = 2"
	if beforeHook {
		queries = append(queries,
			"CREATE TRIGGER route AFTER UPDATE OF settled ON action_invoices WHEN NEW.id = 2 BEGIN "+move+"; END")
	}
	for _, sql := range queries {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	var hooks int
	compiled := invoiceActions(t, func(tx context.Context, _ resource.Operation, invoice actionInvoice) error {
		hooks++
		if invoice.ID == 2 && !beforeHook {
			_, err := db.Exec(tx, move)
			return err
		}
		return nil
	})
	req := laravelmodel.ActionRequest{
		Key: "settle", Bulk: true, Confirmed: true,
		Records: []resource.RevisionedID{{ID: "1", Revision: "1"}, {ID: "2", Revision: "1"}},
	}
	out, err := asCap[laravelmodel.ActionExecutable](t, compiled).ExecuteAction(ctx, req)
	if !errors.Is(err, resource.ErrForbidden) || out.Changed != 0 || len(out.Records) != 0 {
		t.Fatalf("expected rollback on denied settlement scope, got %+v, %v", out, err)
	}
	if beforeHook && hooks != 1 || !beforeHook && hooks != 2 {
		t.Fatalf("unexpected number of write hooks: %d", hooks)
	}
	for _, id := range []int64{1, 2} {
		row, err := model.Query[actionInvoice]().Find(ctx, id)
		if err != nil || row.Settled || row.Team != "first" || row.Revision != 1 {
			t.Fatalf("unexpected stored invoice: %+v, %v", row, err)
		}
	}
}

func invoiceActions(t *testing.T, hook func(context.Context, resource.Operation, actionInvoice) error) laravelmodel.Compiled {
	t.Helper()
	compiled, err := laravelmodel.Compile(resource.Definition[actionInvoice]{
		Key: "invoices", Title: "Invoices", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{fields.Boolean("settled", "Settled")},
	}, laravelmodel.Options[actionInvoice]{
		Scope:     func(_ context.Context, q *model.Builder[actionInvoice]) *model.Builder[actionInvoice] { return q },
		Authorize: func(context.Context, resource.Operation, *actionInvoice) error { return nil },
		AccessScopes: func(_ context.Context, row actionInvoice) ([]rbac.ScopeRef, error) {
			return []rbac.ScopeRef{{Kind: "team", ID: row.Team}}, nil
		},
		AccessScopeQuery: func(context.Context, []rbac.ScopeRef) (*db.Query, error) { return nil, resource.ErrForbidden },
		RecordActions: []laravelmodel.RecordAction[actionInvoice]{
			laravelmodel.Action[actionInvoice]("settle", "Settle").Permission(settlePermission).
				Authorize(func(context.Context, actionInvoice) error { return nil }).
				AllowBulk().Writes("settled").Handle(func(context.Context, actionInvoice) (map[string]any, error) {
				return map[string]any{"settled": true}, nil
			}),
		},
		AfterWrite: hook,
	})
	if err != nil {
		t.Fatal(err)
	}
	return compiled
}
