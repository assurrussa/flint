package flint

import (
	"net/http"

	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
)

const (
	guestAuthNoticeKey = "flint.admin.form_expired"
	guestAuthNotice    = "The form expired. Try again with the new form."
)

func guestAuthCSRF(r *web.Request, next web.Next) *web.Response {
	retry := guestAuthRetryURL(r.URL.Path)
	if retry != "" && r.Method == http.MethodGet && r.Session().Exists(guestAuthNoticeKey) {
		response := next(view.Share(r, "flintGuestAuthNotice", guestAuthNotice))
		if response.Status >= http.StatusMultipleChoices && response.Status < http.StatusBadRequest {
			r.Session().Keep(guestAuthNoticeKey)
		}
		return response
	}
	response := adminauth.CSRF(r, next)
	if retry == "" || !isStaleHTMLForm(r, response) {
		return response
	}
	if retry == adminauth.PasswordResetPath {
		retry = passwordResetFormPath(r)
	}
	if retry == authPath("account") {
		_, retry = accountPresentation(r)
	}
	if retry == authPath("sso") {
		var mode struct {
			Fresh string `json:"fresh"`
		}
		if r.URL.Query().Get("fresh") == "1" || (r.BindInto(&mode) == nil && mode.Fresh == "1") {
			retry = ssoFormURL("", true)
		}
	}
	if r.Header.Get("Sec-Fetch-Site") == "same-origin" {
		r.Session().Flash(guestAuthNoticeKey, true)
		return authRedirect(retry)
	}
	props := map[string]any{viewMessage: "Open a fresh form and try again."}
	if retry == adminLoginURL {
		props[viewLogin] = true
	} else {
		props[viewContinue] = retry
	}
	return authPage("This form has expired", props, response.Status).WithHeader(adminauth.CSRFMismatchHeader, "1")
}

func guestAuthRetryURL(path string) string {
	switch path {
	case adminLoginURL, panelPath + adminSetupPath, authPath("factor"), authPath("forgot"),
		authPath("recover"), authPath("reset"), authPath("sso"), authPath("account"):
		return path
	default:
		return ""
	}
}
