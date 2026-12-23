package e2etest_test

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/resource"
)

const (
	connectionScopedKey  = "connection-scoped"
	connectionScopedPath = "/admin/" + connectionScopedKey
	connectionScopeKind  = "crm.team"
)

func connectionScopeRegistration(business *db.DB) flint.Registration {
	options := reviewResourceOptions()
	options.Connection = business
	options.AccessScopes = func(ctx context.Context, row scopeReviewRow) ([]access.ScopeRef, error) {
		scopeID, err := db.SelectOne[string](ctx, "SELECT scope_id FROM connection_scope_map WHERE team = ?", row.Target.Team)
		if err != nil {
			return nil, err
		}
		return []access.ScopeRef{{Kind: connectionScopeKind, ID: scopeID}}, nil
	}
	options.AccessScopeQuery = connectionScopePredicate
	return flint.Model(withOptions(reviewResourceDefinition(connectionScopedKey), options))
}

func connectionScopePredicate(ctx context.Context, grants []access.ScopeRef) (*db.Query, error) {
	teams := make([]string, 0, len(grants))
	for _, grant := range grants {
		if grant.Kind != connectionScopeKind {
			continue
		}
		team, err := db.SelectOne[string](ctx, "SELECT team FROM connection_scope_map WHERE scope_id = ?", grant.ID)
		if err != nil {
			return nil, err
		}
		teams = append(teams, team)
	}
	return db.Table("scope_review_records AS scoped").
		WhereColumn("scoped.id", "=", "scope_review_records.id").WhereIn("scoped.target_team", teams), nil
}

func connectionScopeSource(actor flint.Principal) *accessFixtureSource {
	return &accessFixtureSource{snapshot: access.Snapshot{
		Generation: 1, Members: []flint.Principal{actor},
		Roles: []access.Role{{ID: "operator", Name: "Operator", Permissions: []string{
			flint.ResourcePermission(connectionScopedKey, resource.List),
			flint.ResourcePermission(connectionScopedKey, resource.Create),
			flint.ResourcePermission(connectionScopedKey, resource.Update),
		}}},
		Assignments: []access.Assignment{{
			Principal: actor, RoleID: "operator", Scope: access.ScopeRef{Kind: connectionScopeKind, ID: "allowed"},
		}},
	}}
}

func newConnectionScopeFixture(t *testing.T, frontend flint.Client) (*laraveltest.Client, context.Context) {
	t.Helper()
	business, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "business.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = business.Close() })
	actor := flint.Principal{Namespace: "staff", Subject: "operator"}
	panel := flint.New(flint.Config{
		Client:           frontend,
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return actor, true, nil },
	}, access.Module(access.Config{Headless: true, Source: connectionScopeSource(actor)}),
		flint.CRUD(connectionScopeRegistration(business)))
	options := appearanceAppOptions(t, panel, "fixture_")
	options.Env = options.Env.With(map[string]string{"SESSION_DRIVER": "memory"})
	client := laraveltest.New(t, options)
	businessCtx := business.Context(t.Context())
	// The table for the correlated predicate exists only in the business DB.
	execConnectionFixture(t, businessCtx,
		"CREATE TABLE scope_review_records (id INTEGER PRIMARY KEY, target_team TEXT NOT NULL, name TEXT NOT NULL)",
		"INSERT INTO scope_review_records VALUES (1, 'A', 'existing'), (2, 'B', 'hidden')")
	// The scope lookup table exists only in the panel DB.
	execConnectionFixture(t, client.Context(),
		"CREATE TABLE connection_scope_map (team TEXT PRIMARY KEY, scope_id TEXT NOT NULL UNIQUE)",
		"INSERT INTO connection_scope_map VALUES ('A', 'allowed'), ('B', 'denied')")
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	return client, businessCtx
}

func TestResourceConnectionScopedAccess(t *testing.T) {
	for _, frontend := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(frontend), func(t *testing.T) {
			client, business := newConnectionScopeFixture(t, frontend)
			path := connectionScopedPath
			client.Get(path).AssertOK().AssertProp("total", 1).AssertProp("rows.0.values.name", "existing")
			client.Get(path + "/create").AssertOK().AssertInertia("Flint/Resources/Form")
			client.Get(path+"/1/edit").AssertOK().AssertProp("record.values.name", "existing")
			client.Get(path + "/2/edit").AssertStatus(http.StatusNotFound)

			form := client.WithHeader("X-Flint-Form", "1").WithHeader("X-Flint-Form-Id", "connected-scope").
				WithHeader("X-Inertia", "true").WithoutRedirects()
			form.PostJSON(path, connectionScopeValues("created", "A")).AssertStatus(http.StatusSeeOther).AssertRedirect(path)
			form.PatchJSON(path+"/1", connectionScopeValues("edited", "A")).AssertStatus(http.StatusSeeOther).AssertRedirect(path)
			client.PostJSON(path, connectionScopeValues("denied create", "B")).AssertStatus(http.StatusForbidden)
			client.PatchJSON(path+"/1", connectionScopeValues("denied move", "B")).AssertStatus(http.StatusForbidden)

			client.Get(path).AssertOK().AssertProp("total", 2).
				AssertProp("rows.0.values.name", "edited").AssertProp("rows.1.values.name", "created")
			assertConnectionCount(t, business, "scope_review_records", 3)
		})
	}
}

func connectionScopeValues(name, team string) map[string]any {
	return map[string]any{"values": map[string]string{"name": name, "team": team}}
}
