package e2etest_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/assurrussa/flint/internal/adminauth"
)

func TestStaleBrowserLoginRedirectsToFreshFormWithNotice(t *testing.T) {
	t.Parallel()
	client := newAdminCookieClient(t).WithHeader("Accept", "text/html").WithHeader("Accept-Language", "ru")
	stale := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	current := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	currentCookie := flintWireCookie(t, current)
	posted := sendAdminCookieRequest(t, client.WithHeader("Sec-Fetch-Site", "same-origin"), http.MethodPost,
		recoveryLogin, adminCredentials(stale.Request.Session().Token()), currentCookie)
	posted.AssertStatus(http.StatusSeeOther).AssertRedirect(recoveryLogin)

	const notice = "Форма устарела. Повторите действие в новой форме."
	fresh := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil, currentCookie).AssertOK()
	refreshed := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil, currentCookie).AssertOK()
	if guestDocumentData(t, fresh.Body).View.Notice != notice || guestDocumentData(t, refreshed.Body).View.Notice != "" {
		t.Fatal("guest form notice must be shown once")
	}
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, currentCookie).AssertRedirect(recoveryLogin)
	sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin,
		adminCredentials(fresh.Request.Session().Token()), currentCookie).AssertRedirect("/admin")
}

func TestStaleBrowserLoginKeepsItsReturnAttempt(t *testing.T) {
	t.Parallel()
	client := newAdminCookieClient(t).WithHeader("Accept", "text/html").WithHeader("Sec-Fetch-Site", "same-origin")
	const target = "/admin/settings/profile?page=2#profile-details"
	entry := recoveryLogin + "?return_to=" + url.QueryEscape(target)
	login := sendAdminCookieRequest(t, client, http.MethodGet, entry, nil).AssertOK()
	cookie := flintWireCookie(t, login)
	attempt := guestDocumentData(t, login.Body).View.form("login").Hidden["attempt"]
	if attempt == "" {
		t.Fatal("login did not render a return attempt")
	}
	form := adminCredentials("stale-token")
	form.Set("attempt", attempt)
	retryURL := recoveryLogin + "?attempt=" + url.QueryEscape(attempt)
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
			failure := sendAdminCookieRequest(t, browser, http.MethodPost, recoveryLogin, stale, cookie).
				AssertStatus(419).AssertHeader(adminauth.CSRFMismatchHeader, "1").
				AssertHeaderContains("Content-Type", "text/html").AssertHeaderMissing("Set-Cookie").
				AssertSee("Open a fresh form and try again.")
			if !guestDocumentData(t, failure.Body).View.linksTo("/admin/login") {
				t.Fatal("guest error lost the return-to-login action")
			}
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
