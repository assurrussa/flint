package adminauth

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelweb"
)

const (
	factorSetupAction   = "setup"
	factorConfirmAction = "confirm"
	pendingKey          = "flint.admin.pending"
	resetTokenKey       = "flint.admin.reset_token"
	factorEnrollMode    = "enroll"
	factorLoginMode     = "login"
	viewContinue        = "Continue"
	viewManualCodeURL   = "ManualCodeURL"
	AccountSecurityPage = "Flint/Settings/Security"
	AccountSectionName  = "account"
	securitySectionName = "security"
)

type pendingFactor struct {
	Remember                               bool
	Social                                 *ssoSession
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

func (h *ReturnValidator) authPath(path string) string { return h.url("/auth/" + path) }

func Redirect(target string) *web.Response {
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
	return guestAuthPage(r, guestSecurity, props, title, status, false)
}

func (h *Handler) registerAdminSecurity(group *routing.Router) {
	if h.config.Security.MFAOn() || h.config.Security.RecoveryToken != "" {
		h.securityRoute(group, "factor", h.factorPage, h.factorSubmit)
	}
	if h.config.Security.VerificationEnabled() {
		h.securityRoute(group, "verify-email", h.verifyEmailPage, h.verifyEmailSubmit)
	}
	h.securityRoute(group, "account", h.accountPage, h.accountSubmit)
	if h.config.Security.Mail != nil {
		h.securityRoute(group, "forgot", h.forgotPage, h.forgotSubmit)
		h.securityRoute(group, "reset", h.resetPage, h.resetSubmit)
	}
	if h.config.Security.RecoveryToken != "" {
		h.securityRoute(group, "recover", h.recoveryPage, h.recoverySubmit)
	}
}

func (h *Handler) securityRoute(group *routing.Router, path string, get, post func(*web.Request) *web.Response) {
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

func (h *Handler) pendingFrom(r *web.Request) (pendingFactor, bool) {
	p, ok := r.Session().Value[pendingFactor](pendingKey)
	if ok && p.Mode == factorEnrollMode && p.RecoveryDigest == "" && p.Account.NeedsEmail(h.config.Security) {
		r.Session().Invalidate()
		return pendingFactor{}, false
	}
	return p, ok && p.Account.ID > 0 && p.Expires > date.Now(r).Unix()
}

func (h *Handler) factorPage(r *web.Request) *web.Response {
	p, ok := h.pendingFrom(r)
	if !ok {
		return Redirect(h.config.LoginURL)
	}
	return h.renderFactor(r, p, "", http.StatusOK)
}

func (h *Handler) renderFactor(r *web.Request, p pendingFactor, message string, status int) *web.Response {
	emailEnabled := h.config.Security.EmailFactor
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

func (h *Handler) factorFailure(r *web.Request, p pendingFactor, err error) *web.Response {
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

func (h *Handler) factorSubmit(r *web.Request) *web.Response {
	p, ok := h.pendingFrom(r)
	if !ok {
		return Redirect(h.config.LoginURL)
	}
	var form securityForm
	if err := r.BindInto(&form); err != nil {
		return authFailure(r, adminauth.ErrInvalid)
	}
	s := h.config.Security
	ctx := r.Context()
	if p.Social != nil && (!s.MFAOn() || !h.pendingSocialValid(r, p)) {
		r.Session().Invalidate()
		return web.Abort(http.StatusForbidden)
	}
	if form.Action == factorSetupAction && p.Kind == "" {
		if err := selectAdminFactor(s, &p, form.Kind); err != nil {
			return authFailure(r, err)
		}
		r.Session().Put(pendingKey, p)
		return Redirect(h.authPath("factor"))
	}
	if form.Action == sendCodeAction && p.Kind == adminauth.FactorEmail && s.EmailFactor {
		if err := adminauth.IssueCode(ctx, s, p.Account, p.ID, "factor", p.Account.Email); err != nil {
			return authFailure(r, err)
		}
		return Redirect(h.authPath("factor"))
	}
	if form.Action != factorConfirmAction || p.Kind == "" {
		return authFailure(r, adminauth.ErrInvalid)
	}
	if p.Mode == factorLoginMode {
		if err := adminauth.CompleteLogin(ctx, p.Account, s, p.ID, form.Code); err != nil {
			return h.factorFailure(r, p, err)
		}
		target := h.finishLogin(r, p.Account, true, p.Remember, p.ReturnAttempt)
		if p.Social != nil {
			r.Session().Put(ssoSessionKey, *p.Social)
		}
		return Redirect(target)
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

func (h *Handler) accountPage(r *web.Request) *web.Response {
	r, a, ok, err := h.securityAccount(r)
	if err != nil {
		if errors.Is(err, ErrSSOUnavailable) {
			return h.host.SSOFailure(r)
		}
		status := adminAdmissionStatus(err)
		if status == http.StatusForbidden && h.FirstReturn(r) {
			return Redirect(h.url("/"))
		}
		return web.Abort(status)
	}
	if !ok {
		return Redirect(h.LoginReturningTo(r.URL.RequestURI()))
	}
	h.FirstReturn(r)
	return h.renderAccount(r, a, "", http.StatusOK)
}

func (h *Handler) renderAccount(r *web.Request, a adminauth.Account, message string, status int) *web.Response {
	s := h.config.Security
	target, err := adminauth.PendingEmailChange(r.Context(), s, a)
	if err != nil {
		return authFailure(r, err)
	}
	factor, err := accountFactorControls(r, s, a.ID)
	if err != nil {
		return authFailure(r, err)
	}
	var linked []string
	if len(h.config.Providers) != 0 {
		linked, err = adminauth.LinkedSSO(r.Context(), a.ID)
		if err != nil {
			return authFailure(r, err)
		}
	}
	section, action := h.accountPresentation(r)
	state := accountSecurityState{
		Section: section, Action: action, Email: a.Email, PendingEmail: target, Message: message,
		LoginURL: h.config.LoginURL, Factor: factor, Mail: s.Mail != nil, Providers: h.config.Providers, Linked: linked,
	}
	page := web.Handler(func(pageRequest *web.Request) *web.Response {
		items, _ := panelweb.RequestSettings(pageRequest)
		return inertia.Render(AccountSecurityPage, inertia.Props{
			"accountSecurity": securityAccountView(state, panelweb.NoticeLocale(pageRequest)),
			"accountSection":  section, panelweb.SettingsItemsProp: items,
		}).WithStatus(status)
	})
	return h.host.RenderPanel(r, page.Respond, true)
}

type accountFactorView adminauth.FactorView

func accountFactorControls(r *web.Request, settings adminauth.Settings, id int64) (accountFactorView, error) {
	view, err := adminauth.FactorControls(r.Context(), settings, id)
	return accountFactorView(view), err
}

func (h *Handler) accountPresentation(r *web.Request) (section, action string) {
	base := h.authPath("account")
	section = r.URL.Query().Get("section")
	if section != AccountSectionName && section != securitySectionName {
		return "", base
	}
	return section, base + "?section=" + section
}

func (h *Handler) accountSubmit(r *web.Request) *web.Response {
	s := h.config.Security
	r, a, ok, err := h.securityAccount(r)
	if err != nil {
		if errors.Is(err, ErrSSOUnavailable) {
			return h.host.SSOFailure(r)
		}
		return web.Abort(adminAdmissionStatus(err))
	}
	if !ok {
		if response := EnhancedSignInRequired(r); response != nil {
			return response
		}
		return Redirect(h.config.LoginURL)
	}
	var form securityForm
	if err := r.BindInto(&form); err != nil {
		return h.accountFailure(r, a, adminauth.ErrInvalid)
	}
	ctx := r.Context()
	action, key, named := strings.Cut(form.Action, ":")
	if !named {
		key = adminauth.DefaultSSOProvider
	}
	if named && action != linkSSOAction && action != unlinkSSOAction {
		return web.Abort(http.StatusNotFound)
	}
	switch action {
	case linkSSOAction, unlinkSSOAction:
		provider, ok := h.config.Providers.lookup(key)
		if !ok {
			return web.Abort(http.StatusNotFound)
		}
		if action == linkSSOAction {
			selected := ssoHandler{Handler: h, provider: provider}
			return selected.startSSOLink(r, a, form)
		}
		err = adminauth.UnlinkSSO(ctx, s, a, key, form.Current, form.Code)
	case accountPasswordField:
		if issue := passwordIssue(form.Password, form.Confirm); issue != "" {
			return h.renderAccount(r, a, issue, http.StatusUnprocessableEntity)
		}
		err = adminauth.ChangePassword(ctx, s, a, form.Current, form.Password, form.Code, false)
	case accountEmailField:
		err = adminauth.StartEmailChange(ctx, s, a, form.Current, form.Code, form.Email)
		if err == nil {
			_, target := h.accountPresentation(r)
			return Redirect(target + "#confirm-email")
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
			return Redirect(target)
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
			return Redirect(h.authPath("factor"))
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
	return Redirect(h.config.LoginURL)
}

func passwordIssue(password, confirm string) string {
	if password != confirm {
		return "Passwords do not match."
	}
	if !adminauth.ValidPassword(password) {
		return lengthRequirementHint
	}
	return ""
}

func (h *Handler) accountFailure(r *web.Request, a adminauth.Account, err error) *web.Response {
	if adminauth.IsDenied(err) {
		return h.renderAccount(r, a, "Check your details and try again.", http.StatusUnprocessableEntity)
	}
	return authFailure(r, err)
}

func (h *Handler) forgotPage(r *web.Request) *web.Response {
	return authPage(r, "Reset your password", map[string]any{
		"Forgot": true, viewAction: h.authPath("forgot"), viewLogin: true,
		viewManualCodeURL: h.authPath("reset") + "?manual=1",
	}, http.StatusOK)
}

func (h *Handler) forgotSubmit(r *web.Request) *web.Response {
	var form securityForm
	if err := r.BindInto(&form); err == nil {
		a, err := adminauth.FindEmail(r.Context(), form.Email)
		if err == nil {
			err = adminauth.BeginReset(r.Context(), h.config.Security, a)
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

func (h *Handler) passwordResetFormPath(r *web.Request) string {
	if r.URL.Query().Get("manual") == "1" {
		return h.authPath("reset") + "?manual=1"
	}
	return h.authPath("reset")
}

func (h *Handler) resetPage(r *web.Request) *web.Response {
	action := h.passwordResetFormPath(r)
	return h.renderReset(r, action, action == h.authPath("reset") && r.Session().Exists(resetTokenKey), "", http.StatusOK)
}

func (h *Handler) renderReset(r *web.Request, action string, hasToken bool, message string, status int) *web.Response {
	props := map[string]any{
		"Reset": true, viewAction: action, "HasResetToken": hasToken, viewLogin: true, viewMessage: message,
	}
	if action == h.authPath("reset") {
		props[viewManualCodeURL] = h.authPath("reset") + "?manual=1"
	}
	return authPage(r, "Choose a new password", props, status)
}

func (h *Handler) resetSubmit(r *web.Request) *web.Response {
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
	if issue := passwordIssue(form.Password, form.Confirm); issue != "" {
		r.Session().Put(resetTokenKey, token)
		return h.renderReset(r, h.authPath("reset"), true, issue, http.StatusUnprocessableEntity)
	}
	err := adminauth.CompleteReset(r.Context(), h.config.Security, token, form.Password)
	if adminauth.IsDenied(err) {
		r.Session().Forget(resetTokenKey)
		return h.renderReset(r, action, false, "The reset code has expired or is incorrect.", http.StatusUnprocessableEntity)
	}
	if err != nil {
		return authFailure(r, err)
	}
	r.Session().Invalidate()
	return Redirect(h.config.LoginURL)
}

func (h *Handler) recoveryAvailable(r *web.Request) bool {
	s := h.config.Security
	if s.RecoveryToken == "" {
		return false
	}
	used, err := adminauth.ConfiguredRecoveryUsed(r.Context(), s)
	return err == nil && !used
}

func (h *Handler) recoveryPage(r *web.Request) *web.Response {
	if !h.recoveryAvailable(r) {
		return web.Abort(http.StatusNotFound)
	}
	return authPage(r, "Recover administrator access", map[string]any{
		"Recover": true, viewAction: h.authPath("recover"), viewLogin: true,
	}, http.StatusOK)
}

func (h *Handler) recoverySubmit(r *web.Request) *web.Response {
	var form securityForm
	if err := r.BindInto(&form); err != nil {
		return authFailure(r, adminauth.ErrInvalid)
	}
	a, err := adminauth.FindEmail(r.Context(), form.Email)
	if err != nil {
		return authFailure(r, err)
	}
	digest, ok := adminauth.RecoveryProof(h.config.Security, a, form.Token)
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
	return Redirect(h.authPath("factor"))
}

const (
	viewMessage = "Message"
	viewAction  = "Action"
	viewLogin   = "Login"
)

func IsAdminAuthRoute(path string) bool {
	if strings.HasPrefix(path, "/auth/sso/") || strings.HasPrefix(path, "/auth/social/") {
		return true
	}
	switch path {
	case "/login", "/logout", adminSetupPath, "/auth/factor", "/auth/account", "/auth/forgot", "/auth/reset",
		"/auth/verify-email", "/auth/recover", "/auth/sso", ssoCallbackRoute:
		return true
	default:
		return false
	}
}
