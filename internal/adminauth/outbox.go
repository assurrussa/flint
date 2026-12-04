package adminauth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"go.laravel.com/db"
)

const (
	pollInterval    = time.Second
	deliveryTimeout = 10 * time.Second
	maxDeliveries   = 6
)

type outboxRow struct {
	ID, Operation, Event, Status, Lease string
	Payload                             sql.NullString
	Attempts, DueAt, ExpiresAt          int64
	Secret                              bool
}

func enqueue(ctx context.Context, s Settings, to, event, subject, body string, secret bool, expires time.Time) (string, error) {
	if s.Mail == nil {
		return "", nil
	}
	id := rand.Text()
	message := Delivery{ID: id, To: to, Event: event, Subject: subject, Text: body, Secret: secret, ExpiresAt: expires}
	payload, err := seal(ctx, "mail", id, message)
	if err != nil {
		return "", err
	}
	err = securityTableQuery(ctx, AdminOutbox).Insert(ctx, db.Values{
		"id": id, "operation": operationID(ctx), "event": event, payloadField: payload, secretField: secret,
		statusField: "queued", leaseField: "", "due_at": time.Now().Unix(), expiryField: expires.Unix(), attemptsField: 0,
	})
	return id, err
}

func cancelMail(ctx context.Context, id string) error {
	if id == "" {
		return nil
	}
	_, err := securityTableQuery(ctx, AdminOutbox).WhereEq("id", id).WhereNotNull(payloadField).
		Update(ctx, db.Values{statusField: "superseded", payloadField: nil, leaseField: ""})
	return err
}

func deliverNext(ctx context.Context, sender Sender) (bool, error) {
	now := time.Now().Unix()
	_, err := securityTableQuery(ctx, AdminOutbox).WhereNotNull(payloadField).WhereLe(expiryField, now).
		Update(ctx, db.Values{statusField: "expired", payloadField: nil, leaseField: ""})
	if err != nil {
		return false, err
	}
	table := securityTableQuery(ctx, AdminOutbox)
	row, err := table.WhereNotNull(payloadField).WhereLe("due_at", now).WhereGt(expiryField, now).
		OrderBy("due_at").OrderBy("id").First[outboxRow](ctx)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	key := rand.Text()
	claim := securityTableQuery(ctx, AdminOutbox).WhereEq("id", row.ID).WhereEq("due_at", row.DueAt).
		WhereEq(leaseField, row.Lease).WhereNotNull(payloadField).WhereGt(expiryField, now)
	n, err := claim.Update(ctx, db.Values{
		leaseField: key, "due_at": now + 30, statusField: "sending", attemptsField: row.Attempts + 1,
	})
	if err != nil || n != 1 {
		return false, err
	}
	// A process may die after an ambiguous send. Only an explicitly idempotent
	// transport can reconcile the original request once its lease has expired.
	safeRetry, _ := sender.(interface{ CanRetryUnknown() bool })
	reconcilable := safeRetry != nil && safeRetry.CanRetryUnknown()
	state := "failed"
	message, err := open[Delivery](ctx, "mail", row.ID, row.Payload.String)
	if row.Status == "sending" && (!reconcilable || row.Attempts >= maxDeliveries) {
		state = "unknown"
	} else if err == nil && message.ExpiresAt.After(time.Now()) {
		attempt, cancel := context.WithDeadline(ctx, deliveryDeadline(message.ExpiresAt))
		err = sender.Send(attempt, message)
		cancel()
		switch {
		case err == nil:
			state = "accepted"
		case errors.Is(err, ErrRetryDelivery):
			state = retryState
		case errors.Is(err, ErrUnknownDelivery):
			state = "unknown"
			if reconcilable {
				state = retryState
			}
		}
	}
	// A completed provider response can be settled while a graceful
	// shutdown joins the worker. The lease still fences abandoned attempts.
	settle, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	result := db.Values{statusField: state, payloadField: nil, leaseField: ""}
	next := time.Now().Add(time.Duration(1<<min(row.Attempts, 5)) * time.Second).Unix()
	if state == retryState {
		if row.Attempts+1 < maxDeliveries && next < row.ExpiresAt {
			result[payloadField], result["due_at"] = row.Payload.String, next
		} else {
			result[statusField] = "failed"
		}
	}
	n, err = securityTableQuery(settle, AdminOutbox).WhereEq("id", row.ID).WhereEq(leaseField, key).Update(settle, result)
	if err == nil && n == 1 {
		slog.InfoContext(ctx, "Flint auth mail", "operation", row.Operation, "event", row.Event, "outcome", result[statusField])
	}
	return true, err
}

func RunMail(ctx context.Context, sender Sender, ready func(bool)) error {
	defer ready(false)
	for ctx.Err() == nil {
		processed, err := deliverNext(ctx, sender)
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

func deliveryDeadline(expires time.Time) time.Time {
	limit := time.Now().Add(deliveryTimeout)
	if expires.Before(limit) {
		return expires
	}
	return limit
}

const statusField = "status"
