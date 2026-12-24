package e2etest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/inbox"
	"github.com/assurrussa/flint/resource"
)

type inboxAccessScope struct {
	reportTenant
	panel *flint.Panel
}

func (s *inboxAccessScope) Current(ctx context.Context, actor flint.Principal) (string, error) {
	if err := s.panel.Access().Check(ctx, access.Manage); err != nil {
		return "", err
	}
	return s.reportTenant.Current(ctx, actor)
}

func TestInboxAccessInTransaction(t *testing.T) {
	t.Parallel()
	scope := &inboxAccessScope{}
	scope.current = "north"
	panel := flint.New(flint.Config{},
		adminauth.Module(), access.Module(), inbox.Module(inbox.Options{Scope: scope}))
	scope.panel = panel
	app := appearanceAppOptions(t, panel, bootstrapGuardPrefix)
	app.Env = app.Env.With(map[string]string{"DATABASE_URL": "sqlite::memory:", "QUEUE_CONNECTION": "database"})
	app.Migrations = []db.Migration{{Name: "2026_12_01_000000_queue", Run: queue.CreateTables}}
	client := laraveltest.New(t, app)
	client.Command("migrate --force").AssertSuccessful()
	owner := bootstrapAdmin(t, client, "owner@example.test")
	outsider := bootstrapAdmin(t, client, "staff@example.test")

	// This database has just one connection. Admission and nested policy checks
	// must work in the caller's transaction, even without the HTTP access runtime.
	ctx, cancel := context.WithTimeout(flint.WithPrincipal(client.Context(), owner), 10*time.Second)
	defer cancel()
	deliver := func(tx context.Context) error {
		if err := panel.Inbox().Notify(tx, inboxMessage("direct")); err != nil {
			return err
		}
		return panel.Inbox().Queue(tx, inboxMessage("queued"))
	}
	rollback := errors.New("rollback")
	err := db.Transaction(ctx, func(tx context.Context) error {
		if err := deliver(tx); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	assertConnectionCount(t, ctx, "jobs", 0)
	client.Command("queue:work --stop-when-empty").AssertSuccessful()
	assertConnectionCount(t, ctx, bootstrapGuardPrefix+"inbox", 0)
	if err := db.Transaction(flint.WithPrincipal(ctx, outsider), deliver); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("non-member delivery: %v", err)
	}
	if err := db.Transaction(ctx, deliver); err != nil {
		t.Fatal(err)
	}
	assertConnectionCount(t, ctx, bootstrapGuardPrefix+"inbox", 1)
	client.Command("queue:work --stop-when-empty").AssertSuccessful()
	assertConnectionCount(t, ctx, bootstrapGuardPrefix+"inbox", 2)
}

func TestInboxAccessRejectsForeignTransaction(t *testing.T) {
	t.Parallel()
	// Both databases have a valid installation and the same verified identity.
	// Only the pool used to start this panel's access runtime owns its catalogue.
	accessCfg := access.Config{
		Headless:              true,
		VerifyBootstrapTarget: bootstrapStaff("manager"),
		Policies:              &access.Policies{Admission: bootstrapStaffAdmission("manager")},
	}
	install := func() (*flint.Panel, context.Context) {
		panel := flint.New(flint.Config{}, access.Module(accessCfg), inbox.Module())
		client := laraveltest.New(t, appearanceAppOptions(t, panel, bootstrapGuardPrefix))
		client.Command("migrate --force").AssertSuccessful()
		client.Command("flint:admin:access:bootstrap staff manager").AssertSuccessful()
		return panel, client.Context()
	}
	panel, app := install()
	_, other := install()
	if err := panel.Access().Start(app); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	ctx := flint.WithPrincipal(app, flint.Principal{Namespace: "staff", Subject: "manager"})
	deliver := func(tx context.Context) error { return panel.Inbox().Notify(tx, inboxMessage("direct")) }
	if err := db.Transaction(db.From(other).Context(ctx), deliver); !errors.Is(err, access.ErrDenied) {
		t.Fatalf("delivery on unrelated pool: %v", err)
	}
	if err := db.Transaction(ctx, deliver); err != nil {
		t.Fatal(err)
	}
	assertConnectionCount(t, app, bootstrapGuardPrefix+"inbox", 1)
	assertConnectionCount(t, other, bootstrapGuardPrefix+"inbox", 0)
}

// The scope checks AccessManage inside a background delivery. Both the
// recipient and that nested check must use the same writer snapshot.
func TestOperationDecisionSharedWithNotificationPolicy(t *testing.T) {
	t.Parallel()
	actor := flint.Principal{Namespace: "host", Subject: "one"}
	source := &accessFixtureSource{snapshot: access.Snapshot{
		Generation: 1, Members: []flint.Principal{actor},
		Roles:       []access.Role{{ID: "manager", Name: "Manager", Permissions: []string{access.Manage}}},
		Assignments: []access.Assignment{{Principal: actor, RoleID: "manager"}},
	}}
	scope := new(inboxAccessScope)
	scope.current = "north"
	panel := flint.New(flint.Config{},
		access.Module(access.Config{Source: source, Headless: true}),
		inbox.Module(inbox.Options{Scope: scope}))
	scope.panel = panel
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "nested_"))
	client.Command("migrate --force").AssertSuccessful()
	ctx := flint.WithPrincipal(client.Context(), actor)
	// Contact resolution and actual delivery reauthorize independently.
	before := source.loads.Load()
	if _, err := panel.Inbox().Contact(ctx); err != nil {
		t.Fatal(err)
	}
	if got := source.loads.Load() - before; got != 1 {
		t.Fatalf("nested policy loaded %d snapshots", got)
	}
	if err := panel.Inbox().Notify(ctx, inboxMessage("before")); err != nil {
		t.Fatal(err)
	}
	source.snapshot.Generation++
	source.snapshot.Assignments = nil
	if err := panel.Inbox().Notify(ctx, inboxMessage("after")); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("after revocation: %v", err)
	}
	assertConnectionCount(t, ctx, "nested_inbox", 1)
}
