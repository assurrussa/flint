//go:build !flintfast

//nolint:testpackage // The deterministic clock is internal; public operations go through Laravel registration.
package otp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"
)

type testQueue struct {
	table   string
	failure error
}

func (q *testQueue) Enqueue(ctx context.Context, m Message) (string, error) {
	if q.failure != nil {
		return "", q.failure
	}
	id := rand.Text()
	return id, db.Table(q.table).Insert(ctx, db.Values{"id": id, "code": m.Code, "cancelled": false})
}

func (q *testQueue) Cancel(ctx context.Context, id string) error {
	if q.failure != nil {
		return q.failure
	}
	_, err := db.Table(q.table).WhereEq("id", id).Update(ctx, db.Values{"cancelled": true})
	return err
}

type fixture struct {
	*Service
	client  *laraveltest.Client
	binding Binding
	queue   *testQueue
	at      time.Time
}

func newFixture(t *testing.T, digits int) *fixture {
	t.Helper()
	return databaseFixture(t, digits, "sqlite:"+filepath.Join(t.TempDir(), "service.sqlite"), "flint_")
}

func databaseFixture(t *testing.T, digits int, dsn, prefix string) *fixture {
	t.Helper()
	f := &fixture{queue: &testQueue{table: prefix + "test_deliveries"}, at: time.Now().UTC()}
	service, err := New(Config{Namespace: "test", Digits: digits, Outbox: f.queue, TablePrefix: prefix})
	if err != nil {
		t.Fatal(err)
	}
	f.Service = service
	service.now = func() time.Time { return f.at }
	f.binding = Binding{
		Subject: "user:7", Purpose: "confirm_export", Recipient: "Owner@Example.test",
		ActionDigest: sha256.Sum256([]byte("project-12;revision-1")),
	}
	f.client = testApp(t, service, dsn, nil)
	return f
}

func testApp(t *testing.T, service *Service, dsn string, extra map[string]string) *laraveltest.Client {
	t.Helper()
	env := map[string]string{"DATABASE_URL": dsn, "APP_URL": "https://otp.test"}
	for k, v := range extra {
		env[k] = v
	}
	client := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver}, Packages: []laravel.Package{service},
		Migrations: []db.Migration{{
			Name: "2026_12_05_010300_" + service.prefix + "example_deliveries",
			Run: func(ctx context.Context) error {
				return schema.Create(ctx, service.prefix+"test_deliveries", func(t *schema.Blueprint) {
					t.String("id").Primary()
					t.String("code")
					t.Boolean("cancelled")
				})
			},
		}},
	}, laraveltest.Env(env))
	client.Command("migrate --force").AssertSuccessful()
	return client
}

func (f *fixture) start(t *testing.T) (Challenge, string) {
	t.Helper()
	ch, err := f.Issue(f.client.Context(), f.binding)
	if err != nil {
		t.Fatal(err)
	}
	return ch, f.currentCode(t)
}

func (f *fixture) currentCode(t *testing.T) string {
	t.Helper()
	item, err := db.Table(f.queue.table).WhereEq("cancelled", false).First[struct{ Code string }](f.client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return item.Code
}

func (f *fixture) check(t *testing.T, ch Challenge, code string) Checked {
	t.Helper()
	checked, err := f.Verify(f.client.Context(), ch.ID, f.binding, code)
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func (f *fixture) consume(checked Checked, b Binding) error {
	return db.Transaction(f.client.Context(), func(tx context.Context) error { return f.Consume(tx, checked, b) })
}

func TestVerifyAndConsumeTransactionBoundary(t *testing.T) {
	f := newFixture(t, 0)
	db.From(f.client.Context()).Pool().SetMaxOpenConns(1)
	ch, code := f.start(t)
	if ch.Digits != 6 || len(code) != 6 {
		t.Fatal("default issuance did not produce six digits")
	}
	checked := f.check(t, ch, code)
	if err := f.Consume(f.client.Context(), checked, f.binding); !errors.Is(err, ErrTransaction) {
		t.Fatalf("consume outside transaction: %v", err)
	}
	if err := db.Transaction(f.client.Context(), func(tx context.Context) error {
		_, err := f.Verify(tx, ch.ID, f.binding, code)
		return err
	}); !errors.Is(err, ErrTransaction) {
		t.Fatalf("verify inside host transaction: %v", err)
	}
	if err := f.consume(Checked{}, f.binding); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty checked value: %v", err)
	}
	rollback := errors.New("business operation rolled back")
	err := db.Transaction(f.client.Context(), func(tx context.Context) error {
		if err := f.Consume(tx, checked, f.binding); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	if err := f.consume(checked, f.binding); err != nil {
		t.Fatalf("consume after rollback: %v", err)
	}
	if err := f.consume(checked, f.binding); !errors.Is(err, ErrInvalid) {
		t.Fatalf("consume after commit: %v", err)
	}
	if _, err := f.Issue(f.client.Context(), f.binding); !errors.Is(err, ErrInvalid) {
		t.Fatalf("fresh issue after consume within original window: %v", err)
	}
}

func TestResendKeepsAttemptsDeadlineAndGeneration(t *testing.T) {
	f := newFixture(t, 8)
	ch, code := f.start(t)
	if ch.Digits != 8 || len(code) != 8 {
		t.Fatal("configured length ignored")
	}
	checked := f.check(t, ch, code)
	for range 3 {
		if _, err := f.Verify(f.client.Context(), ch.ID, f.binding, "bad"); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}
	repeated, err := f.Issue(f.client.Context(), f.binding)
	if err != nil || repeated != ch {
		t.Fatalf("duplicate Issue changed the active challenge: %v", err)
	}
	if _, err := f.Resend(f.client.Context(), ch.ID, f.binding); !errors.Is(err, ErrLimited) {
		t.Fatalf("cooldown: %v", err)
	}
	f.at = f.at.Add(time.Minute)
	replacement, err := f.Resend(f.client.Context(), ch.ID, f.binding)
	if err != nil || replacement != ch {
		t.Fatalf("resend changed the absolute deadline or identity: %v", err)
	}
	if err := f.consume(checked, f.binding); !errors.Is(err, ErrInvalid) {
		t.Fatalf("stale generation after resend: %v", err)
	}
	if _, err := f.Verify(f.client.Context(), ch.ID, f.binding, code); !errors.Is(err, ErrInvalid) {
		t.Fatalf("old code: %v", err)
	}
	fresh := f.check(t, replacement, f.currentCode(t))
	if _, err := f.Verify(f.client.Context(), ch.ID, f.binding, "bad"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if err := f.consume(fresh, f.binding); !errors.Is(err, ErrInvalid) {
		t.Fatalf("attempt exhaustion between verify and consume: %v", err)
	}
	if _, err := f.Issue(f.client.Context(), f.binding); !errors.Is(err, ErrInvalid) {
		t.Fatalf("issue reset spent attempts: %v", err)
	}
	f.at = ch.ExpiresAt
	after, _ := f.start(t)
	if after.ID == ch.ID {
		t.Fatal("expired generation reused")
	}
}

func TestActionBindingAndExpiration(t *testing.T) {
	f := newFixture(t, 6)
	ch, code := f.start(t)
	checked := f.check(t, ch, code)
	for _, change := range []func(*Binding){
		func(b *Binding) { b.Recipient = "elsewhere@example.test" },
		func(b *Binding) { b.Subject = "user:9" },
		func(b *Binding) { b.Purpose = "different_action" },
		func(b *Binding) { b.ActionDigest = sha256.Sum256([]byte("revision-2")) },
	} {
		b := f.binding
		change(&b)
		if err := f.consume(checked, b); !errors.Is(err, ErrInvalid) {
			t.Fatalf("accepted changed binding: %v", err)
		}
	}
	f.at = ch.ExpiresAt
	if err := f.consume(checked, f.binding); !errors.Is(err, ErrInvalid) {
		t.Fatalf("accepted expired checked value: %v", err)
	}
}

func TestConcurrentConsumeAppliesOneHostOperation(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) { concurrentHostAction(t, newFixture(t, 6)) })
	for name, variable := range map[string]string{"postgres": "FLINT_TEST_OTP_POSTGRES_URL", "mysql": "FLINT_TEST_OTP_MYSQL_URL"} {
		t.Run(name, func(t *testing.T) {
			dsn := os.Getenv(variable)
			if dsn == "" {
				t.Skip("set " + variable + " to an isolated test database")
			}
			// The fixture uses fresh tables on every run, even on a reused disposable database.
			prefix := "otp_" + strings.ToLower(rand.Text()[:12]) + "_"
			concurrentHostAction(t, databaseFixture(t, 6, dsn, prefix))
		})
	}
}

func concurrentHostAction(t *testing.T, f *fixture) {
	t.Helper()
	ch, code := f.start(t)
	if _, err := f.Verify(f.client.Context(), ch.ID, f.binding, "bad"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	checked := []Checked{f.check(t, ch, code), f.check(t, ch, code)}
	rollback := errors.New("abort host action")
	err := db.Transaction(f.client.Context(), func(tx context.Context) error {
		if err := f.Consume(tx, checked[0], f.binding); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	results := make(chan error, len(checked))
	start := make(chan struct{})
	var wait sync.WaitGroup
	for _, proof := range checked {
		wait.Go(func() {
			<-start
			results <- db.Transaction(f.client.Context(), func(tx context.Context) error {
				if err := f.Consume(tx, proof, f.binding); err != nil {
					return err
				}
				return db.Table(f.queue.table).Insert(tx, db.Values{"id": rand.Text(), "code": "effect", "cancelled": false})
			})
		})
	}
	close(start)
	wait.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}
	count, err := db.Table(f.queue.table).WhereEq("code", "effect").Count(f.client.Context())
	if err != nil || count != 1 || success != 1 {
		t.Fatalf("committed host effects=%d successes=%d err=%v", count, success, err)
	}
}

func TestConcurrentRecipientBudgetAndOutboxRollback(t *testing.T) {
	f := newFixture(t, 6)
	rejected := errors.New("queue storage unavailable")
	f.queue.failure = rejected
	if _, err := f.Issue(f.client.Context(), f.binding); !errors.Is(err, rejected) {
		t.Fatalf("outbox error misclassified: %v", err)
	}
	f.queue.failure = nil
	const actions = 7
	var wait sync.WaitGroup
	start, results := make(chan struct{}), make(chan error, actions)
	for i := range actions {
		wait.Go(func() {
			<-start
			b := f.binding
			b.ActionDigest = sha256.Sum256(fmt.Appendf(nil, "action-%d", i))
			_, err := f.Issue(f.client.Context(), b)
			results <- err
		})
	}
	close(start)
	wait.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !errors.Is(err, ErrLimited) {
			t.Fatal(err)
		}
	}
	count, err := db.Table(f.queue.table).Count(f.client.Context())
	if err != nil || count != deliveryLimit || success != deliveryLimit {
		t.Fatalf("queued=%d accepted=%d err=%v", count, success, err)
	}
}

func TestRotationAndIndependentWriters(t *testing.T) {
	f := newFixture(t, 8)
	dsn := "sqlite:" + filepath.Join(t.TempDir(), "rotate.sqlite")
	old, next := crypt.GenerateKey(crypt.AES256CBC), crypt.GenerateKey(crypt.AES256CBC)
	f.client = testApp(t, f.Service, dsn, map[string]string{"APP_KEY": old})
	ch, code := f.start(t)
	before := f.check(t, ch, code)
	f.client = testApp(t, f.Service, dsn, map[string]string{"APP_KEY": next, "APP_PREVIOUS_KEYS": old})
	fresh := f.check(t, ch, code)
	if err := f.consume(before, f.binding); !errors.Is(err, ErrTransaction) {
		t.Fatalf("different SQL writer accepted: %v", err)
	}
	if err := f.consume(fresh, f.binding); err != nil {
		t.Fatalf("previous key was unavailable: %v", err)
	}
}

func TestThreeDeliveriesAndBoundedExpiry(t *testing.T) {
	f := newFixture(t, 0)
	ctx := f.client.Context()
	ch, _ := f.start(t)
	if !ch.ExpiresAt.Equal(f.at.Add(lifetime).Truncate(time.Millisecond)) {
		t.Fatal("incorrect absolute expiry")
	}
	for range 2 {
		f.at = f.at.Add(resendDelay)
		if _, err := f.Resend(ctx, ch.ID, f.binding); err != nil {
			t.Fatal(err)
		}
	}
	f.at = f.at.Add(resendDelay)
	if _, err := f.Resend(ctx, ch.ID, f.binding); !errors.Is(err, ErrLimited) {
		t.Fatalf("fourth send: %v", err)
	}
	b := f.binding
	b.Subject, b.Purpose = "different-subject", "different-purpose"
	if _, err := f.Issue(ctx, b); !errors.Is(err, ErrLimited) {
		t.Fatalf("recipient cap across subjects and purposes: %v", err)
	}
	f.at = ch.ExpiresAt
	if err := f.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{challengeTable, budgetTable} {
		count, err := f.table(ctx, table).Count(ctx)
		if err != nil || count != 0 {
			t.Fatalf("expired %s rows=%d err=%v", table, count, err)
		}
	}
	if _, err := f.Issue(ctx, b); err != nil {
		t.Fatalf("expired recipient cap: %v", err)
	}
}

func TestOutboxCancellationFailureRollsBackConsume(t *testing.T) {
	f := newFixture(t, 6)
	ch, code := f.start(t)
	checked := f.check(t, ch, code)
	f.queue.failure = errors.New("supersession unavailable")
	err := db.Transaction(f.client.Context(), func(tx context.Context) error {
		if err := f.Consume(tx, checked, f.binding); !errors.Is(err, f.queue.failure) {
			return fmt.Errorf("outbox error was lost: %w", err)
		}
		// A host that handles a failure can still commit unrelated work.
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f.queue.failure = nil
	if err := f.consume(checked, f.binding); err != nil {
		t.Fatal("failed outbox operation partially consumed the challenge", err)
	}
}

func TestConfigAndWrongDatabaseError(t *testing.T) {
	if _, err := New(Config{Namespace: "app", Digits: 7, Outbox: &testQueue{}}); err == nil {
		t.Fatal("accepted unsupported code length")
	}
	f := newFixture(t, 6)
	ctx := f.client.Context()
	ch, code := f.start(t)
	if err := schema.Drop(ctx, f.prefix+challengeTable); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Verify(ctx, ch.ID, f.binding, code); err == nil || errors.Is(err, ErrInvalid) {
		t.Fatalf("storage error classified as a rejected proof: %v", err)
	}
}

func TestOTPMigrationsResumeAfterTableCreation(t *testing.T) {
	f := newFixture(t, 6)
	ctx := f.client.Context()
	challenge, code := f.start(t)
	migrations := f.migrations()
	for i, test := range []struct {
		table, index string
	}{
		{challengeTable, "otp_chal_exp"},
		{budgetTable, "otp_budget_exp"},
	} {
		table, index := f.prefix+test.table, f.prefix+test.index
		if err := schema.Alter(ctx, table, func(b *schema.Blueprint) {
			b.DropIndex(index)
		}); err != nil {
			t.Fatal(err)
		}
		migration := migrations[i]
		for range 2 {
			if err := migration.Run(ctx); err != nil {
				t.Fatalf("resume %s: %v", migration.Name, err)
			}
		}
		if exists, err := schema.HasIndex(ctx, table, index); err != nil || !exists {
			t.Fatalf("missing %s after resuming migration: %v", index, err)
		}
	}
	if _, err := f.Verify(ctx, challenge.ID, f.binding, code); err != nil {
		t.Fatalf("migration changed an existing challenge: %v", err)
	}
}

func TestNamespacesShareRegisteredSchemaAndRecipientBudget(t *testing.T) {
	fixture := newFixture(t, 6)
	ctx := fixture.client.Context()
	second, err := New(Config{Namespace: "other", Digits: 8, Outbox: fixture.queue, TablePrefix: fixture.prefix})
	if err != nil {
		t.Fatal(err)
	}
	second.now = fixture.now
	firstChallenge, err := fixture.Issue(ctx, fixture.binding)
	if err != nil {
		t.Fatal(err)
	}
	secondChallenge, err := second.Issue(ctx, fixture.binding)
	if err != nil {
		t.Fatal(err)
	}
	if firstChallenge.ID == secondChallenge.ID || firstChallenge.Digits != 6 || secondChallenge.Digits != 8 {
		t.Fatal("namespaces must issue distinct challenges through the same schema")
	}
	for i := 2; i < deliveryLimit; i++ {
		binding := fixture.binding
		binding.Subject = fmt.Sprintf("other-subject:%d", i)
		if _, err := second.Issue(ctx, binding); err != nil {
			t.Fatal(err)
		}
	}
	binding := fixture.binding
	binding.Subject = "new-subject"
	if _, err := fixture.Issue(ctx, binding); !errors.Is(err, ErrLimited) {
		t.Fatalf("shared recipient budget did not block the next send: %v", err)
	}
}
