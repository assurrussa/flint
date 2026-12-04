//nolint:testpackage // Tests transactional delivery states and secret cleanup.
package adminauth

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

type queueTestSender struct {
	send func(ctx context.Context, delivery Delivery) error
}

func (s queueTestSender) Validate() error { return nil }
func (s queueTestSender) Send(ctx context.Context, delivery Delivery) error {
	return s.send(ctx, delivery)
}
func (s queueTestSender) CanRetryUnknown() bool  { return true }
func (s queueTestSender) HandsOffDelivery() bool { return true }

type testRetryAfterError time.Duration

func (e testRetryAfterError) Error() string             { return ErrRetryDelivery.Error() }
func (e testRetryAfterError) Unwrap() error             { return ErrRetryDelivery }
func (e testRetryAfterError) RetryAfter() time.Duration { return time.Duration(e) }

func TestOutboxWaitsForQuotaAndScrubsAfterGatewayHandoff(t *testing.T) {
	var received []Delivery
	sender := queueTestSender{send: func(_ context.Context, delivery Delivery) error {
		received = append(received, delivery)
		if len(received) == 1 {
			return testRetryAfterError(time.Minute)
		}
		return nil
	}}
	ctx, id := queueTestDelivery(t, sender)
	started := time.Now()
	processSecurityDelivery(t, ctx, sender)
	waiting := assertOutboxState(t, ctx, id, retryState, true)
	if waiting.DueAt < started.Add(time.Minute).Unix() {
		t.Fatal("outbox scheduled a retry before the gateway quota ended")
	}
	readyOutbox(t, ctx, id)
	processSecurityDelivery(t, ctx, sender)
	assertOutboxState(t, ctx, id, mailHandedOff, false)
	if len(received) != 2 || received[0] != received[1] {
		t.Fatal("scheduled retry changed the encrypted delivery")
	}
}

func TestOutboxDoesNotConvertAnUnknownHandoffIntoDefiniteFailure(t *testing.T) {
	var calls int
	sender := queueTestSender{send: func(_ context.Context, _ Delivery) error {
		calls++
		if calls == 1 {
			return ErrUnknownDelivery
		}
		return errors.New("permanent rejection after a previous unconfirmed retry")
	}}
	ctx, id := queueTestDelivery(t, sender)
	processSecurityDelivery(t, ctx, sender)
	assertOutboxState(t, ctx, id, mailReconciling, true)
	readyOutbox(t, ctx, id)
	processSecurityDelivery(t, ctx, sender)
	assertOutboxState(t, ctx, id, mailUnknown, false)
	if calls != 2 {
		t.Fatalf("handoff calls = %d, want 2", calls)
	}
}

func TestOutboxPreservesSupersessionDuringGatewayHandoff(t *testing.T) {
	var calls int
	sender := queueTestSender{send: func(ctx context.Context, delivery Delivery) error {
		calls++
		// The current account operation supersedes the proof while the
		// submitted message is still awaiting the gateway response.
		return cancelMail(ctx, delivery.ID)
	}}
	ctx, id := queueTestDelivery(t, sender)
	processSecurityDelivery(t, ctx, sender)
	assertOutboxState(t, ctx, id, "superseded", false)
	processed, err := deliverNext(ctx, sender)
	if err != nil || processed || calls != 1 {
		t.Fatalf("superseded delivery was scheduled again: processed=%v calls=%d err=%v", processed, calls, err)
	}
}

func TestOutboxBridgesExpiredWorkerLeaseUsingSameDeliveryID(t *testing.T) {
	tests := []struct {
		name   string
		sender Sender
		want   string
	}{
		{"queue", queueTestSender{send: func(_ context.Context, d Delivery) error {
			if d.ID == "" {
				return errors.New("missing stable delivery ID")
			}
			return nil
		}}, mailHandedOff},
		{"non_idempotent", &securityTestMailer{}, mailUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, id := queueTestDelivery(t, tt.sender)
			query := securityTableQuery(ctx, AdminOutbox).WhereEq("id", id)
			_, err := query.Update(ctx, db.Values{
				statusField: mailSending, leaseField: "old-worker", attemptsField: 1, mailDueField: time.Now().Unix() - 1,
			})
			if err != nil {
				t.Fatal(err)
			}
			processSecurityDelivery(t, ctx, tt.sender)
			assertOutboxState(t, ctx, id, tt.want, false)
			if mailer, ok := tt.sender.(*securityTestMailer); ok && len(mailer.delivered) != 0 {
				t.Fatal("unknown result was blindly sent with a non-idempotent transport")
			}
		})
	}
}

func TestOutboxActiveIndexesUseInstallationPrefix(t *testing.T) {
	forEachSecurityDB(t, func(t *testing.T, dsn string, driver db.Driver) {
		t.Helper()
		_, ctx, _ := setupSecurityDB(t, Settings{}, dsn, driver)
		for _, suffix := range []string{"outbox_due", "outbox_expiry"} {
			ok, err := schema.HasIndex(ctx, panelstore.Table(ctx, AdminOutbox), panelstore.Table(ctx, suffix))
			if err != nil || !ok {
				t.Fatalf("Flint outbox index %s was not applied: %v", suffix, err)
			}
		}
	})
}

func queueTestDelivery(t *testing.T, sender Sender) (context.Context, string) {
	t.Helper()
	settings := Settings{Mail: sender}
	_, ctx, account := setupSecurityTest(t, settings)
	expiry := time.Now().Add(4 * time.Minute)
	id, err := enqueue(ctx, settings, account.Email, "test", "Synthetic message", "Synthetic body", true, expiry)
	if err != nil {
		t.Fatal(err)
	}
	return ctx, id
}

func assertOutboxState(t *testing.T, ctx context.Context, id, status string, hasPayload bool) outboxRow {
	t.Helper()
	row, err := securityTableQuery(ctx, AdminOutbox).WhereEq("id", id).First[outboxRow](ctx)
	if err != nil || row.Status != status || row.Payload.Valid != hasPayload {
		t.Fatalf("delivery state mismatch: status=%s payload=%v err=%v", row.Status, row.Payload.Valid, err)
	}
	return row
}

func readyOutbox(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	query := securityTableQuery(ctx, AdminOutbox).WhereEq("id", id)
	if _, err := query.Update(ctx, db.Values{mailDueField: time.Now().Unix() - 1}); err != nil {
		t.Fatal(err)
	}
}
