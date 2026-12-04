package flint

import (
	"errors"
	"net/http"
	"time"

	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
)

const pendingKey = "flint.admin.pending"

type pendingFactor struct {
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

func authPath(path string) string { return panelPath + "/auth/" + path }

func authRedirect(target string) *web.Response {
	return web.Redirect(target).WithStatus(http.StatusSeeOther)
}

func authFailure(r *web.Request, err error) *web.Response {
	status, message := http.StatusUnprocessableEntity, "Check your details and start again."
	if !adminauth.IsDenied(err) {
		r.Report(errors.New("flint admin security operation failed"))
		status, message = http.StatusServiceUnavailable, "The security service is temporarily unavailable."
	}
	return authPage("Request could not be completed", map[string]any{viewMessage: message}, status)
}

func authPage(title string, props map[string]any, status int) *web.Response {
	props["Title"] = title
	return web.View("flint::security", props).WithStatus(status)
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
	return pendingFactor{Account: a, ID: id, Mode: mode, Expires: time.Now().Add(adminauth.PendingLifetime).Unix()}, nil
}

func pendingFrom(r *web.Request) (pendingFactor, bool) {
	p, ok := r.Session().Value[pendingFactor](pendingKey)
	return p, ok && p.Account.ID > 0 && p.Expires > time.Now().Unix()
}

func (h *panelHandler) factorPage(r *web.Request) *web.Response {
	p, ok := pendingFrom(r)
	if !ok {
		return authRedirect(adminLoginURL)
	}
	return authPage("Two-step verification", map[string]any{
		"Factor": true, "Kind": p.Kind, "ShowEmail": h.config.AdminSecurity.EmailFactor && p.RecoveryDigest == "",
		"SelectFactor": p.Kind == "", "Secret": p.Secret, viewAction: authPath("factor"),
		"EmailCode": p.Kind == adminauth.FactorEmail, "Mode": p.Mode, viewLogin: true,
	}, http.StatusOK)
}

func (h *panelHandler) factorSubmit(r *web.Request) *web.Response {
	p, ok := pendingFrom(r)
	if !ok {
		return authRedirect(adminLoginURL)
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
		return authRedirect(authPath("factor"))
	}
	if form.Action == "send" && p.Kind == adminauth.FactorEmail && s.EmailFactor {
		if err := adminauth.IssueCode(ctx, s, p.Account, p.ID, "factor", p.Account.Email); err != nil {
			return authFailure(r, err)
		}
		return authRedirect(authPath("factor"))
	}
	if form.Action != "confirm" || p.Kind == "" {
		return authFailure(r, adminauth.ErrInvalid)
	}
	if p.Mode == "login" {
		if err := adminauth.CompleteLogin(ctx, p.Account, s, p.ID, form.Code); err != nil {
			return authFailure(r, err)
		}
		setIndependentSession(r, p.Account, true)
		return authRedirect(panelPath)
	}
	codes, err := adminauth.CompleteFactor(ctx, s, p.Account, p.ID, p.Kind, p.Secret, form.Code, p.RecoveryDigest)
	if err != nil {
		return authFailure(r, err)
	}
	p.Account.SecurityVersion++
	if p.RecoveryDigest == "" {
		setIndependentSession(r, p.Account, true)
	} else {
		r.Session().Invalidate()
	}
	return authPage("Save your recovery codes", map[string]any{
		"Codes": codes, "Continue": map[bool]string{true: adminLoginURL, false: panelPath}[p.RecoveryDigest != ""],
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
	a, ok, err := independentAccount(r, h.config.AdminSecurity, h.config.AdminSSO)
	if err != nil {
		return authFailure(r, err)
	}
	if !ok {
		return authRedirect(adminLoginURL)
	}
	linked := false
	if h.config.AdminSSO != nil {
		linked, err = adminauth.LinkedSSO(r.Context(), a.ID)
		if err != nil {
			return authFailure(r, err)
		}
	}
	return authPage("Account security", map[string]any{
		"Account": true, "Email": a.Email, viewAction: authPath("account"), "MFA": h.config.AdminSecurity.MFAOn(),
		"Mail": h.config.AdminSecurity.Mail != nil, "Optional": h.config.AdminSecurity.MFA == MFAOptional,
		"SendFactor": h.config.AdminSecurity.EmailFactor, "Continue": panelPath,
		"HasSSO": h.config.AdminSSO != nil, "SSOLinked": linked,
	}, http.StatusOK)
}

func (h *panelHandler) accountSubmit(r *web.Request) *web.Response {
	s := h.config.AdminSecurity
	a, ok, err := independentAccount(r, s, h.config.AdminSSO)
	if err != nil {
		return authFailure(r, err)
	}
	if !ok {
		return authRedirect(adminLoginURL)
	}
	var form securityForm
	if err := r.BindInto(&form); err != nil {
		return authFailure(r, adminauth.ErrInvalid)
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
			return authFailure(r, adminauth.ErrInvalid)
		}
		err = adminauth.ChangePassword(ctx, s, a, form.Current, form.Password, form.Code, false)
	case "email":
		err = adminauth.StartEmailChange(ctx, s, a, form.Current, form.Code, form.Email)
		if err == nil {
			return authPage("Confirm your new email", map[string]any{"ConfirmEmail": true, viewAction: authPath("account")}, http.StatusOK)
		}
	case "confirm_email":
		err = adminauth.ConfirmEmailChange(ctx, s, a, form.Code)
	case "send_reauth":
		err = adminauth.BeginReauth(ctx, s, a, form.Current)
		if err == nil {
			return authRedirect(authPath("account"))
		}
	case "setup_factor":
		if !s.MFAOn() {
			return authFailure(r, adminauth.ErrUnavailable)
		}
		var id string
		id, err = adminauth.BeginMFAChange(ctx, s, a, form.Current, form.Code)
		if err == nil {
			r.Session().Invalidate()
			r.Session().Put(pendingKey, pendingFactor{
				Account: a, ID: id, Mode: "enroll", Expires: time.Now().Add(adminauth.PendingLifetime).Unix(),
			})
			return authRedirect(authPath("factor"))
		}
	case "disable_factor":
		err = adminauth.DisableFactor(ctx, s, a, form.Current, form.Code)
	default:
		err = adminauth.ErrInvalid
	}
	if err != nil {
		return authFailure(r, err)
	}
	r.Session().Invalidate()
	return authRedirect(adminLoginURL)
}

func (h *panelHandler) forgotPage(_ *web.Request) *web.Response {
	return authPage("Reset your password", map[string]any{
		"Forgot": true, viewAction: authPath("forgot"), viewLogin: true,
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
	return authPage("Check your email", map[string]any{
		viewMessage: "If the account is eligible, a reset link will be sent.", viewLogin: true,
	}, http.StatusAccepted)
}

func (h *panelHandler) resetPage(r *web.Request) *web.Response {
	token := r.URL.Query().Get("token")
	if len(token) != 52 {
		return authFailure(r, adminauth.ErrInvalid)
	}
	return authPage("Choose a new password", map[string]any{
		"Reset": true, viewAction: authPath("reset"), "Token": token, viewLogin: true,
	}, http.StatusOK)
}

func (h *panelHandler) resetSubmit(r *web.Request) *web.Response {
	var form securityForm
	if err := r.BindInto(&form); err != nil || form.Password != form.Confirm {
		return authFailure(r, adminauth.ErrInvalid)
	}
	if err := adminauth.CompleteReset(r.Context(), h.config.AdminSecurity, form.Token, form.Password); err != nil {
		return authFailure(r, err)
	}
	r.Session().Invalidate()
	return authRedirect(adminLoginURL)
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
	return authPage("Recover administrator access", map[string]any{
		"Recover": true, viewAction: authPath("recover"), viewLogin: true,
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
	p, err := startPending(r, a, "enroll")
	if err != nil {
		return authFailure(r, err)
	}
	p.Kind, p.Secret, p.RecoveryDigest = adminauth.FactorTOTP, adminauth.NewTOTP(), digest
	r.Session().Put(pendingKey, p)
	return authRedirect(authPath("factor"))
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
