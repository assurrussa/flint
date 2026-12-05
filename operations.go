package flint

import (
	"context"
	"errors"
	"sync/atomic"

	"go.laravel.com/auth"
	"go.laravel.com/config"

	"github.com/assurrussa/flint/appearance"
	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/appearance/project"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

var (
	// ErrPanelNotRegistered means this panel is unavailable in the caller's Laravel application.
	ErrPanelNotRegistered = errors.New("flint: panel is not registered")
	// ErrOperationUnavailable means the module for this operation was not installed.
	ErrOperationUnavailable = errors.New("flint: operation is unavailable")
	// ErrUnauthenticated means the operation needs a verified panel identity.
	ErrUnauthenticated = auth.ErrUnauthenticated
)

type panelOperations struct {
	app                *config.Config
	prefix             string
	adminSessionCookie string
	appearance         *project.Service
	resources          map[string]laravelmodel.Compiled
	permissions        map[string]bool
	ownerPermissions   map[string]bool
	access             atomic.Pointer[accessRuntime]
}

func verifiedPrincipal(ctx context.Context) (Principal, error) {
	principal, ok := PrincipalFrom(ctx)
	if !ok || !principal.Valid() {
		return Principal{}, ErrUnauthenticated
	}

	return principal, nil
}

func (p *Panel) operationContext(ctx context.Context) (context.Context, *panelOperations, error) {
	ctx, operations, _, err := p.operationContextFor(ctx, nil)
	return ctx, operations, err
}

func (p *Panel) operationContextFor(
	ctx context.Context, socket *SocketAccess,
) (context.Context, *panelOperations, AccessObservation, error) {
	if panelweb.ReadOnly(ctx) {
		return nil, nil, AccessObservation{}, resource.ErrForbidden
	}
	operations := p.operations.Load()
	if operations == nil {
		return nil, nil, AccessObservation{}, ErrPanelNotRegistered
	}
	principal, err := verifiedPrincipal(ctx)
	if err != nil {
		return nil, nil, AccessObservation{}, err
	}
	if p.config.AuthorizePrincipal == nil && (p.config.Authorize != nil || p.config.Access == nil) {
		return nil, nil, AccessObservation{}, resource.ErrForbidden
	}
	if operations.app != config.From(ctx) {
		return nil, nil, AccessObservation{}, ErrPanelNotRegistered
	}

	ctx = panelstore.WithPrefix(ctx, operations.prefix)
	if err := p.directHostPolicy(ctx, principal); err != nil {
		return nil, nil, AccessObservation{}, err
	}
	if p.config.Access == nil {
		return ctx, operations, AccessObservation{}, nil
	}
	decision, err := p.accessFor(ctx, principal, socket)
	if err != nil {
		return nil, nil, decision.admission, err
	}
	return accesscheck.Bind(ctx, decision), operations, decision.admission, nil
}

// readOperationContext keeps the request's restricted role decision. It must
// only be used by read operations, never by mutation APIs.
func (p *Panel) readOperationContext(ctx context.Context) (context.Context, *panelOperations, error) {
	if !panelweb.ReadOnly(ctx) {
		return p.operationContext(ctx)
	}
	if _, err := p.boundPreview(ctx); err != nil {
		return nil, nil, err
	}
	return ctx, p.operations.Load(), nil
}

func (p *Panel) directHostPolicy(ctx context.Context, principal Principal) error {
	if p.config.AuthorizePrincipal != nil {
		return p.config.AuthorizePrincipal(ctx, principal)
	}
	if p.config.Authorize != nil || p.config.Access == nil {
		return resource.ErrForbidden
	}
	return nil
}

// ReadProjectAppearance returns the installed panel's shared appearance and
// revision. Bind a verified Principal and the Laravel application to ctx.
func (p *Panel) ReadProjectAppearance(ctx context.Context) (appearance.Project, error) {
	ctx, operations, err := p.readOperationContext(ctx)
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

// ReadRecordForUpdate returns the fields and revision that the verified caller
// can see when editing the identified record in a registered model.
func (p *Panel) ReadRecordForUpdate(ctx context.Context, key, id string) (resource.Record, error) {
	ctx, model, err := p.resourceOperation(ctx, key, p.readOperationContext)
	if err != nil {
		return resource.Record{}, err
	}
	return model.Form(ctx, id, resource.Update)
}

// UpdateRecord applies the supplied fields to a registered model. It applies
// the same scope, edit policy, revision checks and transaction as the web panel.
// A successful move can return an ID without values if the caller cannot read the destination.
func (p *Panel) UpdateRecord(
	ctx context.Context, key, id string, command resource.UpdateCommand,
) (resource.UpdateOutcome, error) {
	ctx, model, err := p.resourceOperation(ctx, key, p.operationContext)
	if err != nil {
		return resource.UpdateOutcome{}, err
	}
	return model.UpdateRecord(ctx, id, command)
}

func (p *Panel) resourceOperation(
	ctx context.Context, key string, bind func(context.Context) (context.Context, *panelOperations, error),
) (context.Context, laravelmodel.Compiled, error) {
	ctx, operations, err := bind(ctx)
	if err != nil {
		return nil, nil, err
	}
	model, available := operations.resources[key]
	if !available {
		return nil, nil, ErrOperationUnavailable
	}
	return ctx, model, nil
}

// ListRecords returns one page under the resource's read policy and scope.
func (p *Panel) ListRecords(ctx context.Context, key string, query resource.Query) (resource.Page, error) {
	ctx, model, err := p.resourceOperation(ctx, key, p.readOperationContext)
	if err != nil {
		return resource.Page{}, err
	}
	return model.List(ctx, query)
}

// CreateRecord validates and creates a record using the registered model operation.
// It returns an ID without values if the caller cannot read the result.
func (p *Panel) CreateRecord(ctx context.Context, key string, mutation resource.Mutation) (resource.Record, error) {
	ctx, model, err := p.resourceOperation(ctx, key, p.operationContext)
	if err != nil {
		return resource.Record{}, err
	}
	return model.Create(ctx, mutation)
}

// DeleteRecord removes an authorized record at the expected revision.
func (p *Panel) DeleteRecord(ctx context.Context, key, id, revision string) error {
	ctx, model, err := p.resourceOperation(ctx, key, p.operationContext)
	if err != nil {
		return err
	}
	return model.Delete(ctx, id, revision)
}
