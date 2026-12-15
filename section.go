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
	ops, err := verifiedPageOperations(r)
	if err != nil {
		return resource.SectionDescriptor{}, err
	}
	if !accesscheck.AllowsMutation(r) {
		return resource.SectionDescriptor{}, resource.ErrForbidden
	}
	return admincrud.EditSection(r, ops.resources[resourceKey], id, sectionKey)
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
