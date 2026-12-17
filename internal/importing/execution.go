package importing

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

// Execution states are internal to the business writer.
const (
	ExecutionOpen      = "open"
	ExecutionCommitted = "committed"
	ExecutionClosed    = "closed"
)

// Import-specific failure codes are shared with the operations worker.
const (
	FailureInvalid = "invalid_import"
	FailureLimit   = "import_limit"
	FailureStale   = "import_stale"
)

// ErrExecutionConflict signals a stale attempt, terminal outcome or mismatch.
// Reconcile on the original business writer before publishing any result.
var ErrExecutionConflict = errors.New("flint: import execution no longer current")

// Outcome is a technical fact, independent of access to the private receipt.
type Outcome struct {
	State, Code string
	Total       int
	ExpiresAt   time.Time
}

// Terminal reports an irrevocable decision for a confirmed command.
func (o Outcome) Terminal() bool {
	return o.State == ExecutionCommitted || o.State == ExecutionClosed
}

type executionRow struct {
	Binding, State, Code string
	Attempt, Total       int
	ExpiresAt            int64
}

func (e Execution) query(ctx context.Context) *db.Query {
	return executions(ctx).WhereEq(refColumn, e.Ref)
}

func (e Execution) locked(ctx context.Context) (executionRow, error) {
	row, err := e.query(ctx).LockForUpdate().First[executionRow](ctx)
	if err != nil {
		return executionRow{}, err
	}
	if row.Binding != e.Binding || row.Attempt < 1 {
		return executionRow{}, ErrExecutionConflict
	}
	return row, e.checkStore(ctx)
}

// Open fences earlier attempts, observing the winner even after the preview
// expires. It runs before the worker restores the actor or accesses the file.
func (e Execution) Open(ctx context.Context, attempt int, deadline time.Time) (Outcome, error) {
	if deadline.IsZero() {
		return Outcome{}, ErrInvalid
	}
	return e.decide(ctx, attempt, deadline, "")
}

func allowedFailure(code string) bool {
	switch code {
	case "failed", "forbidden", FailureStale, FailureInvalid, FailureLimit:
		return true
	}
	return false
}

// Close permanently fences a refused command unless its write already won.
// A missing marker on a nonlocking read is never evidence of failure.
func (e Execution) Close(ctx context.Context, attempt int, code string) (Outcome, error) {
	if !allowedFailure(code) {
		return Outcome{}, ErrInvalid
	}
	return e.decide(ctx, attempt, time.Time{}, code)
}

func (e Execution) decide(ctx context.Context, attempt int, deadline time.Time, code string) (Outcome, error) {
	if !e.valid() || attempt < 1 || db.InTransaction(ctx) {
		return Outcome{}, ErrInvalid
	}
	return db.TransactionValue(ctx, func(tx context.Context) (Outcome, error) {
		// The first statement acquires SQLite's write lock. On MySQL, a
		// no-op upsert avoids shared duplicate-key locks upgraded in parallel.
		_, err := executions(tx).Upsert(tx, []db.Values{{
			refColumn: e.Ref, bindingColumn: e.Binding, attemptColumn: attempt, stateColumn: ExecutionOpen,
		}}, []string{refColumn}, []string{})
		if err != nil {
			return Outcome{}, err
		}
		row, err := e.locked(tx)
		if err != nil {
			return Outcome{}, err
		}
		switch row.State {
		case ExecutionCommitted:
			if row.ExpiresAt <= 0 || row.Total < 0 {
				return Outcome{}, ErrExecutionConflict
			}
			return Outcome{State: row.State, Total: row.Total, ExpiresAt: time.Unix(row.ExpiresAt, 0)}, nil
		case ExecutionClosed:
			if !allowedFailure(row.Code) {
				return Outcome{}, ErrExecutionConflict
			}
			return Outcome{State: row.State, Code: row.Code}, nil
		case ExecutionOpen:
			return e.advance(tx, row.Attempt, attempt, deadline, code)
		default:
			return Outcome{}, ErrExecutionConflict
		}
	})
}

func (e Execution) advance(ctx context.Context, current, attempt int, deadline time.Time, code string) (Outcome, error) {
	if current > attempt {
		return Outcome{}, ErrExecutionConflict
	}
	now := date.Now(ctx)
	if code == "" && !now.Before(deadline) {
		code = FailureStale
	}
	out := Outcome{State: ExecutionOpen}
	values := db.Values{attemptColumn: attempt}
	if code != "" {
		out = Outcome{State: ExecutionClosed, Code: code}
		values[stateColumn], values[codeColumn], values[decisionColumn] = out.State, out.Code, now.Unix()
	} else if current == attempt {
		return out, nil
	}
	n, err := e.query(ctx).WhereEq(attemptColumn, current).WhereEq(stateColumn, ExecutionOpen).Update(ctx, values)
	if err != nil {
		return Outcome{}, err
	}
	if n != 1 {
		return Outcome{}, ErrExecutionConflict
	}
	return out, nil
}

// Acknowledge starts the technical retention period after the matching
// terminal result has been committed on the panel. A retry never extends it.
func (e Execution) Acknowledge(ctx context.Context) error {
	if !e.valid() || db.InTransaction(ctx) {
		return ErrInvalid
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		_, err := e.query(tx).WhereEq(bindingColumn, e.Binding).WhereEq(ackColumn, 0).
			WhereIn(stateColumn, []string{ExecutionCommitted, ExecutionClosed}).
			Update(tx, db.Values{ackColumn: date.Now(tx).Unix()})
		if err != nil {
			return err
		}
		row, err := e.locked(tx)
		if db.IsNotFound(err) {
			// A prior acknowledgement can commit before the panel clears
			// its retry flag. Maintenance may already have pruned the row.
			// Only an acknowledgement can treat absence as success.
			return e.checkStore(tx)
		}
		if err != nil {
			return err
		}
		if row.State != ExecutionCommitted && row.State != ExecutionClosed {
			return ErrExecutionConflict
		}
		return nil
	})
}
