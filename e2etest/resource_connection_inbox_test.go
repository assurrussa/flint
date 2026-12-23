package e2etest_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func TestInboxRejectsResourceConnection(t *testing.T) {
	t.Parallel()
	// Both installations have the same tables and prefix. A write to the
	// business connection would succeed and expose the message to another app.
	dir := t.TempDir()
	other := inboxApp(t, "sqlite:"+filepath.Join(dir, "business.sqlite"), flint.NotificationCenter())
	business := other.client.Context()
	execConnectionFixture(t, business, connectionRecordsDDL)

	var panel *flint.Panel
	var sent, queued error
	connected := flint.Model(connectionDefinition("connected-records").WithOptions(flint.ModelOptions[connectionRecord]{
		Connection: db.From(business),
		Scope:      func(_ context.Context, q *model.Builder[connectionRecord]) *model.Builder[connectionRecord] { return q },
		Authorize:  func(context.Context, resource.Operation, *connectionRecord) error { return nil },
		AfterWrite: func(ctx context.Context, _ resource.Operation, _ connectionRecord) error {
			sent = panel.Inbox().Notify(ctx, inboxMessage("1"))
			queued = panel.Inbox().Queue(ctx, inboxMessage("2"))
			return nil
		},
	}))
	host := inboxApp(t, "sqlite:"+filepath.Join(dir, "panel.sqlite"),
		flint.NotificationCenter(), flint.CRUD(connected))
	panel = host.panel
	host.client.WithHeader("X-Test-Account", "one").PostJSON("/office/connected-records", connectionForm("created", "")).
		AssertOK().AssertJSONPath("recordId", "1")
	if !errors.Is(sent, resource.ErrForbidden) || !errors.Is(queued, resource.ErrForbidden) {
		t.Errorf("foreign connection: Notify = %v, QueueNotification = %v", sent, queued)
	}
	assertConnectionCount(t, business, "connection_records", 1)
	assertConnectionCount(t, business, "team_inbox", 0)
	assertConnectionCount(t, business, "jobs", 0)
	assertConnectionCount(t, host.actor(), "jobs", 0)
	assertConnectionCount(t, host.actor(), "team_inbox", 0)

	// After commit the caller can publish through the original application.
	host.send(t, "1")
	assertConnectionCount(t, host.actor(), "team_inbox", 1)
	assertConnectionCount(t, business, "team_inbox", 0)
}

func TestInboxRejectsUnavailableDelivery(t *testing.T) {
	t.Parallel()
	active := inboxApp(t, "sqlite::memory:", flint.NotificationCenter())
	disabled := inboxApp(t, "sqlite::memory:", flint.Dashboard())
	check := func(panel *flint.Panel, ctx context.Context, want error) {
		t.Helper()
		_, contact := panel.Inbox().Contact(ctx)
		direct := panel.Inbox().Notify(ctx, inboxMessage("direct"))
		queued := panel.Inbox().Queue(ctx, inboxMessage("queued"))
		if !errors.Is(direct, want) || !errors.Is(queued, want) || !errors.Is(contact, want) {
			t.Errorf("contact %v, direct %v, queued %v, want %v", contact, direct, queued, want)
		}
	}
	check(active.panel, disabled.actor(), flint.ErrPanelNotRegistered)
	check(disabled.panel, disabled.actor(), flint.ErrOperationUnavailable)
	denied := flint.WithPrincipal(active.actor(), flint.Principal{Namespace: "host", Subject: "disabled"})
	check(active.panel, denied, resource.ErrForbidden)
	assertConnectionCount(t, active.actor(), "team_inbox", 0)
	assertConnectionCount(t, active.actor(), "jobs", 0)
	assertConnectionCount(t, disabled.actor(), "jobs", 0)
}
