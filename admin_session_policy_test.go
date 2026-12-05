package flint_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
)

const policyPrefix = "pol_"

var renderedAttempt = regexp.MustCompile(`name="attempt" value="([a-zA-Z0-9]+)"`)

func policyBrowser(t *testing.T, cfg flint.AdminSecurityConfig, modules ...flint.Module) *laraveltest.Client {
	t.Helper()
	panel := flint.NewWithModules(flint.Config{IndependentAuth: true, AdminSecurity: cfg}, modules...)
	app := laraveltest.New(t, appearanceAppOptions(t, panel, policyPrefix), laraveltest.Env(map[string]string{
		"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4",
	}))
	app.Command("migrate --force").AssertSuccessful()
	app.Command("flint:admin:create "+recoveryEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword)).AssertSuccessful()
	return app.FreezeSecond()
}

func policyLogin(t *testing.T, client *webtest.Client, target string, remember bool) *webtest.Response {
	t.Helper()
	page := sendAdminCookieRequest(t, client, http.MethodGet, target, nil).AssertOK()
	form := adminCredentials(page.Request.Session().Token())
	if id := renderedAttempt.FindStringSubmatch(page.Body); len(id) == 2 {
		form.Set("attempt", id[1])
	}
	if remember {
		form.Set("remember", "1")
	}
	return sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin, form, flintWireCookie(t, page))
}

func TestLocalSessionDeadlines(t *testing.T) {
	const rememberLife = 4 * 24 * time.Hour
	app := policyBrowser(t, flint.AdminSecurityConfig{RememberDuration: rememberLife})
	client := app.Client.WithoutRedirects()
	login := policyLogin(t, client, recoveryLogin, true).AssertRedirect("/admin")
	remembered := flintWireCookie(t, login)
	if remembered.MaxAge != int(rememberLife.Seconds()) || !remembered.Expires.Equal(app.Now().Add(rememberLife)) {
		t.Fatalf("unexpected remember cookie lifetime, got %d seconds ending %s", remembered.MaxAge, remembered.Expires)
	}
	start := app.Now()
	app.TravelTo(start.Add(rememberLife - time.Second))
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, remembered).AssertOK()
	app.Travel(time.Second)
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, remembered).AssertRedirect(recoveryLogin)

	login = policyLogin(t, client, recoveryLogin, false).AssertRedirect("/admin")
	ordinary := flintWireCookie(t, login)
	if ordinary.MaxAge != 0 || !ordinary.Expires.IsZero() {
		t.Fatal("unchecked login set a persistent cookie")
	}
	id := login.Request.Session().ID()
	for range 23 {
		app.Travel(time.Hour)
		sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, ordinary).AssertOK()
	}
	app.Travel(time.Hour)
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, ordinary).AssertRedirect(recoveryLogin)
	rows := db.Table(policyPrefix+"admin_sessions").WhereEq("id", id).WhereGt("expires_at", app.Now().UnixMilli())
	if n, err := rows.Count(app.Context()); err != nil || n != 0 {
		t.Fatalf("active session after absolute deadline: n=%d err=%v", n, err)
	}
}

func TestReturnToOnceAfterLocalLogin(t *testing.T) {
	status := http.StatusForbidden
	requests := 0
	const page = "Flint/Resources/Index"
	module := flint.Module{ID: "test.record", Pages: []string{page}, Routes: []flint.Route{
		{Method: http.MethodGet, Path: "/records/{id}/edit", Page: page, Handler: func(_ *web.Request) *web.Response {
			requests++
			return web.Text("record").WithStatus(status)
		}},
	}}
	app := policyBrowser(t, flint.AdminSecurityConfig{}, module)
	client := app.Client.WithoutRedirects()
	target := "/admin/records/42/edit?page=2"
	entry := recoveryLogin + "?" + url.Values{"return_to": {target + "#details"}}.Encode()
	sendAdminCookieRequest(t, client, http.MethodGet, target, nil).
		AssertRedirect(recoveryLogin + "?" + url.Values{"return_to": {target}}.Encode())
	login := policyLogin(t, client, entry, false).AssertRedirect(target + "#details")
	active := flintWireCookie(t, login)
	// Another document can finish while the browser is following the login redirect.
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin/settings/profile", nil, active).AssertOK()
	sendAdminCookieRequest(t, client, http.MethodGet, target, nil, active).AssertRedirect("/admin")
	sendAdminCookieRequest(t, client, http.MethodGet, target, nil, active).AssertStatus(http.StatusForbidden)
	if requests != 2 {
		t.Fatalf("want one handler invocation per GET, got %d", requests)
	}

	status = http.StatusNotFound
	login = policyLogin(t, client, entry, false).AssertRedirect(target + "#details")
	active = flintWireCookie(t, login)
	sendAdminCookieRequest(t, client, http.MethodGet, target, nil, active).AssertRedirect("/admin")
	sendAdminCookieRequest(t, client, http.MethodGet, target, nil, active).AssertStatus(http.StatusNotFound)

	status = http.StatusForbidden
	login = policyLogin(t, client, entry, false).AssertRedirect(target + "#details")
	app.Travel(10 * time.Minute)
	sendAdminCookieRequest(t, client, http.MethodGet, target, nil, flintWireCookie(t, login)).AssertStatus(http.StatusForbidden)

	status = http.StatusServiceUnavailable
	login = policyLogin(t, client, entry, false).AssertRedirect(target + "#details")
	sendAdminCookieRequest(t, client, http.MethodGet, target, nil, flintWireCookie(t, login)).AssertStatus(status)
	for _, invalid := range []string{
		"https://example.org", "//other.test/admin", "/admin/%2Frecords/42/edit",
		"/admin/records/../login", "/admin/auth/sso/callback", target + "&return_to=https%3A%2F%2Fother.test",
	} {
		rejected := recoveryLogin + "?" + url.Values{"return_to": {invalid}}.Encode()
		policyLogin(t, client, rejected, false).AssertRedirect("/admin")
	}
}

func TestReturnToAccountSettings(t *testing.T) {
	app := policyBrowser(t, flint.AdminSecurityConfig{})
	client := app.Client.WithoutRedirects()
	const target = "/admin/auth/account?section=security"
	sendAdminCookieRequest(t, client, http.MethodGet, target, nil).
		AssertRedirect(recoveryLogin + "?return_to=" + url.QueryEscape(target))
	entry := recoveryLogin + "?return_to=" + url.QueryEscape(target+"#confirm-email")
	login := policyLogin(t, client, entry, false).AssertRedirect(target + "#confirm-email")
	sendAdminCookieRequest(t, client, http.MethodGet, target, nil, flintWireCookie(t, login)).AssertOK()
	for _, invalid := range []string{
		target + "#token=fixture", target + "#details%0A", "/admin/auth/reset#details", "/admin/auth/account?section=forgot",
	} {
		rejected := recoveryLogin + "?return_to=" + url.QueryEscape(invalid)
		policyLogin(t, client, rejected, false).AssertRedirect("/admin")
	}
}

func TestRememberRequiresCompletedMFA(t *testing.T) {
	const factorPath = "/admin/auth/factor"
	app := policyBrowser(t, flint.AdminSecurityConfig{MFA: flint.MFARequired})
	client := app.Client.WithoutRedirects()
	const target = "/admin/settings/profile#profile-details"
	login := policyLogin(t, client, recoveryLogin+"?return_to="+url.QueryEscape(target), true).AssertRedirect(factorPath)
	pending := flintWireCookie(t, login)
	if pending.MaxAge != 0 || !pending.Expires.IsZero() {
		t.Fatal("unfinished MFA obtained persistent cookie")
	}
	page := sendAdminCookieRequest(t, client, http.MethodGet, factorPath, nil, pending).AssertOK()
	selectFactor := url.Values{"action": {"setup"}, "kind": {"totp"}, "_token": {page.Request.Session().Token()}}
	sendAdminCookieRequest(t, client, http.MethodPost, factorPath, selectFactor, pending).AssertRedirect(factorPath)
	page = sendAdminCookieRequest(t, client, http.MethodGet, factorPath, nil, pending).AssertOK()
	secret := testTOTPSecret.FindStringSubmatch(page.Body)
	if len(secret) != 2 {
		t.Fatal("setup secret absent")
	}
	form := url.Values{"action": {"confirm"}, "code": {browserTOTP(t, secret[1])}, "_token": {page.Request.Session().Token()}}
	done := sendAdminCookieRequest(t, client, http.MethodPost, factorPath, form, pending).AssertOK()
	if !strings.Contains(done.Body, `href="`+target+`"`) {
		t.Fatal("completed MFA lost its return destination")
	}
	cookie := flintWireCookie(t, done)
	if cookie.MaxAge != 7*24*60*60 || cookie.Value == pending.Value {
		t.Fatal("MFA did not issue a fresh remembered session")
	}
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, pending).AssertRedirect(recoveryLogin)
}
