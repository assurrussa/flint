package e2etest_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/notification"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

type noticeFixture struct {
	historyFixture
	built     []flint.OperationNotice
	delivered []string
	canExport bool
	verified  bool
	fail      bool
	inbox     bool
}

func (f *noticeFixture) Send(_ context.Context, msg *mail.Email) error {
	if f.fail {
		return errors.New("synthetic mail failure")
	}
	f.delivered = append(f.delivered, msg.To[0].Email+" "+msg.Subject)
	return nil
}

func (f *noticeFixture) contacts(ctx context.Context, p flint.Principal) (map[string]flint.NotificationContact, error) {
	if p.Namespace != "staff" || p.Subject != "staff" {
		return nil, resource.ErrForbidden
	}
	out := map[string]flint.NotificationContact{
		"telegram": {Name: "fixture-tg", Value: "verified-chat"},
	}
	if f.verified {
		out["mail"] = flint.NotificationContact{Name: "mail", Value: mail.Addr("staff@example.test")}
	}
	if f.inbox {
		contact, err := f.panel.Inbox().Contact(ctx)
		if err != nil {
			return nil, err
		}
		out[flint.NotificationInbox] = contact
	}
	return out, nil
}

func (f *noticeFixture) build(ctx context.Context, notice flint.OperationNotice) (notification.Messages, error) {
	f.built = append(f.built, notice)
	if notice.Channel == flint.NotificationMail {
		return notification.Messages{Mail: mail.Message{Subject: notice.Event, Text: notice.URL}}, nil
	}
	if notice.Channel == flint.NotificationInbox {
		return flint.InboxMessage{
			IdempotencyKey: notice.IdempotencyKey, Kind: notice.Event, Title: "Export ready",
			Destination: "flint.operations", Reference: notice.Operation.ID,
		}.Messages(ctx, nil)
	}
	return notification.Messages{Channels: []any{telegramText{Text: notice.URL}}}, nil
}

func newNoticeFixture(t *testing.T) *noticeFixture {
	t.Helper()
	return newNoticeApp(t, false)
}

func newNoticeApp(t *testing.T, inbox bool) *noticeFixture {
	t.Helper()
	f := &noticeFixture{canExport: true, verified: true, inbox: inbox}
	def, opts := reportDefinition(10_000, nil, func(context.Context) error {
		if !f.canExport {
			return resource.ErrForbidden
		}
		return nil
	})
	opts.AccessScopes, opts.AccessScopeQuery = nil, nil
	opts.Export.Scope(nil).AllowQueue()
	cfg := flint.Config{
		BasePath: "/manage",
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "staff", Subject: "staff"}, true, nil
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}
	prefsCfg := flint.NotificationPreferencesConfig{
		Headless: true, VerifiedContacts: f.contacts,
		Kinds: []flint.NotificationKind{
			{ID: "export.ready", Title: "Ready", Channels: []string{"mail", "telegram"}, Default: "mail"},
			{ID: "export.failed", Title: "Failed", Channels: []string{"mail"}, Default: "mail"},
		},
	}
	modules := []flint.Module{
		flint.Dashboard(), flint.CRUD(flint.Model(def.WithOptions(opts))),
		flint.BackgroundOperations(flint.OperationsConfig{Connection: "database", Notify: f.build}),
	}
	if inbox {
		ready := &prefsCfg.Kinds[0]
		ready.Channels = append(ready.Channels, flint.NotificationInbox)
		modules = append(modules, flint.NotificationCenter(flint.NotificationCenterOptions{
			ResolveReference: func(r *web.Request, destination, id string) string {
				if destination != "flint.operations" || !f.canExport {
					return ""
				}
				op, err := f.panel.Operations().Read(r.Context(), id)
				if err != nil || op.Status != flint.OperationReady {
					return ""
				}
				return flint.PanelURL(r, "/operations") + "#" + op.ID
			},
		}))
	}
	modules = append(modules, flint.NotificationPreferences(prefsCfg))
	f.panel = flint.New(cfg, modules...)
	app := appearanceAppOptions(t, f.panel, "notice_")
	app.Env = app.Env.With(map[string]string{
		"QUEUE_CONNECTION": "database", "MAIL_MAILER": "host", "MAIL_FROM_ADDRESS": "host@example.test",
	})
	app.Configure = func(c *config.Config, _ *config.Env) {
		c.Filesystems.Disks["local"] = config.LocalDisk{Root: t.TempDir()}
	}
	app.Migrations = []db.Migration{{Name: "0001_01_01_000002_create_jobs_table", Run: queue.CreateTables}}
	app.Mailers = map[string]mail.Transport{"host": f}
	app.NotificationChannels = []notification.Channel{notification.NewChannel("fixture-tg", func(v string) string { return v },
		func(_ context.Context, chat string, msg telegramText) error {
			f.delivered = append(f.delivered, chat+" "+msg.Text)
			return nil
		})}
	f.client = laraveltest.New(t, app)
	f.client.Command("migrate --force").AssertSuccessful()
	seedReports(t, f.client.Context())
	return f
}

func (f *noticeFixture) submit(t *testing.T, key, id string) string {
	t.Helper()
	op, err := f.panel.Operations().QueueExport(f.actor(), exportKey, flint.QueueExportRequest{
		IdempotencyKey: key, Request: flint.ExportRequest{Format: excel.CSV, RecordIDs: []string{id}},
	})
	if err != nil {
		t.Fatal(err)
	}
	f.client.Command("queue:work --stop-when-empty").AssertSuccessful()
	return op.ID
}

func (f *noticeFixture) retry(t *testing.T) {
	t.Helper()
	f.client.Travel(3 * time.Minute)
	if err := f.client.Tick("flint.operations"); err != nil {
		t.Fatal(err)
	}
	f.client.Command("queue:work --stop-when-empty").AssertSuccessful()
}

func TestOperationNoticeInbox(t *testing.T) {
	t.Parallel()
	f := newNoticeApp(t, true)
	if err := f.panel.Inbox().SetPreference(f.actor(), "export.ready", flint.NotificationInbox); err != nil {
		t.Fatal(err)
	}
	const feed = "/manage/notifications/items"
	id := f.submit(t, "inbox-first", "1")
	page := f.client.GetJSON(feed).AssertOK().JSON[inboxPageResult]()
	if len(f.built) != 1 || f.built[0].Channel != flint.NotificationInbox || len(f.delivered) != 0 ||
		len(page.Items) != 1 || page.Unread != 1 || page.Items[0].URL != "/manage/operations#"+id ||
		page.Items[0].Title != "Export ready" || page.Items[0].ReadAt != "" {
		t.Fatalf("built %+v, external deliveries %v, inbox %+v", f.built, f.delivered, page)
	}

	// Acknowledging a notification leaves the operation itself unread.
	f.client.PostJSON(page.Items[0].ReadURL, nil).AssertOK().AssertJSONPath("unread", 0)
	if op, err := f.panel.Operations().Read(f.actor(), id); err != nil || !op.Unread {
		t.Fatalf("notification changed operation: %+v, %v", op, err)
	}

	// Acknowledging a second operation leaves its notification unread.
	second := f.submit(t, "inbox-second", "3")
	if err := f.panel.Operations().MarkRead(f.actor(), second); err != nil {
		t.Fatal(err)
	}
	f.client.GetJSON(feed+"?unread=1").AssertOK().AssertJSONPath("unread", 1).
		AssertJSONPath("items.0.url", "/manage/operations#"+second)
	f.canExport = false
	revoked := f.client.GetJSON(feed).AssertOK().JSON[inboxPageResult]()
	if len(revoked.Items) != 2 || revoked.Unread != 1 || revoked.Items[0].URL != "" || revoked.Items[1].URL != "" {
		t.Fatalf("revocation should remove both links and keep the history: %+v", revoked)
	}
}

func TestOperationNoticeUsesLatestChannelOnRetry(t *testing.T) {
	t.Parallel()
	f := newNoticeFixture(t)
	f.fail = true
	id := f.submit(t, "queue", "1")
	if len(f.built) != 1 || f.built[0].Channel != "mail" || len(f.delivered) != 0 {
		t.Fatalf("unexpected first attempt %+v, delivered %v", f.built, f.delivered)
	}
	job := flint.OperationNoticeJob{ID: id}
	if err := job.Handle(f.client.Context()); err != nil || len(f.built) != 1 {
		t.Fatalf("duplicate job bypassed backoff: %v, %+v", err, f.built)
	}
	if err := f.panel.Inbox().SetPreference(f.actor(), "export.ready", flint.NotificationTelegram); err != nil {
		t.Fatal(err)
	}
	f.retry(t)
	if err := job.Handle(f.client.Context()); err != nil {
		t.Fatal(err)
	}
	wantURL := "/manage/operations#" + id
	if len(f.built) != 2 || !slices.Equal(f.delivered, []string{"verified-chat " + wantURL}) {
		t.Fatalf("retry attempts %+v, delivered %v", f.built, f.delivered)
	}
	for _, n := range f.built {
		if n.IdempotencyKey != id || n.Event != "export.ready" || n.URL != wantURL ||
			n.Operation.ID != id || n.Operation.Attempt != 1 || n.Operation.Rows != 1 {
			t.Fatalf("bad notice %+v", n)
		}
	}
}

func TestOperationNoticeRevokedBeforeRetry(t *testing.T) {
	for _, change := range []string{"address", "access", "off"} {
		t.Run(change, func(t *testing.T) {
			f := newNoticeFixture(t)
			f.fail = true
			f.submit(t, "revoked", "1")
			f.fail = false
			switch change {
			case "address":
				f.verified = false
			case "access":
				f.canExport = false
			case "off":
				if err := f.panel.Inbox().SetPreference(f.actor(), "export.ready", flint.NotificationOff); err != nil {
					t.Fatal(err)
				}
			}
			f.retry(t)
			n, err := db.Table("notice_op_deliveries").Count(f.client.Context())
			if err != nil || n != 0 || len(f.built) != 1 || len(f.delivered) != 0 {
				t.Fatalf("after revocation: queued %d, built %+v, delivered %v, %v", n, f.built, f.delivered, err)
			}
		})
	}
}

func TestOperationNoticeFailureMail(t *testing.T) {
	t.Parallel()
	f := newNoticeFixture(t)
	id := f.submit(t, "empty", "99")
	if !slices.Equal(f.delivered, []string{"staff@example.test export.failed"}) || len(f.built) != 1 ||
		f.built[0].Operation.ID != id || f.built[0].Operation.Code != "selection_empty" {
		t.Fatalf("failure mail %+v, delivered %v", f.built, f.delivered)
	}
}

func TestOperationNoticeRecoversAbandonedDelivery(t *testing.T) {
	t.Parallel()
	f := newNoticeFixture(t)
	f.fail = true
	id := f.submit(t, "recovery", "3")
	// The next worker claims the pending row and exits before sending.
	until := f.client.Now().Add(2 * time.Minute).UnixMilli()
	n, err := db.Table("notice_op_deliveries").WhereEq("id", id).Update(f.client.Context(), db.Values{
		"lease": "abandoned", "attempt": 2, "next_at": until, "dispatch_at": until,
	})
	if err != nil || n != 1 {
		t.Fatalf("abandoned claim: %d, %v", n, err)
	}
	f.fail = false
	job := flint.OperationNoticeJob{ID: id}
	if err := job.Handle(f.client.Context()); err != nil || len(f.delivered) != 0 {
		t.Fatalf("live lease bypassed: %v, %v", f.delivered, err)
	}
	f.retry(t)
	if !slices.Equal(f.delivered, []string{"staff@example.test export.ready"}) || len(f.built) != 2 ||
		f.built[1].IdempotencyKey != id || f.built[1].Operation.Attempt != 1 {
		t.Fatalf("recovered notices %+v, delivered %v", f.built, f.delivered)
	}
}

// An old Laravel application may still hold the service after a panel is
// registered again. It must leave durable work for an active registration.
func TestOperationWorkersRejectStaleRegistration(t *testing.T) {
	t.Parallel()
	f := newNoticeFixture(t)
	f.fail = true
	noticeID := f.submit(t, "pending-notice", "1")
	f.client.Travel(3 * time.Minute)
	op, err := f.panel.Operations().QueueExport(f.actor(), exportKey, flint.QueueExportRequest{
		IdempotencyKey: "pending-export", Request: flint.ExportRequest{Format: excel.CSV},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := f.client.Context()
	other := appearanceAppOptions(t, f.panel, "another_")
	other.Env = other.Env.With(map[string]string{"QUEUE_CONNECTION": "database"})
	other.Configure = func(c *config.Config, _ *config.Env) {
		c.Filesystems.Disks["local"] = config.LocalDisk{Root: t.TempDir()}
	}
	laraveltest.New(t, other).Context()

	for _, tc := range []struct {
		name string
		run  func(context.Context) error
	}{
		{"export", flint.BackgroundJob{ID: op.ID}.Handle},
		{"notice", flint.OperationNoticeJob{ID: noticeID}.Handle},
		{"maintenance", func(context.Context) error { return f.client.Tick("flint.operations") }},
	} {
		if err := tc.run(ctx); !errors.Is(err, flint.ErrPanelNotRegistered) {
			t.Errorf("%s: expected stale registration error, got %v", tc.name, err)
		}
	}
	for _, row := range []struct {
		table, id string
		attempts  int
	}{
		{"notice_operations", op.ID, 0},
		{"notice_op_deliveries", noticeID, 1},
	} {
		got, err := db.Table(row.table).WhereEq("id", row.id).First[struct{ Attempt int }](ctx)
		if err != nil || got.Attempt != row.attempts {
			t.Errorf("%s: attempts = %d, want %d, err = %v", row.table, got.Attempt, row.attempts, err)
		}
	}
}

func TestOperationWorkersRejectDisabledModule(t *testing.T) {
	panel := flint.New(panelConfig())
	ctx := laraveltest.New(t, appearanceAppOptions(t, panel, "disabled_")).Context()
	for _, tc := range []struct {
		name string
		run  func(context.Context) error
	}{
		{"export", flint.BackgroundJob{ID: "old"}.Handle},
		{"notice", flint.OperationNoticeJob{ID: "old"}.Handle},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.run(ctx); !errors.Is(err, flint.ErrOperationUnavailable) {
				t.Fatalf("disabled module returned %v", err)
			}
		})
	}
}
