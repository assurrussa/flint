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
	adminLoginURL  = panelPath + panelweb.AdminLoginPath
	adminLogoutURL = panelPath + panelweb.AdminLogoutPath
	adminEmailKey  = "flint.admin.email"
)

func registerAdminSignIn(group *routing.Router) {
	group.Get(panelweb.AdminLoginPath, func(*web.Request) *web.Response {
		return adminLoginPage("", http.StatusOK)
	}).Name("flint.admin.login")
	group.Post(panelweb.AdminLoginPath, signInAdmin).
		Middleware(middleware.ThrottlePerMinute(8).WithBucket("flint.admin.login")).
		Name("flint.admin.authenticate")
	group.Post(panelweb.AdminLogoutPath, signOutAdmin).Name("flint.admin.logout")
}

func privateAdminResponse(r *web.Request, next web.Next) *web.Response {
	return next(r).
		WithHeader("Cache-Control", "private, no-store").
		WithHeader("X-Frame-Options", "DENY").
		WithHeader("Referrer-Policy", "same-origin")
}

func adminLoginPage(message string, status int) *web.Response {
	return web.View("flint::login", map[string]any{"message": message, "loginURL": adminLoginURL}).WithStatus(status)
}

func signInAdmin(r *web.Request) *web.Response {
	const invalid = "Email or password is incorrect."
	var credentials struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := r.BindInto(&credentials); err != nil {
		return adminLoginPage(invalid, http.StatusUnprocessableEntity)
	}
	account, ok, err := adminauth.Authenticate(r.Context(), credentials.Email, credentials.Password)
	if err != nil {
		r.Report(err)
		return adminLoginPage("Sign-in is temporarily unavailable.", http.StatusInternalServerError)
	}
	if !ok {
		return adminLoginPage(invalid, http.StatusUnprocessableEntity)
	}

	s := r.Session()
	s.Invalidate()
	s.Put(session.UserIDKey, strconv.FormatInt(account.ID, 10))
	s.Put(adminEmailKey, account.Email)
	return web.Redirect(panelPath).WithStatus(http.StatusSeeOther)
}

func signOutAdmin(r *web.Request) *web.Response {
	r.Session().Invalidate()
	return web.Redirect(adminLoginURL).WithStatus(http.StatusSeeOther)
}

func independentPrincipal(r *web.Request) (Principal, bool, error) {
	if !r.HasSession() {
		return Principal{}, false, nil
	}
	rawID, _ := r.Session().Value[string](session.UserIDKey)
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil {
		id = 0
	}
	if id <= 0 {
		return Principal{}, false, nil
	}

	account, err := adminauth.Find(r.Context(), id)
	if db.IsNotFound(err) {
		r.Session().Invalidate()
		return Principal{}, false, nil
	}
	if err != nil {
		return Principal{}, false, err
	}
	// Keep the displayed account current without a second catalog query.
	r.Session().Put(adminEmailKey, account.Email)
	return Principal{Namespace: panel.AdminNamespace, Subject: rawID}, true, nil
}

func independentProfile(r *web.Request) (ProfileIdentity, error) {
	email, _ := r.Session().Value[string](adminEmailKey)
	return ProfileIdentity{Name: email, Email: email}, nil
}
