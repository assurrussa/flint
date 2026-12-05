package flint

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

func enhancedSignInRequired(r *web.Request) *web.Response {
	if r.Header.Get(adminauth.SessionBindingHeader) == "" ||
		r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return nil
	}
	return panelweb.ResponseError(r, http.StatusUnauthorized, "Sign in to continue.").
		WithHeader(adminauth.CSRFRecoveryHeader, "session-changed")
}

func panelFormCSRF(r *web.Request, next web.Next) *web.Response {
	response := adminauth.CSRF(r, next)
	if r.Method == http.MethodGet && r.Session().Exists(guestAuthNoticeKey) &&
		response.Status >= http.StatusMultipleChoices && response.Status < http.StatusBadRequest {
		// An expired account session can send this GET onward to sign-in.
		r.Session().Keep(guestAuthNoticeKey)
	}
	if !isStaleHTMLForm(r, response) || !sameOriginFormRequest(r) {
		return response
	}
	var retry string
	switch r.URL.Path {
	case PanelURL(r, panelweb.ProfilePath):
		retry = PanelURL(r, panelweb.ProfilePath)
	case PanelURL(r, "/settings/brand"):
		retry = PanelURL(r, panelweb.AppearancePath)
	default:
		return response
	}
	r.Session().Flash(guestAuthNoticeKey, true)
	return authRedirect(retry)
}
