package adminauth

import (
	"net/http"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelweb"
)

func isStaleHTMLForm(r *web.Request, response *web.Response) bool {
	return response.Status == 419 && response.Header.Get(adminauth.CSRFMismatchHeader) == "1" &&
		response.Header.Get(adminauth.CSRFRecoveryHeader) == "" &&
		r.Method == http.MethodPost && !r.ExpectsJSON() && !r.IsAJAX() && r.Header.Get("X-Inertia") == "" &&
		r.Prefers("text/plain", "text/html") == "text/html"
}

func sameOriginFormRequest(r *web.Request) bool {
	return r.Header.Get("Sec-Fetch-Site") == "same-origin"
}

func EnhancedSignInRequired(r *web.Request) *web.Response {
	if r.Header.Get(adminauth.SessionBindingHeader) == "" ||
		r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return nil
	}
	return panelweb.ResponseError(r, http.StatusUnauthorized, "Sign in to continue.").
		WithHeader(adminauth.CSRFRecoveryHeader, "session-changed")
}

func PanelFormCSRF(r *web.Request, next web.Next) *web.Response {
	response := adminauth.CSRF(r, next)
	if r.Method == http.MethodGet && r.Session().Exists(GuestAuthNoticeKey) &&
		response.Status >= http.StatusMultipleChoices && response.Status < http.StatusBadRequest {
		// An expired account session can send this GET onward to sign-in.
		r.Session().Keep(GuestAuthNoticeKey)
	}
	if !isStaleHTMLForm(r, response) || !sameOriginFormRequest(r) {
		return response
	}
	var retry string
	switch r.URL.Path {
	case panelweb.URL(panelweb.BasePath(r.Context()), panelweb.ProfilePath):
		retry = panelweb.URL(panelweb.BasePath(r.Context()), panelweb.ProfilePath)
	case panelweb.URL(panelweb.BasePath(r.Context()), "/settings/brand"):
		retry = panelweb.URL(panelweb.BasePath(r.Context()), panelweb.AppearancePath)
	default:
		return response
	}
	r.Session().Flash(GuestAuthNoticeKey, true)
	return Redirect(retry)
}
