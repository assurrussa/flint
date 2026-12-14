package flint

import (
	"context"
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/resource"
)

// ReadOperation returns one safe status summary for the current owner and partition.
func (p *Panel) ReadOperation(ctx context.Context, id string) (Operation, error) {
	ctx, owner, err := p.operationActor(ctx)
	if err != nil {
		return Operation{}, err
	}
	row, err := findOperation(ctx, owner, id)
	if err != nil {
		return Operation{}, err
	}
	return row.summary(ctx), nil
}

// MarkOperationRead acknowledges only a terminal operation belonging to this caller.
func (p *Panel) MarkOperationRead(ctx context.Context, id string) error {
	ctx, owner, err := p.operationActor(ctx)
	if err != nil {
		return err
	}
	row, err := findOperation(ctx, owner, id)
	if err != nil {
		return err
	}
	if row.Unread == 0 {
		return nil
	}
	_, err = operationTable(ctx).WhereEq("id", row.ID).WhereEq(opOwner, owner.key).Update(ctx, db.Values{opUnread: 0})
	return err
}

// DismissOperation removes a terminal operation from its owner's history without
// deleting its result, idempotency record or audit data.
func (p *Panel) DismissOperation(ctx context.Context, id string) error {
	ctx, owner, err := p.operationActor(ctx)
	if err != nil {
		return err
	}
	row, err := findOperation(ctx, owner, id)
	if err != nil {
		return err
	}
	if !dismissibleOperation(row.Status) {
		return ErrOperationPending
	}
	_, err = operationTable(ctx).WhereEq("id", id).WhereEq(opOwner, owner.key).
		WhereEq(opDismissed, 0).WhereIn(opStatus, []string{OperationReady, OperationFailed, OperationExpired}).
		Update(ctx, db.Values{opDismissed: date.Now(ctx).UnixMilli(), opUnread: 0})
	return err
}

func dismissibleOperation(status string) bool {
	return status == OperationReady || status == OperationFailed || status == OperationExpired
}

func operationCounts(ctx context.Context, owner operationOwner) (active, unread int, err error) {
	active, err = operationTable(ctx).WhereEq(opOwner, owner.key).
		WhereIn(opStatus, []string{OperationQueued, OperationRunning, operationRetry}).Count(ctx)
	if err != nil {
		return 0, 0, err
	}
	unread, err = operationTable(ctx).WhereEq(opOwner, owner.key).WhereEq(opUnread, 1).WhereEq(opDismissed, 0).Count(ctx)
	return active, unread, err
}

// ListOperations returns metadata only, without loading encrypted commands or samples.
func (p *Panel) ListOperations(ctx context.Context, query OperationQuery) (OperationPage, error) {
	ctx, owner, err := p.operationActor(ctx)
	if err != nil {
		return OperationPage{}, err
	}
	if query.Limit < 0 || query.Limit > 100 || len(query.After) > 48 {
		return OperationPage{}, resource.ErrInvalidQuery
	}
	if query.Limit == 0 {
		query.Limit = 25
	}
	q := operationTable(ctx).WhereEq(opOwner, owner.key).WhereEq(opDismissed, 0)
	if query.After != "" {
		q = q.WhereLt("id", query.After)
	}
	rows, err := q.Select("id", opKind, "resource", "format", opStatus, opCode, opAttempt, opProcessed, "total",
		"rows_count", "skipped", opUnread, "created_at", opExpiry, opSuccessor).
		OrderByDesc("id").Limit(query.Limit + 1).Get[operationRow](ctx)
	if err != nil {
		return OperationPage{}, err
	}
	page := OperationPage{Items: make([]Operation, 0, len(rows))}
	if len(rows) > query.Limit {
		rows = rows[:query.Limit]
		page.Next = rows[len(rows)-1].ID
	}
	for _, row := range rows {
		page.Items = append(page.Items, row.summary(ctx))
	}
	page.Active, page.Unread, err = operationCounts(ctx, owner)
	return page, err
}

func unavailableOwner(err error) bool {
	return errors.Is(err, resource.ErrForbidden) || errors.Is(err, ErrUnauthenticated) || errors.Is(err, ErrAccessDenied)
}
