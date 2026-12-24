package e2etest_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/webtest"

	flintadminauth "github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
)

func TestCSRFRecoveryRetriesOnlyWithSameLiveSession(t *testing.T) {
	t.Parallel()
	client := newAdminCookieClient(t)
	login := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	cookie := flintWireCookie(t, login)
	binding := findCSRFSessionBinding(t, login)
	enhanced := csrfRecoveryClient(client, binding)
	stale := sendAdminCookieRequest(t, enhanced, http.MethodPost, recoveryLogin,
		adminCredentials("stale-token"), cookie).
		AssertStatus(419).AssertHeader(adminauth.CSRFMismatchHeader, "1").
		AssertHeader(adminauth.CSRFRecoveryHeader, "same-session").
		AssertHeader("Cache-Control", "private, no-store").AssertHeaderMissing("Set-Cookie")
	currentToken := stale.Header.Get(adminauth.CSRFTokenHeader)
	if currentToken == "" || currentToken != login.Request.Session().Token() {
		t.Fatal("a marked response must return the current session's CSRF token")
	}
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, cookie).AssertRedirect(recoveryLogin)
	success := sendAdminCookieRequest(t, enhanced, http.MethodPost, recoveryLogin, adminCredentials(currentToken), cookie).
		AssertRedirect("/admin").AssertHeaderMissing(adminauth.CSRFRecoveryHeader)
	authCookie := flintWireCookie(t, success)
	admin := sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, authCookie).AssertOK()
	if findCSRFSessionBinding(t, admin) == binding {
		t.Fatal("the session binding did not rotate at successful authentication")
	}
	form := url.Values{"_token": {admin.Request.Session().Token()}}
	sendAdminCookieRequest(t, enhanced, http.MethodPost, "/admin/logout", form, authCookie).
		AssertStatus(419).AssertHeader(adminauth.CSRFRecoveryHeader, "session-changed").
		AssertHeaderMissing(adminauth.CSRFMismatchHeader).AssertHeaderMissing(adminauth.CSRFTokenHeader).
		AssertHeaderMissing("Set-Cookie")
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, authCookie).AssertOK()
}

func TestCSRFRecoveryDoesNotRenewOtherOrMissingSession(t *testing.T) {
	t.Parallel()
	app := policyBrowser(t, flintadminauth.SecurityConfig{})
	client := app.Client.WithoutRedirects()
	login := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	enhanced := csrfRecoveryClient(client, findCSRFSessionBinding(t, login))
	form := adminCredentials(login.Request.Session().Token())
	sendAdminCookieRequest(t, enhanced, http.MethodPost, recoveryLogin, form).
		AssertStatus(419).AssertHeader(adminauth.CSRFRecoveryHeader, "session-changed").
		AssertHeaderMissing(adminauth.CSRFTokenHeader).AssertHeaderMissing("Set-Cookie")

	other := loginForCookie(t, client)
	app.Travel(2*time.Hour - time.Minute)
	sendAdminCookieRequest(t, enhanced, http.MethodPost, recoveryLogin, form, other).
		AssertStatus(419).AssertHeader(adminauth.CSRFRecoveryHeader, "session-changed").
		AssertHeaderMissing(adminauth.CSRFTokenHeader).AssertHeaderMissing("Set-Cookie")
	app.Travel(2 * time.Minute)
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, other).
		AssertRedirect(recoveryLogin)
}

func TestCSRFRecoveryFailsClosedWithoutSameOriginAndRecognizedBinding(t *testing.T) {
	client := newAdminCookieClient(t)
	login := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	cookie := flintWireCookie(t, login)
	binding := findCSRFSessionBinding(t, login)
	form := adminCredentials(login.Request.Session().Token())
	for _, tc := range []struct{ name, site, binding string }{
		{name: "cross-site", site: "cross-site", binding: binding},
		{name: "same-site", site: "same-site", binding: binding},
		{name: "malformed binding", site: "same-origin", binding: strings.Repeat("z", 64)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := csrfRecoveryClient(client, tc.binding).WithHeader("Sec-Fetch-Site", tc.site)
			sendAdminCookieRequest(t, request, http.MethodPost, recoveryLogin, form, cookie).
				AssertStatus(419).AssertHeader(adminauth.CSRFRecoveryHeader, "unavailable").
				AssertHeaderMissing(adminauth.CSRFMismatchHeader).AssertHeaderMissing(adminauth.CSRFTokenHeader).
				AssertHeaderMissing("Set-Cookie")
		})
	}
}

func TestCSRFRecoveryAcceptsValidSubmissionWithoutFetchMetadata(t *testing.T) {
	t.Parallel()
	client := newAdminCookieClient(t)
	login := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	cookie := flintWireCookie(t, login)
	browser := csrfRecoveryClient(client, findCSRFSessionBinding(t, login)).WithHeader("Sec-Fetch-Site", "")
	sendAdminCookieRequest(t, browser, http.MethodPost, recoveryLogin, adminCredentials("expired"), cookie).
		AssertStatus(419).AssertHeader(adminauth.CSRFRecoveryHeader, "unavailable").
		AssertHeaderMissing(adminauth.CSRFTokenHeader).AssertHeaderMissing("Set-Cookie")
	sendAdminCookieRequest(t, browser, http.MethodPost, recoveryLogin, adminCredentials(login.Request.Session().Token()), cookie).
		AssertRedirect("/admin").AssertHeaderMissing(adminauth.CSRFRecoveryHeader)
}

func TestCSRFRecoveryReturnsSignInWhenAccountSessionIsRevoked(t *testing.T) {
	t.Parallel()
	app := policyBrowser(t, flintadminauth.SecurityConfig{})
	client := app.Client.WithoutRedirects()
	cookie := loginForCookie(t, client)
	const profile = "/admin/settings/profile"
	page := sendAdminCookieRequest(t, client, http.MethodGet, profile, nil, cookie).AssertOK()
	enhanced := csrfRecoveryClient(client, findCSRFSessionBinding(t, page))
	_, err := db.Table(policyPrefix+panelstore.AdminAccounts).WhereEq("email", recoveryEmail).
		Update(app.Context(), db.Values{"security_version": 1})
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"_token": {page.Request.Session().Token()}, "name": {"Fixture profile name"}}
	sendAdminCookieRequest(t, enhanced, http.MethodPost, profile, form, cookie).
		AssertStatus(http.StatusUnauthorized).AssertHeader(adminauth.CSRFRecoveryHeader, "session-changed").
		AssertHeaderMissing(adminauth.CSRFTokenHeader).AssertHeaderMissing(adminauth.CSRFMismatchHeader)
}

func csrfRecoveryClient(client *webtest.Client, binding string) *webtest.Client {
	return client.WithHeader("Accept", "text/html").WithHeader("Sec-Fetch-Site", "same-origin").
		WithHeader(adminauth.SessionBindingHeader, binding)
}

var csrfSessionBindingPattern = regexp.MustCompile(`name="flint-session-binding" content="([a-f0-9]{64})"`)

func findCSRFSessionBinding(t *testing.T, response *webtest.Response) string {
	t.Helper()
	match := csrfSessionBindingPattern.FindStringSubmatch(response.Body)
	if len(match) != 2 || strings.Contains(response.Body, response.Request.Session().ID()) {
		t.Fatal("expected an opaque session binding without revealing the session ID")
	}
	return match[1]
}
