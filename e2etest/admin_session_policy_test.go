package e2etest_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	flintadminauth "github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/inbox"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panel"
)

const policyPrefix = "pol_"

func policyBrowser(t *testing.T, cfg flintadminauth.SecurityConfig, modules ...flint.Module) *laraveltest.Client {
	t.Helper()
	all := append([]flint.Module{flintadminauth.Module(flintadminauth.Config{Security: cfg})}, modules...)
	panel := flint.New(flint.Config{}, all...)
	return startPolicyBrowser(t, appearanceAppOptions(t, panel, policyPrefix), false)
}

func startPolicyBrowser(t *testing.T, options laravel.Options, refresh bool) *laraveltest.Client {
	t.Helper()
	testOptions := []laraveltest.Option{laraveltest.Env(map[string]string{
		"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4",
	})}
	if refresh {
		testOptions = append(testOptions, laraveltest.RefreshDatabase)
	}
	app := laraveltest.New(t, options, testOptions...)
	if !refresh {
		app.Command("migrate --force").AssertSuccessful()
	}
	app.Command("flint:admin:create "+recoveryEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword)).AssertSuccessful()
	return app.FreezeSecond()
}

func policyLogin(t *testing.T, client *webtest.Client, target string, remember bool) *webtest.Response {
	t.Helper()
	page := sendAdminCookieRequest(t, client, http.MethodGet, target, nil).AssertOK()
	form := adminCredentials(page.Request.Session().Token())
	if id := guestDocumentData(t, page.Body).View.form("login").Hidden["attempt"]; id != "" {
		form.Set("attempt", id)
	}
	if remember {
		form.Set("remember", "1")
	}
	return sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin, form, flintWireCookie(t, page))
}

type sessionBackend struct {
	name, variable string
	driver         db.Driver
}

func sessionDatabases() []sessionBackend {
	return []sessionBackend{
		{"sqlite", "", sqlite.Driver},
		{"postgres", "FLINT_TEST_ADMIN_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_ADMIN_MYSQL_URL", mysql.Driver},
	}
}

func (backend sessionBackend) databaseURL(t *testing.T) string {
	t.Helper()
	if backend.variable == "" {
		return ""
	}
	databaseURL := os.Getenv(backend.variable)
	if databaseURL == "" {
		t.Skip("set " + backend.variable + " to a disposable database")
	}
	return databaseURL
}

func (backend sessionBackend) options(t *testing.T, panel *flint.Panel) laravel.Options {
	t.Helper()
	options := appearanceAppOptions(t, panel, policyPrefix)
	if backend.driver != nil {
		options.Drivers = []db.Driver{backend.driver}
	}
	if databaseURL := backend.databaseURL(t); databaseURL != "" {
		options.Env = options.Env.With(map[string]string{"DATABASE_URL": databaseURL})
	}
	return options
}

// RefreshDatabase migrates a shared copy only once per test binary. Give
// the optional SSO tables a separate schema from the password-only copy
// using the dedicated admin test database and Laravel's test transactions.
func (backend sessionBackend) socialBrowser(t *testing.T, panel *flint.Panel) *laraveltest.Client {
	t.Helper()
	options := backend.options(t, panel)
	if backend.variable != "" {
		options.Config = config.FromEnv(options.Env.With(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"}))
	}
	return startPolicyBrowser(t, options, true)
}

func TestLocalSessionDeadlines(t *testing.T) {
	const rememberLife = 4 * 24 * time.Hour
	for _, backend := range sessionDatabases() {
		t.Run(backend.name, func(t *testing.T) {
			panel := flint.New(flint.Config{}, flintadminauth.Module(flintadminauth.Config{
				Security: flintadminauth.SecurityConfig{RememberDuration: rememberLife},
			}))
			verifyLocalSessionDeadlines(t, startPolicyBrowser(t, backend.options(t, panel), true), rememberLife)
		})
	}
}

func verifyLocalSessionDeadlines(t *testing.T, app *laraveltest.Client, rememberLife time.Duration) {
	t.Helper()
	client := app.Client.WithoutRedirects().WithHeader("Sec-Fetch-Mode", "navigate")
	guest := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	guestCookie := flintWireCookie(t, guest)
	app.Travel(time.Minute)
	sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil, guestCookie).
		AssertOK().AssertCookieMissing(adminauth.SessionCookie)

	login := policyLogin(t, client, recoveryLogin, true).AssertRedirect("/admin")
	remembered := flintWireCookie(t, login)
	if remembered.MaxAge != int(rememberLife.Seconds()) || !remembered.Expires.Equal(app.Now().Add(rememberLife)) {
		t.Fatalf("unexpected remember cookie lifetime, got %d seconds ending %s", remembered.MaxAge, remembered.Expires)
	}
	start := app.Now()
	app.TravelTo(start.Add(rememberLife - time.Second))
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, remembered).AssertOK()
	rows := db.Table(policyPrefix + "admin_sessions")
	saved, err := rows.WhereEq("id", login.Request.Session().ID()).First[struct{ IdleExpiresAt *int64 }](app.Context())
	if err != nil || saved.IdleExpiresAt != nil {
		t.Fatalf("remembered session did not preserve its null idle deadline: %v", err)
	}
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
	active := rows.WhereEq("id", id).WhereGt("expires_at", app.Now().UnixMilli())
	if n, err := active.Count(app.Context()); err != nil || n != 0 {
		t.Fatalf("active session after absolute deadline: n=%d err=%v", n, err)
	}
}

func TestPanelDocumentNavigationRefreshesLocalSession(t *testing.T) {
	viewer := flint.Principal{Namespace: panel.AdminNamespace, Subject: "1"}
	p := flint.New(flint.Config{},
		flintadminauth.Module(),
		access.Module(access.Config{Headless: true, Source: &accessFixtureSource{snapshot: access.Snapshot{
			Generation: 1, Members: []flint.Principal{viewer}, Superusers: []flint.Principal{viewer},
			Roles: []access.Role{{ID: "reader", Name: "Reader"}},
		}}}),
		inbox.Preferences(inbox.PreferencesConfig{
			Kinds: []inbox.Kind{{
				ID: "report", Title: "Report", Channels: []string{inbox.Mail}, Default: inbox.Mail,
			}},
			VerifiedContacts: func(context.Context, flint.Principal) (map[string]inbox.Contact, error) {
				return map[string]inbox.Contact{}, nil
			},
		}),
		flint.RolePreview(), flint.Settings(), flint.Locale(),
	)
	app := startPolicyBrowser(t, appearanceAppOptions(t, p, policyPrefix), false)
	if err := p.Access().Start(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Access().Stop)
	waitForAccess(t, p)

	client := app.Client.WithoutRedirects().WithHeader("Sec-Fetch-Mode", "navigate")
	prefetch := client.WithHeader("Sec-Purpose", "prefetch")
	preview := "/admin/access/preview/view/reader/" + base64.RawURLEncoding.EncodeToString([]byte("/admin"))
	for _, page := range []struct{ name, path string }{
		{"preview root", preview},
		{"preview page", preview + "/settings/interface"},
		{"notifications", prefsURL},
	} {
		t.Run(page.name, func(t *testing.T) {
			login := policyLogin(t, client, recoveryLogin, false).AssertRedirect("/admin")
			cookie := flintWireCookie(t, login)
			sessionID := login.Request.Session().ID()
			app.Travel(time.Hour)

			sendAdminCookieRequest(t, prefetch, http.MethodGet, page.path, nil, cookie).AssertOK()
			assertIdleDeadline(t, app, sessionID, app.Now().Add(time.Hour))

			sendAdminCookieRequest(t, client, http.MethodGet, page.path, nil, cookie).AssertOK()
			assertIdleDeadline(t, app, sessionID, app.Now().Add(2*time.Hour))
			app.Travel(time.Hour)
			sendAdminCookieRequest(t, client, http.MethodGet, page.path, nil, cookie).AssertOK()
		})
	}
}

func assertIdleDeadline(t *testing.T, app *laraveltest.Client, sessionID string, want time.Time) {
	t.Helper()
	rows := db.Table(policyPrefix+"admin_sessions").WhereEq("id", sessionID)
	row, err := rows.First[struct{ IdleExpiresAt int64 }](app.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := time.UnixMilli(row.IdleExpiresAt); !got.Equal(want) {
		t.Fatalf("session idle deadline = %s, want %s", got, want)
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
	app := policyBrowser(t, flintadminauth.SecurityConfig{}, module)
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

func TestReturnToSortedListAfterLocalLogin(t *testing.T) {
	const page = "Flint/Resources/Index"
	module := flint.Module{ID: "test.sorted", Pages: []string{page}, Routes: []flint.Route{
		{Method: http.MethodGet, Path: "/sorted", Page: page, Handler: func(r *web.Request) *web.Response {
			return web.Text(r.URL.RawQuery)
		}},
	}}
	client := policyBrowser(t, flintadminauth.SecurityConfig{}, module).Client.WithoutRedirects()
	const query = "filter.active=true&page=2&sort=-displayName"
	const target = "/admin/sorted?" + query
	entry := recoveryLogin + "?" + url.Values{"return_to": {target}}.Encode()
	sendAdminCookieRequest(t, client, http.MethodGet, target, nil).AssertRedirect(entry)
	login := policyLogin(t, client, entry, false).AssertRedirect(target)
	sendAdminCookieRequest(t, client, http.MethodGet, target, nil, flintWireCookie(t, login)).AssertOK().AssertSee(query)

	for _, invalid := range []string{"sort=", "sort=--name", "sort=name%2Fedit", "sort=name&sort=-name"} {
		entry := recoveryLogin + "?" + url.Values{"return_to": {"/admin/sorted?" + invalid}}.Encode()
		policyLogin(t, client, entry, false).AssertRedirect("/admin")
	}
}

func TestReturnToAccountSettings(t *testing.T) {
	app := policyBrowser(t, flintadminauth.SecurityConfig{})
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
	app := policyBrowser(t, flintadminauth.SecurityConfig{MFA: flintadminauth.MFARequired})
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
	secret := guestDocumentData(t, page.Body).View.Key
	if !testTOTPSecret.MatchString(secret) {
		t.Fatal("setup secret absent")
	}
	form := url.Values{"action": {"confirm"}, "code": {browserTOTP(t, secret)}, "_token": {page.Request.Session().Token()}}
	done := sendAdminCookieRequest(t, client, http.MethodPost, factorPath, form, pending).AssertOK()
	if !guestDocumentData(t, done.Body).View.linksTo(target) {
		t.Fatal("completed MFA lost its return destination")
	}
	cookie := flintWireCookie(t, done)
	if cookie.MaxAge != 7*24*60*60 || cookie.Value == pending.Value {
		t.Fatal("MFA did not issue a fresh remembered session")
	}
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, pending).AssertRedirect(recoveryLogin)
}
