package flint

import (
	"net/http"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/session"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
)

const (
	adminLoginURL   = panelPath + panelweb.AdminLoginPath
	adminLogoutURL  = panelPath + panelweb.AdminLogoutPath
	adminEmailKey   = "flint.admin.email"
	adminVersionKey = "flint.admin.secver"
	adminMFAKey     = "flint.admin.mfa"
)

func (h *panelHandler) registerAdminSignIn(group *routing.Router) {
	group.Get(panelweb.AdminLoginPath, func(r *web.Request) *web.Response {
		return h.adminLoginPage(r, "", http.StatusOK)
	}).Name("flint.admin.login")
	group.Post(panelweb.AdminLoginPath, h.signInAdmin).
		Middleware(middleware.ThrottlePerMinute(8).WithBucket("flint.admin.login")).
		Name("flint.admin.authenticate")
}

func privateAdminResponse(r *web.Request, next web.Next) *web.Response {
	return next(r).
		WithHeader("Cache-Control", "private, no-store").
		WithHeader("X-Frame-Options", "DENY").
		WithHeader("Referrer-Policy", "strict-origin")
}

func (h *panelHandler) adminLoginPage(r *web.Request, message string, status int) *web.Response {
	s := h.config.AdminSecurity
	attempt := h.formAttempt(r)
	props := map[string]any{
		"attempt": attempt.ID,
		"message": message, "loginURL": adminLoginURL, "setupAvailable": h.adminSetupAvailable(r),
		"mailEnabled": s.Mail != nil, "recoveryAvailable": h.recoveryAvailable(r),
	}
	if provider := h.config.AdminSSO; provider != nil {
		w := newSSOResponse()
		request := r.Clone(r.Context())
		request.Method, request.Body, request.GetBody, request.ContentLength = http.MethodGet, http.NoBody, nil, 0
		request.Form, request.PostForm, request.MultipartForm = nil, nil, nil
		props["ssoURL"] = ssoFormURL(attempt.ID, "", false)
		if csrf := provider.Prepare(w, request); csrf != "" {
			props["ssoAction"] = authPath("sso")
			props["ssoCSRF"] = csrf
			props["ssoFlow"] = ssoSignInFlow
			return w.preparedPage(web.View("flint::login", props).WithStatus(status))
		}
	}
	return web.View("flint::login", props).WithStatus(status)
}

func (h *panelHandler) signInAdmin(r *web.Request) *web.Response {
	ctx := adminauth.WithOperation(r.Context())
	const invalid = "Email or password is incorrect."
	var credentials struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Remember string `json:"remember"`
		Attempt  string `json:"attempt"`
	}
	if err := r.BindInto(&credentials); err != nil {
		return h.adminLoginPage(r, invalid, http.StatusUnprocessableEntity)
	}
	account, ok, err := adminauth.Authenticate(ctx, credentials.Email, credentials.Password)
	if err != nil {
		return authFailure(r, err)
	}
	outcome := "denied"
	if ok {
		outcome = "accepted"
	}
	if err := adminauth.Audit(ctx, account.ID, "login_password", outcome); err != nil {
		return authFailure(r, err)
	}
	adminauth.LogSecurity(ctx, "login_password", outcome)
	if !ok {
		return h.adminLoginPage(r, invalid, http.StatusUnprocessableEntity)
	}

	attempt := h.loadAttempt(r, credentials.Attempt)
	remember := credentials.Remember == "1"
	settings := h.config.AdminSecurity
	if settings.MFAOn() {
		response := h.passwordFactor(r, account, remember, attempt)
		if response != nil {
			return response
		}
	}
	return authRedirect(h.finishLogin(r, account, false, remember, attempt))
}

func (h *panelHandler) passwordFactor(
	r *web.Request, account adminauth.Account, remember bool, attempt loginAttempt,
) *web.Response {
	settings := h.config.AdminSecurity
	factor, err := adminauth.ReadFactor(r.Context(), account.ID)
	if err != nil {
		return authFailure(r, err)
	}
	if factor.Kind != "" && factor.Kind != adminauth.FactorEmail && !factor.Allowed(settings) {
		const message = "The enrolled factor is unavailable. Use owner recovery or contact the installation owner."
		return h.adminLoginPage(r, message, http.StatusForbidden)
	}
	if settings.MFA != MFARequired && factor.Kind == "" {
		return nil
	}
	pending, err := startPending(r, account, factorLoginMode)
	if err != nil {
		return authFailure(r, err)
	}
	pending.Remember, pending.ReturnAttempt = remember, attempt
	if factor.Kind == "" {
		pending.Mode = factorEnrollMode
	} else {
		pending.Kind = factor.Kind
	}
	r.Session().Put(pendingKey, pending)
	return authRedirect(authPath("factor"))
}

func setIndependentSession(r *web.Request, account adminauth.Account, mfa bool) {
	s := r.Session()
	s.Invalidate()
	s.Put(session.UserIDKey, strconv.FormatInt(account.ID, 10))
	s.Put(adminEmailKey, account.Email)
	s.Put(adminVersionKey, account.SecurityVersion)
	s.Put(adminMFAKey, mfa)
}

func signOutAdmin(r *web.Request) *web.Response {
	r.Session().Invalidate()
	return authRedirect(adminLoginURL)
}

func independentPrincipal(r *web.Request, settings adminauth.Settings, provider AdminSSO) (Principal, bool, error) {
	account, ok, err := independentAccount(r, settings, provider)
	if err != nil || !ok {
		return Principal{}, false, err
	}
	return Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(account.ID, 10)}, true, nil
}

func independentAccount(r *web.Request, settings adminauth.Settings, provider AdminSSO) (adminauth.Account, bool, error) {
	if !r.HasSession() {
		return adminauth.Account{}, false, nil
	}
	idText, _ := r.Session().Value[string](session.UserIDKey)
	id, _ := strconv.ParseInt(idText, 10, 64)
	if id <= 0 {
		return adminauth.Account{}, false, nil
	}
	account, err := adminauth.Find(r.Context(), id)
	if err != nil && !db.IsNotFound(err) {
		return account, false, err
	}
	version, _ := r.Session().Value[int64](adminVersionKey)
	mfa, _ := r.Session().Value[bool](adminMFAKey)
	if db.IsNotFound(err) || version != account.SecurityVersion {
		r.Session().Invalidate()
		return adminauth.Account{}, false, nil
	}
	if !mfa {
		required, err := needsAdminSessionMFA(r, settings, account.ID)
		if err != nil {
			return account, false, err
		}
		if required {
			r.Session().Invalidate()
			return adminauth.Account{}, false, nil
		}
	}
	valid, err := validateSSOSession(r, provider, settings.MFA, account.ID)
	if err != nil {
		return account, false, err
	}
	if !valid {
		r.Session().Invalidate()
		return account, false, nil
	}
	r.Session().Put(adminEmailKey, account.Email)
	return account, true, nil
}

func needsAdminSessionMFA(r *web.Request, settings adminauth.Settings, accountID int64) (bool, error) {
	if r.Session().Exists(ssoSessionKey) {
		return settings.MFA == MFARequired, nil
	}
	return adminauth.RequiresSessionMFA(r.Context(), settings, accountID)
}
