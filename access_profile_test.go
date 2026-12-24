package flint_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type profileTask struct {
	ID, OwnerID, Revision int64
	Team, Name            string
	Active                bool
	Owner                 *profileOwner `model:"belongs_to"`
}

type profileOwner struct {
	ID         int64
	Name, Team string
}

func (profileTask) TableName() string  { return "profile_tasks" }
func (profileOwner) TableName() string { return "profile_owners" }

type listProfile struct {
	sql, directory, owners, policies, scopes atomic.Int64
	sqlNanos                                 atomic.Int64
	updates, deletes                         [101]atomic.Int64
}

func (p *listProfile) query(_ context.Context, query db.ExecutedQuery) {
	p.sql.Add(1)
	p.sqlNanos.Add(query.Duration.Nanoseconds())
	switch {
	case strings.Contains(query.SQL, "profile_directory"):
		p.directory.Add(1)
	case strings.Contains(query.SQL, "profile_owners"):
		p.owners.Add(1)
	}
}

func (p *listProfile) reset() {
	p.sql.Store(0)
	p.sqlNanos.Store(0)
	p.directory.Store(0)
	p.owners.Store(0)
	p.policies.Store(0)
	p.scopes.Store(0)
	for i := range p.updates {
		p.updates[i].Store(0)
		p.deletes[i].Store(0)
	}
}

func (p *listProfile) resource(mode string) flint.Registration {
	lookup := func(ctx context.Context, principal flint.Principal) (bool, error) {
		if principal.Namespace != "staff" {
			return false, nil
		}
		return db.Table("profile_directory").WhereEq("id", principal.Subject).Exists(ctx)
	}
	if mode == "once" {
		lookup = laravel.OnceFor(lookup)
	}
	return flint.Model(flint.Resource[profileTask]{
		Key: "tasks", Title: "Tasks",
		Fields:      []flint.Field{fields.Text("name", "Name", fields.Editable())},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Pagination:  datagrid.Pagination{Style: datagrid.Links, Sizes: []int{100}, DefaultSize: 100},

		Scope: func(_ context.Context, query *model.Builder[profileTask]) *model.Builder[profileTask] {
			return query.WhereEq("active", true)
		},
		Relations: []flint.Relation[profileTask]{
			flint.BelongsTo[profileTask]("owner", "Owner", "owner",
				func(_ context.Context, q *model.Builder[profileOwner]) *model.Builder[profileOwner] {
					return q.WhereEq("team", "A")
				},
				func(owner profileOwner) string { return owner.Name }, fields.Editable()),
		},
		AccessScopes: func(_ context.Context, row profileTask) ([]access.ScopeRef, error) {
			p.scopes.Add(1)
			return []access.ScopeRef{{Kind: "team", ID: row.Team}, {Kind: "org", ID: "north"}}, nil
		},
		AccessScopeQuery: func(_ context.Context, grants []access.ScopeRef) (*db.Query, error) {
			var teams []string
			for _, grant := range grants {
				if grant.Kind == "team" {
					teams = append(teams, grant.ID)
				}
			}
			return db.Table("profile_tasks AS permitted").WhereColumn("permitted.id", "=", "profile_tasks.id").
				WhereIn("permitted.team", teams), nil
		},
		Authorize: func(ctx context.Context, operation resource.Operation, row *profileTask) error {
			p.policies.Add(1)
			if row == nil {
				return nil
			}
			if operation == resource.Update {
				p.updates[row.ID].Add(1)
			}
			if operation == resource.Delete {
				p.deletes[row.ID].Add(1)
			}
			if mode != "plain" {
				actor, _ := flint.PrincipalFrom(ctx)
				active, err := lookup(ctx, actor)
				if err != nil {
					return err
				}
				if !active {
					return resource.ErrForbidden
				}
			}
			if operation == resource.Update && row.ID%2 == 0 {
				return resource.ErrForbidden
			}
			return nil
		},
	},
	)
}

func (p *listProfile) app(t *testing.T, mode string) *laraveltest.Client {
	t.Helper()
	actor := flint.Principal{Namespace: "staff", Subject: "42"}
	source := &accessFixtureSource{snapshot: access.Snapshot{
		Generation: 1, Members: []flint.Principal{actor},
		Roles: []access.Role{
			{ID: "reader", Name: "Reader", Permissions: []string{flint.ResourcePermission("tasks", resource.List)}},
			{ID: "editor", Name: "Editor", Permissions: []string{
				flint.ResourcePermission("tasks", resource.Update), flint.ResourcePermission("tasks", resource.Delete),
			}},
		},
		Assignments: []access.Assignment{
			{Principal: actor, RoleID: "reader", Scope: access.ScopeRef{Kind: "team", ID: "A"}},
			{Principal: actor, RoleID: "editor", Scope: access.ScopeRef{Kind: "org", ID: "north"}},
		},
	}}
	panel := flint.New(flint.Config{
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return actor, true, nil },
	}, access.Module(access.Config{Headless: true, Source: source, RefreshInterval: time.Hour}),
		flint.CRUD(p.resource(mode)))
	opts := appearanceAppOptions(t, panel, "profile_")
	opts.QueryListener = p.query
	client := laraveltest.New(t, opts)
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	execConnectionFixture(t, client.Context(),
		"CREATE TABLE profile_directory (id TEXT PRIMARY KEY)",
		"INSERT INTO profile_directory VALUES ('42')",
		"CREATE TABLE profile_owners (id INTEGER PRIMARY KEY, name TEXT, team TEXT)",
		"INSERT INTO profile_owners VALUES (1,'Alice','A'),(2,'Bob','A')",
		"CREATE TABLE profile_tasks (id INTEGER PRIMARY KEY, owner_id INTEGER, revision INTEGER, team TEXT, name TEXT, active BOOLEAN)",
		// One row outside the granted team and one outside the host scope.
		"INSERT INTO profile_tasks VALUES (101,1,1,'B','Other team',1),(102,1,1,'A','Inactive',0)")
	return client
}

func insertProfileTasks(t *testing.T, ctx context.Context, first, last int) {
	t.Helper()
	rows := make([]db.Values, 0, last-first+1)
	for id := first; id <= last; id++ {
		rows = append(rows, db.Values{
			"id": id, "owner_id": 2 - id%2, "revision": 1, "team": "A", "name": fmt.Sprintf("Task %d", id), "active": true,
		})
	}
	if err := db.Table("profile_tasks").Insert(ctx, rows...); err != nil {
		t.Fatal(err)
	}
}

// TestListPolicyProfile counts SQL and row decisions on a warmed HTTP request.
// Document bytes include the initial Inertia shell. This is not a latency test.
func TestListPolicyProfile(t *testing.T) {
	for _, mode := range []string{"plain", "per-check", "once"} {
		t.Run(mode, func(t *testing.T) {
			var profile listProfile
			client := profile.app(t, mode)
			first := 1
			for _, n := range []int{1, 25, 100} {
				insertProfileTasks(t, client.Context(), first, n)
				profile.checkList(t, client, mode, n)
				first = n + 1
			}
			if mode == "once" {
				execConnectionFixture(t, client.Context(), "DELETE FROM profile_directory")
				client.Get("/admin/tasks").AssertOK().AssertPropMissing("rows.0.editUrl")
				client.Get("/admin/tasks/1/edit").AssertStatus(http.StatusForbidden)
			}
		})
	}
}

func profileSamples(t *testing.T) int {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	raw := os.Getenv("FLINT_PROFILE_SAMPLES")
	if raw == "" {
		t.Skip("run make profile for opt-in timings")
	}
	count, err := strconv.Atoi(raw)
	if err != nil || count < 1 {
		t.Fatal("FLINT_PROFILE_SAMPLES must be positive")
	}
	return count
}

// TestHTTPProfile pairs the first request on a fresh application with the next
// request on that same instance. The access snapshot is ready before both.
func TestHTTPProfile(t *testing.T) {
	for sample := range profileSamples(t) {
		for _, rows := range []int{1, 25, 100} {
			for _, mode := range []string{"plain", "per-check", "once"} {
				t.Run(fmt.Sprintf("%d/%s/%d", sample, mode, rows), func(t *testing.T) {
					var p listProfile
					client := p.app(t, mode)
					insertProfileTasks(t, client.Context(), 1, rows)
					for _, phase := range []string{"cold", "warm"} {
						p.reset()
						start := time.Now()
						response := client.Get("/admin/tasks")
						wall := time.Since(start)
						response.AssertOK().AssertProp("total", rows).AssertProp("rows.0.values.owner", "Alice")
						p.report(t, fmt.Sprintf("list/%s/%d/%s", mode, rows, phase), wall, len(response.Body), rows)
					}
					if mode == "once" && rows == 100 {
						p.editOwner(t, client)
					}
				})
			}
		}
	}
}

func (p *listProfile) editOwner(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	p.reset()
	start := time.Now()
	form := client.Get("/admin/tasks/1/edit")
	wall := time.Since(start)
	form.AssertOK().AssertProp("record.revision", "1")
	p.report(t, "related/edit", wall, len(form.Body), 1)
	input := map[string]any{"revision": "1", "values": map[string]string{"owner": "2"}}
	p.reset()
	start = time.Now()
	saved := client.PatchJSON("/admin/tasks/1", input)
	wall = time.Since(start)
	saved.AssertOK()
	p.report(t, "related/save", wall, len(saved.Body), 1)
	client.Get("/admin/tasks").AssertOK().AssertProp("rows.0.values.owner", "Bob")
}

func (p *listProfile) report(t *testing.T, name string, wall time.Duration, size, rows int) {
	t.Helper()
	var updates, deletes int64
	for id := 1; id <= rows; id++ {
		updates += p.updates[id].Load()
		deletes += p.deletes[id].Load()
	}
	t.Logf("FLINT_PROFILE http/%s wall_ns=%d bytes=%d sql_count=%d sql_ns=%d directory_queries=%d owner_queries=%d "+
		"policy_calls=%d scope_calls=%d update_checks=%d delete_checks=%d row_checks_per_row=%.2f",
		name, wall.Nanoseconds(), size, p.sql.Load(), p.sqlNanos.Load(), p.directory.Load(), p.owners.Load(),
		p.policies.Load(), p.scopes.Load(), updates, deletes, float64(updates+deletes)/float64(rows))
}

func (p *listProfile) checkList(t *testing.T, client *laraveltest.Client, mode string, n int) {
	t.Helper()
	client.Get("/admin/tasks").AssertOK()
	p.reset()
	res := client.Get("/admin/tasks").AssertOK().AssertProp("total", n).
		AssertProp(fmt.Sprintf("rows.%d.values.name", n-1), fmt.Sprintf("Task %d", n)).
		AssertProp("rows.0.values.owner", "Alice").AssertProp("rows.0.editUrl", "/admin/tasks/1/edit")
	if n > 1 {
		res.AssertProp("rows.1.values.owner", "Bob").AssertPropMissing("rows.1.editUrl")
	}
	t.Logf("rows=%d sql=%d directory=%d owners=%d policies=%d scopes=%d initial_html_bytes=%d",
		n, p.sql.Load(), p.directory.Load(), p.owners.Load(), p.policies.Load(), p.scopes.Load(), len(res.Body))
	want := map[string]int64{"plain": 0, "per-check": int64(2 * n), "once": 1}[mode]
	if p.directory.Load() != want || p.owners.Load() != 1 || p.sql.Load() != 3+want {
		t.Errorf("rows %d: want count, page, one eager load and %d directory queries", n, want)
	}
	for id := 1; id <= n; id++ {
		if p.updates[id].Load() != 1 || p.deletes[id].Load() != 1 {
			t.Fatalf("row %d: want one update and one delete check", id)
		}
	}
}
