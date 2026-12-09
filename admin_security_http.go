package flint

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelweb"
)

const (
	pendingKey          = "flint.admin.pending"
	resetTokenKey       = "flint.admin.reset_token"
	factorEnrollMode    = "enroll"
	factorLoginMode     = "login"
	viewContinue        = "Continue"
	viewManualCodeURL   = "ManualCodeURL"
	accountSecurityPage = "Flint/Settings/Security"
	accountSectionName  = "account"
	securitySectionName = "security"
)

type pendingFactor struct {
	Remember                               bool
	ReturnAttempt                          loginAttempt
	Account                                adminauth.Account
	ID, Mode, Kind, Secret, RecoveryDigest string
	Expires                                int64
}

type securityForm struct {
	Action   string `json:"action"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Confirm  string `json:"confirm"`
	Current  string `json:"current"`
	Code     string `json:"code"`
	Kind     string `json:"kind"`
	Token    string `json:"token"`
}

func (h *panelHandler) authPath(path string) string { return h.url("/auth/" + path) }

func authRedirect(target string) *web.Response {
	return web.Redirect(target).WithStatus(http.StatusSeeOther)
}

func authFailure(r *web.Request, err error) *web.Response {
	status, message := http.StatusUnprocessableEntity, "Check your details and start again."
	if errors.Is(err, adminauth.ErrSendLimited) {
		status, message = http.StatusTooManyRequests, "Wait before requesting another code."
	} else if !adminauth.IsDenied(err) {
		r.Report(errors.New("flint admin security operation failed"))
		status, message = http.StatusServiceUnavailable, "The security service is temporarily unavailable."
	}
	return authPage(r, "Request could not be completed", map[string]any{viewMessage: message}, status)
}

func authPage(r *web.Request, title string, props map[string]any, status int) *web.Response {
	props["Title"] = title
	return guestAuthPage(r, "flint::security", props, title, status, false)
}

func (h *panelHandler) registerAdminSecurity(group *routing.Router) {
	if h.config.AdminSecurity.MFAOn() || h.config.AdminSecurity.RecoveryToken != "" {
		h.securityRoute(group, "factor", h.factorPage, h.factorSubmit)
	}
	h.securityRoute(group, "account", h.accountPage, h.accountSubmit)
	if h.config.AdminSecurity.Mail != nil {
		h.securityRoute(group, "forgot", h.forgotPage, h.forgotSubmit)
		h.securityRoute(group, "reset", h.resetPage, h.resetSubmit)
	}
	if h.config.AdminSecurity.RecoveryToken != "" {
		h.securityRoute(group, "recover", h.recoveryPage, h.recoverySubmit)
	}
}

func (h *panelHandler) securityRoute(group *routing.Router, path string, get, post func(*web.Request) *web.Response) {
	group.Get("/auth/"+path, get).Name("flint.admin.auth." + path)
	group.Post("/auth/"+path, post).Middleware(middleware.ThrottlePerMinute(8).WithBucket("flint.admin." + path)).
		Name("flint.admin.auth." + path + ".submit")
}

func startPending(r *web.Request, a adminauth.Account, mode string) (pendingFactor, error) {
	id, err := adminauth.BeginFactor(r.Context(), a)
	if err != nil {
		return pendingFactor{}, err
	}
	r.Session().Invalidate()
	return pendingFactor{Account: a, ID: id, Mode: mode, Expires: date.Now(r).Add(adminauth.PendingLifetime).Unix()}, nil
}

func pendingFrom(r *web.Request) (pendingFactor, bool) {
	p, ok := r.Session().Value[pendingFactor](pendingKey)
	return p, ok && p.Account.ID > 0 && p.Expires > date.Now(r).Unix()
}

func (h *panelHandler) factorPage(r *web.Request) *web.Response {
	p, ok := pendingFrom(r)
	if !ok {
		return authRedirect(h.config.LoginURL)
	}
	return h.renderFactor(r, p, "", http.StatusOK)
}

func (h *panelHandler) renderFactor(r *web.Request, p pendingFactor, message string, status int) *web.Response {
	emailEnabled := h.config.AdminSecurity.EmailFactor
	props := map[string]any{
		"Factor": true, "Kind": p.Kind, "ShowEmail": emailEnabled && p.RecoveryDigest == "",
		"SelectFactor": p.Kind == "", "Secret": p.Secret, viewAction: h.authPath("factor"),
		"EmailCode": p.Kind == adminauth.FactorEmail && emailEnabled, "Mode": p.Mode, viewLogin: true,
		"RecoveryOnly": p.Mode == factorLoginMode && p.Kind == adminauth.FactorEmail && !emailEnabled, viewMessage: message,
	}
	if p.Mode == factorEnrollMode && p.Kind == adminauth.FactorTOTP && p.Secret != "" {
		props["SetupQR"] = totpSetupQR(p.Account.Email, p.Secret)
	}
	return authPage(r, "Two-step verification", props, status)
}

func (h *panelHandler) factorFailure(r *web.Request, p pendingFactor, err error) *web.Response {
	if errors.Is(err, adminauth.ErrExpired) {
		r.Session().Invalidate()
		return authPage(r, "Verification expired", map[string]any{
			viewMessage: "Start again to request a new verification.", viewLogin: true,
		}, http.StatusUnprocessableEntity)
	}
	if !adminauth.IsDenied(err) {
		return authFailure(r, err)
	}
	p.Secret = ""
	return h.renderFactor(r, p, "Check the verification code and try again.", http.StatusUnprocessableEntity)
}

func (h *panelHandler) factorSubmit(r *web.Request) *web.Response {
	p, ok := pendingFrom(r)
	if !ok {
		return authRedirect(h.config.LoginURL)
	}
	var form securityForm
	if err := r.BindInto(&form); err != nil {
		return authFailure(r, adminauth.ErrInvalid)
	}
	s := h.config.AdminSecurity
	ctx := r.Context()
	if form.Action == "setup" && p.Kind == "" {
		if err := selectAdminFactor(s, &p, form.Kind); err != nil {
			return authFailure(r, err)
		}
		r.Session().Put(pendingKey, p)
		return authRedirect(h.authPath("factor"))
	}
	if form.Action == "send" && p.Kind == adminauth.FactorEmail && s.EmailFactor {
		if err := adminauth.IssueCode(ctx, s, p.Account, p.ID, "factor", p.Account.Email); err != nil {
			return authFailure(r, err)
		}
		return authRedirect(h.authPath("factor"))
	}
	if form.Action != "confirm" || p.Kind == "" {
		return authFailure(r, adminauth.ErrInvalid)
	}
	if p.Mode == factorLoginMode {
		if err := adminauth.CompleteLogin(ctx, p.Account, s, p.ID, form.Code); err != nil {
			return h.factorFailure(r, p, err)
		}
		return authRedirect(h.finishLogin(r, p.Account, true, p.Remember, p.ReturnAttempt))
	}
	codes, err := adminauth.CompleteFactor(ctx, s, p.Account, p.ID, p.Kind, p.Secret, form.Code, p.RecoveryDigest)
	if err != nil {
		return h.factorFailure(r, p, err)
	}
	p.Account.SecurityVersion++
	target := h.config.LoginURL
	if p.RecoveryDigest == "" {
		target = h.finishLogin(r, p.Account, true, p.Remember, p.ReturnAttempt)
	} else {
		r.Session().Invalidate()
	}
	return authPage(r, "Save your recovery codes", map[string]any{
		"Codes": codes, viewContinue: target,
	}, http.StatusOK)
}

func selectAdminFactor(s adminauth.Settings, p *pendingFactor, kind string) error {
	if p.RecoveryDigest != "" && kind != adminauth.FactorTOTP {
		return adminauth.ErrInvalid
	}
	if p.RecoveryDigest == "" {
		if err := adminauth.ValidateFactorKind(s, kind); err != nil {
			return adminauth.ErrInvalid
		}
	}
	p.Kind = kind
	if kind == adminauth.FactorTOTP {
		p.Secret = adminauth.NewTOTP()
	}
	return nil
}

func (h *panelHandler) accountPage(r *web.Request) *web.Response {
	r, a, ok, err := h.securityAccount(r)
	if err != nil {
		status := adminAdmissionStatus(err)
		if status == http.StatusForbidden && h.firstReturn(r) {
			return authRedirect(h.url("/"))
		}
		return web.Abort(status)
	}
	if !ok {
		return authRedirect(h.loginReturningTo(r.URL.RequestURI()))
	}
	h.firstReturn(r)
	return h.renderAccount(r, a, "", http.StatusOK)
}

func (h *panelHandler) renderAccount(r *web.Request, a adminauth.Account, message string, status int) *web.Response {
	s := h.config.AdminSecurity
	target, err := adminauth.PendingEmailChange(r.Context(), s, a)
	if err != nil {
		return authFailure(r, err)
	}
	factor, err := accountFactorControls(r, s, a.ID)
	if err != nil {
		return authFailure(r, err)
	}
	linked := false
	if h.config.AdminSSO != nil {
		linked, err = adminauth.LinkedSSO(r.Context(), a.ID)
		if err != nil {
			return authFailure(r, err)
		}
	}
	section, action := h.accountPresentation(r)
	props := map[string]any{
		"Email": a.Email, viewAction: action, "Section": section, "FactorControls": factor,
		"Mail": s.Mail != nil, "LocalLoginURL": h.config.LoginURL, viewContinue: h.url("/"),
		"PendingEmail": target, viewMessage: message,
		"HasSSO": h.config.AdminSSO != nil, "SSOLinked": linked,
	}
	page := web.Handler(func(pageRequest *web.Request) *web.Response {
		language := panelweb.NoticeLocale(pageRequest)
		pageRequest = view.Share(pageRequest, "flintTranslate", func(text string) string { return authText(language, text) })
		accountHTML, err := view.Render(pageRequest, "flint::security-account", props)
		if err != nil {
			return authFailure(pageRequest, err)
		}
		items, _ := panelweb.RequestSettings(pageRequest)
		return inertia.Render(accountSecurityPage, inertia.Props{
			"accountHTML": string(accountHTML), "accountSection": section, settingsItemsProp: items,
		}).WithStatus(status)
	})
	return h.render(r, page.Respond, true)
}

type accountFactorView struct {
	Status, CodeLabel                                   string
	Locked, CanConfigure, Replace, CanDisable, SendCode bool
}

func accountFactorControls(r *web.Request, settings adminauth.Settings, id int64) (accountFactorView, error) {
	if !settings.MFAOn() {
		return accountFactorView{Status: "Two-step verification is disabled for this project."}, nil
	}
	factor, err := adminauth.ReadFactor(r.Context(), id)
	if err != nil {
		return accountFactorView{}, err
	}
	if !factor.NeedsVerification(settings) {
		return accountFactorView{Status: "Two-step verification is not set up.", CanConfigure: true}, nil
	}
	if factor.Kind == "" {
		return accountFactorView{Status: "Sign in with your password to set up two-step verification.", Locked: true}, nil
	}
	out := accountFactorView{
		Status: "Two-step verification is enabled.", CodeLabel: "Verification or recovery code",
		CanConfigure: true, Replace: true, CanDisable: settings.MFA == MFAOptional,
		SendCode: factor.Kind == adminauth.FactorEmail && settings.EmailFactor,
	}
	if factor.Kind == adminauth.FactorEmail && !settings.EmailFactor {
		out.CodeLabel = "Recovery code"
		out.Status = "Email verification is unavailable. Use a recovery code to manage two-step verification."
	}
	return out, nil
}

func (h *panelHandler) accountPresentation(r *web.Request) (section, action string) {
	base := h.authPath("account")
	section = r.URL.Query().Get("section")
	if section != accountSectionName && section != securitySectionName {
		return "", base
	}
	return section, base + "?section=" + section
}

func (h *panelHandler) accountSubmit(r *web.Request) *web.Response {
	s := h.config.AdminSecurity
	r, a, ok, err := h.securityAccount(r)
	if err != nil {
		return web.Abort(adminAdmissionStatus(err))
	}
	if !ok {
		if response := enhancedSignInRequired(r); response != nil {
			return response
		}
		return authRedirect(h.config.LoginURL)
	}
	var form securityForm
	if err := r.BindInto(&form); err != nil {
		return h.accountFailure(r, a, adminauth.ErrInvalid)
	}
	ctx := r.Context()
	switch form.Action {
	case "link_sso":
		if h.config.AdminSSO == nil {
			return web.Abort(http.StatusNotFound)
		}
		return h.startSSOLink(r, a, form)
	case "unlink_sso":
		if h.config.AdminSSO == nil {
			return web.Abort(http.StatusNotFound)
		}
		err = adminauth.UnlinkSSO(ctx, s, a, form.Current, form.Code)
	case "password":
		if form.Password != form.Confirm {
			return h.accountFailure(r, a, adminauth.ErrInvalid)
		}
		err = adminauth.ChangePassword(ctx, s, a, form.Current, form.Password, form.Code, false)
	case "email":
		err = adminauth.StartEmailChange(ctx, s, a, form.Current, form.Code, form.Email)
		if err == nil {
			_, target := h.accountPresentation(r)
			return authRedirect(target + "#confirm-email")
		}
	case "confirm_email":
		err = adminauth.ConfirmEmailChange(ctx, s, a, form.Code)
		if adminauth.IsDenied(err) {
			return h.renderAccount(r, a, "The address or code could not be confirmed.", http.StatusUnprocessableEntity)
		}
	case "send_reauth":
		err = adminauth.BeginReauth(ctx, s, a, form.Current)
		if err == nil {
			_, target := h.accountPresentation(r)
			return authRedirect(target)
		}
	case "setup_factor":
		if !s.MFAOn() {
			return h.accountFailure(r, a, adminauth.ErrUnavailable)
		}
		var id string
		id, err = adminauth.BeginMFAChange(ctx, s, a, form.Current, form.Code)
		if err == nil {
			r.Session().Invalidate()
			r.Session().Put(pendingKey, pendingFactor{
				Account: a, ID: id, Mode: factorEnrollMode, Expires: date.Now(r).Add(adminauth.PendingLifetime).Unix(),
			})
			return authRedirect(h.authPath("factor"))
		}
	case "disable_factor":
		err = adminauth.DisableFactor(ctx, s, a, form.Current, form.Code)
	default:
		err = adminauth.ErrInvalid
	}
	if err != nil {
		return h.accountFailure(r, a, err)
	}
	r.Session().Invalidate()
	return authRedirect(h.config.LoginURL)
}

func (h *panelHandler) accountFailure(r *web.Request, a adminauth.Account, err error) *web.Response {
	if adminauth.IsDenied(err) {
		return h.renderAccount(r, a, "Check your details and try again.", http.StatusUnprocessableEntity)
	}
	return authFailure(r, err)
}

func (h *panelHandler) forgotPage(r *web.Request) *web.Response {
	return authPage(r, "Reset your password", map[string]any{
		"Forgot": true, viewAction: h.authPath("forgot"), viewLogin: true,
		viewManualCodeURL: h.authPath("reset") + "?manual=1",
	}, http.StatusOK)
}

func (h *panelHandler) forgotSubmit(r *web.Request) *web.Response {
	var form securityForm
	if err := r.BindInto(&form); err == nil {
		a, err := adminauth.FindEmail(r.Context(), form.Email)
		if err == nil {
			err = adminauth.BeginReset(r.Context(), h.config.AdminSecurity, a)
		}
		if err != nil && !adminauth.IsDenied(err) {
			r.Report(errors.New("flint password reset request was unavailable"))
		}
	}
	return authPage(r, "Check your email", map[string]any{
		viewMessage:       "If the account is eligible, an email with a reset link and code will be sent.",
		viewLogin:         true,
		viewManualCodeURL: h.authPath("reset") + "?manual=1",
	}, http.StatusAccepted)
}

func (h *panelHandler) passwordResetFormPath(r *web.Request) string {
	if r.URL.Query().Get("manual") == "1" {
		return h.authPath("reset") + "?manual=1"
	}
	return h.authPath("reset")
}

func (h *panelHandler) resetPage(r *web.Request) *web.Response {
	action := h.passwordResetFormPath(r)
	return h.renderReset(r, action, action == h.authPath("reset") && r.Session().Exists(resetTokenKey), "", http.StatusOK)
}

func (h *panelHandler) renderReset(r *web.Request, action string, hasToken bool, message string, status int) *web.Response {
	props := map[string]any{
		"Reset": true, viewAction: action, "HasResetToken": hasToken, viewLogin: true, viewMessage: message,
	}
	if action == h.authPath("reset") {
		props[viewManualCodeURL] = h.authPath("reset") + "?manual=1"
	}
	return authPage(r, "Choose a new password", props, status)
}

func (h *panelHandler) resetSubmit(r *web.Request) *web.Response {
	var form securityForm
	if err := r.BindInto(&form); err != nil {
		return authFailure(r, adminauth.ErrInvalid)
	}
	action := h.passwordResetFormPath(r)
	token := strings.TrimSpace(form.Token)
	if token == "" && action == h.authPath("reset") {
		token, _ = r.Session().Value[string](resetTokenKey)
	}
	if len(token) != 52 {
		return h.renderReset(r, action, false, "Enter the reset code from your email.", http.StatusUnprocessableEntity)
	}
	if form.Password != form.Confirm || !adminauth.ValidPassword(form.Password) {
		r.Session().Put(resetTokenKey, token)
		message := "Use at least 12 characters and at most 72 bytes."
		if form.Password != form.Confirm {
			message = "Passwords do not match."
		}
		return h.renderReset(r, h.authPath("reset"), true, message, http.StatusUnprocessableEntity)
	}
	err := adminauth.CompleteReset(r.Context(), h.config.AdminSecurity, token, form.Password)
	if adminauth.IsDenied(err) {
		r.Session().Forget(resetTokenKey)
		return h.renderReset(r, action, false, "The reset code has expired or is incorrect.", http.StatusUnprocessableEntity)
	}
	if err != nil {
		return authFailure(r, err)
	}
	r.Session().Invalidate()
	return authRedirect(h.config.LoginURL)
}

func (h *panelHandler) recoveryAvailable(r *web.Request) bool {
	s := h.config.AdminSecurity
	if s.RecoveryToken == "" {
		return false
	}
	used, err := adminauth.ConfiguredRecoveryUsed(r.Context(), s)
	return err == nil && !used
}

func (h *panelHandler) recoveryPage(r *web.Request) *web.Response {
	if !h.recoveryAvailable(r) {
		return web.Abort(http.StatusNotFound)
	}
	return authPage(r, "Recover administrator access", map[string]any{
		"Recover": true, viewAction: h.authPath("recover"), viewLogin: true,
	}, http.StatusOK)
}

func (h *panelHandler) recoverySubmit(r *web.Request) *web.Response {
	var form securityForm
	if err := r.BindInto(&form); err != nil {
		return authFailure(r, adminauth.ErrInvalid)
	}
	a, err := adminauth.FindEmail(r.Context(), form.Email)
	if err != nil {
		return authFailure(r, err)
	}
	digest, ok := adminauth.RecoveryProof(h.config.AdminSecurity, a, form.Token)
	if !ok {
		return authFailure(r, adminauth.ErrInvalid)
	}
	used, err := adminauth.RecoveryUsed(r.Context(), digest)
	if err != nil {
		return authFailure(r, err)
	}
	if used {
		return authFailure(r, adminauth.ErrInvalid)
	}
	p, err := startPending(r, a, factorEnrollMode)
	if err != nil {
		return authFailure(r, err)
	}
	p.Kind, p.Secret, p.RecoveryDigest = adminauth.FactorTOTP, adminauth.NewTOTP(), digest
	r.Session().Put(pendingKey, p)
	return authRedirect(h.authPath("factor"))
}

const (
	viewMessage = "Message"
	viewAction  = "Action"
	viewLogin   = "Login"
)

func isAdminAuthRoute(path string) bool {
	switch path {
	case "/login", "/logout", adminSetupPath, "/auth/factor", "/auth/account", "/auth/forgot", "/auth/reset",
		"/auth/recover", "/auth/sso", ssoCallbackRoute:
		return true
	default:
		return false
	}
}
