package flint_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

type accessFixtureSource struct {
	snapshot flint.AccessSnapshot
	loads    atomic.Int64
}

func (s *accessFixtureSource) Load(context.Context) (flint.AccessSnapshot, error) {
	s.loads.Add(1)
	return s.snapshot, nil
}

type accessFixtureRecord struct {
	ID   int64  `db:"id"`
	Team string `db:"team"`
	Name string `db:"name"`
}

func (accessFixtureRecord) TableName() string { return "access_records" }

func scopedAccessRegistration() flint.Registration {
	return flint.Model(flint.Resource[accessFixtureRecord]{
		Key: "tasks", Title: "Tasks", Concurrency: flint.Concurrency{LastWriteWins: true},
		Fields: []flint.Field{
			{Key: "name", Column: "name", Kind: resource.Text, Label: "Name", Read: true, Update: true},
			{Key: "team", Column: "team", Kind: resource.Text, Label: "Team", Read: true, Update: true},
		},
	}, flint.ModelOptions[accessFixtureRecord]{
		Scope: func(_ context.Context, query *model.Builder[accessFixtureRecord]) *model.Builder[accessFixtureRecord] {
			return query.WhereGroup(func(q *model.Builder[accessFixtureRecord]) *model.Builder[accessFixtureRecord] {
				return q.Where("id", ">", 0).OrWhere("team", "=", "host-only")
			})
		},
		Authorize: func(context.Context, resource.Operation, *accessFixtureRecord) error { return nil },
		AccessScopes: func(_ context.Context, row accessFixtureRecord) ([]flint.ScopeRef, error) {
			scopes := []flint.ScopeRef{{Kind: "crm.team", ID: row.Team}}
			if row.Team == "A" || row.Team == "B" {
				scopes = append(scopes, flint.ScopeRef{Kind: "crm.org", ID: "north"})
			}
			return scopes, nil
		},
		AccessScopeQuery: func(_ context.Context, grants []flint.ScopeRef) (*db.Query, error) {
			return db.Table("access_records AS scoped").WhereColumn("scoped.id", "=", "access_records.id").
				WhereGroup(func(q *db.Query) *db.Query {
					q = q.WhereRaw("1 = 0")
					for _, grant := range grants {
						switch {
						case grant.Kind == "crm.team":
							q = q.OrWhere("scoped.team", "=", grant.ID)
						case grant.Kind == "crm.org" && grant.ID == "north":
							q = q.OrWhereGroup(func(q *db.Query) *db.Query { return q.WhereIn("scoped.team", []string{"A", "B"}) })
						}
					}
					return q
				}), nil
		},
	})
}

func TestAccessScopesAcrossTransports(t *testing.T) {
	anna := flint.Principal{Namespace: "staff", Subject: "anna"}
	list := flint.ResourcePermission("tasks", resource.List)
	update := flint.ResourcePermission("tasks", resource.Update)
	source := &accessFixtureSource{snapshot: flint.AccessSnapshot{
		Generation: 1, Members: []flint.Principal{anna},
		Roles: []flint.AccessRole{
			{ID: "viewer", Name: "Viewer", Permissions: []string{list}},
			{ID: "editor", Name: "Editor", Permissions: []string{list, update}},
		},
		Assignments: []flint.AccessAssignment{
			{Principal: anna, RoleID: "viewer", Scope: flint.ScopeRef{Kind: "crm.org", ID: "north"}},
			{Principal: anna, RoleID: "editor", Scope: flint.ScopeRef{Kind: "crm.team", ID: "A"}},
			{Principal: anna, RoleID: "editor", Scope: flint.ScopeRef{Kind: "billing.project", ID: "B"}},
		},
	}}
	panel := flint.New(flint.Config{
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return anna, true, nil },
	}, flint.Access(flint.AccessConfig{
		Headless: true, Source: source, RefreshInterval: time.Hour,
	}), flint.CRUD(scopedAccessRegistration()))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "flint_"))
	ctx := flint.WithPrincipal(client.Context(), anna)
	setup := []string{
		"CREATE TABLE access_records (id INTEGER PRIMARY KEY, team TEXT, name TEXT)",
		"INSERT INTO access_records (id, team, name) VALUES (1, 'A', 'a'), (2, 'B', 'b'), (3, 'C', 'c')",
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

	page, err := panel.Records().List(ctx, "tasks", resource.Query{})
	if err != nil || page.Total != 2 || len(page.Records) != 2 {
		t.Fatalf("list = %#v, %v", page, err)
	}
	for _, test := range []struct {
		id     string
		err    error
		status int
	}{
		{"1", nil, 200}, {"2", resource.ErrForbidden, 403}, {"3", resource.ErrNotFound, 404}, {"99", resource.ErrNotFound, 404},
	} {
		_, err := panel.Records().ReadForUpdate(ctx, "tasks", test.id)
		if !errors.Is(err, test.err) {
			t.Errorf("Go access for %s: %v, want %v", test.id, err, test.err)
		}
		client.Get("/admin/tasks/" + test.id + "/edit").AssertStatus(test.status)
	}
	move := resource.UpdateCommand{Values: map[string]any{"team": "B"}}
	if _, err := panel.Records().Update(ctx, "tasks", "1", move); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("move from A to B = %v", err)
	}
	updated, err := panel.Records().Update(ctx, "tasks", "1", resource.UpdateCommand{Values: map[string]any{"name": "changed"}})
	if err != nil || updated.Record.Values["team"] != "A" || updated.Record.Values["name"] != "changed" {
		t.Fatalf("update after rollback = %#v, %v", updated, err)
	}
	if source.loads.Load() != 1 {
		t.Fatalf("normal operations loaded the source %d times", source.loads.Load())
	}
}

func waitForAccess(t *testing.T, panel *flint.Panel) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := panel.Access().WaitReady(ctx); err != nil {
		t.Fatalf("access snapshot not ready: %v", err)
	}
}

func TestDelegatedPermissionUsesHostScopes(t *testing.T) {
	const delegated = "reports.export"
	actor := flint.Principal{Namespace: "staff", Subject: "anna"}
	target := flint.ScopeRef{Kind: "billing.project", ID: "A"}
	source := &accessFixtureSource{snapshot: flint.AccessSnapshot{Generation: 1, Members: []flint.Principal{actor}}}
	failure := errors.New("temporary provider failure")
	policy := func(ctx context.Context, req flint.AccessRequest, _ flint.SnapshotView) (flint.AccessDecision, error) {
		if req.Principal != actor {
			t.Error("policy received an unverified participant")
		}
		if ctx.Err() != nil {
			return flint.AccessDecision{}, failure
		}
		return flint.AccessDecision{Mode: flint.AccessScopes, Scopes: []flint.ScopeRef{target}}, nil
	}
	panel := flint.New(flint.Config{}, flint.Access(flint.AccessConfig{
		Headless: true, Source: source, Permissions: []string{delegated},
		Policies: &flint.AccessPolicies{
			ByPermission: map[string]flint.BusinessAccessPolicy{delegated: policy},
		},
	}))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "flint_"))
	ctx := flint.WithPrincipal(client.Context(), actor)
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	if err := panel.Access().Check(ctx, delegated, target); err != nil {
		t.Fatalf("host grant without role = %v", err)
	}
	if err := panel.Access().Check(
		ctx, delegated, flint.ScopeRef{Kind: "crm.team", ID: "A"},
	); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("host grant for different domain = %v", err)
	}
	if err := panel.Access().Check(flint.WithPrincipal(client.Context(), flint.Principal{Namespace: "staff", Subject: "guest"}),
		delegated, target); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("guest grant = %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	err := panel.Access().Check(canceled, delegated, target)
	if !errors.Is(err, flint.ErrAccessUnavailable) || !errors.Is(err, failure) {
		t.Fatalf("failed host policy = %v", err)
	}
}
