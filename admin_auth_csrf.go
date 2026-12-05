package flint

import (
	"net/http"
	"net/url"

	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
)

const (
	guestAuthNoticeKey = "flint.admin.form_expired"
	guestAuthNotice    = "The form expired. Try again with the new form."
)

func (h *panelHandler) guestAuthCSRF(r *web.Request, next web.Next) *web.Response {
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
	retry = h.freshAuthFormURL(r, retry)
	if sameOriginFormRequest(r) {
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

func (h *panelHandler) freshAuthFormURL(r *web.Request, retry string) string {
	switch retry {
	case adminLoginURL:
		return loginAttemptFormURL(h.formAttempt(r).ID)
	case adminauth.PasswordResetPath:
		return passwordResetFormPath(r)
	case authPath("account"):
		_, target := accountPresentation(r)
		return target
	case authPath("sso"):
		var mode ssoForm
		if err := r.BindInto(&mode); err != nil {
			return ssoFormURL("", "", r.URL.Query().Get("fresh") == "1")
		}
		if mode.LinkIntent != "" {
			if intent := activeSSOLink(r, mode.LinkIntent); intent.ID != "" {
				return ssoFormURL("", intent.ID, mode.Fresh == "1")
			}
			return authPath("account")
		}
		attempt := h.loadAttempt(r, mode.Attempt).ID
		if mode.Flow == ssoSignInFlow {
			return loginAttemptFormURL(attempt)
		}
		return ssoFormURL(attempt, "", mode.Fresh == "1" || r.URL.Query().Get("fresh") == "1")
	}
	return retry
}

func loginAttemptFormURL(attempt string) string {
	if attempt == "" {
		return adminLoginURL
	}
	return adminLoginURL + "?" + url.Values{"attempt": {attempt}}.Encode()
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
