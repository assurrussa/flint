package operations

import (
	"context"
	"unicode/utf8"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

type operationOwner struct {
	principal      panel.Principal
	partition, key string
}

func (p *Service) operationOwner(ctx context.Context) (operationOwner, error) {
	if !p.host.CheckApp(ctx) {
		return operationOwner{}, panel.ErrPanelNotRegistered
	}
	if p.unavailable {
		return operationOwner{}, panel.ErrOperationUnavailable
	}
	if !accesscheck.AllowsMutation(ctx) || db.InTransaction(ctx) {
		return operationOwner{}, resource.ErrForbidden
	}
	actor, err := panelweb.VerifiedPrincipal(ctx)
	if err != nil {
		return operationOwner{}, err
	}
	if !utf8.ValidString(actor.Subject) {
		return operationOwner{}, resource.ErrForbidden
	}
	owner := operationOwner{principal: actor}
	if adapter := p.cfg.Scope; adapter != nil {
		owner.partition, err = adapter.Current(panelstore.OperationWriter(ctx), actor)
		if err != nil {
			return operationOwner{}, err
		}
		if owner.partition == "" || !utf8.ValidString(owner.partition) {
			return operationOwner{}, resource.ErrForbidden
		}
		if bound, ok := panelstore.Partition(ctx); ok && bound != owner.partition {
			return operationOwner{}, resource.ErrForbidden
		}
	}
	owner.key = panel.OperationHash(panel.PreferenceKey(actor), owner.partition)
	return owner, nil
}

// Worker, CLI and web commands load authoritative data independently of the HTTP runtime.
// Only nested operations within this decision reuse the resulting immutable view.
func (p *Service) operationActor(ctx context.Context) (context.Context, operationOwner, error) {
	ctx = panelstore.OperationWriter(ctx)
	owner, err := p.operationOwner(ctx)
	if err != nil {
		return nil, owner, err
	}
	ctx = p.backgroundContext(ctx)
	// HTTP already carries the verified partition. Bind the same value for
	// API calls and restored workers before signing or verifying a receipt.
	if owner.partition != "" {
		ctx = panelstore.WithPartition(ctx, owner.partition)
	}
	ctx, err = p.host.AuthorizeActor(ctx, owner.principal)
	return ctx, owner, err
}

func (p *Service) restoreOperation(ctx context.Context, row operationRow, in *operationInput) (context.Context, error) {
	actor := in.Actor
	ctx = panel.WithPrincipal(ctx, actor)
	if adapter := p.cfg.Scope; adapter != nil {
		restored, err := adapter.Restore(ctx, actor, in.Partition)
		if err != nil {
			return nil, err
		}
		if restored == nil {
			return nil, resource.ErrForbidden
		}
		ctx = restored
	}
	ctx, owner, err := p.operationActor(ctx)
	if err != nil {
		return nil, err
	}
	if owner.principal != actor || owner.partition != in.Partition || row.Owner != owner.key {
		return nil, resource.ErrForbidden
	}
	return p.host.WithJournal(ctx, actor, in.Browser), nil
}

func (p *Service) operationModel(ctx context.Context, row operationRow, in *operationInput) (laravelmodel.Compiled, error) {
	model := p.resources[row.Resource]
	if model == nil {
		return nil, panel.ErrOperationUnavailable
	}
	if row.Kind == exportKind {
		exp, ok := model.(laravelmodel.Exportable)
		if !ok || !exp.CanQueueExport() {
			return nil, panel.ErrOperationUnavailable
		}
		scope, err := exp.AuthorizeExport(ctx)
		if err != nil {
			return nil, err
		}
		if scope != in.Scope {
			return nil, resource.ErrForbidden
		}
		return model, nil
	}
	imp, ok := model.(laravelmodel.Importable)
	if !ok || !imp.CanQueueImport() || row.Kind == applyKind && !imp.CanApplyImport() {
		return nil, panel.ErrOperationUnavailable
	}
	if _, err := imp.PrepareImport(ctx); err != nil {
		return nil, err
	}
	return model, nil
}

func (p *Service) noticeContext(ctx context.Context, id string) (context.Context, Operation, error) {
	row, err := lookupOperation(ctx, operationTable(ctx).WhereEq("id", id))
	if err != nil {
		return nil, Operation{}, err
	}
	in, err := row.decode(ctx)
	if err != nil {
		return nil, Operation{}, err
	}
	ctx, err = p.restoreOperation(ctx, row, &in)
	if err != nil {
		return nil, Operation{}, err
	}
	if _, err = p.operationModel(ctx, row, &in); err != nil {
		return nil, Operation{}, err
	}
	return ctx, row.summary(ctx), nil
}
