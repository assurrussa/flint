package flint_test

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
	// Both installations have the same tables and prefix. A write to the
	// business connection would succeed and expose the message to another app.
	dir := t.TempDir()
	other := inboxApp(t, "sqlite:"+filepath.Join(dir, "business.sqlite"), flint.NotificationCenter())
	business := other.client.Context()
	execConnectionFixture(t, business, connectionRecordsDDL)

	var panel *flint.Panel
	var sent, queued error
	connected := flint.Model(connectionDefinition("connected-records"), flint.ModelOptions[connectionRecord]{
		Connection: db.From(business),
		Scope:      func(_ context.Context, q *model.Builder[connectionRecord]) *model.Builder[connectionRecord] { return q },
		Authorize:  func(context.Context, resource.Operation, *connectionRecord) error { return nil },
		AfterWrite: func(ctx context.Context, _ resource.Operation, _ connectionRecord) error {
			sent = panel.Notify(ctx, inboxMessage("1"))
			queued = panel.QueueNotification(ctx, inboxMessage("2"))
			return nil
		},
	})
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
	assertConnectionCount(t, host.actor(), "team_inbox", 0)

	// After commit the caller can publish through the original application.
	host.send(t, "1")
	assertConnectionCount(t, host.actor(), "team_inbox", 1)
	assertConnectionCount(t, business, "team_inbox", 0)
}
