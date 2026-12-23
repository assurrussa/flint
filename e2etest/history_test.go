package e2etest_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	flinthistory "github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type historyProduct struct {
	ID       int64
	Revision int64
	Price    int64
	Name     string
	Secret   string
	Team     string
}

func (historyProduct) TableName() string { return "history_products" }

func historyResource() flint.Registration { return historyResourceOn(nil) }

type skipHistory struct{}

type historyWriteHook struct{}

func historyResourceOn(conn *db.DB) flint.Registration {
	allow := func(ctx context.Context, _ historyProduct) error {
		if conn != nil && db.From(ctx).Pool() == conn.Pool() {
			return resource.ErrForbidden
		}
		if actor, _ := flint.PrincipalFrom(ctx); actor.Subject == "staff" {
			return nil
		}
		return resource.ErrForbidden
	}
	history := flinthistory.For[historyProduct]().Fields("price", "name").
		AuthorizeView(allow).AllowRestore().AuthorizeRestore(allow).
		Scope(func(_ context.Context, row historyProduct) (string, error) { return "team/" + row.Team, nil })
	if conn != nil {
		history.ConnectionName("catalog").TrackViews().When(func(ctx context.Context, _, _ string) bool {
			return db.From(ctx).Pool() != conn.Pool() && ctx.Value(skipHistory{}) == nil
		})
	}
	return flint.Model(flint.Resource[historyProduct]{
		Key: "products", Title: "Products", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Presentation: resource.Presentation{EditLayout: &resource.FormLayout{Tabs: []resource.FormTab{{
			Key: "item", Title: "Item", Sections: []resource.FormSection{
				{Key: "identity", Title: "Identity", Fields: []string{"name"}, SaveIndependently: true},
				{Key: "cost", Title: "Cost", Fields: []string{"price"}, SaveIndependently: true},
			},
		}}}},
		Fields: []flint.Field{fields.Integer("price", "Price", fields.Editable()), fields.Text("name", "Name", fields.Editable())},

		Scope: func(_ context.Context, q *model.Builder[historyProduct]) *model.Builder[historyProduct] {
			return q.WhereEq("team", "north")
		},
		Authorize: func(context.Context, resource.Operation, *historyProduct) error { return nil },
		AfterWrite: func(ctx context.Context, _ resource.Operation, row historyProduct) error {
			if hook, ok := ctx.Value(historyWriteHook{}).(func(context.Context) error); ok {
				return hook(ctx)
			}
			if row.Name == "Rejected" {
				return resource.ErrForbidden
			}
			return nil
		},
		History: history, Connection: conn,
	},
	)
}

type historyFixture struct {
	client  *laraveltest.Client
	panel   *flint.Panel
	journal *audit.Journal
}

func (h historyFixture) actor() context.Context {
	return flint.WithPrincipal(h.client.Context(), flint.Principal{Namespace: "staff", Subject: "staff"})
}

func newHistoryFixture(t *testing.T, enabled bool) historyFixture {
	t.Helper()
	return historyFixtureOn(t, enabled, nil)
}

func historyFixtureOn(t *testing.T, enabled bool, conn *db.DB, databases ...flinthistory.AuditSource) historyFixture {
	t.Helper()
	actor := flint.Principal{Namespace: "staff", Subject: "staff"}
	reader := flint.Principal{Namespace: "staff", Subject: "reader"}
	source := &accessFixtureSource{snapshot: access.Snapshot{
		Generation: 1, Members: []flint.Principal{actor, reader},
		Roles: []access.Role{
			{ID: "editor", Name: "Editor", Permissions: []string{
				flint.ResourcePermission("products", resource.List), flint.ResourcePermission("products", resource.Update),
			}},
		}, Assignments: []access.Assignment{{Principal: actor, RoleID: "editor"}, {Principal: reader, RoleID: "editor"}},
	}}
	cfg := flint.Config{
		BasePath: "/manage",
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			if r.Header.Get("X-User") == "reader" {
				return reader, true, nil
			}
			return actor, true, nil
		},
	}
	j := audit.New(audit.Config{
		ResolveActor: func(context.Context) (audit.Actor, error) {
			return audit.Actor{Namespace: "site", Subject: "staff", Kind: "customer"}, nil
		},
		Authorize: func(context.Context, audit.Entry) error { return nil },
	})
	modules := []flint.Module{
		access.Module(access.Config{Headless: true, Source: source}), flint.Dashboard(), flint.CRUD(historyResourceOn(conn)),
	}
	if enabled {
		cfg.Journal = j
		source.snapshot.Roles = append(source.snapshot.Roles, access.Role{
			ID: "preview", Name: "Preview", Permissions: []string{access.Preview},
		})
		source.snapshot.Assignments = append(source.snapshot.Assignments, access.Assignment{Principal: actor, RoleID: "preview"})
		source.snapshot.Roles = append(source.snapshot.Roles, access.Role{
			ID: "audit", Name: "Audit", Permissions: []string{flinthistory.AuditView},
		})
		source.snapshot.Assignments = append(source.snapshot.Assignments, access.Assignment{
			Principal: actor, RoleID: "audit", Scope: access.ScopeRef{Kind: "team", ID: "north"},
		})
		modules = append(modules, flinthistory.AuditFrom(databases...), flint.RolePreview())
	}
	p := flint.New(cfg, modules...)
	opts := appearanceAppOptions(t, p, "fixture_")
	if enabled {
		opts.Migrations = j.Migrations()
	}
	c := laraveltest.New(t, opts)
	if enabled {
		c.Command("migrate --force").AssertSuccessful()
	}
	ctx := c.Context()
	if conn != nil {
		ctx = conn.Context(ctx)
	}
	for _, query := range []string{
		"CREATE TABLE history_products (id INTEGER PRIMARY KEY, price INTEGER, revision INTEGER, name TEXT, secret TEXT, team TEXT)",
		"INSERT INTO history_products VALUES (1, 10, 1, 'First', 'private', 'north'), (2, 20, 1, 'Second', 'secret', 'south')",
	} {
		if _, err := db.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Access().Start(c.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Access().Stop)
	waitForAccess(t, p)
	return historyFixture{client: c, panel: p, journal: j}
}

func externalPrice(t *testing.T, h historyFixture, price int64) {
	t.Helper()
	tracker := audit.Track[historyProduct]("products").Fields("name", "price", "secret").Source(audit.API).
		Scope(func(row historyProduct) string { return "team/" + row.Team })
	err := db.Transaction(h.client.Context(), func(ctx context.Context) error {
		before, err := model.Query[historyProduct]().WhereEq("id", 1).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		after := before
		if err := model.Update(ctx, &after, db.Values{"price": price, "revision": before.Revision + 1}); err != nil {
			return err
		}
		return tracker.Record(ctx, h.journal, before, after)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestHistorySharedByAPIAndPanel(t *testing.T) {
	t.Parallel()
	h := newHistoryFixture(t, true)
	ctx := h.actor()
	externalPrice(t, h, 15)
	const path = "/manage/products/1/history"
	h.client.Get(path).AssertOK().AssertSee("site/staff").AssertDontSee("private").AssertDontSee("secret")
	h.client.WithHeader("X-User", "reader").Get(path).AssertStatus(http.StatusForbidden)
	h.client.Get("/manage/products/2/history").AssertStatus(http.StatusNotFound)
	h.client.WithHeader("X-User", "reader").Get("/manage/audit-log").AssertStatus(http.StatusForbidden)
	_, err := h.panel.Records().Update(ctx, "products", "1", resource.UpdateCommand{
		Revision: "2", Values: map[string]any{"price": int64(20), "name": "Changed"},
	})
	if err != nil {
		t.Fatal(err)
	}
	page, err := h.journal.History(h.client.Context(), audit.Subject("products", "1"))
	if err != nil || len(page.Entries) != 2 || page.Entries[0].Actor.Namespace != "staff" ||
		page.Entries[0].After["name"] != "Changed" {
		t.Fatalf("independent reader: %+v %v", page, err)
	}
	panelPage, err := h.panel.History().Read(ctx, "products", "1", "")
	if err != nil || len(panelPage.Entries) != 2 {
		t.Fatalf("history: %+v %v", panelPage, err)
	}
	versions := panelPage.Entries
	changes, err := h.panel.History().Compare(ctx, "products", "1", versions[1].ID, versions[0].ID)
	if err != nil || len(changes) != 2 {
		t.Fatalf("diff: %+v %v", changes, err)
	}
	checkHistoryRestore(t, h, versions[1].ID)
}

func checkHistoryRestore(t *testing.T, h historyFixture, key string) {
	t.Helper()
	ctx := h.actor()
	preview, err := h.panel.History().PreviewRestore(ctx, "products", "1", key)
	if err != nil || preview.Revision != "3" || len(preview.Changes) != 2 {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	cmd := flinthistory.RestoreCommand{Version: key, Revision: preview.Revision, Fields: []string{"secret"}}
	if _, err := h.panel.History().Restore(ctx, "products", "1", cmd); !errors.Is(err, resource.ErrInvalidQuery) {
		t.Fatalf("hidden: %v", err)
	}
	cmd.Fields = []string{"price"}
	result, err := h.panel.History().Restore(ctx, "products", "1", cmd)
	if err != nil || !result.Changed {
		t.Fatalf("restore: %+v %v", result, err)
	}
	product, err := model.Find[historyProduct](ctx, 1)
	if err != nil || product.Price != 15 || product.Name != "Changed" || product.Revision != 4 {
		t.Fatalf("restored: %+v %v", product, err)
	}
	var conflict *resource.ConflictError
	if _, err = h.panel.History().Restore(ctx, "products", "1", cmd); !errors.As(err, &conflict) {
		t.Fatalf("stale: %v", err)
	}
	log, err := h.panel.History().AuditEvents(ctx, flinthistory.AuditFilter{Resource: "products", Limit: 2})
	if err != nil || len(log.Entries) != 2 || log.Entries[0].Kind != "record.version_restored" ||
		!log.Entries[0].Version || log.Entries[0].RestoredFrom != "" || log.Next == "" {
		t.Fatalf("audit: %+v %v", log, err)
	}
	h.client.GetJSON("/manage/products/1/history").AssertOK().
		AssertJSONPath("entries.0.restoredFrom", "2").AssertDontSee("source_event_id")
	log, err = h.panel.History().AuditEvents(ctx, flinthistory.AuditFilter{Action: "restore_version"})
	if err != nil || len(log.Entries) != 1 || log.Entries[0].RestoredFrom != "" {
		t.Fatalf("source outside the visible audit page: %+v %v", log, err)
	}
	raw, err := json.Marshal(log)
	if err != nil || strings.Contains(string(raw), "Changed") || strings.Contains(string(raw), "private") {
		t.Fatalf("headers: %s", raw)
	}
}

func TestHistoryInRolePreviewIsReadOnly(t *testing.T) {
	t.Parallel()
	h := newHistoryFixture(t, true)
	externalPrice(t, h, 15)
	externalPrice(t, h, 20)
	root := "/manage/access/preview/view/editor/" + base64.RawURLEncoding.EncodeToString([]byte("/manage"))
	history := root + "/products/1/history"
	h.client.Get(root + "/products").AssertOK().AssertSee(history)
	h.client.GetJSON(history).AssertOK().AssertSee("site/staff").AssertDontSee("restoreUrl").AssertDontSee("restorable").
		AssertJSONPath("compareUrl", history+"/compare")
	h.client.GetJSON(history + "/compare?from=1&to=2").AssertOK().AssertSee("20")
	h.client.GetJSON(root + "/audit-log").AssertStatus(http.StatusForbidden)
	h.client.PostJSON(history+"/restore", map[string]any{
		"revision": "3", "version": "1", "fields": []string{"price"},
	}).AssertStatus(http.StatusForbidden)
	page, err := h.panel.History().Read(h.actor(), "products", "1", "")
	if err != nil || len(page.Entries) != 2 || page.Revision != "3" {
		t.Fatalf("preview changed product or history: %+v %v", page, err)
	}
}

func TestHistoryRejectsIncompatibleExternalFieldShapes(t *testing.T) {
	t.Parallel()
	h := newHistoryFixture(t, true)
	ctx := h.actor()
	err := db.Transaction(ctx, func(tx context.Context) error {
		return h.journal.Append(tx, audit.Entry{
			Resource: "products", RecordID: "1", Scope: "team/north", Kind: audit.Updated,
			After: map[string]any{"name": []string{"private", "annotation"}, "price": map[string]any{"nested": 5}},
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	page, err := h.panel.History().Read(ctx, "products", "1", "")
	if err != nil || len(page.Entries) != 1 || len(page.Entries[0].Changes) != 0 {
		t.Fatalf("incompatible snapshot exposed: %+v %v", page, err)
	}
	preview, err := h.panel.History().PreviewRestore(ctx, "products", "1", page.Entries[0].ID)
	if err != nil || len(preview.Changes) != 0 {
		t.Fatalf("incompatible snapshot offered for restore: %+v %v", preview, err)
	}
}

func TestHistoryScopesBeforePagination(t *testing.T) {
	t.Parallel()
	h := newHistoryFixture(t, true)
	externalPrice(t, h, 15)
	for _, step := range []struct{ scope, actor string }{{"team/south", "other"}, {"team/north", "mine"}, {"team/south", "other"}} {
		err := h.journal.Append(h.actor(), audit.Entry{
			Resource: "products", RecordID: "1", Scope: step.scope, Kind: "product.inspect",
			Actor: audit.Actor{Namespace: "site", Subject: step.actor},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	page, err := h.panel.History().AuditEvents(h.actor(), flinthistory.AuditFilter{Limit: 1})
	if err != nil || len(page.Entries) != 1 || page.Entries[0].Actor != "site/mine" {
		t.Fatalf("first: %+v %v", page, err)
	}
	cursor, err := strconv.ParseInt(page.Next, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	page, err = h.panel.History().AuditEvents(h.actor(), flinthistory.AuditFilter{Limit: 1, Cursor: cursor})
	if err != nil || len(page.Entries) != 1 || page.Next != "" || page.Entries[0].Actor != "site/staff" {
		t.Fatalf("second: %+v %v", page, err)
	}
	h.client.Get("/manage/audit-log").AssertOK().AssertDontSee("site/other").AssertDontSee("private")
	h.client.Get("/manage/products/1/history").AssertOK().AssertDontSee("site/other")
	if _, err := db.Exec(h.actor(), "UPDATE history_products SET team='south' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	page, err = h.panel.History().AuditEvents(h.actor(), flinthistory.AuditFilter{})
	if err != nil || len(page.Entries) != 0 {
		t.Fatalf("left scope: %+v %v", page, err)
	}
}

func TestHistoryDisabledNeedsNoJournalTables(t *testing.T) {
	t.Parallel()
	h := newHistoryFixture(t, false)
	h.client.Get("/manage/products").AssertOK().AssertDontSee("historyUrl")
	h.client.Get("/manage/products/1/history").AssertStatus(http.StatusNotFound)
	if _, err := h.panel.History().Read(h.actor(), "products", "1", ""); !errors.Is(err, flint.ErrOperationUnavailable) {
		t.Fatalf("history enabled: %v", err)
	}
	if _, err := h.panel.Records().Update(h.actor(), "products", "1", resource.UpdateCommand{
		Revision: "1", Values: map[string]any{"name": "without audit"},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestHistoryNeverRestoresAnExternalMask(t *testing.T) {
	t.Parallel()
	h := newHistoryFixture(t, true)
	ctx := h.actor()
	err := db.Transaction(ctx, func(tx context.Context) error {
		return h.journal.Append(tx, audit.Entry{
			Resource: "products", RecordID: "1", Scope: "team/north", Kind: audit.Updated,
			After:  map[string]any{"name": "redacted elsewhere", "price": 5},
			Masked: []string{"name"},
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	page, err := h.panel.History().Read(ctx, "products", "1", "")
	if err != nil || len(page.Entries) != 1 {
		t.Fatalf("history: %+v %v", page, err)
	}
	preview, err := h.panel.History().PreviewRestore(ctx, "products", "1", page.Entries[0].ID)
	if err != nil || len(preview.Changes) != 1 || preview.Changes[0].Key != "price" {
		t.Fatalf("changes: %+v %v", preview, err)
	}
	_, err = h.panel.History().Restore(ctx, "products", "1", flinthistory.RestoreCommand{
		Version: page.Entries[0].ID, Fields: []string{"name"}, Revision: preview.Revision,
	})
	if !errors.Is(err, resource.ErrInvalidQuery) {
		t.Fatalf("mask restore: %v", err)
	}
}
