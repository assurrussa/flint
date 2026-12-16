package flint

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
)

// Failure describes the server error offered to Config.DiagnoseError. Operation
// uses the registered route pattern and HTTP method, without path values or query data.
type Failure = panelweb.Failure

// Diagnostic is the browser-safe code and reason approved by the host.
// Both are required to expose the diagnostic.
type Diagnostic = panelweb.Diagnostic

func (h *panelHandler) serverFailure(r *web.Request, failed *web.Response, authorized bool) *web.Response {
	handler := panelweb.FailureHandler{
		HomeURL: h.config.HomeURL, Inertia: h.inertiaMiddleware(), DiagnoseError: h.config.DiagnoseError,
	}
	return handler.ServerFailure(r, failed, authorized)
}
