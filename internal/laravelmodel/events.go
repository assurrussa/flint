package laravelmodel

import (
	"context"
	"fmt"
	"log/slog"

	"go.laravel.com/db"
	"go.laravel.com/event"
)

// dispatchAfterCommit schedules a typed Laravel event to run only after the
// outermost database transaction commits. Listener errors are logged and never
// fail an already-committed write response.
func dispatchAfterCommit(ctx context.Context, ev any) {
	if ev == nil {
		return
	}
	_ = db.AfterCommit(ctx, func(afterCtx context.Context) error {
		safeDispatchEvent(afterCtx, ev)
		return nil
	})
}

func safeDispatchEvent(ctx context.Context, ev any) {
	defer func() {
		// Standalone unit tests without a Laravel application scope have no
		// event dispatcher attached to ctx; ignore that absence cleanly.
		_ = recover()
	}()
	if err := event.Dispatch(ctx, ev); err != nil {
		slog.ErrorContext(ctx, "flint: post-commit resource event listener failed",
			"event", fmt.Sprintf("%T", ev),
			"error", err,
		)
	}
}
