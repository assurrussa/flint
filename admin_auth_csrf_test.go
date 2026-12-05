package flint_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/assurrussa/flint/internal/adminauth"
)

func TestStaleBrowserLoginRedirectsToFreshFormWithNotice(t *testing.T) {
	client := newAdminCookieClient(t).WithHeader("Accept", "text/html").WithHeader("Accept-Language", "ru")
	stale := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	current := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	currentCookie := flintWireCookie(t, current)
	posted := sendAdminCookieRequest(t, client.WithHeader("Sec-Fetch-Site", "same-origin"), http.MethodPost,
		recoveryLogin, adminCredentials(stale.Request.Session().Token()), currentCookie)
	posted.AssertStatus(http.StatusSeeOther).AssertRedirect(recoveryLogin)

	const notice = "Форма устарела. Повторите действие в новой форме."
	fresh := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil, currentCookie).
		AssertOK().AssertSee(notice)
	sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil, currentCookie).AssertOK().AssertDontSee(notice)
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, currentCookie).AssertRedirect(recoveryLogin)
	sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin,
		adminCredentials(fresh.Request.Session().Token()), currentCookie).AssertRedirect("/admin")
}

func TestStaleBrowserLoginKeepsItsReturnAttempt(t *testing.T) {
	client := newAdminCookieClient(t).WithHeader("Accept", "text/html").WithHeader("Sec-Fetch-Site", "same-origin")
	const target = "/admin/settings/profile?page=2#profile-details"
	entry := recoveryLogin + "?return_to=" + url.QueryEscape(target)
	login := sendAdminCookieRequest(t, client, http.MethodGet, entry, nil).AssertOK()
	cookie := flintWireCookie(t, login)
	attempt := renderedAttempt.FindStringSubmatch(login.Body)
	if len(attempt) != 2 {
		t.Fatal("login did not render a return attempt")
	}
	form := adminCredentials("stale-token")
	form.Set("attempt", attempt[1])
	retryURL := recoveryLogin + "?attempt=" + url.QueryEscape(attempt[1])
	sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin, form, cookie).AssertRedirect(retryURL)
	fresh := sendAdminCookieRequest(t, client, http.MethodGet, retryURL, nil, cookie).AssertOK()
	form.Set("_token", fresh.Request.Session().Token())
	sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin, form, cookie).AssertRedirect(target)
}

func TestStaleLoginKeepsFallbackAndProtocolResponses(t *testing.T) {
	client := newAdminCookieClient(t)
	page := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	cookie := flintWireCookie(t, page)
	stale := adminCredentials("invalid-csrf-token")
	for _, site := range []string{"", "cross-site"} {
		t.Run("HTML/"+site, func(t *testing.T) {
			browser := client.WithHeader("Accept", "text/html").WithHeader("Sec-Fetch-Site", site)
			sendAdminCookieRequest(t, browser, http.MethodPost, recoveryLogin, stale, cookie).
				AssertStatus(419).AssertHeader(adminauth.CSRFMismatchHeader, "1").
				AssertHeaderContains("Content-Type", "text/html").AssertHeaderMissing("Set-Cookie").
				AssertSee("Open a fresh form and try again.").AssertSeeHTML(`href="/admin/login"`)
		})
	}
	for _, mode := range []struct{ name, accept, inertia string }{
		{name: "JSON", accept: "application/json"},
		{name: "Inertia", accept: "text/html", inertia: "true"},
	} {
		t.Run(mode.name, func(t *testing.T) {
			request := client.WithHeader("Accept", mode.accept).WithHeader("X-Inertia", mode.inertia).
				WithHeader("Sec-Fetch-Site", "same-origin")
			sendAdminCookieRequest(t, request, http.MethodPost, recoveryLogin, stale, cookie).
				AssertStatus(419).AssertHeader(adminauth.CSRFMismatchHeader, "1").
				AssertHeaderContains("Content-Type", "text/plain").AssertSee("CSRF token mismatch.")
		})
	}
	// Ambiguous session rejection happens before CSRF and cannot be retried as a token mismatch.
	sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin, stale, cookie, cookie).
		AssertStatus(419).AssertHeaderMissing(adminauth.CSRFMismatchHeader)
}
