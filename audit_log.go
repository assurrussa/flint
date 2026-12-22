package flint

import (
	"context"
	"errors"
	"slices"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/modules/auditlog"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

// AuditView permits reading event headers within explicitly granted scopes.
const AuditView = auditlog.AuditView

// AuditFilter selects a page of event headers. Until is an exclusive bound.
type AuditFilter = auditlog.AuditFilter

// AuditLog adds a read-only, scoped event list. It neither installs the
// journal's migrations nor grants access to record snapshots.
func AuditLog() Module { return AuditLogFrom() }

// AuditSource describes a server-owned journal database. A nil connection uses the application pool.
type AuditSource = auditlog.Source

// AuditLogFrom exposes one selected journal at a time. Sources are checked on every request.
func AuditLogFrom(sources ...AuditSource) Module {
	sources = slices.Clone(sources)
	module := auditlog.Module(func(ctx context.Context) *auditlog.Service { return From(ctx).operations.Load().auditLog })
	panelweb.SetCompileHooks(&module, func(raw any) error {
		ctx, ok := raw.(*compileContext)
		if !ok {
			return errors.New("flint: invalid audit log compile context")
		}
		service, err := auditlog.New(ctx.panel.config.Journal, ctx.operations.resources, ctx.panel.config.access != nil, sources...)
		if err != nil {
			return err
		}
		ctx.operations.auditLog = service
		return nil
	}, nil)
	return module
}

// AuditEvents runs the same policy as the HTTP log and never returns
// snapshot contents, arbitrary metadata or counts of inaccessible events.
func (s HistoryService) AuditEvents(ctx context.Context, f AuditFilter) (HistoryPage, error) {
	// A resource hook may be running on a different writer. Never interpret
	// that transaction as the application journal or use it for admission.
	if laravelmodel.UsesSeparateWriter(ctx) {
		return HistoryPage{}, resource.ErrForbidden
	}
	ctx, ops, err := s.panel.readOperationContext(ctx)
	if err != nil {
		return HistoryPage{}, err
	}
	return ops.auditLog.List(ctx, f)
}
