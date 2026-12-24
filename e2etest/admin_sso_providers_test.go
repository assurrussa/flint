package e2etest_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	flintadminauth "github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/commands"
	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	workLogin    = ssotestPath + "?provider=work"
	workCallback = ssotestPath + "/work/callback"
	workLabel    = "Work account"
)

type namedIssuer struct {
	callbackProvider
	offline bool
}

func (s *namedIssuer) Ready(context.Context) error {
	if s.offline {
		return errors.Join(flintadminauth.ErrSSOUnavailable, errors.New("private details"))
	}
	return nil
}

func (*namedIssuer) FactorSettingsURL() string { return "" }

func (s *namedIssuer) Begin(w http.ResponseWriter, r *http.Request, fresh bool) {
	s.authorizationState = rand.Text()
	s.testSSOProvider.Begin(w, r, fresh)
	w.Header().Set("Location", s.callback+"?state="+s.authorizationState)
}

func (s *namedIssuer) Callback(w http.ResponseWriter, r *http.Request) (flintadminauth.SSOProof, error) {
	proof, err := s.testSSOProvider.Callback(w, r)
	if err == nil {
		proof.Issuer = "https://work.example.test"
		s.verified = proof
	}
	return proof, err
}

func TestSSOProviderSelectionAndDiagnostics(t *testing.T) {
	t.Parallel()
	offline, work := &namedIssuer{offline: true}, new(namedIssuer)
	offline.prepareUnavailable = true
	settings := flintadminauth.Config{Providers: []flintadminauth.SSOProvider{
		{Key: "work", Label: workLabel, Adapter: work},
		{Key: "default", Label: "Personal", Adapter: offline},
	}}
	settings.Security.MFA = flintadminauth.MFARequired
	panel := flint.New(flint.Config{}, flintadminauth.Module(settings))
	// Changing the caller’s list must not change the sign-in choices.
	settings.Providers[0] = flintadminauth.SSOProvider{}
	app := newRealtimeSSOBrowser(t, panel, recoveryEmail)
	if err := panel.Auth().ReadySSO(app.Context()); err != nil {
		t.Fatal(err)
	}
	raw := app.Command("flint:doctor --json").AssertSuccessful().Stdout
	var report commands.DoctorReport
	if err := json.Unmarshal([]byte(raw), &report); err != nil {
		t.Fatal(err)
	}
	checks := map[string]string{}
	for _, c := range report.Checks {
		checks[c.ID] = c.Status
	}
	if checks["auth.sso.default"] != "warn" || checks["auth.sso.work"] != "ok" || strings.Contains(raw, "private details") {
		t.Fatalf("unexpected readiness %v", checks)
	}
	client := app.Client.WithoutRedirects()
	for _, qs := range []string{"", "unknown", "Work", "work&provider=work"} {
		sendAdminCookieRequest(t, client, http.MethodGet, ssotestPath+"?provider="+qs, nil).AssertNotFound()
	}
	page := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin+"?lang=ru", nil).AssertOK()
	if !strings.Contains(page.Body, "Войти через "+workLabel) || strings.Contains(page.Body, "AuthHub") {
		t.Error("guest page needs localized, provider-neutral labels")
	}
	cookie := flintWireCookie(t, page)
	sendAdminCookieRequest(t, client, http.MethodGet, ssotestPath+"?lang=ru", nil, cookie).
		AssertStatus(http.StatusServiceUnavailable).AssertInertia("Flint/Guest").
		AssertSee("Вход через Personal временно недоступен").AssertSee("Вернуться ко входу")
	start := submitTestSSOForm(t, client, cookie, workLogin).AssertRedirectContains(workCallback)
	callback := start.Header.Get("Location")
	wrong := strings.Replace(callback, workCallback, flintadminauth.SSOCallback, 1)
	sendAdminCookieRequest(t, client, http.MethodGet, wrong, nil, cookie).AssertForbidden()
	sendAdminCookieRequest(t, client, http.MethodGet, callback, nil).AssertForbidden()
	sendAdminCookieRequest(t, client, http.MethodGet, callback+"&state=duplicate", nil, cookie).AssertForbidden()
	if !work.pending {
		t.Fatal("another browser or callback consumed a pending sign-in")
	}
	retry := sendAdminCookieRequest(t, client, http.MethodGet, callback, nil, cookie).AssertRedirectContains(workLogin)
	reason := sendAdminCookieRequest(t, client, http.MethodGet, retry.Header.Get("Location"), nil, cookie).
		AssertStatus(http.StatusUnauthorized)
	if strings.Contains(reason.Body, "/sso/mfa") || !strings.Contains(reason.Body, workLabel) {
		t.Fatal("missing provider-specific MFA message or unexpected settings link")
	}
	sendAdminCookieRequest(t, client, http.MethodGet, callback, nil, cookie).AssertForbidden()
	expiring := submitTestSSOForm(t, client, cookie, workLogin).Header.Get("Location")
	app.TravelTo(time.Now().Add(6 * time.Minute))
	sendAdminCookieRequest(t, client, http.MethodGet, expiring, nil, cookie).AssertForbidden()
}

func TestNamedSSORetirementRevokesHTTPAndRealtime(t *testing.T) {
	t.Parallel()
	work := new(namedIssuer)
	work.mfa = true
	cfg := flintadminauth.Config{Providers: []flintadminauth.SSOProvider{{Key: "work", Label: workLabel, Adapter: work}}}
	cfg.Security.MFA = flintadminauth.MFARequired
	panel := flint.New(flint.Config{}, flintadminauth.Module(cfg))
	app := newRealtimeSSOBrowser(t, panel, recoveryEmail)
	ctx := panelstore.WithPrefix(app.Context(), "test_realtime_sso_")
	if exists, err := schema.HasTable(ctx, "sso_example_sessions"); err != nil || exists {
		t.Fatalf("unrelated adapter store: %v, %v", exists, err)
	}
	client := app.Client.WithoutRedirects()
	sendAdminCookieRequest(t, client, http.MethodGet, ssotestPath, nil).AssertNotFound()
	local, codes := enrollSSOBrowserTOTP(t, client)
	profile := sendAdminCookieRequest(t, client, http.MethodGet, ssotestAccountPath, nil, local).AssertOK()
	form := url.Values{
		"action": {"link_sso:work"}, "current": {recoveryPassword}, "code": {codes[0]},
		"_token": {profile.Request.Session().Token()},
	}
	started := sendAdminCookieRequest(t, client, http.MethodPost, ssotestAccountPath, form, local).
		AssertRedirectContains("linkIntent=")
	linked := submitTestSSOForm(t, client, local, started.Header.Get("Location")).AssertRedirectContains(workCallback)
	sendAdminCookieRequest(t, client, http.MethodGet, linked.Header.Get("Location"), nil, local).AssertRedirect(ssotestAccountPath)

	login := func() (*http.Cookie, string) {
		t.Helper()
		guest := flintWireCookie(t, sendAdminCookieRequest(t, client, http.MethodGet, workLogin, nil).AssertOK())
		start := submitTestSSOForm(t, client, guest, workLogin).AssertRedirectContains(workCallback)
		return guest, start.Header.Get("Location")
	}
	guest, path := login()
	signed := sendAdminCookieRequest(t, client, http.MethodGet, path, nil, guest).AssertRedirect("/admin")
	cookie := flintWireCookie(t, signed)
	csrf := url.Values{"_token": {signed.Request.Session().Token()}}
	sendAdminCookieRequest(t, client, http.MethodPost, realtimeAuthEndpoint, csrf, cookie).AssertNoContent()
	waiting, path := login()
	if err := adminauth.RetireSSOProviders(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := adminauth.SSOEpoch(ctx, "work"); err != nil {
		t.Fatal(err)
	}
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil, waiting).AssertForbidden()
	sendAdminCookieRequest(t, client, http.MethodPost, realtimeAuthEndpoint, csrf, cookie).AssertForbidden()
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, cookie).AssertRedirect(recoveryLogin)
	sendAdminCookieRequest(t, client, http.MethodGet, ssotestAccountPath, nil, local).AssertOK()
	guest, path = login()
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil, guest).AssertRedirect("/admin")
}

func addWorkLogin(accounts flintadminauth.Config, work flintadminauth.SSO) flintadminauth.Config {
	accounts.Providers = append(slices.Clone(accounts.Providers),
		flintadminauth.SSOProvider{Key: "work", Label: "Work account", Adapter: work},
	)
	return accounts
}

func TestDocumentedSSOUpgradePreservesLinkAfterReordering(t *testing.T) {
	t.Parallel()
	legacy := new(callbackProvider)
	legacy.mfa = true
	settings := flintadminauth.Config{
		Providers: []flintadminauth.SSOProvider{{Key: "default", Label: "Personal", Adapter: legacy}},
		Security:  flintadminauth.SecurityConfig{MFA: flintadminauth.MFARequired},
	}
	options := appearanceAppOptions(t, flint.New(flint.Config{}, flintadminauth.Module(settings)), "sso_upgrade_")
	env := laraveltest.Env(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"})
	before := laraveltest.New(t, options, env)
	before.Command("migrate --force").AssertSuccessful()
	before.Command("flint:admin:create "+recoveryEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword),
	).AssertSuccessful()
	client := before.Client.WithoutRedirects()
	local, codes := enrollSSOBrowserTOTP(t, client)
	link, _ := startTestSSOLink(t, client, local, codes[0])
	submitTestSSOForm(t, client, local, link).AssertRedirect(flintadminauth.SSOCallback)
	sendAdminCookieRequest(t, client, http.MethodGet, flintadminauth.SSOCallback, nil, local).AssertRedirect(ssotestAccountPath)

	// Restart with a fresh adapter, keep the same issuer and callback, and
	// change both the button order and label. No OIDC network call is needed.
	original := new(callbackProvider)
	original.mfa, original.authorizationState = true, rand.Text()
	settings.Providers = []flintadminauth.SSOProvider{{Key: "default", Label: "Personal", Adapter: original}}
	next := addWorkLogin(settings, new(namedIssuer))
	slices.Reverse(next.Providers)
	next.Providers[1].Label = "Personal account"
	options.Packages[0] = flint.New(flint.Config{}, flintadminauth.Module(next))
	after := laraveltest.New(t, options, env)
	after.Command("migrate --force").AssertSuccessful()
	if !original.requireMFA || original.callback != flintadminauth.SSOCallback || settings.Providers[0].Adapter != original {
		t.Fatal("adding a provider changed MFA, the legacy callback or the caller's settings")
	}
	client = after.Client.WithoutRedirects()
	page := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	first := strings.Index(page.Body, "Sign in with Work account")
	if first < 0 || first >= strings.Index(page.Body, "Sign in with Personal account") {
		t.Fatal("sign-in choices did not follow the new display order")
	}
	guest := flintWireCookie(t, page)
	start := submitTestSSOForm(t, client, guest, ssotestPath).AssertRedirectContains(flintadminauth.SSOCallback)
	signed := sendAdminCookieRequest(t, client, http.MethodGet, start.Header.Get("Location"), nil, guest).AssertRedirect("/admin")
	profile := sendAdminCookieRequest(t, client, http.MethodGet, ssotestAccountPath, nil, flintWireCookie(t, signed)).AssertOK()
	profile.AssertSee("Unlink Personal account").AssertSee("Link Work account")
}

func TestSSOProviderConfigurationIsUnambiguous(t *testing.T) {
	t.Parallel()
	provider := flintadminauth.SSOProvider{Key: "work", Label: workLabel, Adapter: new(namedIssuer)}
	for _, tc := range []struct {
		second flintadminauth.SSOProvider
		want   string
	}{
		{provider, "duplicate SSO provider key"},
		{flintadminauth.SSOProvider{Key: "other", Label: "WORK ACCOUNT", Adapter: new(namedIssuer)}, "duplicate SSO label"},
		{
			flintadminauth.SSOProvider{Key: "../work", Label: "Other", Adapter: new(namedIssuer)},
			"invalid or duplicate SSO provider key",
		},
		{flintadminauth.SSOProvider{Key: "other", Label: "Other", Adapter: (*namedIssuer)(nil)}, "requires an adapter"},
		{flintadminauth.SSOProvider{Key: "other", Label: "Other", Adapter: provider.Adapter}, "separate adapter instances"},
	} {
		cfg := flintadminauth.Config{Providers: []flintadminauth.SSOProvider{provider, tc.second}}
		assertStartupError(t, flint.New(flint.Config{}, flintadminauth.Module(cfg)), tc.want)
	}
	named := flintadminauth.Config{Providers: []flintadminauth.SSOProvider{
		{Key: "team", Label: "Team", Adapter: new(testSSOProvider)},
	}}
	assertStartupError(t, flint.New(flint.Config{}, flintadminauth.Module(named)), "require flint.AdminSSOWithCallback")
}
