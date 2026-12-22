package flint

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	admincrud "github.com/assurrussa/flint/internal/modules/crud"
	"github.com/assurrussa/flint/resource"
)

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
