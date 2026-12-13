package importing

import (
	"context"
	"time"
)

type (
	progressKey   struct{}
	completionKey struct{}
	scopeKey      struct{}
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
	if fn, _ := ctx.Value(completionKey{}).(func(context.Context, Report, time.Time) error); fn != nil {
		// Use the persisted deadline even when replaying a previous commit.
		receipt, err := results(ctx).Select(expiryColumn).WhereEq("id", confirmation.id).
			SharedLock().First[struct{ ExpiresAt int64 }](ctx)
		if err != nil {
			return err
		}
		return fn(ctx, report, time.Unix(receipt.ExpiresAt, 0))
	}
	return nil
}
