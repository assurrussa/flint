package flint

import (
	"context"
	"errors"

	"go.laravel.com/auth"

	"github.com/assurrussa/flint/appearance"
	"github.com/assurrussa/flint/internal/appearance/project"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/resource"
)

var (
	// ErrPanelNotRegistered means this instance has not completed registration.
	ErrPanelNotRegistered = errors.New("flint: panel is not registered")
	// ErrOperationUnavailable means the module for this operation was not installed.
	ErrOperationUnavailable = errors.New("flint: operation is unavailable")
	// ErrUnauthenticated means the operation needs a verified panel identity.
	ErrUnauthenticated = auth.ErrUnauthenticated
)

type panelOperations struct {
	prefix     string
	appearance *project.Service
}

func authorizePrincipal(ctx context.Context, policy func(context.Context, Principal) error) error {
	principal, ok := PrincipalFrom(ctx)
	if !ok || !principal.Valid() {
		return ErrUnauthenticated
	}
	if policy == nil {
		return resource.ErrForbidden
	}
	return policy(ctx, principal)
}

func (p *Panel) operationContext(ctx context.Context) (context.Context, *panelOperations, error) {
	operations := p.operations.Load()
	if operations == nil {
		return nil, nil, ErrPanelNotRegistered
	}
	ctx = panelstore.WithPrefix(ctx, operations.prefix)
	if err := authorizePrincipal(ctx, p.config.AuthorizePrincipal); err != nil {
		return nil, nil, err
	}
	return ctx, operations, nil
}

// ReadProjectAppearance returns the installed panel's shared appearance and
// revision. Bind a verified Principal and the Laravel application to ctx.
func (p *Panel) ReadProjectAppearance(ctx context.Context) (appearance.Project, error) {
	ctx, operations, err := p.operationContext(ctx)
	if err != nil {
		return appearance.Project{}, err
	}
	if operations.appearance == nil {
		return appearance.Project{}, ErrOperationUnavailable
	}
	return operations.appearance.Read(ctx)
}

// SaveProjectAppearance saves appearance at the expected revision in input.
// It requires the shared panel and appearance edit policies to grant access.
func (p *Panel) SaveProjectAppearance(ctx context.Context, input appearance.Project) (appearance.Outcome, error) {
	ctx, operations, err := p.operationContext(ctx)
	if err != nil {
		return appearance.Outcome{}, err
	}
	if operations.appearance == nil {
		return appearance.Outcome{}, ErrOperationUnavailable
	}
	return operations.appearance.Save(ctx, input)
}
