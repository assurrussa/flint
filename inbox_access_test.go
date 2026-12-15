package flint_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

type inboxAccessScope struct {
	reportTenant
	panel *flint.Panel
}

func (s *inboxAccessScope) Current(ctx context.Context, actor flint.Principal) (string, error) {
	if err := s.panel.CheckAccess(ctx, flint.AccessManage); err != nil {
		return "", err
	}
	return s.reportTenant.Current(ctx, actor)
}

func TestInboxAccessInTransaction(t *testing.T) {
	scope := &inboxAccessScope{}
	scope.current = "north"
	panel := flint.New(flint.Config{},
		flint.IndependentAuth(), flint.Access(), flint.NotificationCenter(flint.NotificationCenterOptions{Scope: scope}))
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
		if err := panel.Notify(tx, inboxMessage("direct")); err != nil {
			return err
		}
		return panel.QueueNotification(tx, inboxMessage("queued"))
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
	// Both databases have a valid installation and the same verified identity.
	// Only the pool used to start this panel's access runtime owns its catalogue.
	accessCfg := flint.AccessConfig{
		Headless:              true,
		VerifyBootstrapTarget: bootstrapStaff("manager"),
		Policies:              &flint.AccessPolicies{Admission: bootstrapStaffAdmission("manager")},
	}
	install := func() (*flint.Panel, context.Context) {
		panel := flint.New(flint.Config{}, flint.Access(accessCfg), flint.NotificationCenter())
		client := laraveltest.New(t, appearanceAppOptions(t, panel, bootstrapGuardPrefix))
		client.Command("migrate --force").AssertSuccessful()
		client.Command("flint:admin:access:bootstrap staff manager").AssertSuccessful()
		return panel, client.Context()
	}
	panel, app := install()
	_, other := install()
	if err := panel.StartAccess(app); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.StopAccess)
	waitForAccess(t, panel)
	ctx := flint.WithPrincipal(app, flint.Principal{Namespace: "staff", Subject: "manager"})
	deliver := func(tx context.Context) error { return panel.Notify(tx, inboxMessage("direct")) }
	if err := db.Transaction(db.From(other).Context(ctx), deliver); !errors.Is(err, flint.ErrAccessDenied) {
		t.Fatalf("delivery on unrelated pool: %v", err)
	}
	if err := db.Transaction(ctx, deliver); err != nil {
		t.Fatal(err)
	}
	assertConnectionCount(t, app, bootstrapGuardPrefix+"inbox", 1)
	assertConnectionCount(t, other, bootstrapGuardPrefix+"inbox", 0)
}
