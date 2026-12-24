package e2etest_test

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	flintadminauth "github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/internal/adminauth"
)

const (
	recoveryOrigin   = "https://admin.example.test"
	recoveryDomain   = "example.test"
	recoveryLogin    = "/admin/login"
	recoveryEmail    = "admin@example.test"
	recoveryPassword = "test-flint-admin-password"
)

func TestIndependentAdminRejectsDuplicateSessionCookies(t *testing.T) {
	client := newAdminCookieClient(t)
	first := loginForCookie(t, client)
	second := loginForCookie(t, client)
	page := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil, first).AssertOK()
	form := adminCredentials(page.Request.Session().Token())

	for _, tc := range []struct {
		name, method, path string
		form               url.Values
	}{
		{name: "protected read", method: http.MethodGet, path: "/admin"},
		{name: "logout", method: http.MethodPost, path: "/admin/logout", form: form},
		{name: "login submission", method: http.MethodPost, path: recoveryLogin, form: form},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sendAdminCookieRequest(t, client, tc.method, tc.path, tc.form, first, second).
				AssertStatus(419).AssertHeaderMissing("Set-Cookie")
		})
	}

	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, first).AssertOK()
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, second).AssertOK()
}

func TestIndependentAdminLoginRecoversDuplicateSessionCookies(t *testing.T) {
	client := newAdminCookieClient(t)
	first := loginForCookie(t, client)
	second := loginForCookie(t, client)
	oldPage := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil, first).AssertOK()
	oldToken := oldPage.Request.Session().Token()
	loginURL := oldPage.Request.URL

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		t.Run(method, func(t *testing.T) {
			jar := conflictingCookieJar(t, loginURL, first, second)
			page := sendAdminCookieRequest(t, client, method, recoveryLogin, nil, jar.Cookies(loginURL)...).AssertOK()
			jar.SetCookies(loginURL, (&http.Response{Header: page.Header}).Cookies())
			guest := jar.Cookies(loginURL)
			if len(guest) != 1 || guest[0].Value == first.Value || guest[0].Value == second.Value {
				t.Fatal("the login page did not replace conflicting cookies with one new session")
			}
			sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, guest...).AssertRedirect(recoveryLogin)
			if method == http.MethodHead {
				page = sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil, guest...).AssertOK()
			}
			token := page.Request.Session().Token()
			if token == "" || token == oldToken || !strings.Contains(page.Body, `name="csrf-token" content="`+token+`"`) {
				t.Fatal("the login page did not render a fresh guest CSRF token")
			}
			sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin, adminCredentials(oldToken), guest...).AssertStatus(419)
			sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin, adminCredentials(token), guest...).AssertRedirect("/admin")
		})
	}

	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, first).AssertOK()
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, second).AssertOK()
}

func conflictingCookieJar(t *testing.T, target *url.URL, first, second *http.Cookie) *cookiejar.Jar {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	jar.SetCookies(target, []*http.Cookie{
		first,
		legacyFlintCookie(first.Value, "/", ""),
		legacyFlintCookie(second.Value, recoveryLogin, ""),
		legacyFlintCookie(second.Value, second.Path, recoveryDomain),
	})
	if got := len(jar.Cookies(target)); got != 4 {
		t.Fatalf("fixture sent %d cookies, want 4", got)
	}
	return jar
}

func legacyFlintCookie(value, path, domain string) *http.Cookie {
	return &http.Cookie{
		Name: adminauth.SessionCookie, Value: value, Path: path, Domain: domain,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	}
}

func newAdminCookieClient(t *testing.T) *webtest.Client {
	t.Helper()
	panel := flint.New(flint.Config{}, flintadminauth.Module())
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "cookie_recovery_"), laraveltest.Env(map[string]string{
		"APP_URL": recoveryOrigin, "SESSION_DOMAIN": "." + recoveryDomain, "BCRYPT_ROUNDS": "4",
	}))
	client.Command("migrate --force").AssertSuccessful()
	client.Command("flint:admin:create "+recoveryEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword),
	).AssertSuccessful()
	return client.Client.WithoutRedirects()
}

func loginForCookie(t *testing.T, client *webtest.Client) *http.Cookie {
	t.Helper()
	page := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	guest := flintWireCookie(t, page)
	form := adminCredentials(page.Request.Session().Token())
	login := sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin, form, guest).AssertRedirect("/admin")
	return flintWireCookie(t, login)
}

func flintWireCookie(t *testing.T, response *webtest.Response) *http.Cookie {
	t.Helper()
	for _, cookie := range (&http.Response{Header: response.Header}).Cookies() {
		if cookie.Name == adminauth.SessionCookie {
			return cookie
		}
	}
	t.Fatal("response did not issue a Flint session cookie")
	return nil
}

func adminCredentials(token string) url.Values {
	return url.Values{"email": {recoveryEmail}, "password": {recoveryPassword}, "_token": {token}}
}

func sendAdminCookieRequest(
	t *testing.T, client *webtest.Client, method, path string, form url.Values, cookies ...*http.Cookie,
) *webtest.Response {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, recoveryOrigin+path, strings.NewReader(form.Encode()))
	if form != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if len(cookies) == 0 {
		// Use a new guest even if the test client's shared jar has a session.
		request.Header.Set("Cookie", adminauth.SessionCookie+"=")
	}
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	return client.Do(request)
}
