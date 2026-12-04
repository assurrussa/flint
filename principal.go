package flint

import (
	"context"
	"errors"
	"net/http"
	"runtime/debug"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panel"
)

// Principal identifies a stable panel account through Namespace and Subject.
type Principal = panel.Principal

// PrincipalFrom returns the panel account associated with ctx, when present.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	return panel.PrincipalFrom(ctx)
}

// WithPrincipal associates an already verified account with ctx. It carries
// identity for server code and does not grant access to any operation.
func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return panel.WithPrincipal(ctx, principal)
}

func (h *panelHandler) resolvePrincipal(r *web.Request) (resolved Principal, admitted bool, resolveErr error) {
	if h.config.IndependentAuth {
		return independentPrincipal(r, h.config.AdminSecurity, h.config.AdminSSO)
	}
	if h.config.ResolvePrincipal == nil {
		if id := auth.ID(r); id != "" {
			return Principal{Namespace: panel.LaravelNamespace, Subject: id}, true, nil
		}

		if h.config.Access != nil {
			return Principal{}, false, nil
		}

		// A host can authorize a stateless panel without a Laravel account.
		return Principal{}, true, nil
	}

	defer func() {
		if value := recover(); value != nil {
			if cause, ok := value.(error); ok && errors.Is(cause, http.ErrAbortHandler) {
				panic(http.ErrAbortHandler)
			}
			resolveErr = &web.PanicError{Value: value, Stack: debug.Stack()}
		}
	}()

	principal, present, err := h.config.ResolvePrincipal(r)
	if err != nil {
		return Principal{}, false, err
	}
	if !present {
		return Principal{}, false, nil
	}
	if !principal.ValidExternal() {
		return Principal{}, false, errors.New("flint: panel resolver returned an invalid principal")
	}

	return principal, true, nil
}

// Report the original fault while leaving the browser response to Flint.
func principalFailure(r *web.Request, err error) *web.Response {
	r.Report(&web.Error{Status: http.StatusInternalServerError, Err: err})
	return web.Text(http.StatusText(http.StatusInternalServerError)).WithStatus(http.StatusInternalServerError)
}

// identityFailureRequest lets Inertia render the failure with the current
// bundle version even when the failing visit carries an older version.
func (h *panelHandler) identityFailureRequest(r *web.Request) *web.Request {
	if r.Header.Get("X-Inertia") == "" {
		return r
	}

	request := r.Clone(r.Context())
	request.Header.Set("X-Inertia-Version", h.version)
	return r.WithHTTP(request)
}
