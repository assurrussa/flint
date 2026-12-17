package importing

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

type (
	progressKey   struct{}
	completionKey struct{}
	scopeKey      struct{}
	executionKey  struct{}
)

// WithScope binds a queued confirmation to the host's trusted data scope.
// Even an empty scope separates background proofs from synchronous ones.
func WithScope(ctx context.Context, scope string) context.Context {
	return context.WithValue(ctx, scopeKey{}, scope)
}

// WithProgress observes the number of source rows processed so far.
func WithProgress(ctx context.Context, fn func(int)) context.Context {
	return context.WithValue(ctx, progressKey{}, fn)
}

// Progress runs between preview batches or after each processed write.
func Progress(ctx context.Context, rows int) {
	if fn, _ := ctx.Value(progressKey{}).(func(int)); fn != nil {
		fn(rows)
	}
}

// WithCompletion binds publication of a background result to the import transaction.
func WithCompletion(ctx context.Context, fn func(context.Context, Report, time.Time) error) context.Context {
	return context.WithValue(ctx, completionKey{}, fn)
}

// Complete publishes a verified report before commit, including a recovered receipt.
func Complete(ctx context.Context, report Report, confirmation Confirmation) error {
	run, separate := ctx.Value(executionKey{}).(executionAttempt)
	fn, _ := ctx.Value(completionKey{}).(func(context.Context, Report, time.Time) error)
	if fn == nil && !separate {
		return nil
	}
	// Use the persisted deadline even when replaying a previous commit.
	receipt, err := results(ctx).Select(expiryColumn).WhereEq("id", confirmation.id).WhereNe(resultColumn, "").
		SharedLock().First[struct{ ExpiresAt int64 }](ctx)
	if err != nil {
		return err
	}
	if separate {
		return run.commit(ctx, confirmation, report.Total, receipt.ExpiresAt)
	}
	return fn(ctx, report, time.Unix(receipt.ExpiresAt, 0))
}

type executionAttempt struct {
	Execution
	attempt int
}

// WithExecution makes Claim and Complete use a business-side fence instead
// of publishing to the panel's operations table inside a different transaction.
func WithExecution(ctx context.Context, e Execution, attempt int) context.Context {
	return context.WithValue(ctx, executionKey{}, executionAttempt{Execution: e, attempt: attempt})
}

func (run executionAttempt) current(ctx context.Context) *db.Query {
	return run.query(ctx).WhereEq(bindingColumn, run.Binding).WhereEq(attemptColumn, run.attempt).
		WhereEq(stateColumn, ExecutionOpen)
}

func (run executionAttempt) matches(ctx context.Context, c Confirmation) bool {
	return db.InTransaction(ctx) && c.id != "" && executionRef(c.id) == run.Ref && run.valid() && run.attempt > 0
}

// Lock the same row used by Open and Close before the receipt claim or
// catalogue reads. SQLite needs a write first. MySQL can report zero affected
// rows for a no-op, so always check the locked state explicitly.
func (run executionAttempt) lock(ctx context.Context, c Confirmation) error {
	if !run.matches(ctx, c) {
		return ErrExecutionConflict
	}
	if _, err := run.current(ctx).Update(ctx, db.Values{attemptColumn: run.attempt}); err != nil {
		return err
	}
	row, err := run.locked(ctx)
	if err != nil {
		return err
	}
	if row.State != ExecutionOpen || row.Attempt != run.attempt {
		return ErrExecutionConflict
	}
	return nil
}

func (run executionAttempt) commit(ctx context.Context, c Confirmation, total int, expiry int64) error {
	if !run.matches(ctx, c) || total < 0 || expiry <= 0 {
		return ErrExecutionConflict
	}
	n, err := run.current(ctx).Update(ctx, db.Values{
		stateColumn: ExecutionCommitted, decisionColumn: date.Now(ctx).Unix(), totalColumn: total, expiryColumn: expiry,
	})
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrExecutionConflict
	}
	return nil
}
