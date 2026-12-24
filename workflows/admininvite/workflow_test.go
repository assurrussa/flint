package admininvite_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/schema"
	"go.laravel.com/workflow"

	"github.com/assurrussa/flint/workflows/admininvite"
)

const (
	pendingState = "pending"
	worker       = "queue:work --stop-when-empty --max-time=5"
	invites      = "invitation_test_records"
	deliveries   = "invitation_test_delivery"
	stateField   = "state"
)

type testLifecycle struct{}

func (testLifecycle) QueueDelivery(ctx context.Context, delivery admininvite.Delivery) error {
	row, err := readInvitation(ctx, delivery.ID)
	if err != nil || row.State != pendingState || !row.ExpiresAt.After(date.Now(ctx)) {
		return err
	}
	_, err = db.Table(deliveries).InsertOrIgnore(ctx, db.Values{"dedupe_key": delivery.DeduplicationKey, "invite_id": delivery.ID})
	return err
}

func (testLifecycle) Settle(ctx context.Context, invite admininvite.Invitation) (admininvite.Status, error) {
	_, err := db.Table(invites).WhereEq("id", fixtureID(invite.ID)).WhereEq(stateField, pendingState).
		WhereLe("expires_at", date.Now(ctx)).Update(ctx, db.Values{stateField: admininvite.Expired})
	if err != nil {
		return "", err
	}
	row, err := readInvitation(ctx, invite.ID)
	return admininvite.Status(row.State), err
}

func fixtureID(id string) string {
	digest := sha256.Sum256([]byte(id))
	return hex.EncodeToString(digest[:])
}

type storedInvitation struct {
	State     string
	ExpiresAt time.Time
}

func readInvitation(ctx context.Context, id string) (storedInvitation, error) {
	return db.Table(invites).WhereEq("id", fixtureID(id)).First[storedInvitation](ctx)
}

func createFixtureTables(ctx context.Context) error {
	if err := schema.Create(ctx, invites, func(table *schema.Blueprint) {
		table.String("id").Primary()
		table.String(stateField)
		table.Timestamp("expires_at")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, deliveries, func(table *schema.Blueprint) {
		table.String("dedupe_key").Primary()
		table.String("invite_id")
	})
}

func TestInvitationRunsOnLaravelWorkers(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	fixtures := []struct {
		name, env string
		driver    db.Driver
	}{
		{"sqlite", "", sqlite.Driver},
		{"postgres", "FLINT_TEST_INVITE_WORKFLOW_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_INVITE_WORKFLOW_MYSQL_URL", mysql.Driver},
	}
	for _, fixture := range fixtures {
		t.Run(fixture.name, func(t *testing.T) {
			dsn := "sqlite:" + filepath.Join(t.TempDir(), "invitations.sqlite")
			if fixture.env != "" {
				dsn = os.Getenv(fixture.env)
				if dsn == "" {
					t.Skip("set " + fixture.env + " to a disposable empty database")
				}
			}
			exerciseInvitation(t, dsn, fixture.driver)
		})
	}
}

func exerciseInvitation(t *testing.T, dsn string, driver db.Driver) {
	t.Helper()
	options := laravel.Options{
		Drivers:  []db.Driver{driver},
		Packages: []laravel.Package{admininvite.New(testLifecycle{})},
		Migrations: []db.Migration{
			{Name: "0001_01_01_000001_create_queue_tables", Run: queue.CreateTables},
			{Name: "0001_01_01_000002_create_workflow_tables", Run: workflow.CreateTables},
			{Name: "0001_01_01_000003_create_invitation_fixture_tables", Run: createFixtureTables},
		},
	}
	env := laraveltest.Env(map[string]string{
		"DATABASE_URL": dsn, "QUEUE_CONNECTION": "database", "WORKFLOW_STORE": "database",
	})
	now := time.Date(2026, time.December, 6, 10, 0, 0, 0, time.UTC)
	client := laraveltest.New(t, options, env).TravelTo(now)
	client.Command("migrate --force").AssertSuccessful()
	ctx := client.Context()
	accepted, runID := start(t, ctx, "fixture_accepts_1", now.Add(time.Hour))
	repeated, err := admininvite.Start(ctx, accepted)
	if err != nil || repeated.Outcome != workflow.StartedExisting || repeated.ID != runID {
		t.Fatalf("duplicate start changed the run: %+v, %v", repeated, err)
	}
	client.Command(worker).AssertSuccessful()
	requireRun(t, ctx, runID, workflow.Waiting, "")
	if info, _, err := workflow.Find(ctx, runID); err != nil || !info.WakeAt.Equal(accepted.ExpiresAt) {
		t.Fatalf("native wait did not journal the deadline: %+v, %v", info, err)
	}
	requireDeliveries(t, ctx, accepted.ID, 1)

	// Use a new Laravel application over the same database/queue.
	second := laraveltest.New(t, options, env).TravelTo(now.Add(20 * time.Minute))
	ctx = second.Context()
	commitDecision(t, ctx, accepted.ID, admininvite.Accepted)
	second.Command(worker).AssertSuccessful()
	requireRun(t, ctx, runID, workflow.Completed, admininvite.Accepted)
	requireDeliveries(t, ctx, accepted.ID, 1)

	revoked, revokeRun := start(t, ctx, "fixture_revoked_1", now.Add(time.Hour))
	commitDecision(t, ctx, revoked.ID, admininvite.Revoked) // Before the worker reaches its wait.
	second.Command(worker).AssertSuccessful()
	requireRun(t, ctx, revokeRun, workflow.Completed, admininvite.Revoked)
	requireDeliveries(t, ctx, revoked.ID, 0)

	_, expiredRun := start(t, ctx, "fixture_expires_1", now.Add(30*time.Minute))
	second.Command(worker).AssertSuccessful()
	requireRun(t, ctx, expiredRun, workflow.Waiting, "")
	second.TravelTo(now.Add(31 * time.Minute)).Command(worker).AssertSuccessful()
	requireRun(t, ctx, expiredRun, workflow.Completed, admininvite.Expired)

	late, lateRun := start(t, ctx, "fixture_held_back", now.Add(32*time.Minute))
	second.TravelTo(now.Add(33 * time.Minute)).Command(worker).AssertSuccessful()
	requireRun(t, ctx, lateRun, workflow.Completed, admininvite.Expired)
	requireDeliveries(t, ctx, late.ID, 0)

	waiting, signalledRun := start(t, ctx, "fixture_signal_1", now.Add(40*time.Minute))
	second.Command(worker).AssertSuccessful()
	for _, offset := range []time.Duration{34 * time.Minute, 37 * time.Minute} {
		second.TravelTo(now.Add(offset))
		wakePending(t, second, waiting, signalledRun)
	}

	second.TravelTo(now.Add(41 * time.Minute)).Command(worker).AssertSuccessful()
	requireRun(t, ctx, signalledRun, workflow.Completed, admininvite.Expired)

	checkMissingWakeRecovery(t, second, now)

	_, lowerRun := start(t, ctx, "fixture_case_a_1", now.Add(time.Hour))
	_, upperRun := start(t, ctx, "fixture_case_A_1", now.Add(time.Hour))
	if lowerRun == upperRun {
		t.Fatal("case-distinct invitation IDs shared a native workflow run")
	}
}

func checkMissingWakeRecovery(t *testing.T, client *laraveltest.Client, now time.Time) {
	t.Helper()
	ctx := client.Context()
	invite, id := start(t, ctx, "fixture_lost_wake", now.Add(50*time.Minute))
	client.Command(worker).AssertSuccessful()
	requireRun(t, ctx, id, workflow.Waiting, "")
	// The journal committed the wait, but no worker will receive the delayed wake.
	if _, err := db.Table("jobs").WhereEq("queue", "default").Delete(ctx); err != nil {
		t.Fatal(err)
	}
	client.TravelTo(now.Add(49 * time.Minute)).Command("workflow:recover").AssertSuccessful()
	client.Command(worker).AssertSuccessful()
	info, _, err := workflow.Find(ctx, id)
	if err != nil || info.Status != workflow.Waiting || !info.WakeAt.Equal(invite.ExpiresAt) {
		t.Fatalf("pre-deadline recovery changed the wait: %+v, %v", info, err)
	}
	client.TravelTo(now.Add(51 * time.Minute)).Command("workflow:recover").AssertSuccessful()
	client.Command(worker).AssertSuccessful()
	requireRun(t, ctx, id, workflow.Completed, admininvite.Expired)
	requireDeliveries(t, ctx, invite.ID, 1)
}

func wakePending(t *testing.T, client *laraveltest.Client, waiting admininvite.Invitation, runID workflow.RunID) {
	t.Helper()
	ctx := client.Context()
	if signal, err := admininvite.NotifyDecided(ctx, waiting.ID); err != nil || signal != workflow.ResumeDelivered {
		t.Fatalf("wake delivery: %v, %v", signal, err)
	}
	client.Command(worker).AssertSuccessful()
	row, err := readInvitation(ctx, waiting.ID)
	if err != nil || row.State != pendingState {
		t.Fatalf("signal alone changed the authoritative state: %s, %v", row.State, err)
	}
	requireRun(t, ctx, runID, workflow.Waiting, "")
	if info, _, err := workflow.Find(ctx, runID); err != nil || !info.WakeAt.Equal(waiting.ExpiresAt) {
		t.Fatalf("early wake extended the recorded deadline: %+v, %v", info, err)
	}
}

func start(t *testing.T, ctx context.Context, id string, expires time.Time) (admininvite.Invitation, workflow.RunID) {
	t.Helper()
	values := db.Values{"id": fixtureID(id), stateField: pendingState, "expires_at": expires}
	if err := db.Table(invites).Insert(ctx, values); err != nil {
		t.Fatal(err)
	}
	invite := admininvite.Invitation{ID: id, ExpiresAt: expires}
	started, err := admininvite.Start(ctx, invite)
	if err != nil || started.Outcome != workflow.StartedNew {
		t.Fatalf("start invitation: %+v, %v", started, err)
	}
	return invite, started.ID
}

func commitDecision(t *testing.T, ctx context.Context, id string, status admininvite.Status) {
	t.Helper()
	if _, err := db.Table(invites).WhereEq("id", fixtureID(id)).WhereEq(stateField, pendingState).Update(ctx,
		db.Values{stateField: status}); err != nil {
		t.Fatal(err)
	}
	if resumed, err := admininvite.NotifyDecided(ctx, id); err != nil || resumed != workflow.ResumeDelivered {
		t.Fatalf("notify committed invitation: %v, %v", resumed, err)
	}
}

func requireRun(t *testing.T, ctx context.Context, id workflow.RunID, status workflow.Status, result admininvite.Status) {
	t.Helper()
	got, found, err := workflow.Find(ctx, id)
	if err != nil || !found || got.Status != status {
		t.Fatalf("run = %+v, found %v, err %v; want %s", got, found, err, status)
	}
	if result != "" && string(got.Output) != `"`+string(result)+`"` {
		t.Fatalf("output = %s, want %s", got.Output, result)
	}
}

func requireDeliveries(t *testing.T, ctx context.Context, id string, expected int) {
	t.Helper()
	count, err := db.Table(deliveries).WhereEq("invite_id", id).Count(ctx)
	if err != nil || count != expected {
		t.Fatalf("deliveries for fixture %s = %d, %v; want %d", id, count, err, expected)
	}
}

func TestInvalidIDDoesNotReachWorkflowEngine(t *testing.T) {
	invite := admininvite.Invitation{ID: "too-short"}
	if _, err := admininvite.Start(t.Context(), invite); !errors.Is(err, admininvite.ErrInvalidInvitation) {
		t.Fatalf("expected invalid invitation error, got %v", err)
	}
}
