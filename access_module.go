package flint

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	accessModuleID = "flint.access"
	accessPath     = "/access"
	accessPage     = "Flint/Access"
)

type accessPanelKey struct{}

func withAccessPanel(r *web.Request, p *Panel) *web.Request {
	return r.WithContext(context.WithValue(r.Context(), accessPanelKey{}, p))
}

func accessPanel(ctx context.Context) *Panel {
	p, _ := ctx.Value(accessPanelKey{}).(*Panel)
	return p
}

// Access installs the access management page for a panel with RBAC enabled.
func Access() Module {
	return Module{
		ID:    accessModuleID,
		Pages: []string{accessPage},
		Routes: []Route{
			{Method: http.MethodGet, Path: accessPath, Page: accessPage, Destination: accessModuleID, Handler: readAccess},
			{Method: http.MethodPost, Path: accessPath, Destination: accessModuleID, Handler: changeAccess},
		},
		Navigation: []Navigation{{
			ID: accessModuleID, Title: "Access", Titles: map[string]string{"ru": "Доступ"},
			Path: accessPath, Parent: HomeDestination, Order: 950,
			Authorize: func(r *web.Request) error {
				p := accessPanel(r.Context())
				if p == nil {
					return resource.ErrForbidden
				}

				return p.CanManageAccess(r.Context())
			},
		}},
	}
}

type accessPageData struct {
	Snapshot              AccessSnapshot `json:"snapshot"`
	Permissions           []string       `json:"permissions"`
	RegisteredPermissions []string       `json:"registeredPermissions"`
	Writable              bool           `json:"writable"`
}

func readAccess(r *web.Request) *web.Response {
	p := accessPanel(r.Context())
	if p == nil {
		return web.Abort(http.StatusServiceUnavailable)
	}

	snapshot, err := p.ReadAccess(r.Context())
	if err != nil {
		return accessResponseError(r, err)
	}

	data := accessPageData{
		Snapshot: snapshot, Permissions: p.accessAssignablePermissions(),
		RegisteredPermissions: p.AccessPermissions(), Writable: p.AccessWritable(),
	}
	if r.ExpectsJSON() {
		return web.JSON(data)
	}

	return inertia.Render(accessPage, inertia.Props{"accessData": data})
}

type accessChangeRequest struct {
	AccessChange
	ExpectedGeneration *uint64 `json:"expectedGeneration,string"`
}

func changeAccess(r *web.Request) *web.Response {
	p := accessPanel(r.Context())
	if p == nil {
		return web.Abort(http.StatusServiceUnavailable)
	}

	input, invalid := panelweb.ReadJSON[accessChangeRequest](r)
	if invalid != nil {
		return invalid
	}
	if input.ExpectedGeneration == nil {
		return accessResponseError(r, ErrAccessInvalid)
	}
	input.AccessChange.ExpectedGeneration = *input.ExpectedGeneration

	generation, err := p.ChangeAccess(r.Context(), input.AccessChange)
	if err != nil {
		return accessResponseError(r, err)
	}

	return web.JSON(struct {
		Generation uint64 `json:"generation,string"`
	}{Generation: generation})
}

func accessResponseError(r *web.Request, err error) *web.Response {
	switch {
	case errors.Is(err, auth.ErrUnauthenticated):
		return panelweb.ResponseError(r, http.StatusUnauthorized, "Sign in to continue.")
	case errors.Is(err, ErrAccessDenied), errors.Is(err, resource.ErrForbidden):
		return panelweb.PanelRejection(r, http.StatusForbidden, "Access denied.")
	case errors.Is(err, ErrAccessConflict):
		return panelweb.CodedResponseError(
			r, http.StatusConflict, "access_conflict", "Access changed. Reload the latest state before editing.",
		)
	case errors.Is(err, ErrAccessLastManager):
		return panelweb.CodedResponseError(
			r, http.StatusConflict, "access_last_manager", "At least one global access manager must remain.",
		)
	case errors.Is(err, ErrAccessInvalid):
		return panelweb.CodedResponseError(r, http.StatusUnprocessableEntity, "access_invalid", "Check the submitted fields.")
	case errors.Is(err, ErrAccessReadOnly):
		return panelweb.CodedResponseError(r, http.StatusForbidden, "access_read_only", "The access provider is read-only.")
	case errors.Is(err, ErrAccessUnavailable):
		return web.Abort(http.StatusServiceUnavailable)
	default:
		return web.Fail(err)
	}
}
