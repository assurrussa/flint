package office

import (
	"context"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/inbox"
)

// ExportReady runs after the worker commits its result. The application
// verifies the recipient and reads the stable export ID from its own job.
func ExportReady(ctx context.Context, panel *flint.Panel, recipient flint.Principal, exportID string) error {
	return panel.Inbox().Notify(flint.WithPrincipal(ctx, recipient), inbox.Message{
		IdempotencyKey: "posts.export." + exportID,
		Kind:           "posts.export.ready",
		Title:          "Post export ready",
		Message:        "Open your exports to download the file.",
	})
}
