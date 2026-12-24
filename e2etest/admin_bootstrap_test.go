package e2etest_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/adminauth"
)

func TestFirstAdminSetupBrowser(t *testing.T) {
	t.Parallel()
	const setupPath = "/admin/auth/register"
	token := strings.Repeat("a4", 32)
	panel := flint.New(flint.Config{}, adminauth.Module(adminauth.Config{FirstAdminSetupToken: token}))
	setup := laraveltest.New(t, appearanceAppOptions(t, panel, "setup_browser_"), laraveltest.Env(map[string]string{
		"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4",
	}))
	setup.Command("migrate --force").AssertSuccessful()
	client := setup.Client.WithoutRedirects()
	login := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	if !guestDocumentData(t, login.Body).View.linksTo(setupPath) || strings.Contains(login.Body, token) {
		t.Fatal("login did not advertise setup or exposed the setup token")
	}

	page := sendAdminCookieRequest(t, client, http.MethodGet, setupPath, nil).AssertOK()
	if strings.Contains(page.Body, "data-flint-history-form-response") {
		t.Fatal("setup GET must not be marked as a form response")
	}
	cookie := flintWireCookie(t, page)
	form := url.Values{
		"_token":       {page.Request.Session().Token()},
		"email":        {recoveryEmail},
		"password":     {recoveryPassword},
		"confirmation": {recoveryPassword},
		"token":        {strings.Repeat("b3", 32)},
	}
	bad := sendAdminCookieRequest(t, client, http.MethodPost, setupPath, form, cookie).AssertStatus(http.StatusUnprocessableEntity)
	if strings.Contains(bad.Body, form.Get("token")) {
		t.Fatal("setup form reflected an invalid token")
	}
	if !strings.Contains(bad.Body, "data-flint-history-form-response") {
		t.Fatal("setup validation response must not be resubmitted on history restore")
	}
	form.Set("token", token)
	sendAdminCookieRequest(t, client, http.MethodPost, setupPath, form, cookie).AssertRedirect(recoveryLogin)
	login = sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	if guestDocumentData(t, login.Body).View.linksTo(setupPath) {
		t.Fatal("login still advertised a closed registration")
	}
	cookie = flintWireCookie(t, login)
	form.Set("_token", login.Request.Session().Token())
	sendAdminCookieRequest(t, client, http.MethodPost, setupPath, form, cookie).AssertStatus(http.StatusNotFound)
	signed := loginForCookie(t, client)
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, signed).AssertOK()

	const second = "another-admin@example.test"
	setup.Command("flint:admin:create "+second,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword),
	).AssertSuccessful()
	login = sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	credentials := adminCredentials(login.Request.Session().Token())
	credentials.Set("email", second)
	cookie = flintWireCookie(t, login)
	sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin, credentials, cookie).AssertRedirect("/admin")
	sendAdminCookieRequest(t, client, http.MethodGet, setupPath, nil).AssertStatus(http.StatusNotFound)
}

func TestWebSetupRecordsEmailRequirement(t *testing.T) {
	t.Parallel()
	const path = "/admin/auth/register"
	token := strings.Repeat("1f", 32)
	panel := flint.New(flint.Config{}, adminauth.Module(adminauth.Config{
		FirstAdminSetupToken: token,
		Security: adminauth.SecurityConfig{
			EmailVerification: adminauth.EmailVerificationNew, Mail: make(accountRecoveryMailbox, 1),
		},
	}))
	app := laraveltest.New(t, appearanceAppOptions(t, panel, "web_verification_"),
		laraveltest.Env(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"}))
	app.Command("migrate --force").AssertSuccessful()
	client := app.Client.WithoutRedirects()
	page := sendAdminCookieRequest(t, client, http.MethodGet, path, nil).AssertOK()
	form := adminCredentials(page.Request.Session().Token())
	form.Set("token", token)
	form.Set("confirmation", recoveryPassword)
	sendAdminCookieRequest(t, client, http.MethodPost, path, form, flintWireCookie(t, page)).AssertRedirect(recoveryLogin)
	login := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin, adminCredentials(login.Request.Session().Token()),
		flintWireCookie(t, login)).AssertRedirect("/admin/auth/verify-email")
}
