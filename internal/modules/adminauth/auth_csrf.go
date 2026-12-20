package adminauth

import (
	"net/http"
	"net/url"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
)

const (
	GuestAuthNoticeKey = "flint.admin.form_expired"
	GuestAuthNotice    = "The form expired. Try again with the new form."
)

func (h *Handler) guestAuthCSRF(r *web.Request, next web.Next) *web.Response {
	retry := h.guestAuthRetryURL(r.URL.Path)
	if retry != "" && r.Method == http.MethodGet && r.Session().Exists(GuestAuthNoticeKey) {
		response := next(r)
		if response.Status >= http.StatusMultipleChoices && response.Status < http.StatusBadRequest {
			r.Session().Keep(GuestAuthNoticeKey)
		}
		return response
	}
	response := adminauth.CSRF(r, next)
	if retry == "" || !isStaleHTMLForm(r, response) {
		return response
	}
	retry = h.freshAuthFormURL(r, retry)
	if sameOriginFormRequest(r) {
		r.Session().Flash(GuestAuthNoticeKey, true)
		return Redirect(retry)
	}
	props := map[string]any{viewMessage: "Open a fresh form and try again."}
	if retry == h.config.LoginURL {
		props[viewLogin] = true
	} else {
		props[viewContinue] = retry
	}
	return authPage(r, "This form has expired", props, response.Status).WithHeader(adminauth.CSRFMismatchHeader, "1")
}

func (h *Handler) freshAuthFormURL(r *web.Request, retry string) string {
	switch retry {
	case h.config.LoginURL:
		return h.loginAttemptFormURL(h.formAttempt(r).ID)
	case h.authPath("reset"):
		return h.passwordResetFormPath(r)
	case h.authPath("account"):
		_, target := h.accountPresentation(r)
		return target
	case h.authPath("sso"):
		selected, ok := h.selectedSSO(r)
		if !ok {
			return h.config.LoginURL
		}
		var mode ssoForm
		if err := r.BindInto(&mode); err != nil {
			return selected.ssoFormURL("", "", r.URL.Query().Get("fresh") == "1")
		}
		if mode.LinkIntent != "" {
			if intent := selected.activeSSOLink(r, mode.LinkIntent); intent.ID != "" {
				return selected.ssoFormURL("", intent.ID, mode.Fresh == "1")
			}
			return h.authPath("account")
		}
		attempt := h.loadAttempt(r, mode.Attempt).ID
		if mode.Flow == ssoSignInFlow {
			return h.loginAttemptFormURL(attempt)
		}
		return selected.ssoFormURL(attempt, "", mode.Fresh == "1" || r.URL.Query().Get("fresh") == "1")
	}
	return retry
}

func (h *Handler) loginAttemptFormURL(attempt string) string {
	if attempt == "" {
		return h.config.LoginURL
	}
	return h.config.LoginURL + "?" + url.Values{attemptQuery: {attempt}}.Encode()
}

func (h *Handler) guestAuthRetryURL(path string) string {
	switch path {
	case h.config.LoginURL, h.url(adminSetupPath), h.authPath("factor"), h.authPath("forgot"),
		h.authPath("recover"), h.authPath("reset"), h.authPath("sso"), h.authPath("account"):
		return path
	default:
		return ""
	}
}
