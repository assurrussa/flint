package e2etest_test

import (
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/adminauth"
)

func TestIndependentProfileNameFlash(t *testing.T) {
	t.Parallel()
	language := "en"
	locale := flint.Module{
		ID: "test.profile.locale",
		Share: func(_ *web.Request, state *flint.PanelState) error {
			state.Locale = language
			return nil
		},
	}
	app := policyBrowser(t, adminauth.SecurityConfig{}, locale)
	client := app.Client.WithoutRedirects()
	login := policyLogin(t, client, recoveryLogin, false).AssertRedirect("/admin")
	cookie := flintWireCookie(t, login)
	const path = "/admin/settings/profile"
	page := sendAdminCookieRequest(t, client, http.MethodGet, path, nil, cookie).AssertOK()
	form := url.Values{"_token": {page.Request.Session().Token()}, "name": {"  New Name  "}}

	sendAdminCookieRequest(t, client, http.MethodPost, path, form, cookie).AssertRedirect(path)
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil, cookie).AssertOK().
		AssertProp("profile.name", "New Name").
		AssertFlash("notification.type", "success").
		AssertFlash("notification.message", "Display name updated.")
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil, cookie).AssertOK().
		AssertFlashMissing("notification")

	sendAdminCookieRequest(t, client, http.MethodPost, path, form, cookie).AssertRedirect(path)
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil, cookie).AssertOK().
		AssertFlashMissing("notification")

	language = "ru"
	form.Set("name", "Новое имя")
	sendAdminCookieRequest(t, client, http.MethodPost, path, form, cookie).AssertRedirect(path)
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil, cookie).AssertOK().
		AssertProp("profile.name", "Новое имя").
		AssertFlash("notification.message", "Имя обновлено.")

	form.Set("name", "  ")
	sendAdminCookieRequest(t, client, http.MethodPost, path, form, cookie).AssertStatus(http.StatusUnprocessableEntity)
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil, cookie).AssertOK().
		AssertProp("profile.name", "Новое имя").
		AssertFlashMissing("notification")

	form.Set("name", "Stale update")
	form.Set("_token", "outdated")
	browser := client.WithHeader("Accept", "text/html").WithHeader("Sec-Fetch-Site", "same-origin")
	sendAdminCookieRequest(t, browser, http.MethodPost, path, form, cookie).
		AssertStatus(http.StatusSeeOther).AssertRedirect(path)
	sendAdminCookieRequest(t, browser, http.MethodGet, path, nil, cookie).AssertOK().
		AssertProp("profile.name", "Новое имя").
		AssertFlash("notification.type", "warning").
		AssertFlash("notification.message", "Форма устарела. Повторите действие в новой форме.")

	expired := sendAdminCookieRequest(t, browser, http.MethodPost, path, form).
		AssertStatus(http.StatusSeeOther).AssertRedirect(path)
	guest := flintWireCookie(t, expired)
	reauth := recoveryLogin + "?return_to=" + url.QueryEscape(path)
	sendAdminCookieRequest(t, browser, http.MethodGet, path, nil, guest).AssertRedirect(reauth)
	sendAdminCookieRequest(t, browser, http.MethodGet, reauth, nil, guest).AssertOK().
		AssertSee("The form expired. Try again with the new form.")
}
