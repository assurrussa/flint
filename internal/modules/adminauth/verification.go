package adminauth

import (
	"errors"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
)

const (
	sendCodeAction  = "send"
	emailPendingKey = "flint.admin.pending_email"
)

type emailPending struct {
	Account       adminauth.Account
	Attempt       loginAttempt
	MFA, Remember bool
	Expires       int64
}

func (h *Handler) verificationForm(r *web.Request, message string, status int) *web.Response {
	return authPage(r, "Verify your email address", map[string]any{
		"Factor": true, "EmailCode": true, viewAction: h.authPath("verify-email"), viewMessage: message, viewLogin: true,
	}, status)
}

func pendingEmail(r *web.Request) (emailPending, bool) {
	p, ok := r.Session().Value[emailPending](emailPendingKey)
	return p, ok && p.Account.ID > 0 && p.Expires > date.Now(r).Unix()
}

func (h *Handler) verifyEmailPage(r *web.Request) *web.Response {
	if _, ok := pendingEmail(r); !ok {
		return Redirect(h.config.LoginURL)
	}
	return h.verificationForm(r, "Request an email code to finish signing in.", http.StatusOK)
}

func (h *Handler) verifyEmailSubmit(r *web.Request) *web.Response {
	p, ok := pendingEmail(r)
	if !ok {
		return Redirect(h.config.LoginURL)
	}
	var f securityForm
	if err := r.BindInto(&f); err != nil {
		return authFailure(r, adminauth.ErrInvalid)
	}
	s := h.config.Security
	ctx := r.Context()
	a, err := adminauth.Find(ctx, p.Account.ID)
	if err != nil {
		return authFailure(r, err)
	}
	if a != p.Account || !a.NeedsEmail(s) {
		return Redirect(h.config.LoginURL)
	}
	if f.Action == sendCodeAction {
		err = adminauth.RequestVerification(ctx, s, a)
		if errors.Is(err, adminauth.ErrSendLimited) {
			return h.verificationForm(r, "Wait before requesting another code.", http.StatusTooManyRequests)
		}
		if err != nil {
			return authFailure(r, err)
		}
		return h.verificationForm(r, "Code requested. Check your email.", http.StatusOK)
	}
	if f.Action != factorConfirmAction {
		return authFailure(r, adminauth.ErrInvalid)
	}
	valid, err := validateSSOSession(r, h.config.Providers, s.MFA, a.ID)
	if err != nil {
		return authFailure(r, err)
	}
	if !valid {
		return Redirect(h.config.LoginURL)
	}
	if !p.MFA {
		required, err := needsAdminSessionMFA(r, s, a.ID)
		if err != nil {
			return authFailure(r, err)
		}
		if required {
			return Redirect(h.config.LoginURL)
		}
	}
	if err := adminauth.VerifyCurrentEmail(ctx, s, a, f.Code); err != nil {
		if adminauth.IsDenied(err) {
			return h.verificationForm(r, "Check the verification code and try again.", http.StatusUnprocessableEntity)
		}
		return authFailure(r, err)
	}
	a.SecurityVersion++
	a.VerifiedEmail = a.Email
	binding, external := r.Session().Value[ssoSession](ssoSessionKey)
	target := h.finishLogin(r, a, p.MFA, p.Remember, p.Attempt)
	if external {
		r.Session().Put(ssoSessionKey, binding)
	}
	return Redirect(target)
}
