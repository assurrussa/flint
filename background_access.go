package flint

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"

	"go.laravel.com/config"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbacsql"
	"github.com/assurrussa/flint/resource"
)

type (
	operationAccessKey struct{}
	operationOwner     struct {
		principal      Principal
		partition, key string
	}
)

// ReadFromWriter changes the request's shared write tracker. Isolate the
// operation lookup so ordinary list queries keep their replica routing.
func operationWriter(ctx context.Context) context.Context { return panelstore.OperationWriter(ctx) }

func (p *Panel) operationOwner(ctx context.Context) (operationOwner, error) {
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return operationOwner{}, ErrPanelNotRegistered
	}
	if ops.background == nil {
		return operationOwner{}, ErrOperationUnavailable
	}
	if !accesscheck.AllowsMutation(ctx) || db.InTransaction(ctx) {
		return operationOwner{}, resource.ErrForbidden
	}
	actor, err := verifiedPrincipal(ctx)
	if err != nil {
		return operationOwner{}, err
	}
	if !utf8.ValidString(actor.Subject) {
		return operationOwner{}, resource.ErrForbidden
	}
	owner := operationOwner{principal: actor}
	if adapter := ops.background.Scope; adapter != nil {
		owner.partition, err = adapter.Current(operationWriter(ctx), actor)
		if err != nil {
			return operationOwner{}, err
		}
		if owner.partition == "" || !utf8.ValidString(owner.partition) {
			return operationOwner{}, resource.ErrForbidden
		}
	}
	owner.key = operationHash(panel.PreferenceKey(actor), owner.partition)
	return owner, nil
}

// Worker, CLI and web commands load authoritative data independently of the HTTP runtime.
// Only nested operations within this decision reuse the resulting immutable view.
func (p *Panel) operationActor(ctx context.Context) (context.Context, operationOwner, error) {
	ctx = operationWriter(ctx)
	owner, err := p.operationOwner(ctx)
	if err != nil {
		return nil, owner, err
	}
	ctx = p.backgroundContext(ctx)
	if err = p.directHostPolicy(ctx, owner.principal); err != nil {
		return nil, owner, err
	}
	if p.config.independentAuth {
		if owner.principal.Namespace != panel.AdminNamespace {
			return nil, owner, resource.ErrForbidden
		}
		if err = p.verifyUploadActor(ctx); err != nil {
			return nil, owner, err
		}
	}
	ctx = p.withJournal(ctx, owner.principal, false)
	if p.config.access == nil {
		return ctx, owner, nil
	}
	decision, err := p.operationDecision(ctx, owner.principal)
	if err != nil {
		return nil, owner, err
	}
	ctx = accesscheck.Bind(ctx, decision)
	return context.WithValue(ctx, operationAccessKey{}, p), owner, nil
}

func (p *Panel) operationSnapshot(ctx context.Context, ops *panelOperations) (rbac.Snapshot, error) {
	source := p.newAccessSource(ctx, ops)
	if !db.InTransaction(ctx) || p.config.access.Source != nil {
		return source.Load(ctx)
	}
	if runtime := ops.access.Load(); runtime != nil {
		// The HTTP runtime already knows which pool owns this installation.
		source = runtime.source
	}
	store, ok := source.(*rbacsql.Store)
	if !ok {
		return rbac.Snapshot{}, ErrAccessUnavailable
	}
	return store.LoadInTransaction(ctx)
}

func (p *Panel) operationDecision(ctx context.Context, actor Principal) (accessDecision, error) {
	ops := p.operations.Load()
	now := time.Now()
	snapshot, err := p.operationSnapshot(ctx, ops)
	if err != nil {
		return accessDecision{}, errors.Join(ErrAccessUnavailable, err)
	}
	index, err := rbac.NewIndex(snapshot)
	if err != nil {
		return accessDecision{}, errors.Join(ErrAccessUnavailable, err)
	}
	view := SnapshotView{
		principal: actor, registered: ops.permissions, ownerPermissions: ops.ownerPermissions,
		index: index, available: true, observation: AccessObservation{Generation: snapshot.Generation, ObservedAt: now},
	}
	if age := p.config.access.MaxAge; age > 0 {
		view.observation.ValidUntil = now.Add(age)
	}
	admission, err := p.authorizeAdmission(ctx, view, nil)
	if err != nil {
		return accessDecision{}, err
	}
	return accessDecision{
		panel: p, principal: actor, view: view, policies: p.config.access.Policies, delegated: p.config.access.Delegated,
		admission: admission.observation, admissionUsedSnapshot: admission.usedSnapshot,
	}, nil
}

func (p *Panel) restoreOperation(ctx context.Context, row operationRow, in *operationInput) (context.Context, error) {
	actor := in.Actor
	ctx = WithPrincipal(ctx, actor)
	if adapter := p.operations.Load().background.Scope; adapter != nil {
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
	return p.withJournal(ctx, actor, in.Browser), nil
}

func (p *Panel) operationModel(ctx context.Context, row operationRow, in *operationInput) (laravelmodel.Compiled, error) {
	model := p.operations.Load().resources[row.Resource]
	if model == nil {
		return nil, ErrOperationUnavailable
	}
	if row.Kind == exportKind {
		exp, ok := model.(laravelmodel.Exportable)
		if !ok || !exp.CanQueueExport() {
			return nil, ErrOperationUnavailable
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
		return nil, ErrOperationUnavailable
	}
	if _, err := imp.PrepareImport(ctx); err != nil {
		return nil, err
	}
	return model, nil
}

func (p *Panel) noticeContext(ctx context.Context, id string) (context.Context, Operation, error) {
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
