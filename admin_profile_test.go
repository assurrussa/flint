package flint_test

import (
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

func TestIndependentProfileNameFlash(t *testing.T) {
	language := "en"
	locale := flint.Module{
		ID: "test.profile.locale",
		Share: func(_ *web.Request, state *flint.PanelState) error {
			state.Locale = language
			return nil
		},
	}
	app := policyBrowser(t, flint.AdminSecurityConfig{}, locale)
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
}
