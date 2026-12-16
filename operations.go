package flint

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/appearance"
	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/appearance/project"
	"github.com/assurrussa/flint/internal/featuregate"
	"github.com/assurrussa/flint/internal/laravelmodel"
	admincrud "github.com/assurrussa/flint/internal/modules/crud"
	"github.com/assurrussa/flint/internal/modules/inbox"
	"github.com/assurrussa/flint/internal/modules/operations"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbacsql"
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
	mcp                *mcpService
	developer          *developerService
	background         *operations.Service
	inbox              *inbox.Service
	auditLog           bool
	serverUnavailable  atomic.Bool
	serverRuntimes     []func(context.Context, func(context.Context) error) error
	app                *config.Config
	prefix             string
	adminSessionCookie string
	appearance         *project.Service
	searchProviders    []SearchProvider
	resources          map[string]laravelmodel.Compiled
	permissions        map[string]bool
	ownerPermissions   map[string]bool
	access             atomic.Pointer[accessRuntime]
}

func verifiedPrincipal(ctx context.Context) (Principal, error) {
	return panelweb.VerifiedPrincipal(ctx)
}

func (p *Panel) operationContext(ctx context.Context) (context.Context, *panelOperations, error) {
	ctx, operations, _, err := p.operationContextFor(ctx, nil)
	return ctx, operations, err
}

func (p *Panel) operationContextFor(
	ctx context.Context, socket *SocketAccess,
) (context.Context, *panelOperations, AccessObservation, error) {
	if !accesscheck.AllowsMutation(ctx) {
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
	if p.config.Authorize == nil && p.config.access == nil {
		return nil, nil, AccessObservation{}, resource.ErrForbidden
	}
	if operations.app != config.From(ctx) {
		return nil, nil, AccessObservation{}, ErrPanelNotRegistered
	}

	// Nested checks by host policies must use the same freshly loaded decision,
	// including in queue workers where the server's RCU runtime is absent.
	if socket == nil && ctx.Value(operationAccessKey{}) == p {
		if decision, err := p.boundAccess(ctx); err == nil {
			return ctx, operations, decision.admission, nil
		}
	}
	ctx = panelstore.WithPrefix(ctx, operations.prefix)
	if p.config.FeatureScope != nil {
		ctx = featuregate.WithScope(ctx, p.config.FeatureScope)
	}
	if err := p.directHostPolicy(ctx, principal); err != nil {
		return nil, nil, AccessObservation{}, err
	}
	ctx = p.withJournal(ctx, principal, false)
	if p.config.access == nil {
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

// ReadRecord returns the display values of an active record under the list
// policy and scope. Supply the registered application's context and a verified
// Principal. The result omits uploads and does not require edit permission.
// Use ReadRecordForUpdate for editable values and the current revision.
func (p *Panel) ReadRecord(ctx context.Context, key, id string) (resource.RecordDetail, error) {
	ctx, model, err := p.resourceOperation(ctx, key, p.readOperationContext)
	if err != nil {
		return resource.RecordDetail{}, err
	}
	return model.ReadRecord(ctx, id)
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

// AuthorizeResumableUpload resolves the installed field's upload settings
// after applying the same record visibility and update policy as the edit form.
// Call it with a verified panel principal for each transport operation.
func (p *Panel) AuthorizeResumableUpload(ctx context.Context, target resource.UploadTarget) (resource.Upload, error) {
	ctx, store, err := p.resourceOperation(ctx, target.Resource, p.uploadContext)
	if errors.Is(err, ErrOperationUnavailable) {
		return resource.Upload{}, resource.ErrNotFound
	}
	if err != nil {
		return resource.Upload{}, err
	}
	if target.RecordID == "" {
		return resource.Upload{}, resource.ErrNotFound
	}
	for _, field := range store.Definition().Fields {
		if field.Key != target.Field {
			continue
		}
		if video := admincrud.RichTextVideoSettings(p.operations.Load().resources, store, field); video != nil {
			if err := admincrud.AuthorizeRichTextVideo(db.Writer(ctx), p.operations.Load().resources, target, field); err != nil {
				return resource.Upload{}, err
			}
			return *video, nil
		}
		if !field.Update || field.Upload == nil || field.Upload.Mode != resource.TUS {
			continue
		}
		mediaCap, ok := store.(laravelmodel.MediaResource)
		if !ok {
			return resource.Upload{}, resource.ErrNotFound
		}
		if err := mediaCap.AuthorizeUploadRow(db.From(ctx).Writer().Context(ctx), target.RecordID); err != nil {
			return resource.Upload{}, err
		}
		settings := *field.Upload
		settings.MediaTypes = slices.Clone(settings.MediaTypes)
		return settings, nil
	}
	return resource.Upload{}, resource.ErrNotFound
}

// CompleteRichTextUpload runs an explicitly background-safe attachment binding under the verified actor.
func (p *Panel) CompleteRichTextUpload(ctx context.Context, target resource.UploadTarget, receipt string) (string, error) {
	ctx, operations, err := p.operationContext(ctx)
	if err != nil {
		return "", err
	}
	if err := p.verifyUploadActor(ctx); err != nil {
		return "", err
	}
	if runtime := p.accessRuntime(); runtime != nil {
		snapshot, err := runtime.source.Load(ctx)
		if err != nil {
			return "", err
		}
		decision, err := p.boundAccess(ctx)
		if err != nil {
			return "", err
		}
		if snapshot.Generation != decision.view.observation.Generation {
			return "", ErrAccessUnavailable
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
	_, err = adminauth.Find(ctx, id)
	if db.IsNotFound(err) {
		return resource.ErrForbidden
	}
	return err
}

// ResumableUploadFields returns the server-side declarations for editable TUS
// fields after the panel has been registered. No record data is returned.
func (p *Panel) ResumableUploadFields() []resource.ResumableUploadField {
	operations := p.operations.Load()
	if operations == nil {
		return nil
	}
	var fields []resource.ResumableUploadField
	for key, store := range operations.resources {
		for _, field := range store.Definition().Fields {
			if video := admincrud.RichTextVideoSettings(operations.resources, store, field); video != nil {
				fields = append(fields, resource.ResumableUploadField{Resource: key, Field: field.Key, Settings: *video, Inline: true})
				continue
			}
			if !field.Update || field.Upload == nil || field.Upload.Mode != resource.TUS {
				continue
			}
			settings := *field.Upload
			settings.MediaTypes = slices.Clone(settings.MediaTypes)
			fields = append(fields, resource.ResumableUploadField{Resource: key, Field: field.Key, Settings: settings})
		}
	}
	return fields
}

// PromoteMediaFile switches an admitted upload to a ready rendition inside
// the integration's writer transaction. This is a server-only maintenance API.
func (p *Panel) PromoteMediaFile(ctx context.Context, target resource.UploadTarget, source, ready string) (bool, error) {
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

// ManagedMediaKey verifies the stored reference before an integration reclaims
// a superseded source. It is for server-side storage maintenance only.
func (p *Panel) ManagedMediaKey(ctx context.Context, target resource.UploadTarget) (string, error) {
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

// ActiveMediaKey lets a server-side processor stop serving an original once the
// resource has detached it or moved the record to the trash.
func (p *Panel) ActiveMediaKey(ctx context.Context, target resource.UploadTarget) (string, error) {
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

// CountRecords counts active records under the same list policy and visibility
// predicates as ListRecords, without fetching a page. Leave Limit and Offset
// to pagination. CountRecords respects any bounds set by the host's Scope.
func (p *Panel) CountRecords(ctx context.Context, key string) (int, error) {
	ctx, model, err := p.resourceOperation(ctx, key, p.readOperationContext)
	if err != nil {
		return 0, err
	}
	return model.Count(ctx)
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

// RunRecordAction applies a declared row action at the expected revision.
// The host supplies the actor. The action computes its own changes under lock.
func (p *Panel) RunRecordAction(ctx context.Context, key, id, action, revision string) error {
	ctx, model, err := p.resourceOperation(ctx, key, p.operationContext)
	if err != nil {
		return err
	}
	actions, ok := model.(laravelmodel.ActionExecutable)
	if !ok {
		return ErrOperationUnavailable
	}
	_, err = actions.RunAction(ctx, id, action, revision)
	return err
}

// DeleteRecord removes an authorized record at the expected revision.
func (p *Panel) DeleteRecord(ctx context.Context, key, id, revision string) error {
	ctx, model, err := p.resourceOperation(ctx, key, p.operationContext)
	if err != nil {
		return err
	}
	return model.Delete(ctx, id, revision)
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
