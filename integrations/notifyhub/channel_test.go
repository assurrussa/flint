//nolint:testpackage // Worker-time expiry is checked at the otherwise private transport handoff.
package notifyhub

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/assurrussa/gonotify/transport"
	gateway "github.com/assurrussa/gonotify/transport/notifyhub"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"
	"go.laravel.com/notificationtest"
	"go.laravel.com/schema"
)

type notice struct{ msg Message }

func (n notice) Messages(context.Context, Notifiable) (notification.Messages, error) {
	return notification.Messages{Channels: []any{n.msg}}, nil
}

type recipient struct{ route Route }

func (r recipient) NotifyHubRoute() Route { return r.route }

type submitFunc func(context.Context, transport.Request) (transport.Receipt, error)

func (fn submitFunc) Submit(ctx context.Context, req transport.Request) (transport.Receipt, error) {
	return fn(ctx, req)
}

func TestNativeSendSelectsExplicitChannelAndReusesHandoff(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	type wire struct {
		Key      string                     `json:"-"`
		Event    string                     `json:"event"`
		Expires  int64                      `json:"expires_at"` //nolint:tagliatelle // NotifyHub wire contract.
		Email    *transport.EmailMessage    `json:"email"`
		Telegram *transport.TelegramMessage `json:"telegram"`
	}
	got := make(chan wire, 3)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/notifications" ||
			r.Header.Get("Authorization") != "Bearer test-only" {
			t.Error("incorrect gateway request")
		}
		var req wire
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		req.Key = r.Header.Get("Idempotency-Key")
		got <- req
		w.Header().Set("Content-Type", "application/json")
		if len(got) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = fmt.Fprint(w, `{"message":"private gateway diagnostic"}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"id":"notif-123","deliveries":[{"id":"d-1","status":"queued"}]}`)
	}))
	defer server.Close()
	client, err := gateway.New(gateway.Config{BaseURL: server.URL, ProjectKey: "test-only", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	pkg := Package{Transport: client, From: "sender@example.test"}
	app := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}})
	r := recipient{Route{Email: "reader@example.test", TelegramChatID: "tg-reader"}}
	deadline := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	msg := Message{
		Event: "report.ready", IdempotencyKey: "report-1:user-1:telegram",
		TelegramText: "Ready", ExpiresAt: &deadline,
	}
	err = notification.Send(app.Context(), notice{msg}, Notifiable(r))
	if !errors.Is(err, transport.ErrTemporarilyUnavailable) || strings.Contains(err.Error(), "private gateway") {
		t.Fatalf("expected a redacted retryable gateway error; got %v", err)
	}
	if err := notification.Send(app.Context(), notice{msg}, Notifiable(r)); err != nil {
		t.Fatal(err)
	}
	first, second := <-got, <-got
	for _, req := range []wire{first, second} {
		if req.Key != msg.IdempotencyKey || req.Event != msg.Event || req.Expires != deadline.Unix() || req.Email != nil ||
			req.Telegram == nil || req.Telegram.ChatID != r.route.TelegramChatID || req.Telegram.Text != msg.TelegramText {
			t.Fatal("unexpected handoff: wrong payload, key, deadline or destinations")
		}
	}
}

func TestNativeQueueWorker(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	for _, backend := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(backend, func(t *testing.T) {
			checkNativeQueueWorker(t, queueDSN(t, backend))
		})
	}
}

func queueDSN(t *testing.T, backend string) string {
	t.Helper()

	if backend == "sqlite" {
		return "sqlite:" + filepath.Join(t.TempDir(), "queue.sqlite")
	}
	variable := "FLINT_TEST_NOTIFYHUB_" + strings.ToUpper(backend) + "_URL"
	dsn := os.Getenv(variable)
	if dsn == "" {
		t.Skip(variable + " not set; requires a disposable database")
	}
	return dsn
}

func createQueueTable(t *testing.T, ctx context.Context, table string) {
	t.Helper()

	if err := schema.Create(ctx, table, func(b *schema.Blueprint) {
		b.ID()
		b.String("queue").Index()
		b.LongText("payload")
		b.Integer("attempts").Default(0)
		b.Timestamp("reserved_at").Nullable()
		b.Timestamp("available_at")
		b.Timestamp("created_at")
	}); err != nil {
		t.Fatal(err)
	}
}

func checkNativeQueueWorker(t *testing.T, dsn string) {
	t.Helper()

	// Unique, portable table; never truncate or replace another suite's table.
	table := "nhq_" + strings.ToLower(rand.Text()[:12])
	received := make(chan transport.Request, 1)
	pkg := Package{
		From: "sender@example.test",
		Transport: submitFunc(func(_ context.Context, req transport.Request) (transport.Receipt, error) {
			received <- req
			return transport.Receipt{ID: "queued-handoff"}, nil
		}),
	}
	options := laravel.Options{
		Packages: []laravel.Package{pkg},
		Drivers:  []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
	}
	env := map[string]string{"DATABASE_URL": dsn, "QUEUE_CONNECTION": "database", "DB_QUEUE_TABLE": table}
	app := laraveltest.New(t, options, laraveltest.Env(env))
	ctx := app.Context()
	createQueueTable(t, ctx, table)
	defer func() {
		if err := schema.DropIfExists(ctx, table); err != nil {
			t.Error(err)
		}
	}()
	email := "reader@example.test"
	m := Message{
		Event: "report.ready", IdempotencyKey: "report-5:user-7:mail",
		Email: &Email{Subject: "Report", Text: "Private content"},
	}
	r := Notifiable(recipient{Route{Email: email, TelegramChatID: "not-selected"}})
	if err := notification.OnQueue("notices").Queue(ctx, notice{m}, r); err != nil {
		t.Fatal(err)
	}
	if len(received) != 0 {
		t.Fatal("transport submitted before worker ran")
	}
	rows, err := db.Table(table).Pluck[string](ctx, "payload")
	if err != nil || len(rows) != 1 {
		t.Fatalf("queued rows: %d, error=%v", len(rows), err)
	}
	if strings.Contains(rows[0], m.Email.Text) || strings.Contains(rows[0], email) ||
		strings.Contains(rows[0], m.IdempotencyKey) {
		t.Fatal("raw queue payload exposes notification data")
	}
	app.Command("queue:work --stop-when-empty --queue notices").AssertSuccessful()
	select {
	case req := <-received:
		checkEmailHandoff(t, req, m, pkg.From, email)
	default:
		t.Fatal("worker did not submit the message")
	}
}

func checkEmailHandoff(t *testing.T, req transport.Request, msg Message, from, to string) {
	t.Helper()

	if req.Telegram != nil || req.Email == nil || len(req.Email.To) != 1 || req.Email.To[0] != to ||
		req.Email.From != from || req.Email.Subject != msg.Email.Subject || req.Email.Text != msg.Email.Text ||
		req.IdempotencyKey != msg.IdempotencyKey {
		t.Fatal("worker altered message or sent an unselected channel")
	}
}

func TestWorkerRejectsExpiredAndInvalidRouteBeforeHandoff(t *testing.T) {
	pkg := Package{Transport: submitFunc(func(context.Context, transport.Request) (transport.Receipt, error) {
		t.Fatal("unexpected handoff")
		return transport.Receipt{}, nil
	})}
	app := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}})
	msg := Message{Event: "report.ready", IdempotencyKey: "test-user-tg-2", TelegramText: "Ready"}
	r := recipient{Route{Email: "reader@example.test"}}
	if err := notification.Send(app.Context(), notice{msg}, Notifiable(r)); !errors.Is(err, transport.ErrInvalidRequest) {
		t.Fatalf("wanted invalid telegram route; got %v", err)
	}
	if err := notification.Send(app.Context(), notice{msg}, Notifiable(recipient{})); err != nil {
		t.Fatal(err)
	}
	expired := time.Now().Add(-time.Minute)
	msg.ExpiresAt = &expired
	err := pkg.submit(app.Context(), Route{TelegramChatID: "123"}, msg)
	var refused interface{ Permanent() bool }
	if !errors.Is(err, transport.ErrExpired) || !errors.As(err, &refused) || !refused.Permanent() {
		t.Fatalf("expected final expiration, got %v", err)
	}
}

func TestRejectsUnusableRegistration(t *testing.T) {
	shouldNotSend := submitFunc(func(context.Context, transport.Request) (transport.Receipt, error) {
		t.Fatal("registering the channel must not contact the transport")
		return transport.Receipt{}, nil
	})
	for _, pkg := range []Package{{}, {Transport: submitFunc(nil)}, {Transport: shouldNotSend, From: "bad\nsender"}} {
		if _, err := laravel.Migrations(laravel.Options{Packages: []laravel.Package{pkg}}); err == nil {
			t.Fatal("bad package configuration was accepted")
		}
	}
}

func TestTelegramProbeRequiresExactInstalledChannelAndActualHandoff(t *testing.T) {
	p := TelegramProbe{}
	route := Route{TelegramChatID: "verified-chat-7"}
	missing := laraveltest.New(t, laravel.Options{})
	if p.Ready(missing.Context(), Name, route) || p.Send(missing.Context(), Name, route) == nil {
		t.Fatal("unregistered provider accepted")
	}
	var calls int
	var acknowledged bool
	pkg := Package{Transport: submitFunc(func(_ context.Context, req transport.Request) (transport.Receipt, error) {
		calls++
		if req.Email != nil || req.Telegram == nil || req.Telegram.ChatID != route.TelegramChatID ||
			req.Telegram.Text != "Flint: this is a test notification." {
			t.Fatal("probe was not Telegram-only and fixed")
		}
		if acknowledged {
			return transport.Receipt{ID: "accepted-by-stub"}, nil
		}
		return transport.Receipt{}, nil
	})}
	app := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}})
	ctx := app.Context()
	for _, bad := range []struct {
		name  string
		value any
	}{
		{"wrong-driver", route}, {Name, "untyped"}, {Name, Route{}}, {Name, Route{Email: "mixed@example.test", TelegramChatID: "same"}},
	} {
		if p.Ready(ctx, bad.name, bad.value) || p.Send(ctx, bad.name, bad.value) == nil {
			t.Fatal("invalid or mixed binding accepted")
		}
	}
	if calls != 0 || !p.Ready(ctx, Name, route) {
		t.Fatal("incorrect capability or unexpected provider call")
	}
	if p.Send(ctx, Name, route) == nil || calls != 1 {
		t.Fatal("missing receipt accepted")
	}
	acknowledged = true
	if err := p.Send(ctx, Name, route); err != nil || calls != 2 {
		t.Fatalf("genuine handoff: %v calls=%d", err, calls)
	}
	notificationtest.New(app)
	if err := p.Send(ctx, Name, route); err == nil || calls != 2 {
		t.Fatalf("a fake/no-handoff was marked successful: %v calls=%d", err, calls)
	}
}
