package adminauth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	// InvitationMailEvent identifies the optional administrator invitation in the shared outbox.
	InvitationMailEvent = "admin_invite"

	pollInterval        = time.Second
	mailCleanupInterval = time.Minute
	deliveryTimeout     = 10 * time.Second
	maxDeliveries       = 6
)

type outboxRow struct {
	ID, Operation, Event, Status, Lease string
	Payload, ReceiptID                  sql.NullString
	Attempts, DueAt, ExpiresAt          int64
	Secret                              bool
}

func enqueue(ctx context.Context, s Settings, to, event, subject, body string, secret bool, expires time.Time) (string, error) {
	if s.Mail == nil {
		return "", nil
	}
	return EnqueueDelivery(ctx, Delivery{To: to, Event: event, Subject: subject, Text: body, Secret: secret, ExpiresAt: expires})
}

func EnqueueDelivery(ctx context.Context, message Delivery) (string, error) {
	id := rand.Text()
	message.ID = id
	payload, err := seal(ctx, "mail", id, message)
	if err != nil {
		return "", err
	}
	err = securityTableQuery(ctx, AdminOutbox).Insert(ctx, db.Values{
		"id": id, "operation": operationID(ctx), "event": message.Event, payloadField: payload, secretField: message.Secret,
		statusField: mailQueued, leaseField: "", mailDueField: time.Now().Unix(),
		expiryField: message.ExpiresAt.Unix(), attemptsField: 0,
	})
	return id, err
}

func CancelDelivery(ctx context.Context, id string) error {
	if id == "" {
		return nil
	}
	_, err := securityTableQuery(ctx, AdminOutbox).WhereEq("id", id).WhereNotNull(payloadField).
		Update(ctx, db.Values{statusField: "superseded", payloadField: nil, leaseField: ""})
	return err
}

// DeliveryPendingOrCooling reports whether an invitation delivery still has
// work pending or is inside the existing short cooldown from its last claim.
func DeliveryPendingOrCooling(ctx context.Context, id string) (bool, error) {
	return securityTableQuery(ctx, AdminOutbox).WhereEq("id", id).WhereEq("event", InvitationMailEvent).
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereNotNull(payloadField).OrWhere(mailDueField, ">", time.Now().Unix())
		}).Exists(ctx)
}

func cancelMail(ctx context.Context, id string) error { return CancelDelivery(ctx, id) }

func canReplaceFailedMail(ctx context.Context, id string, now int64) (bool, error) {
	if id == "" {
		return false, nil
	}
	// The last delivery claim leaves a short cooldown in due_at, even
	// for a terminal failure. This bounds repeat requests while mail is down.
	return securityTableQuery(ctx, AdminOutbox).WhereEq("id", id).WhereEq(statusField, mailFailed).
		WhereNull(payloadField).WhereLe(mailDueField, now).Exists(ctx)
}

var pendingMailStates = []string{mailQueued, retryState, mailSending, mailReconciling}

const (
	mailQueued        = "queued"
	mailSending       = "sending"
	mailReconciling   = "reconciling"
	mailUnknown       = "unknown"
	mailFailed        = "failed"
	mailExpired       = "expired"
	mailAccepted      = "accepted"
	mailHandedOff     = "handed_off"
	mailDueField      = "due_at"
	mailReceiptField  = "receipt_id"
	mailReceiptLength = 32
)

func activeOutbox(ctx context.Context) *db.Query {
	return securityTableQuery(ctx, AdminOutbox).WhereIn(statusField, pendingMailStates).WhereNotNull(payloadField)
}

func deliverNext(ctx context.Context, sender Sender, excludedEvent string) (bool, error) {
	now := time.Now().Unix()
	if err := expireMail(ctx, now); err != nil {
		return false, err
	}
	due := activeOutbox(ctx).WhereLe(mailDueField, now).WhereGt(expiryField, now)
	if excludedEvent != "" {
		due = due.WhereNe("event", excludedEvent)
	}
	row, err := due.
		OrderBy(mailDueField).OrderBy("id").First[outboxRow](ctx)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	// An expired lease fences the previous worker's settlement. Reuse its
	// request only if the transport can reconcile an unknown outcome.
	safeRetry, _ := sender.(interface{ CanRetryUnknown() bool })
	reconcilable := safeRetry != nil && safeRetry.CanRetryUnknown()
	ambiguous := row.Status == mailSending || row.Status == mailReconciling
	canSend := row.Attempts < maxDeliveries && (!ambiguous || reconcilable)
	attempts := row.Attempts
	if canSend {
		attempts++
	}
	key := rand.Text()
	claim := activeOutbox(ctx).WhereEq("id", row.ID).WhereEq(mailDueField, row.DueAt).WhereEq(leaseField, row.Lease).
		WhereGt(expiryField, now)
	n, err := claim.Update(ctx, db.Values{
		leaseField: key, mailDueField: now + 30, statusField: mailSending, attemptsField: attempts,
	})
	if err != nil || n != 1 {
		return false, err
	}

	outcome := deliveryOutcome{status: failedState(ambiguous)}
	if canSend {
		current, err := claimedMail(ctx, row.ID, key).WhereGt(expiryField, time.Now().Unix()).Exists(ctx)
		if err != nil || !current {
			return true, err
		}
		outcome = sendMail(ctx, sender, row, ambiguous, reconcilable)
	}
	return true, settleMail(ctx, row, key, attempts, outcome)
}

func expireMail(ctx context.Context, now int64) error {
	_, err := activeOutbox(ctx).WhereLe(expiryField, now).
		Update(ctx, db.Values{statusField: mailExpired, payloadField: nil, leaseField: ""})
	return err
}

func claimedMail(ctx context.Context, id, key string) *db.Query {
	return securityTableQuery(ctx, AdminOutbox).WhereEq("id", id).WhereEq(leaseField, key).WhereEq(statusField, mailSending)
}

type deliveryOutcome struct {
	status     string
	receiptID  string
	retry      bool
	retryAfter time.Duration
}

func sendMail(ctx context.Context, sender Sender, row outboxRow, ambiguous, reconcilable bool) deliveryOutcome {
	message, err := open[Delivery](ctx, "mail", row.ID, row.Payload.String)
	if err != nil {
		return deliveryOutcome{status: failedState(ambiguous)}
	}
	if !message.ExpiresAt.After(time.Now()) {
		return deliveryOutcome{status: mailExpired}
	}
	attempt, cancel := context.WithDeadline(ctx, deliveryDeadline(message.ExpiresAt))
	defer cancel()
	var receiptID string
	if withReceipt, ok := sender.(interface {
		SendWithReceipt(ctx context.Context, delivery Delivery) (string, error)
	}); ok {
		receiptID, err = withReceipt.SendWithReceipt(attempt, message)
	} else {
		err = sender.Send(attempt, message)
	}
	switch {
	case err == nil:
		handoff, _ := sender.(interface{ HandsOffDelivery() bool })
		if handoff != nil && handoff.HandsOffDelivery() {
			return deliveryOutcome{status: mailHandedOff, receiptID: sanitizedMailReceipt(receiptID)}
		}
		return deliveryOutcome{status: mailAccepted}
	case errors.Is(err, ErrRetryDelivery):
		var pacing interface{ RetryAfter() time.Duration }
		result := deliveryOutcome{status: failedState(ambiguous), retry: true}
		if errors.As(err, &pacing) {
			result.retryAfter = pacing.RetryAfter()
		}
		return result
	case errors.Is(err, ErrUnknownDelivery):
		return deliveryOutcome{status: mailUnknown, retry: reconcilable}
	default:
		return deliveryOutcome{status: failedState(ambiguous)}
	}
}

// NotifyHub uses 16 random bytes encoded as lowercase hex for notification IDs.
func sanitizedMailReceipt(id string) string {
	if len(id) != mailReceiptLength {
		return ""
	}
	for _, char := range id {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') {
			return ""
		}
	}
	return id
}

func failedState(ambiguous bool) string {
	if ambiguous {
		return mailUnknown
	}
	return mailFailed
}

func settleMail(ctx context.Context, row outboxRow, key string, attempts int64, outcome deliveryOutcome) error {
	// Complete the short writer settlement even during graceful shutdown.
	settle, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	values := db.Values{statusField: outcome.status, payloadField: nil, leaseField: ""}
	if outcome.receiptID != "" {
		values[mailReceiptField] = outcome.receiptID
	}
	delay := max(time.Duration(1<<min(row.Attempts, 5))*time.Second, outcome.retryAfter)
	// due_at has second resolution. Round up so a gateway's Retry-After
	// is never shortened by truncation.
	next := time.Now().Add(delay).Add(time.Second - time.Nanosecond).Unix()
	if outcome.retry && attempts < maxDeliveries && next < row.ExpiresAt {
		state := retryState
		if outcome.status == mailUnknown {
			state = mailReconciling
		}
		values[statusField], values[payloadField], values[mailDueField] = state, row.Payload.String, next
	}
	n, err := claimedMail(settle, row.ID, key).Update(settle, values)
	if err != nil {
		return err
	}
	if n == 1 {
		slog.InfoContext(ctx, "Flint auth mail", "operation", row.Operation, "event", row.Event,
			"delivery", row.ID, "outcome", values[statusField], "receipt_id", outcome.receiptID)
	} else {
		// Supersession/expiry can race with a request already on the wire.
		// Keep the newer row state and record the result without its payload.
		slog.InfoContext(ctx, "Flint auth mail", "operation", row.Operation, "event", row.Event,
			"delivery", row.ID, "outcome", outcome.status, "receipt_id", outcome.receiptID, "settlement", "lease_lost")
	}
	return nil
}

func addOutboxReceipt(ctx context.Context) error {
	table := outboxTable(ctx)
	present, err := schema.HasColumn(ctx, table, mailReceiptField)
	if err != nil || present {
		return err
	}
	return schema.Alter(ctx, table, func(b *schema.Blueprint) {
		b.String(mailReceiptField).Length(mailReceiptLength).Nullable()
	})
}

func indexActiveOutbox(ctx context.Context) error {
	table := outboxTable(ctx)
	indexes := []struct{ suffix, field string }{
		{"outbox_due", mailDueField},
		{"outbox_expiry", expiryField},
	}
	for _, index := range indexes {
		name := panelstore.Table(ctx, outboxIndex(ctx, index.suffix))
		present, err := schema.HasIndex(ctx, table, name)
		if err != nil {
			return err
		}
		if !present {
			if err := schema.Alter(ctx, table, func(b *schema.Blueprint) {
				b.Index(statusField, index.field).Name(name)
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func RunMail(ctx context.Context, sender Sender, ready func(bool)) error {
	return RunMailExcept(ctx, sender, "", ready)
}

// RunMailExcept leaves one event type unclaimed while still expiring all mail.
func RunMailExcept(ctx context.Context, sender Sender, excludedEvent string, ready func(bool)) error {
	defer ready(false)
	for ctx.Err() == nil {
		processed, err := deliverNext(ctx, sender, excludedEvent)
		ready(err == nil)
		if err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "Flint auth mail database operation failed")
		}
		if !processed || err != nil {
			timer := time.NewTimer(pollInterval)
			select {
			case <-ctx.Done():
				timer.Stop()
			case <-timer.C:
			}
		}
	}
	return ctx.Err()
}

// RunMailCleanup retires expired payloads without invoking a sender.
func RunMailCleanup(ctx context.Context) error {
	ticker := time.NewTicker(mailCleanupInterval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := expireMail(ctx, time.Now().Unix()); err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "Flint auth mail expiry failed")
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	return ctx.Err()
}

func deliveryDeadline(expires time.Time) time.Time {
	limit := time.Now().Add(deliveryTimeout)
	if expires.Before(limit) {
		return expires
	}
	return limit
}

const statusField = "status"
