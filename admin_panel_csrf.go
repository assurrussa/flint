package flint

import (
	"net/http"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelweb"
)

func isStaleHTMLForm(r *web.Request, response *web.Response) bool {
	return response.Status == 419 && response.Header.Get(adminauth.CSRFMismatchHeader) == "1" &&
		r.Method == http.MethodPost && !r.ExpectsJSON() && !r.IsAJAX() && r.Header.Get("X-Inertia") == "" &&
		r.Prefers("text/plain", "text/html") == "text/html"
}

func panelFormCSRF(r *web.Request, next web.Next) *web.Response {
	response := adminauth.CSRF(r, next)
	if r.Method == http.MethodGet && r.Session().Exists(guestAuthNoticeKey) &&
		response.Status >= http.StatusMultipleChoices && response.Status < http.StatusBadRequest {
		// An expired account session can send this GET onward to sign-in.
		r.Session().Keep(guestAuthNoticeKey)
	}
	if !isStaleHTMLForm(r, response) || r.Header.Get("Sec-Fetch-Site") != "same-origin" {
		return response
	}
	var retry string
	switch r.URL.Path {
	case panelPath + panelweb.ProfilePath:
		retry = panelPath + panelweb.ProfilePath
	case panelPath + "/settings/brand":
		retry = panelPath + panelweb.AppearancePath
	default:
		return response
	}
	r.Session().Flash(guestAuthNoticeKey, true)
	return authRedirect(retry)
}
