package e2etest_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/resource"
)

type scopeReviewRow struct {
	ID     int64
	Name   string
	Target scopeReviewTarget `db:"target,embed"`
}

type scopeReviewTarget struct {
	Team string
}

func (scopeReviewRow) TableName() string { return "scope_review_records" }

func reviewResourceDefinition(key string) flint.Resource[scopeReviewRow] {
	return flint.Resource[scopeReviewRow]{
		Key: key, Title: "Review records", Concurrency: flint.Concurrency{LastWriteWins: true},
		Fields: []flint.Field{
			{Key: "name", Kind: resource.Text, Read: true, Create: true, Update: true},
			{Key: "team", Column: "target_team", Kind: resource.Text, Read: true, Create: true, Update: true},
		},
	}
}

func reviewResourceOptions() modelOptions[scopeReviewRow] {
	return modelOptions[scopeReviewRow]{
		Scope: func(_ context.Context, query *model.Builder[scopeReviewRow]) *model.Builder[scopeReviewRow] {
			return query
		},
		Authorize: func(context.Context, resource.Operation, *scopeReviewRow) error { return nil },
	}
}

func reviewScopedOptions(t *testing.T, writes *int) modelOptions[scopeReviewRow] {
	t.Helper()
	options := reviewResourceOptions()
	options.AccessScopes = func(_ context.Context, row scopeReviewRow) ([]access.ScopeRef, error) {
		return []access.ScopeRef{{Kind: "crm.team", ID: row.Target.Team}}, nil
	}
	options.AccessScopeQuery = func(_ context.Context, grants []access.ScopeRef) (*db.Query, error) {
		var teams []string
		for _, scope := range grants {
			if scope.Kind == "crm.team" {
				teams = append(teams, scope.ID)
			}
		}
		return db.Table("scope_review_records AS scoped").
			WhereColumn("scoped.id", "=", "scope_review_records.id").WhereIn("scoped.target_team", teams), nil
	}
	options.Update = func(ctx context.Context, row *scopeReviewRow, values db.Values) error {
		(*writes)++
		if row.Target.Team != "A" {
			t.Errorf("writer got modified source rather than locked row: %q", row.Target.Team)
		}
		return model.Update(ctx, row, values)
	}
	return options
}

func reviewScopedSnapshot(actor flint.Principal) access.Snapshot {
	list := flint.ResourcePermission("scoped", resource.List)
	edit := flint.ResourcePermission("scoped", resource.Update)
	create := flint.ResourcePermission("scoped", resource.Create)
	globalOnly := flint.ResourcePermission("global", resource.List)
	teamA := access.ScopeRef{Kind: "crm.team", ID: "A"}
	teamB := access.ScopeRef{Kind: "crm.team", ID: "B"}
	return access.Snapshot{
		Generation: 1, Members: []flint.Principal{actor},
		Roles: []access.Role{
			{ID: "reader", Name: "Reader", Permissions: []string{list, globalOnly}},
			{ID: "editor", Name: "Editor", Permissions: []string{edit}},
			{ID: "creator", Name: "Creator", Permissions: []string{create}},
		},
		Assignments: []access.Assignment{
			{Principal: actor, RoleID: "reader", Scope: teamA},
			{Principal: actor, RoleID: "editor", Scope: teamA},
			{Principal: actor, RoleID: "editor", Scope: teamB},
			{Principal: actor, RoleID: "creator", Scope: teamB},
		},
	}
}

func TestAccessScopeReviewActions(t *testing.T) {
	actor := flint.Principal{Namespace: "staff", Subject: "anna"}
	writes := 0
	panel := flint.New(flint.Config{
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return actor, true, nil },
	}, access.Module(access.Config{
		Headless: true, Source: &accessFixtureSource{snapshot: reviewScopedSnapshot(actor)},
	}), flint.CRUD(
		flint.Model(withOptions(reviewResourceDefinition("scoped"), reviewScopedOptions(t, &writes))),
		flint.Model(withOptions(reviewResourceDefinition("global"), reviewResourceOptions())),
	))
	appOptions := appearanceAppOptions(t, panel, "flint_")
	appOptions.Env = appOptions.Env.With(map[string]string{"SESSION_DRIVER": "memory"})
	client := laraveltest.New(t, appOptions)
	ctx := flint.WithPrincipal(client.Context(), actor)
	setup := []string{
		"CREATE TABLE scope_review_records (id INTEGER PRIMARY KEY, target_team TEXT, name TEXT)",
		"INSERT INTO scope_review_records (id, target_team, name) VALUES (1, 'A', 'existing')",
	}
	for _, query := range setup {
		if _, err := db.From(ctx).Pool().ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)

	t.Run("scoped role cannot open a global collection", func(t *testing.T) {
		client.Get("/admin/global").AssertStatus(http.StatusForbidden)
		if _, err := panel.Records().List(ctx, "global", resource.Query{}); !errors.Is(err, resource.ErrForbidden) {
			t.Fatalf("scoped list permission authorized global resource: %v", err)
		}
	})

	t.Run("creation commits without granting visibility", func(t *testing.T) {
		input := resource.Mutation{Values: map[string]json.RawMessage{"team": json.RawMessage(`"B"`), "name": json.RawMessage(`"new"`)}}
		record, err := panel.Records().Create(ctx, "scoped", input)
		if err != nil || record.ID == "" || record.Values != nil || record.CanUpdate || record.CanDelete {
			t.Fatalf("create in unreadable scope: %#v, %v", record, err)
		}
		row, err := model.Query[scopeReviewRow]().Find(ctx, record.ID)
		if err != nil || row.Name != "new" || row.Target.Team != "B" {
			t.Fatalf("created record was not committed: %#v, %v", row, err)
		}
		client.PostJSON("/admin/scoped", input).AssertOK().AssertJSONPath("location", "/admin")
		const formID = "scope-review-create"
		visit := client.WithHeader("X-Flint-Form", "1").WithHeader("X-Flint-Form-Id", formID)
		landing := visit.Get("/admin").AssertOK()
		form := visit.WithHeader("X-Inertia", "true").WithoutRedirects()
		form.PostJSON("/admin/scoped", input).AssertStatus(http.StatusSeeOther).AssertRedirect("/admin")
		landing.Reload().AssertOK().AssertFlash("flintForm.formId", formID).AssertFlash("flintForm.success", true)
	})

	t.Run("update checks destination before invoking its writer", func(t *testing.T) {
		rejected := resource.UpdateCommand{Values: map[string]any{"team": "C"}}
		if _, err := panel.Records().Update(ctx, "scoped", "1", rejected); !errors.Is(err, resource.ErrForbidden) || writes != 0 {
			t.Fatalf("unauthorized destination reached writer: err=%v calls=%d", err, writes)
		}
		allowed := resource.UpdateCommand{Values: map[string]any{"team": "B"}}
		outcome, err := panel.Records().Update(ctx, "scoped", "1", allowed)
		if err != nil || !outcome.Changed || outcome.Record.ID != "1" || outcome.Record.Values != nil || writes != 1 {
			t.Fatalf("authorized move into unreadable scope: %#v, err=%v calls=%d", outcome, err, writes)
		}
		client.Get("/admin/scoped/1/edit").AssertStatus(http.StatusNotFound)
	})
}
