package flint

import (
	"context"

	audit "github.com/assurrussa/laravel-go-audit"

	"github.com/assurrussa/flint/history"
	historyint "github.com/assurrussa/flint/internal/history"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/modules/auditlog"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

func (p *Panel) withJournal(ctx context.Context, principal Principal, browser bool) context.Context {
	if p.config.Journal == nil {
		return ctx
	}
	actor := audit.Actor{Namespace: principal.Namespace, Subject: principal.Subject, Kind: "user"}
	if principal.Namespace == panel.AdminNamespace {
		actor.Kind = "admin"
	}
	source := audit.API
	if browser {
		source = audit.Panel
	}
	return laravelmodel.WithJournal(ctx, p.config.Journal, actor, source)
}

func (p *Panel) historyView(ctx context.Context, key, id string, write bool) (context.Context, historyint.View, error) {
	bind := p.readOperationContext
	if write {
		bind = p.operationContext
	}
	ctx, model, err := p.resourceOperation(ctx, key, bind)
	if err != nil {
		return nil, historyint.View{}, err
	}
	aud, ok := model.(laravelmodel.Auditable)
	if !ok || !aud.HasHistory() || (!aud.HasExternalHistory() && p.config.Journal == nil) {
		return nil, historyint.View{}, ErrOperationUnavailable
	}
	view, err := historyint.Open(ctx, model, id, panelweb.ContextLocale(ctx))
	return ctx, view, err
}

func (p *Panel) auditEvents(ctx context.Context, f history.AuditFilter) (history.Page, error) {
	if laravelmodel.UsesSeparateWriter(ctx) {
		return history.Page{}, resource.ErrForbidden
	}
	ctx, ops, err := p.readOperationContext(ctx)
	if err != nil {
		return history.Page{}, err
	}
	return ops.auditLog.List(ctx, f)
}

func compileAuditBefore(ctx *compileContext) error {
	slot, ok := panelweb.ModuleFeature(ctx.module).(*auditlog.ServiceSlot)
	var sources []auditlog.Source
	if ok && slot != nil {
		sources = slot.Sources
	}
	service, err := auditlog.New(ctx.panel.config.Journal, ctx.operations.resources, ctx.panel.config.access != nil, sources...)
	if err != nil {
		return err
	}
	ctx.operations.auditLog = service
	ctx.modules[ctx.index] = auditlog.Module(func(r context.Context) *auditlog.Service {
		return From(r).operations.Load().auditLog
	})
	return nil
}

// History returns the record history and audit log operations for this panel.
func (p *Panel) History() history.Service {
	return auditlog.NewFacadeService(p.historyView, p.auditEvents)
}
