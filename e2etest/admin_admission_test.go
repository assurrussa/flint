package e2etest_test

import (
	"context"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/resource"
)

func TestIndependentAccountSecurityHonorsCurrentHostAdmission(t *testing.T) {
	t.Parallel()
	var allowed atomic.Bool
	allowed.Store(true)
	panel := flint.New(flint.Config{
		Authorize: func(_ context.Context, p flint.Principal) error {
			if allowed.Load() && p.Namespace == "flint-admin" {
				return nil
			}
			return resource.ErrForbidden
		},
	}, adminauth.Module())
	setup := laraveltest.New(t, appearanceAppOptions(t, panel, "security_policy_"), laraveltest.Env(map[string]string{
		"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4",
	}))
	setup.Command("migrate --force").AssertSuccessful()
	setup.Command("flint:admin:create "+recoveryEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword),
	).AssertSuccessful()

	client := setup.Client.WithoutRedirects()
	page := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	form := adminCredentials(page.Request.Session().Token())
	login := sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin, form, flintWireCookie(t, page))
	login.AssertRedirect("/admin")
	active := flintWireCookie(t, login)

	const accountPath = "/admin/auth/account"
	page = sendAdminCookieRequest(t, client, http.MethodGet, accountPath, nil, active).AssertOK()
	allowed.Store(false)
	sendAdminCookieRequest(t, client, http.MethodGet, accountPath, nil, active).AssertStatus(http.StatusForbidden)
	replacement := "another-test-password"
	change := url.Values{
		"_token": {page.Request.Session().Token()}, "action": {"password"},
		"current": {recoveryPassword}, "password": {replacement}, "confirm": {replacement},
	}
	sendAdminCookieRequest(t, client, http.MethodPost, accountPath, change, active).AssertStatus(http.StatusForbidden)

	allowed.Store(true)
	sendAdminCookieRequest(t, client, http.MethodGet, accountPath, nil, active).AssertOK()
}
