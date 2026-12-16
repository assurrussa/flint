package access

import (
	"context"
	"errors"
	"maps"
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

// AccessPermissions returns all the permission keys registered for this panel.
func (p *Service) AccessPermissions() []string {
	if ops := p.State; ops != nil {
		return slices.Sorted(maps.Keys(ops.permissions))
	}
	return nil
}

func (p *Service) AssignablePermissions() []string {
	return slices.DeleteFunc(p.AccessPermissions(), func(key string) bool {
		return p.Config.Delegated[key] != nil
	})
}

// AccessWritable reports whether the configured authoritative source accepts changes.
func (p *Service) AccessWritable() bool {
	if p.Config == nil {
		return false
	}
	_, writable := p.Config.Source.(Manager)
	return p.Config.Source == nil || writable
}

type verifiedWebAccess struct{}

type accessIdentity struct {
	owner     *State
	principal Principal
}

func (p *Service) managementContext(ctx context.Context) (context.Context, Principal, *Runtime, error) {
	ops := p.State
	if ops == nil {
		return nil, Principal{}, nil, panel.ErrPanelNotRegistered
	}
	if p.Config == nil {
		return nil, Principal{}, nil, panel.ErrOperationUnavailable
	}
	principal, err := panelweb.VerifiedPrincipal(ctx)
	if err != nil {
		return nil, Principal{}, nil, err
	}
	if p.App != config.From(ctx) {
		return nil, Principal{}, nil, panel.ErrPanelNotRegistered
	}
	ctx = panelstore.WithPrefix(ctx, p.Prefix)
	if identity, _ := ctx.Value(verifiedWebAccess{}).(accessIdentity); identity != (accessIdentity{p.State, principal}) {
		if err := p.HostPolicy(ctx, principal); err != nil {
			return nil, Principal{}, nil, err
		}
		if p.HasCustomAdmission() {
			if _, err := p.authorizeAdmission(ctx, p.snapshotView(principal), nil); err != nil {
				return nil, Principal{}, nil, err
			}
		}
	}
	if db.InTransaction(ctx) {
		return nil, Principal{}, nil, ErrAccessInvalid
	}
	runtime := ops.access.Load()
	if !runtime.Initialized() {
		return nil, Principal{}, nil, ErrAccessUnavailable
	}
	return ctx, principal, runtime, nil
}

// ReadAccess reads the authoritative catalogue and checks the manager in the same generation.
func (p *Service) ReadAccess(ctx context.Context) (Snapshot, error) {
	if !accesscheck.AllowsMutation(ctx) {
		decision, err := p.BoundAccess(ctx)
		if err != nil {
			return Snapshot{}, err
		}
		if err := decision.Check(ctx, Manage); err != nil {
			return Snapshot{}, err
		}
		return decision.view.index.Catalogue(), nil
	}
	if identity, ok := ctx.Value(verifiedWebAccess{}).(accessIdentity); ok && identity.owner == p.State &&
		p.IsVerifiedAccess(ctx, identity.principal) {
		if snapshot, ok := ctx.Value(authorizedAccessRead{}).(Snapshot); ok {
			return snapshot, nil
		}
	}
	snapshot, _, err := p.readAccess(ctx)
	return snapshot, err
}

type authorizedAccessRead struct{}

func (p *Service) readAccess(ctx context.Context) (Snapshot, *rbac.Index, error) {
	ctx, principal, runtime, err := p.managementContext(ctx)
	if err != nil {
		return Snapshot{}, nil, err
	}
	return loadManagedAccess(ctx, principal, runtime.source)
}

func loadManagedAccess(ctx context.Context, principal Principal, source Source) (Snapshot, *rbac.Index, error) {
	snapshot, err := source.Load(ctx)
	if err != nil {
		return Snapshot{}, nil, errors.Join(ErrAccessUnavailable, err)
	}
	index, err := rbac.NewIndex(snapshot)
	if err != nil {
		return Snapshot{}, nil, errors.Join(ErrAccessUnavailable, err)
	}
	if !index.Allows(principal, Manage) {
		return Snapshot{}, nil, ErrAccessDenied
	}
	return snapshot, index, nil
}

// ChangeAccess applies a change with a fresh authoritative check and publishes
// its committed generation. Publish failure is recorded by the runtime.
func (p *Service) ChangeAccess(ctx context.Context, change Change) (uint64, error) {
	if !accesscheck.AllowsMutation(ctx) {
		return 0, resource.ErrForbidden
	}
	ctx, principal, runtime, err := p.managementContext(ctx)
	if err != nil {
		return 0, err
	}
	manager, writable := runtime.source.(Manager)
	if !writable {
		return 0, ErrAccessReadOnly
	}
	if err := change.Validate(); err != nil {
		return 0, err
	}
	change, err = p.prepareAccessRoleChange(ctx, principal, manager, change)
	if err != nil {
		return 0, err
	}
	generation, err := manager.Apply(ctx, principal, change)
	if err != nil {
		return 0, accessMutationError(err)
	}
	_ = runtime.cache.PublishChange(context.WithoutCancel(ctx), generation)
	return generation, nil
}

func accessMutationError(err error) error {
	switch {
	case errors.Is(err, ErrAccessDenied), errors.Is(err, resource.ErrForbidden), errors.Is(err, auth.ErrUnauthenticated),
		errors.Is(err, ErrAccessConflict), errors.Is(err, ErrAccessInvalid), errors.Is(err, ErrAccessLastManager),
		errors.Is(err, ErrAccessLastSuperuser), errors.Is(err, ErrAccessRoleExists),
		errors.Is(err, ErrAccessReadOnly), errors.Is(err, ErrAccessUnavailable), errors.Is(err, context.Canceled):
		return err
	default:
		return errors.Join(ErrAccessUnavailable, err)
	}
}
