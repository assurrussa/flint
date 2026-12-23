package flint

import (
	"log/slog"
	"net/http"

	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	modadminauth "github.com/assurrussa/flint/internal/modules/adminauth"
	"github.com/assurrussa/flint/internal/panelweb"
)

type (
	// Failure describes the server error offered to Config.DiagnoseError. Operation
	// uses the registered route pattern and HTTP method, without path values or query data.
	Failure = panelweb.Failure
	// Diagnostic is the browser-safe code and reason approved by the host.
	// Both are required to expose the diagnostic.
	Diagnostic = panelweb.Diagnostic
)

func (h *panelHandler) serverFailure(r *web.Request, failed *web.Response, authorized bool) *web.Response {
	handler := panelweb.FailureHandler{
		HomeURL: h.config.HomeURL, Inertia: h.inertiaMiddleware(), DiagnoseError: h.config.DiagnoseError,
	}
	return handler.ServerFailure(r, failed, authorized)
}

func (h *panelHandler) ssoFailure(r *web.Request) *web.Response {
	// The SDK folds pending refreshes and other verification failures into
	// one public error. Never log the provider error, URL, body or proof.
	slog.WarnContext(r, "Flint SSO verification unavailable",
		"reason", "sso_unavailable", "status", http.StatusServiceUnavailable,
		"requestId", r.ID(), "method", r.Method, "route", r.Route().Name,
		"requestCanceled", r.Context().Err() != nil)
	var retry string
	if adminauth.ForegroundNavigation(r) {
		retry = h.admin.Target(r.URL.RequestURI())
	}
	handler := panelweb.FailureHandler{HomeURL: h.config.HomeURL, Inertia: h.inertiaMiddleware()}
	// Keep native history protection while the error page renders with
	// the session detached. No credentials are included in the page props.
	binding := adminauth.DocumentSessionBinding(r)
	r = panelweb.WithNoticeLocale(r, modadminauth.GuestLanguage(r))
	r = view.Share(h.identityFailureRequest(r), "flintSessionBinding", func() string { return binding })
	res := handler.SSOFailure(r, h.admin.LoginReturningTo(retry), retry)
	// Only rejection before dispatch proves that the write did not run.
	// A GET after a successful mutation can also fail its identity check.
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		res.WithHeader("X-Flint-Auth-Rejected", "sso-unavailable")
	}
	return res
}
