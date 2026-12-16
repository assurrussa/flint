package panelweb

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

type Client string

const (
	React     Client = "react"
	Vue       Client = "vue"
	RootPage         = "Flint/Root"
	ErrorPage        = "Flint/Error"
)

func CheckAccess(r *web.Request, permission string, authorize func(*web.Request) error) error {
	if permission != "" {
		decision := accesscheck.From(r.Context())
		if decision == nil {
			return rbac.ErrUnavailable
		}
		if err := decision.Check(r.Context(), permission); err != nil {
			return err
		}
	}
	if authorize != nil {
		return authorize(r)
	}
	return nil
}

func AdmissionStatus(err error) int {
	switch {
	case errors.Is(err, rbac.ErrUnavailable):
		return http.StatusServiceUnavailable
	case errors.Is(err, resource.ErrForbidden), errors.Is(err, rbac.ErrDenied), errors.Is(err, auth.ErrUnauthenticated):
		return http.StatusForbidden
	default:
		return http.StatusServiceUnavailable
	}
}

// VerifiedPrincipal requires a valid identity bound by the caller.
func VerifiedPrincipal(ctx context.Context) (panel.Principal, error) {
	principal, ok := panel.PrincipalFrom(ctx)
	if !ok || !principal.Valid() {
		return panel.Principal{}, auth.ErrUnauthenticated
	}

	return principal, nil
}
