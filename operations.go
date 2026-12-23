package flint

import (
	"context"
	"errors"
	"strconv"
	"sync/atomic"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/appearance"
	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/appearance/project"
	"github.com/assurrussa/flint/internal/featuregate"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/modules/auditlog"
	admincrud "github.com/assurrussa/flint/internal/modules/crud"
	inboxmod "github.com/assurrussa/flint/internal/modules/inbox"
	opsmod "github.com/assurrussa/flint/internal/modules/operations"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

var (
	// ErrPanelNotRegistered means this panel is unavailable in the caller's Laravel application.
	ErrPanelNotRegistered = panel.ErrPanelNotRegistered
	// ErrOperationUnavailable means the module for this operation was not installed.
	ErrOperationUnavailable = panel.ErrOperationUnavailable
	// ErrUnauthenticated means the operation needs a verified panel identity.
	ErrUnauthenticated = auth.ErrUnauthenticated
)

type operationAccessKey struct{}

type panelOperations struct {
	workspaceGrids       map[string]string
	mcp                  *mcpService
	developer            *developerService
	background           *opsmod.Service
	inbox                *inboxmod.Service
	auditLog             *auditlog.Service
	serverUnavailable    atomic.Bool
	serverRuntimeStarted atomic.Bool
	runtimeMissingLogged atomic.Bool
	needsServerRuntime   bool
	serverRuntimes       []func(context.Context, func(context.Context) error) error
	app                  *config.Config
	prefix               string
	adminSessionCookie   string
	appearance           *project.Service
	searchProviders      []SearchProvider
	resources            map[string]laravelmodel.Compiled
	access               accessState
}

func (p *Panel) registerServices(registrar *laravel.Registrar, ops *panelOperations) {
	registrar.Services(p)
	if ops.inbox != nil {
		registrar.Services(ops.inbox)
	}
	// A host may invoke old jobs directly after disabling BackgroundOperations.
	// Register a guard without installing jobs, routes or maintenance ticks.
	if ops.background == nil {
		registrar.Services(opsmod.Unavailable(p.checkRegistration(ops)))
	}
}

func (p *Panel) checkRegistration(ops *panelOperations) func(context.Context) bool {
	return func(ctx context.Context) bool {
		return ops != nil && p.operations.Load() == ops && ops.app == config.From(ctx)
	}
}

func verifiedPrincipal(ctx context.Context) (Principal, error) {
	return panelweb.VerifiedPrincipal(ctx)
}

func (p *Panel) operationContext(ctx context.Context) (context.Context, *panelOperations, error) {
	ctx, operations, _, err := p.operationContextFor(ctx, nil)
	return ctx, operations, err
}

func (p *Panel) operationContextFor(
	ctx context.Context, socket *access.SocketAccess,
) (context.Context, *panelOperations, access.Observation, error) {
	if !accesscheck.AllowsMutation(ctx) {
		return nil, nil, access.Observation{}, resource.ErrForbidden
	}
	operations := p.operations.Load()
	if operations == nil {
		return nil, nil, access.Observation{}, ErrPanelNotRegistered
	}
	principal, err := verifiedPrincipal(ctx)
	if err != nil {
		return nil, nil, access.Observation{}, err
	}
	if p.config.Authorize == nil && p.config.access == nil {
		return nil, nil, access.Observation{}, resource.ErrForbidden
	}
	if operations.app != config.From(ctx) {
		return nil, nil, access.Observation{}, ErrPanelNotRegistered
	}

	// Nested checks by host policies must use the same freshly loaded decision,
	// including in queue workers where the server's RCU runtime is absent.
	if socket == nil && ctx.Value(operationAccessKey{}) == p {
		if decision, err := p.boundAccess(ctx); err == nil {
			return ctx, operations, decision.Admission(), nil
		}
	}
	ctx = panelstore.WithPrefix(ctx, operations.prefix)
	if p.config.FeatureScope != nil {
		ctx = featuregate.WithScope(ctx, p.config.FeatureScope)
	}
	if err := p.directHostPolicy(ctx, principal); err != nil {
		return nil, nil, access.Observation{}, err
	}
	ctx = p.withJournal(ctx, principal, false)
	if p.config.access == nil {
		return ctx, operations, access.Observation{}, nil
	}
	decision, err := p.accessFor(ctx, principal, socket)
	if err != nil {
		return nil, nil, decision.Admission(), err
	}
	return accesscheck.Bind(ctx, decision), operations, decision.Admission(), nil
}

// readOperationContext keeps the request's restricted role decision. It must
// only be used by read operations, never by mutation APIs.
func (p *Panel) readOperationContext(ctx context.Context) (context.Context, *panelOperations, error) {
	if accesscheck.AllowsMutation(ctx) {
		return p.operationContext(ctx)
	}
	if _, err := p.boundAccess(ctx); err != nil {
		return nil, nil, err
	}
	return ctx, p.operations.Load(), nil
}

func (p *Panel) directHostPolicy(ctx context.Context, principal Principal) error {
	if p.config.Authorize != nil {
		return p.config.Authorize(ctx, principal)
	}
	if p.config.access == nil {
		return resource.ErrForbidden
	}
	return nil
}

// AppearanceService exposes authorized reads and writes of project-wide appearance.
type AppearanceService struct {
	panel *Panel
}

// Appearance returns the project appearance operations for this panel.
func (p *Panel) Appearance() AppearanceService { return AppearanceService{panel: p} }

// Read returns the installed panel's shared appearance and
// revision. Bind a verified Principal and the Laravel application to ctx.
func (s AppearanceService) Read(ctx context.Context) (appearance.Project, error) {
	ctx, operations, err := s.panel.readOperationContext(ctx)
	if err != nil {
		return appearance.Project{}, err
	}
	if operations.appearance == nil {
		return appearance.Project{}, ErrOperationUnavailable
	}
	return operations.appearance.Read(ctx)
}

// Save saves appearance at the expected revision in input.
// It requires the shared panel and appearance edit policies to grant access.
func (s AppearanceService) Save(ctx context.Context, input appearance.Project) (appearance.Outcome, error) {
	ctx, operations, err := s.panel.operationContext(ctx)
	if err != nil {
		return appearance.Outcome{}, err
	}
	if operations.appearance == nil {
		return appearance.Outcome{}, ErrOperationUnavailable
	}
	return operations.appearance.Save(ctx, input)
}

// RecordService exposes authorized CRUD, action, export and import operations on registered resources.
type RecordService struct {
	panel *Panel
}

// Records returns the resource record operations for this panel.
func (p *Panel) Records() RecordService { return RecordService{panel: p} }

// Read returns the display values of an active record under the list
// policy and scope. Supply the registered application's context and a verified
// Principal. The result omits uploads and does not require edit permission.
// Use ReadForUpdate for editable values and the current revision.
func (s RecordService) Read(ctx context.Context, key, id string) (resource.RecordDetail, error) {
	ctx, model, err := s.panel.resourceOperation(ctx, key, s.panel.readOperationContext)
	if err != nil {
		return resource.RecordDetail{}, err
	}
	return model.ReadRecord(ctx, id)
}

// ReadForUpdate returns the fields and revision that the verified caller
// can see when editing the identified record in a registered model.
func (s RecordService) ReadForUpdate(ctx context.Context, key, id string) (resource.Record, error) {
	ctx, model, err := s.panel.resourceOperation(ctx, key, s.panel.readOperationContext)
	if err != nil {
		return resource.Record{}, err
	}
	return model.Form(ctx, id, resource.Update)
}

// The browser can reuse its authenticated request and native host admission.
type verifiedPanelRequest struct{}

func (p *Panel) uploadContext(ctx context.Context) (context.Context, *panelOperations, error) {
	identity, ok := ctx.Value(verifiedPanelRequest{}).(accessIdentity)
	if !ok || identity.panel != p || !p.isVerifiedAccess(ctx, identity.principal) {
		return p.operationContext(ctx)
	}
	if !accesscheck.AllowsMutation(ctx) {
		return nil, nil, resource.ErrForbidden
	}
	operations := p.operations.Load()
	return panelstore.WithPrefix(ctx, operations.prefix), operations, nil
}

func (p *Panel) authorizeResumableUpload(ctx context.Context, target resource.UploadTarget) (resource.Upload, error) {
	ctx, operations, err := p.uploadContext(ctx)
	if errors.Is(err, ErrOperationUnavailable) {
		return resource.Upload{}, resource.ErrNotFound
	}
	if err != nil {
		return resource.Upload{}, err
	}
	return admincrud.AuthorizeResumableUpload(ctx, operations.resources, target)
}

func (p *Panel) completeRichTextUpload(ctx context.Context, target resource.UploadTarget, receipt string) (string, error) {
	ctx, operations, err := p.operationContext(ctx)
	if err != nil {
		return "", err
	}
	if err := p.verifyUploadActor(ctx); err != nil {
		return "", err
	}
	if runtime := p.accessRuntime(); runtime != nil {
		snapshot, err := runtime.Load(ctx)
		if err != nil {
			return "", err
		}
		decision, err := p.boundAccess(ctx)
		if err != nil {
			return "", err
		}
		if snapshot.Generation != decision.Generation() {
			return "", access.ErrUnavailable
		}
	}
	return admincrud.CompleteRichTextVideo(ctx, operations.resources, target, receipt, true)
}

func (p *Panel) verifyUploadActor(ctx context.Context) error {
	principal, _ := PrincipalFrom(ctx)
	if !p.config.independentAuth || principal.Namespace != panel.AdminNamespace {
		if p.config.Authorize == nil {
			return resource.ErrForbidden
		}
		return nil
	}
	id, err := strconv.ParseInt(principal.Subject, 10, 64)
	if err != nil {
		return resource.ErrForbidden
	}
	account, err := adminauth.Find(ctx, id)
	if db.IsNotFound(err) || err == nil && account.NeedsEmail(p.config.adminSecurity) {
		return resource.ErrForbidden
	}
	return err
}

func (p *Panel) resumableUploadFields() []resource.ResumableUploadField {
	operations := p.operations.Load()
	if operations == nil {
		return nil
	}
	return admincrud.ResumableUploadFields(operations.resources)
}

func (p *Panel) promoteMediaFile(ctx context.Context, target resource.UploadTarget, source, ready string) (bool, error) {
	operations := p.operations.Load()
	if operations == nil || operations.app != config.From(ctx) {
		return false, ErrPanelNotRegistered
	}
	if !db.From(ctx).Within(ctx).InTransaction() {
		return false, errors.New("flint: media promotion requires the host writer transaction")
	}
	store, ok := operations.resources[target.Resource].(interface {
		PromoteMedia(ctx context.Context, target resource.UploadTarget, source, ready string) (bool, error)
	})
	if !ok {
		return false, nil
	}
	return store.PromoteMedia(ctx, target, source, ready)
}

func (p *Panel) managedMediaKey(ctx context.Context, target resource.UploadTarget) (string, error) {
	operations := p.operations.Load()
	if operations == nil || operations.app != config.From(ctx) {
		return "", ErrPanelNotRegistered
	}
	store, ok := operations.resources[target.Resource].(interface {
		ManagedMediaKey(ctx context.Context, target resource.UploadTarget) (string, error)
	})
	if !ok {
		return "", resource.ErrNotFound
	}
	return store.ManagedMediaKey(ctx, target)
}

func (p *Panel) activeMediaKey(ctx context.Context, target resource.UploadTarget) (string, error) {
	operations := p.operations.Load()
	if operations == nil || operations.app != config.From(ctx) {
		return "", ErrPanelNotRegistered
	}
	store, ok := operations.resources[target.Resource].(interface {
		ActiveMediaKey(ctx context.Context, target resource.UploadTarget) (string, error)
	})
	if !ok {
		return "", resource.ErrNotFound
	}
	return store.ActiveMediaKey(ctx, target)
}

// Update applies the supplied fields to a registered model. It applies
// the same scope, edit policy, revision checks and transaction as the web panel.
// A successful move can return an ID without values if the caller cannot read the destination.
func (s RecordService) Update(
	ctx context.Context, key, id string, command resource.UpdateCommand,
) (resource.UpdateOutcome, error) {
	ctx, model, err := s.panel.resourceOperation(ctx, key, s.panel.operationContext)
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

// List returns one page under the resource's read policy and scope.
func (s RecordService) List(ctx context.Context, key string, query resource.Query) (resource.Page, error) {
	ctx, model, err := s.panel.resourceOperation(ctx, key, s.panel.readOperationContext)
	if err != nil {
		return resource.Page{}, err
	}
	return model.List(ctx, query)
}

// Count counts active records under the same list policy and visibility
// predicates as List, without fetching a page. Leave Limit and Offset
// to pagination. Count respects any bounds set by the host's Scope.
func (s RecordService) Count(ctx context.Context, key string) (int, error) {
	ctx, model, err := s.panel.resourceOperation(ctx, key, s.panel.readOperationContext)
	if err != nil {
		return 0, err
	}
	return model.Count(ctx)
}

// Create validates and creates a record using the registered model operation.
// It returns an ID without values if the caller cannot read the result.
func (s RecordService) Create(ctx context.Context, key string, mutation resource.Mutation) (resource.Record, error) {
	ctx, model, err := s.panel.resourceOperation(ctx, key, s.panel.operationContext)
	if err != nil {
		return resource.Record{}, err
	}
	return model.Create(ctx, mutation)
}

// Delete removes an authorized record at the expected revision.
func (s RecordService) Delete(ctx context.Context, key, id, revision string) error {
	ctx, model, err := s.panel.resourceOperation(ctx, key, s.panel.operationContext)
	if err != nil {
		return err
	}
	return model.Delete(ctx, id, revision)
}
