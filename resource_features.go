package flint

import (
	"context"
	"slices"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	admincrud "github.com/assurrussa/flint/internal/modules/crud"
	"github.com/assurrussa/flint/internal/modules/modelfields"
	"github.com/assurrussa/flint/internal/panelregistry"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

// ModelFieldsView is the permission registered for the model field map with Access.
const ModelFieldsView = modelfields.View

type (
	// Wizard uses the create layout's tabs as steps and adds a review before Create.
	Wizard[T any] = laravelmodel.Wizard[T]
	// WizardDrafts enables explicit saving of permitted scalar values for a scoped employee.
	WizardDrafts = laravelmodel.WizardDrafts
	// WizardDraft holds one versioned form draft or a completed revision without values.
	WizardDraft = laravelmodel.WizardDraft
	// WizardStore lets the application load, replace and retire a draft on the business writer.
	WizardStore = laravelmodel.WizardStore

	// ResourceCreated is dispatched via go.laravel.com/event after a create transaction commits.
	ResourceCreated[T any] = resource.Created[T]
	// ResourceUpdated is dispatched via go.laravel.com/event after an update transaction commits.
	ResourceUpdated[T any] = resource.Updated[T]
	// ResourceDeleted is dispatched via go.laravel.com/event after a delete or trash transaction commits.
	ResourceDeleted[T any] = resource.Deleted[T]
	// ResourceRestored is dispatched via go.laravel.com/event after a restore transaction commits.
	ResourceRestored[T any] = resource.Restored[T]
	// RecordActionExecuted is dispatched via go.laravel.com/event after a record action transaction commits.
	RecordActionExecuted[T any] = resource.RecordActionExecuted[T]
	// BatchEdited is dispatched via go.laravel.com/event after an atomic batch edit transaction commits.
	BatchEdited[T any] = resource.BatchEdited[T]

	// ResourcePatch extends an existing model-backed resource registration before compilation.
	// Create one with [ExtendResource] and contribute it through [Module].ResourcePatches.
	ResourcePatch = panelweb.ResourcePatch
	// ResourceExtension describes a type-safe, fail-closed extension to a registered resource.
	ResourceExtension[T any] = panelweb.ResourceExtension[T]
	// ResourceListLink is an immutable selection of rows from a registered resource.
	ResourceListLink = panelweb.ResourceListLink

	// Draft contains the candidate and, on edit, the original model.
	Draft[T any] = laravelmodel.Draft[T]
	// Reaction resolves a field in the parent form or in a repeater row.
	Reaction[T any] = laravelmodel.Reaction[T]
	// Calculation is a server-owned derived value, virtual unless Persist is set.
	Calculation[T, V any] = laravelmodel.Calculation[T, V]
	// Group is a typed collection of inline children owned by one resource.
	Group[T any] = laravelmodel.Group[T]
	// RepeaterSpec configures an inline group before registration.
	RepeaterSpec[T, R any] = laravelmodel.RepeaterSpec[T, R]
)

// Translations maps each additional language to an explicit Laravel model
// column. The first locale uses the existing field and its normal column.
func Translations(column func(field, locale string) string, locales ...string) *resource.TranslationColumns {
	return &resource.TranslationColumns{Column: column, Locales: slices.Clone(locales)}
}

// DescribeBatchEdit returns batch-editable columns, authorized row baselines, and mutation URLs
// for a custom admin page showing rows of the named resource. A nil descriptor with no error
// indicates that batch editing is disabled or no supplied row is editable by the viewer.
func DescribeBatchEdit(
	r *web.Request, resourceKey string, refs []resource.RevisionedID,
) (*resource.BatchEditDescriptor, error) {
	ops, err := verifiedPageOperations(r)
	if err != nil {
		return nil, err
	}
	return admincrud.DescribeBatchEdit(r, ops.resources[resourceKey], refs)
}

// ExtendResource creates a patch for the registered resource key.
// By default startup fails if key is not registered; call Optional on the returned patch to allow absence.
func ExtendResource[T any](key string, configure func(*ResourceExtension[T])) ResourcePatch {
	return panelweb.ExtendResource(key, configure)
}

// ResourceLink declares a list target by its public key. Resolve it with URL
// inside a panel request to use the current base path and destination policy.
func ResourceLink(key string) ResourceListLink {
	return panelweb.ResourceLink(key)
}

func (h *panelHandler) withResourceLinks(r *web.Request) *web.Request {
	ctx := panelweb.WithListLinks(r.Context(), func(key string) (string, laravelmodel.Compiled, error) {
		compiled := h.operations.resources[key]
		dest, ok := h.registry.NavByID[ResourceDestination(key)]
		if !ok || compiled == nil || dest.Path == "" {
			return "", nil, resource.ErrNotFound
		}
		route, ok := h.registry.NavRoutes[dest.Path]
		if !ok || route.Destination != dest.ID {
			return "", nil, resource.ErrNotFound
		}
		if err := panelregistry.DestinationAccess(dest, r, route); err != nil {
			if accesscheck.IsPolicyDenial(err) {
				return "", nil, resource.ErrForbidden
			}
			return "", nil, err
		}
		return PanelURL(r, dest.Path), compiled, nil
	})
	return r.WithContext(ctx)
}

// ModelFields installs an optional read-only diagnostic page. Authorize must
// explicitly permit disclosure of a resource's storage metadata. The ordinary
// CRUD policy grants no such access. With Access, check Can(r, ModelFieldsView).
func ModelFields(authorize func(r *web.Request, resource string) bool) Module {
	return modelfields.New(authorize, func(r *web.Request) map[string]laravelmodel.Compiled {
		p := From(r)
		if p.accessService().Superseded(r.Context()) {
			return nil
		}
		return p.operations.Load().resources
	})
}

// Computed declares a derived field evaluated from the named controls.
func Computed[T, V any](key string, deps []string, fn func(context.Context, Draft[T]) (V, error)) Calculation[T, V] {
	return laravelmodel.Computed(key, deps, fn)
}

// DynamicChoices supplies the options of a dynamic select.
func DynamicChoices[T any](key string, deps []string, fn func(context.Context, Draft[T]) ([]resource.Choice, error)) Reaction[T] {
	return laravelmodel.DynamicChoices(key, deps, fn)
}

// DependentRelation further restricts the existing BelongsTo scope.
func DependentRelation[T, R any](
	key string, deps []string, fn func(context.Context, Draft[T], *model.Builder[R]) *model.Builder[R],
) Reaction[T] {
	return laravelmodel.DependentRelation(key, deps, fn)
}

// Repeater binds a native has_many relation to an editor saved with its parent.
func Repeater[T, R any](key, label string) RepeaterSpec[T, R] {
	return laravelmodel.Repeater[T, R](key, label)
}

// EditSection loads an independent section for a Page loader using this panel
// request's verified principal, resource scope and edit policy.
func EditSection(r *web.Request, resourceKey, id, sectionKey string) (resource.SectionDescriptor, error) {
	ops, err := sectionOperations(r)
	if err != nil {
		return resource.SectionDescriptor{}, err
	}
	return admincrud.EditSection(r, ops.resources[resourceKey], id, sectionKey)
}

// Inline declares an independently saved group for a resource's EditLayout.
func Inline(key, title string, fields ...string) resource.FormSection {
	return resource.FormSection{Key: key, Title: title, Fields: fields, SaveIndependently: true, Inline: true}
}

// EditSections loads the requested independent forms from one authorized row.
// Supply one or more unique section keys. The automatic editor supports
// unconditional fields only. Use EditSection for a manually rendered section.
func EditSections(r *web.Request, resourceKey, id string, keys ...string) (map[string]resource.SectionForm, error) {
	ops, err := sectionOperations(r)
	if err != nil {
		return nil, err
	}
	return admincrud.EditSections(r, ops.resources[resourceKey], id, keys)
}

func sectionOperations(r *web.Request) (*panelOperations, error) {
	ops, err := verifiedPageOperations(r)
	if err != nil {
		return nil, err
	}
	if !accesscheck.AllowsMutation(r) {
		return nil, resource.ErrForbidden
	}
	return ops, nil
}

func verifiedPageOperations(r *web.Request) (*panelOperations, error) {
	if r == nil {
		return nil, resource.ErrForbidden
	}
	identity, ok := r.Context().Value(verifiedPanelRequest{}).(accessIdentity)
	principal, err := verifiedPrincipal(r)
	if err != nil || !ok || identity.panel == nil || identity.principal != principal {
		return nil, resource.ErrForbidden
	}
	ops := identity.panel.operations.Load()
	if ops == nil {
		return nil, ErrPanelNotRegistered
	}
	return ops, nil
}
