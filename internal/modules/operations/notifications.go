package operations

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/notification"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/modules/notifprefs"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

// OperationNotice lets a host build one message for an authorized operation
// owner. URL is panel-relative to the host origin. IdempotencyKey is stable
// across delivery attempts, including recovery after a worker crash.
type OperationNotice struct {
	Operation      Operation
	Event          string
	Channel        string
	URL            string
	IdempotencyKey string
}

// OperationNoticeJob carries only the operation ID. Resolve the recipient and
// delivery route in the worker, after claiming the corresponding outbox row.
type OperationNoticeJob struct {
	ID string `json:"id"`
}

const (
	noticeTable       = "op_deliveries"
	noticeDispatch    = "dispatch_at"
	noticeLease       = "lease"
	noticeAttempts    = 5
	noticeLeasePeriod = 2 * time.Minute
)

// NextAt controls when a job may claim the row. DispatchAt throttles the
// separate handoff to Laravel, which can fail on either side of the push.
type noticeRow struct {
	ID         string
	Lease      string
	Attempt    int
	NextAt     int64
	DispatchAt int64
}

func notificationOutboxMigration() db.Migration {
	return db.Migration{Name: "2026_12_13_181000_create_flint_op_deliveries", Run: func(ctx context.Context) error {
		table := panelstore.Table(ctx, noticeTable)
		index := panelstore.Table(ctx, "op_delivery_idx")
		if exists, err := schema.HasTable(ctx, table); err != nil {
			return err
		} else if !exists {
			return schema.Create(ctx, table, func(t *schema.Blueprint) {
				t.String("id").Length(64).Primary()
				t.String(noticeLease).Length(64).Default("")
				t.BigInteger(opAttempt).Default(0)
				t.BigInteger(opNext)
				t.BigInteger(noticeDispatch)
				t.Index(noticeDispatch, "id").Name(index)
			})
		}
		if exists, err := schema.HasIndex(ctx, table, index); exists || err != nil {
			return err
		}
		return schema.Alter(ctx, table, func(t *schema.Blueprint) { t.Index(noticeDispatch, "id").Name(index) })
	}}
}

func noticeRows(ctx context.Context) *db.Query {
	return db.Table(panelstore.Table(ctx, noticeTable))
}

func operationEvent(op Operation) string {
	return op.Kind + "." + op.Status
}

// Only the winning terminal transition inserts a row, in its own transaction.
// The built-in inbox is independent of external delivery.
func (p *Service) enqueueNotice(ctx context.Context, op Operation) error {
	if p.cfg.Notify == nil || p.host.ResolveNotification == nil ||
		(op.Status != OperationReady && op.Status != OperationFailed) {
		return nil
	}
	if !p.host.HasNotificationKind(operationEvent(op)) {
		return noticeFailure(notifprefs.ErrKind)
	}
	now := date.Now(ctx).UnixMilli()
	return noticeRows(ctx).Insert(ctx, db.Values{"id": op.ID, opNext: now, noticeDispatch: now})
}

func (p *Service) dispatchNotices(ctx context.Context) error {
	now := date.Now(ctx)
	rows, err := noticeRows(ctx).WhereLe(noticeDispatch, now.UnixMilli()).
		OrderBy(noticeDispatch).OrderBy("id").Limit(50).Get[noticeRow](ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		n, err := noticeRows(ctx).WhereEq("id", row.ID).WhereEq(noticeDispatch, row.DispatchAt).
			Update(ctx, db.Values{noticeDispatch: now.Add(noticeLeasePeriod).UnixMilli()})
		if err != nil {
			return err
		}
		if n == 1 {
			if err := p.dispatchOperationJob(ctx, OperationNoticeJob{ID: row.ID}); err != nil {
				return err
			}
		}
	}
	return nil
}

// JobName preserves jobs queued before the module moved out of flint.
func (OperationNoticeJob) JobName() string { return "github.com/assurrussa/flint.OperationNoticeJob" }

// Handle claims one delivery. A retry rereads all permissions and contacts.
// A lease prevents a previous attempt from acknowledging a newer one.
func (job OperationNoticeJob) Handle(ctx context.Context) error {
	p, err := workerService(ctx)
	if err != nil {
		return err
	}
	ctx = p.backgroundContext(ctx)
	now := date.Now(ctx)
	row, err := noticeRows(ctx).WhereEq("id", job.ID).WhereLe(opNext, now.UnixMilli()).First[noticeRow](ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	token := rand.Text()
	until := now.Add(noticeLeasePeriod).UnixMilli()
	n, err := noticeRows(ctx).WhereEq("id", row.ID).WhereEq(noticeLease, row.Lease).
		WhereEq(opNext, row.NextAt).WhereEq(opAttempt, row.Attempt).
		Update(ctx, db.Values{opAttempt: row.Attempt + 1, noticeLease: token, opNext: until, noticeDispatch: until})
	if err != nil || n != 1 {
		return err
	}
	claimed := noticeRows(ctx).WhereEq("id", row.ID).WhereEq(noticeLease, token)
	if row.Attempt < noticeAttempts && p.sendNotice(ctx, row.ID) != nil {
		// Keep provider responses, addresses and host errors out of failed jobs.
		slog.WarnContext(ctx, "Flint operation notification failed", "operation", row.ID, "attempt", row.Attempt+1)
		if row.Attempt+1 < noticeAttempts {
			next := date.Now(ctx).Add(time.Minute << row.Attempt).UnixMilli()
			_, err := claimed.Update(ctx, db.Values{noticeLease: "", opNext: next, noticeDispatch: next})
			return err
		}
	}
	_, err = claimed.Delete(ctx)
	return err
}

type operationMessage struct{ payload notification.Messages }

func (m operationMessage) Messages(context.Context, notification.Routes) (notification.Messages, error) {
	return m.payload, nil
}

func (p *Service) sendNotice(ctx context.Context, id string) (err error) {
	build := p.cfg.Notify
	if build == nil || p.host.ResolveNotification == nil {
		return nil
	}
	// A mismatched host payload or route can panic in Laravel. Fail only
	// this delivery, without serializing the panic into a queue record.
	defer func() {
		if recover() != nil {
			err = errors.New("flint: operation notification adapter failed")
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	recipient, op, err := p.noticeContext(ctx, id)
	if err != nil {
		return noticeFailure(err)
	}
	if op.Status != OperationReady && op.Status != OperationFailed ||
		op.ExpiresAt != nil && !date.Now(ctx).Before(*op.ExpiresAt) {
		return nil
	}
	event := operationEvent(op)
	target, err := p.host.ResolveNotification(recipient, event)
	if err != nil {
		return noticeFailure(err)
	}
	if target.Disabled {
		return nil
	}
	payload, err := build(recipient, OperationNotice{
		Operation: op, Event: event, Channel: target.Channel,
		URL: p.host.URL(operationsPath) + "#" + op.ID, IdempotencyKey: op.ID,
	})
	if err != nil {
		return err
	}
	_, mail := target.Routes[notifprefs.Mail]
	if mail && (payload.Mail == nil || len(payload.Channels) != 0) ||
		!mail && (payload.Mail != nil || len(payload.Channels) != 1) {
		return errors.New("flint: expected one payload matching the selected notification channel")
	}
	if err := recipient.Err(); err != nil {
		return err
	}
	return notification.Send(recipient, operationMessage{payload}, target.Routes)
}

// An explicit opt-out, a revoked address or a lost permission ends delivery.
// Transient storage and admission errors can be retried later.
func noticeFailure(err error) error {
	for _, stop := range []error{
		notifprefs.ErrKind, notifprefs.ErrNoRoute, ErrOperationExpired, panel.ErrOperationUnavailable,
		auth.ErrUnauthenticated, rbac.ErrDenied, resource.ErrForbidden, resource.ErrNotFound,
	} {
		if errors.Is(err, stop) {
			return nil
		}
	}
	return err
}
