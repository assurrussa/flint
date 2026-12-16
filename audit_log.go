package flint

import (
	"context"
	"errors"

	"github.com/assurrussa/flint/internal/modules/auditlog"
	"github.com/assurrussa/flint/internal/panelweb"
)

// AuditView permits reading event headers within explicitly granted scopes.
const AuditView = auditlog.AuditView

// AuditFilter selects a page of event headers. Until is an exclusive bound.
type AuditFilter = auditlog.AuditFilter

// AuditLog adds a read-only, scoped event list. It neither installs the
// journal's migrations nor grants access to record snapshots.
func AuditLog() Module {
	module := auditlog.Module(func(ctx context.Context) *auditlog.Service { return From(ctx).operations.Load().auditLog })
	panelweb.SetCompileHooks(&module, func(raw any) error {
		ctx, ok := raw.(*compileContext)
		if !ok {
			return errors.New("flint: invalid audit log compile context")
		}
		service, err := auditlog.New(ctx.panel.config.Journal, ctx.operations.resources, ctx.panel.config.access != nil)
		if err != nil {
			return err
		}
		ctx.operations.auditLog = service
		return nil
	}, nil)
	return module
}

// ListAuditEvents runs the same policy as the HTTP log and never returns
// snapshot contents, arbitrary metadata or counts of inaccessible events.
func (p *Panel) ListAuditEvents(ctx context.Context, f AuditFilter) (HistoryPage, error) {
	ctx, ops, err := p.readOperationContext(ctx)
	if err != nil {
		return HistoryPage{}, err
	}
	return ops.auditLog.List(ctx, f)
}
