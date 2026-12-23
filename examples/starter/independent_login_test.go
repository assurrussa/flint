package main_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/examples/starter/policies"
)

const (
	adminLoginPath    = "/admin/login"
	adminLogoutPath   = "/admin/logout"
	adminCookieName   = "flint_admin_session"
	independentEmail  = "staff@example.test"
	independentSecret = "flint-test-staff-password"
	hostProbePath     = "/test/host-session"
)

func TestIndependentAdminAndHostSessions(t *testing.T) {
	options := bootstrap.Options(config.NewEnv(map[string]string{
		"APP_KEY":        crypt.GenerateKey(crypt.AES256CBC),
		"APP_ENV":        "testing",
		"APP_URL":        "http://127.0.0.1",
		"DATABASE_URL":   "sqlite:" + filepath.Join(t.TempDir(), "starter.sqlite"),
		"SESSION_DRIVER": "cookie",
		"FLINT_ACCESS":   "false",
	}))
	hostRoutes := options.Routes.Web
	options.Routes.Web = func(router *routing.Router, cfg *config.Config) {
		hostRoutes(router, cfg)
		router.Get(hostProbePath, func(r *web.Request) *web.Response {
			return web.JSON(hostSession{ID: auth.ID(r), Token: r.Session().Token()})
		})
	}
	setup := laraveltest.New(t, options)
	setup.Command("migrate --force").AssertSuccessful()
	setup.Command("db:seed --force").AssertSuccessful()
	setup.Command("flint:admin:create "+independentEmail,
		laraveltest.Answer("Administrator password", independentSecret),
		laraveltest.Answer("Repeat the administrator password", independentSecret),
	).AssertSuccessful()
	_, err := db.Table("users").WhereEq("email", independentEmail).First[struct{ ID int64 }](setup.Context())
	if !db.IsNotFound(err) {
		t.Fatalf("independent administrator unexpectedly present in the host user table: %v", err)
	}
	var hostLogins, hostLogouts atomic.Int32
	options.Listeners = append(options.Listeners,
		laravel.Listen(func(context.Context, auth.LoggedIn[models.User]) error {
			hostLogins.Add(1)
			return nil
		}),
		laravel.Listen(func(context.Context, auth.LoggedOut[models.User]) error {
			hostLogouts.Add(1)
			return nil
		}),
	)
	browser := openStarterBrowser(t, options)

	hostLogin := browser.get("/login")
	hostLogin.wantStatus(t, http.StatusOK)
	hostToken := formToken(t, hostLogin.body)
	browser.postForm("/login", url.Values{"email": {seeders.DemoEmail}, "password": {seeders.DemoPassword}, "_token": {hostToken}}).
		wantRedirect(t, "/")
	host := browser.hostSession()
	if host.ID == "" {
		t.Fatal("host login did not establish a session")
	}

	browser.get("/admin").wantRedirect(t, adminLoginPath)
	browser.loginAdmin(host.Token)
	admin := browser.wantAdmin()
	browser.get("/admin/access").wantStatus(t, http.StatusNotFound) // The management module is opt-in.
	browser.get("/admin/settings/appearance").wantStatus(t, http.StatusOK)
	if got := browser.hostSession().ID; got != host.ID {
		t.Fatalf("Flint sign-in changed the host user from %q to %q", host.ID, got)
	}

	adminToken := csrfMeta(t, admin.body)
	browser.postForm(adminLogoutPath, url.Values{"_token": {host.Token}}).wantStatus(t, 419)
	browser.wantAdmin()
	signedInCookie := browser.adminCookie()
	browser.postForm(adminLogoutPath, url.Values{"_token": {adminToken}}).wantRedirect(t, adminLoginPath)
	browser.get("/admin").wantRedirect(t, adminLoginPath)
	expiredVisit := browser.send(http.MethodGet, "/admin", "", http.Header{"X-Inertia": {"true"}})
	expiredVisit.wantStatus(t, http.StatusConflict)
	if location := expiredVisit.headers.Get("X-Inertia-Location"); location != adminLoginPath {
		t.Fatalf("Inertia visit after logout sent to %q, want %s", location, adminLoginPath)
	}
	if got := browser.hostSession().ID; got != host.ID {
		t.Fatalf("Flint logout changed the host user from %q to %q", host.ID, got)
	}
	browser.replayCookie(signedInCookie).wantRedirect(t, adminLoginPath)

	browser.loginAdmin("")
	if hostLogins.Load() != 1 || hostLogouts.Load() != 0 {
		t.Fatalf("host events after independent sign-in and sign-out: logins=%d logouts=%d", hostLogins.Load(), hostLogouts.Load())
	}
	currentHost := browser.hostSession()
	browser.postForm("/logout", url.Values{"_token": {currentHost.Token}}).wantRedirect(t, "/login")
	if got := browser.hostSession().ID; got != "" {
		t.Fatalf("host logout left host user %q signed in", got)
	}
	if hostLogins.Load() != 1 || hostLogouts.Load() != 1 {
		t.Fatalf("host events after host sign-out: logins=%d logouts=%d", hostLogins.Load(), hostLogouts.Load())
	}
	browser.wantAdmin()
}

type hostSession struct {
	ID    string `json:"id"`
	Token string `json:"token"`
}

type starterBrowser struct {
	t      *testing.T
	client *http.Client
	base   *url.URL
}

func openStarterBrowser(t *testing.T, options laravel.Options, panel ...*flint.Panel) starterBrowser {
	t.Helper()
	app, err := laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	if len(panel) > 0 {
		if err := panel[0].Access().Start(app.Context(t.Context())); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(panel[0].Access().Stop)
		deadline, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		if err := panel[0].Access().WaitReady(deadline); err != nil {
			t.Fatalf("no access snapshot at startup: %v", err)
		}
	}
	server := httptest.NewServer(app)
	t.Cleanup(server.Close)
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := server.Client()
	client.CheckRedirect = refuseRedirect
	client.Timeout = 10 * time.Second
	client.Jar = jar
	return starterBrowser{t: t, client: client, base: base}
}

func refuseRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

type starterResponse struct {
	status  int
	headers http.Header
	body    string
	cookies []*http.Cookie
}

func (r starterResponse) wantStatus(t *testing.T, status int) {
	t.Helper()
	if r.status != status {
		t.Fatalf("response status %d, want %d", r.status, status)
	}
}

func (r starterResponse) wantRedirect(t *testing.T, destination string) {
	t.Helper()
	location := r.headers.Get("Location")
	if r.status < 300 || r.status >= 400 || location != destination {
		t.Fatalf("response status %d, Location %q, want redirect to %q", r.status, location, destination)
	}
}

func (b starterBrowser) get(path string) starterResponse {
	return b.send(http.MethodGet, path, "", nil)
}

func (b starterBrowser) postForm(path string, data url.Values) starterResponse {
	return b.send(http.MethodPost, path, data.Encode(), http.Header{
		"Content-Type": {"application/x-www-form-urlencoded"},
	})
}

func (b starterBrowser) send(method, path, body string, headers http.Header, cookies ...*http.Cookie) starterResponse {
	b.t.Helper()
	request, err := http.NewRequestWithContext(b.t.Context(), method, b.base.String()+path, strings.NewReader(body))
	if err != nil {
		b.t.Fatal(err)
	}
	for key, values := range headers {
		request.Header[key] = values
	}
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	response, err := b.client.Do(request)
	if err != nil {
		b.t.Fatal(err)
	}
	defer response.Body.Close()
	contents, err := io.ReadAll(response.Body)
	if err != nil {
		b.t.Fatal(err)
	}
	return starterResponse{
		status: response.StatusCode, headers: response.Header, body: string(contents), cookies: response.Cookies(),
	}
}

func (b starterBrowser) hostSession() hostSession {
	b.t.Helper()
	response := b.send(http.MethodGet, hostProbePath, "", http.Header{"Accept": {"application/json"}})
	response.wantStatus(b.t, http.StatusOK)
	var result hostSession
	if err := json.Unmarshal([]byte(response.body), &result); err != nil {
		b.t.Fatalf("decode host session probe: %v", err)
	}
	return result
}

func (b starterBrowser) loginAdmin(hostToken string) {
	b.t.Helper()
	page := b.get(adminLoginPath)
	page.wantStatus(b.t, http.StatusOK)
	for _, cookie := range page.cookies {
		if cookie.Name == "XSRF-TOKEN" {
			b.t.Fatal("Flint sign-in emitted the host's XSRF cookie")
		}
	}
	for _, cookie := range b.client.Jar.Cookies(b.base) {
		if cookie.Name == adminCookieName {
			b.t.Fatal("the Flint session cookie would be sent to the host homepage")
		}
	}
	before := b.adminCookie()
	login := url.Values{"email": {independentEmail}, "password": {independentSecret}}
	if hostToken != "" {
		login.Set("_token", hostToken)
		b.postForm(adminLoginPath, login).wantStatus(b.t, 419)
	}
	login.Set("_token", formToken(b.t, page.body))
	if hostToken != "" {
		login.Set("password", "incorrect-test-password")
		denied := b.postForm(adminLoginPath, login)
		denied.wantStatus(b.t, http.StatusUnprocessableEntity)
		if !strings.Contains(denied.body, "Email or password is incorrect.") ||
			!strings.Contains(denied.body, `"action":"/admin/login"`) {
			b.t.Fatal("the failed login did not render a usable form and error")
		}
		login.Set("password", independentSecret)
	}
	response := b.postForm(adminLoginPath, login)
	response.wantRedirect(b.t, "/admin")
	if before.Value == b.adminCookie().Value {
		b.t.Fatal("Flint authentication did not rotate its session cookie")
	}
	b.replayCookie(before).wantRedirect(b.t, adminLoginPath)
	for _, cookie := range response.cookies {
		if cookie.Name == adminCookieName {
			if cookie.Path != "/admin" || cookie.Domain != "" || !cookie.HttpOnly {
				b.t.Fatalf("invalid Flint cookie scope: path=%q, domain=%q, HttpOnly=%v", cookie.Path, cookie.Domain, cookie.HttpOnly)
			}
			return
		}
	}
	b.t.Fatal("Flint did not send its session cookie after login")
}

func (b starterBrowser) replayCookie(cookie *http.Cookie) starterResponse {
	b.t.Helper()
	b.client = &http.Client{CheckRedirect: refuseRedirect, Timeout: 10 * time.Second}
	return b.send(http.MethodGet, "/admin", "", nil, cookie)
}

func (b starterBrowser) adminCookie() *http.Cookie {
	b.t.Helper()
	adminURL := *b.base
	adminURL.Path = "/admin"
	for _, cookie := range b.client.Jar.Cookies(&adminURL) {
		if cookie.Name == adminCookieName {
			return cookie
		}
	}
	b.t.Fatal("Flint session cookie absent")
	return nil
}

func (b starterBrowser) wantAdmin() starterResponse {
	b.t.Helper()
	response := b.get("/admin")
	response.wantStatus(b.t, http.StatusOK)
	match := initialPagePattern.FindStringSubmatch(response.body)
	if len(match) != 2 {
		b.t.Fatal("panel response lacks the initial Inertia page")
	}
	var page struct {
		Props struct {
			NativeForms bool `json:"nativeForms"`
			Profile     struct {
				Email     string `json:"email"`
				LogoutURL string `json:"logoutUrl"`
			} `json:"profile"`
		} `json:"props"`
	}
	if err := json.Unmarshal([]byte(match[1]), &page); err != nil {
		b.t.Fatalf("decode the Flint panel page: %v", err)
	}
	if !page.Props.NativeForms || page.Props.Profile.Email != independentEmail || page.Props.Profile.LogoutURL != adminLogoutPath {
		b.t.Fatalf("unexpected panel account or session features: %+v", page.Props)
	}
	return response
}

var (
	formTokenPattern   = regexp.MustCompile(`name="_token" value="([^"]+)"`)
	csrfMetaPattern    = regexp.MustCompile(`name="csrf-token" content="([^"]+)"`)
	initialPagePattern = regexp.MustCompile(`(?s)<script data-page="[^"]+" type="application/json">(.*?)</script>`)
)

func formToken(t *testing.T, body string) string {
	t.Helper()
	if strings.Contains(body, `id="flint-document-data"`) {
		return csrfMeta(t, body)
	}
	return tokenMatch(t, formTokenPattern, body)
}

func csrfMeta(t *testing.T, body string) string {
	t.Helper()
	return tokenMatch(t, csrfMetaPattern, body)
}

func tokenMatch(t *testing.T, pattern *regexp.Regexp, body string) string {
	t.Helper()
	match := pattern.FindStringSubmatch(body)
	if len(match) != 2 {
		t.Fatal("response lacks a CSRF token")
	}
	return match[1]
}

func TestAccessMembershipInBothSignInModes(t *testing.T) {
	cases := []struct {
		name        string
		independent bool
		admitted    bool
	}{
		{"host member", false, true},
		{"host outsider", false, false},
		{"independent member", true, true},
		{"independent outsider", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { testAccessSignIn(t, tc.independent, tc.admitted) })
	}
}

func testAccessSignIn(t *testing.T, independent, admitted bool) {
	t.Helper()
	options := bootstrap.Options(config.NewEnv(map[string]string{
		"APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_ENV": "testing", "APP_URL": "http://127.0.0.1",
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "starter.sqlite"), "SESSION_DRIVER": "cookie",
	}))
	accessCfg := access.Config{Headless: true}
	var modules []flint.Module
	if independent {
		modules = append(modules, adminauth.Module())
	} else {
		accessCfg.VerifyBootstrapTarget = policies.PanelPrincipal
		accessCfg.Policies = &access.Policies{
			Admission: func(ctx context.Context, req access.AdmissionRequest, _ access.SnapshotView) (access.AdmissionDecision, error) {
				err := policies.PanelPrincipal(ctx, req.Principal)
				return access.AdmissionDecision{Allowed: err == nil}, err
			},
		}
	}
	modules = append(modules, access.Module(accessCfg))
	panel := flint.New(flint.Config{}, modules...)
	options.Packages = []laravel.Package{panel}
	setup := laraveltest.New(t, options)
	setup.Command("migrate --force").AssertSuccessful()
	setup.Command("db:seed --force").AssertSuccessful()

	if !independent && admitted {
		reader, err := db.Table("users").WhereEq("email", "reader@example.test").First[struct{ ID int64 }](setup.Context())
		if err != nil {
			t.Fatal(err)
		}
		setup.Command("flint:admin:access:bootstrap laravel " + strconv.FormatInt(reader.ID, 10)).
			AssertFailed().AssertErrorOutputContains("verify bootstrap target")
	}

	namespace, table, email := "laravel", "users", seeders.DemoEmail
	if !independent && !admitted {
		email = "reader@example.test"
	}
	if independent {
		namespace, table, email = "flint-admin", "flint_admin_accounts", independentEmail
		if admitted {
			setup.Command("flint:admin:create "+independentEmail,
				laraveltest.Answer("Administrator password", independentSecret),
				laraveltest.Answer("Repeat the administrator password", independentSecret),
			).AssertSuccessful()
		} else {
			insertLegacyAdministrator(t, setup.Context(), table, email)
		}
	}
	account, err := db.Table(table).WhereEq("email", email).First[struct{ ID int64 }](setup.Context())
	if err != nil {
		t.Fatal(err)
	}
	if independent && !admitted {
		// A role for the exact ID in another namespace never grants access.
		namespace = "other"
	}
	grant := setup.Command("flint:admin:access:bootstrap " + namespace + " " + strconv.FormatInt(account.ID, 10))
	if admitted {
		grant.AssertSuccessful()
	} else {
		grant.AssertFailed()
	}

	browser := openStarterBrowser(t, options, panel)
	if independent {
		browser.loginAdmin("")
	} else {
		token := formToken(t, browser.get("/login").body)
		browser.postForm("/login", url.Values{"email": {email}, "password": {seeders.DemoPassword}, "_token": {token}}).
			wantRedirect(t, "/")
	}
	want := http.StatusForbidden
	if admitted {
		want = http.StatusOK
	}
	browser.get("/admin").wantStatus(t, want)
}

// An independent account on an upgraded database retains its prior membership.
func insertLegacyAdministrator(t *testing.T, ctx context.Context, table, email string) {
	t.Helper()
	digest, err := hash.Make(ctx, independentSecret)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Table(table).Insert(ctx, db.Values{"email": email, "password_hash": digest}); err != nil {
		t.Fatal(err)
	}
}
