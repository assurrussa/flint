package access

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbacsql"
	"github.com/assurrussa/flint/resource"
)

func (p *Service) operationSnapshot(ctx context.Context, ops *State) (rbac.Snapshot, error) {
	source := p.newAccessSource(ctx)
	if !db.InTransaction(ctx) || p.Config.Source != nil {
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

func (p *Service) OperationDecision(ctx context.Context, actor Principal) (Decision, error) {
	ops := p.State
	now := time.Now()
	snapshot, err := p.operationSnapshot(ctx, ops)
	if err != nil {
		return Decision{}, errors.Join(ErrAccessUnavailable, err)
	}
	index, err := rbac.NewIndex(snapshot)
	if err != nil {
		return Decision{}, errors.Join(ErrAccessUnavailable, err)
	}
	view := SnapshotView{
		principal: actor, registered: ops.permissions, ownerPermissions: ops.ownerPermissions,
		index: index, available: true, observation: Observation{Generation: snapshot.Generation, ObservedAt: now},
	}
	if age := p.Config.MaxAge; age > 0 {
		view.observation.ValidUntil = now.Add(age)
	}
	admission, err := p.authorizeAdmission(ctx, view, nil)
	if err != nil {
		return Decision{}, err
	}
	return Decision{
		owner: p.State, principal: actor, view: view, policies: p.Config.Policies, delegated: p.Config.Delegated,
		admission: admission.observation, admissionUsedSnapshot: admission.usedSnapshot,
	}, nil
}

// ProposalReader binds a fresh writer-side decision for MCP without granting business writes.
func (p *Service) ProposalReader(ctx context.Context, actor Principal) (Decision, error) {
	d, err := p.OperationDecision(ctx, actor)
	if err != nil {
		return Decision{}, err
	}
	d.mutationDenied = true
	d.proposal = true
	return d, nil
}

// EnableProposalWrite is reserved for the authenticated browser review handler.
// It cannot reopen a narrowed grant or a decision belonging to another account.
func (p *Service) EnableProposalWrite(ctx context.Context, actor Principal) (context.Context, error) {
	return p.enableBoundWrite(ctx, actor)
}

// EnableMCPWrite requires an explicit direct write delegation in addition to
// the fresh identity and the resource permissions checked by the host.
func (p *Service) EnableMCPWrite(ctx context.Context, actor Principal) (context.Context, error) {
	d, err := p.BoundAccess(ctx)
	if err != nil {
		return nil, err
	}
	allowed, err := d.AllowsSnapshot("mcp.write")
	if err != nil || !allowed || !d.IsMember() || d.Check(ctx, "mcp.write") != nil {
		return nil, resource.ErrForbidden
	}
	return p.enableBoundWrite(ctx, actor)
}

func (p *Service) enableBoundWrite(ctx context.Context, actor Principal) (context.Context, error) {
	d, err := p.BoundAccess(ctx)
	if err != nil {
		return nil, err
	}
	if d.principal != actor || !d.proposal || !d.mutationDenied || d.limitPermission != nil {
		return nil, resource.ErrForbidden
	}
	d.mutationDenied = false
	d.proposal = false
	return accesscheck.Bind(ctx, d), nil
}
