package flint_test

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

const (
	stubIssuer         = "https://authhub.example.test"
	stubSubject        = "provider-user-63"
	stubCSRF           = "sdk-test-csrf"
	stubCallbackCSP    = "default-src 'none'"
	stubBrowserCookie  = "test-sdk-browser"
	ssotestPath        = "/admin/auth/sso"
	ssotestAccountPath = "/admin/auth/account"
)

type testSSOProvider struct {
	requireMFA, mfa, pending, fresh bool
	returnPasswordOnlyProof         bool
	prepareUnavailable              bool
	starts                          int
	returnPath, authorizationState  string
	verified                        flint.SSOProof
	discarded                       []flint.SSOProof
	beforeCallback                  func()
	beforeVerify                    func()
}

func (p *testSSOProvider) Validate(origin string, requireMFA bool) error {
	if origin != recoveryOrigin {
		return errors.New("test issuer received an unexpected callback origin")
	}
	p.requireMFA = requireMFA
	return nil
}

func (*testSSOProvider) Migrations() []db.Migration  { return nil }
func (*testSSOProvider) Ready(context.Context) error { return nil }
func (*testSSOProvider) FactorSettingsURL() string   { return stubIssuer + "/sso/mfa" }

func (p *testSSOProvider) Prepare(w http.ResponseWriter, r *http.Request) string {
	if p.prepareUnavailable {
		w.WriteHeader(http.StatusServiceUnavailable)
		return ""
	}
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return ""
	}
	w.Header().Set("Content-Security-Policy", stubCallbackCSP)
	http.SetCookie(w, &http.Cookie{
		Name: stubBrowserCookie, Value: "prepared", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
	return stubCSRF
}

func (p *testSSOProvider) Begin(w http.ResponseWriter, r *http.Request, fresh bool) {
	if r.PostForm.Get("csrf") != stubCSRF {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	p.starts++
	p.fresh, p.pending = fresh, true
	target, err := url.Parse(r.PostForm.Get("return"))
	p.returnPath = "/"
	// Model the SDK's root-only canonical return contract.
	if err == nil && target.Host == "" && target.Scheme == "" && target.Path == "/" && target.Fragment == "" {
		p.returnPath = target.RequestURI()
	}
	location := flint.AdminSSOCallback
	if p.authorizationState != "" {
		location += "?" + url.Values{"state": {p.authorizationState}}.Encode()
	}
	w.Header().Set("Location", location)
	w.WriteHeader(http.StatusSeeOther)
}

func (p *testSSOProvider) Callback(w http.ResponseWriter, _ *http.Request) (flint.SSOProof, error) {
	w.Header().Set("Content-Security-Policy", stubCallbackCSP)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !p.pending {
		w.WriteHeader(http.StatusBadRequest)
		return flint.SSOProof{}, errors.New("test provider login is not pending")
	}
	p.pending = false
	if p.beforeCallback != nil {
		p.beforeCallback()
	}
	if p.requireMFA && !p.mfa && !p.returnPasswordOnlyProof {
		w.WriteHeader(http.StatusUnauthorized)
		return flint.SSOProof{}, flint.ErrSSOMFA
	}
	login := strconv.Itoa(p.starts)
	p.verified = flint.SSOProof{
		Issuer: stubIssuer, Subject: stubSubject, ReturnPath: p.returnPath,
		Login: "test-login-" + login, Binding: "test-binding-" + login,
		Transient: "test-callback-" + login, MFA: p.mfa, Deadline: time.Now().Add(time.Minute),
	}
	return p.verified, nil
}

func TestIndependentSSOPreparesDirectSignInOnLogin(t *testing.T) {
	stub := new(testSSOProvider)
	client := newSSOBrowser(t, stub).WithHeader("Accept", "text/html").WithHeader("Sec-Fetch-Site", "same-origin")
	entry := recoveryLogin + "?return_to=" + url.QueryEscape("/admin/settings/profile#details")
	page := sendAdminCookieRequest(t, client, http.MethodGet, entry, nil).AssertOK().
		AssertCookiePresent(stubBrowserCookie).AssertHeaderMissing("Content-Security-Policy").
		AssertSeeHTML(`<form method="post" action="/admin/auth/sso">`).
		AssertSeeHTML(`name="csrf" value="` + stubCSRF + `"`).AssertSee("Sign in with SSO")
	if stub.starts != 0 {
		t.Fatal("rendering the login page started an SSO attempt")
	}
	attempt := renderedAttempt.FindStringSubmatch(page.Body)
	if len(attempt) != 2 {
		t.Fatal("direct SSO form did not render a return attempt")
	}
	guest := flintWireCookie(t, page)
	form := url.Values{"_token": {"stale"}, "csrf": {stubCSRF}, "attempt": {attempt[1]}, "flow": {"sign-in"}}
	sendAdminCookieRequest(t, client, http.MethodPost, ssotestPath, form, guest).
		AssertRedirect(recoveryLogin + "?attempt=" + url.QueryEscape(attempt[1]))
	form.Set("_token", page.Request.Session().Token())
	sendAdminCookieRequest(t, client, http.MethodPost, ssotestPath, form, guest).AssertRedirect(flint.AdminSSOCallback)
	if stub.starts != 1 || stub.returnPath != "/?flint_login_attempt="+attempt[1] {
		t.Fatal("direct login did not start SSO with the original return attempt")
	}
	sendAdminCookieRequest(t, client, http.MethodGet, ssotestPath, nil, guest).AssertOK().
		AssertCookiePresent(stubBrowserCookie).AssertHeaderMissing("Content-Security-Policy").AssertSee("Continue to AuthHub")
}

func TestIndependentSSOMFARequiredPreservesCallbackHeaders(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		returnPasswordOnlyProof bool
		wantDiscarded           int
	}{
		{name: "provider rejects password-only callback"},
		{name: "Flint rejects password-only proof", returnPasswordOnlyProof: true, wantDiscarded: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &testSSOProvider{returnPasswordOnlyProof: tc.returnPasswordOnlyProof}
			client := newSSOBrowser(t, stub)
			page := sendAdminCookieRequest(t, client, http.MethodGet, ssotestPath, nil).AssertOK()
			guest := flintWireCookie(t, page)
			sendTestSSOBegin(t, client, guest, false)
			const callbackMarker = "synthetic-oauth-callback-secret"
			denied := sendAdminCookieRequest(t, client, http.MethodGet, flint.AdminSSOCallback+"?code="+callbackMarker, nil, guest)
			denied.AssertStatus(http.StatusUnauthorized).
				AssertHeader("Content-Security-Policy", stubCallbackCSP).
				AssertHeader("X-Content-Type-Options", "nosniff").
				AssertHeaderMissing("Location").
				AssertInertia("Flint/Guest")
			if strings.Contains(guestInertiaPayload(t, denied.Body), callbackMarker) {
				t.Fatal("OAuth callback code entered the guest page URL or payload")
			}
			if !strings.Contains(denied.Body, stub.FactorSettingsURL()) || len(stub.discarded) != tc.wantDiscarded {
				t.Fatal("MFA-required response lost factor settings or did not clean up exactly the completed proof")
			}
		})
	}
}

func TestIndependentSSOSignInRetryStaysSeparateFromLink(t *testing.T) {
	stub := &testSSOProvider{authorizationState: "provider-sign-in-without-return-target"}
	client := newSSOBrowser(t, stub)
	local, codes := enrollSSOBrowserTOTP(t, client)
	startTestSSOLink(t, client, local, codes[0])
	stub.prepareUnavailable = true
	sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil, local).AssertOK().
		AssertSeeHTML(`href="` + ssotestPath + `">Sign in with SSO</a>`)
	stub.prepareUnavailable = false
	sendAdminCookieRequest(t, client, http.MethodGet, ssotestPath, nil, local).AssertOK().AssertSee("Continue to AuthHub")
	page := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil, local).AssertOK()
	form := url.Values{"_token": {page.Request.Session().Token()}, "csrf": {stubCSRF}, "flow": {"sign-in"}}
	callback := flint.AdminSSOCallback + "?state=" + stub.authorizationState
	sendAdminCookieRequest(t, client, http.MethodPost, ssotestPath, form, local).AssertRedirect(callback)
	retry := ssotestPath + "?fresh=1"
	sendAdminCookieRequest(t, client, http.MethodGet, callback, nil, local).AssertStatus(http.StatusUnauthorized).
		AssertSeeHTML(`href="` + retry + `"`)
	retry = switchSSOAppearance(t, client, local, retry)
	submitTestSSOForm(t, client, local, retry).AssertRedirect(callback)
	if !stub.fresh || stub.returnPath != "/" {
		t.Fatal("SSO retry changed sign-in into a different operation")
	}
}

func TestIndependentSSOAppearancePreservesReturnAttempt(t *testing.T) {
	stub := &testSSOProvider{}
	client := newSSOBrowser(t, stub)
	target := ssotestAccountPath + "?section=security"
	login := sendAdminCookieRequest(t, client, http.MethodGet,
		recoveryLogin+"?"+url.Values{"return_to": {target}}.Encode(), nil).AssertOK()
	attempt := renderedAttempt.FindStringSubmatch(login.Body)
	if len(attempt) != 2 {
		t.Fatal("login form has no return attempt")
	}
	cookie := flintWireCookie(t, login)
	path := ssotestPath + "?" + url.Values{"attempt": {attempt[1]}, "lang": {"ru"}}.Encode()
	path = switchSSOAppearance(t, client, cookie, path)
	submitTestSSOForm(t, client, cookie, path).AssertRedirect(flint.AdminSSOCallback)
	want := "/?" + url.Values{"flint_login_attempt": {attempt[1]}}.Encode()
	if stub.returnPath != want || stub.fresh {
		t.Fatal("switching appearance changed the ordinary SSO return attempt")
	}
}

func TestIndependentSSOExplicitLinkCanRetryWithMFA(t *testing.T) {
	for _, returnsProof := range []bool{false, true} {
		t.Run("returns-proof="+strconv.FormatBool(returnsProof), func(t *testing.T) {
			stub := &testSSOProvider{authorizationState: "provider-mfa-state-for-linking", returnPasswordOnlyProof: returnsProof}
			client := newSSOBrowser(t, stub)
			local, codes := enrollSSOBrowserTOTP(t, client)
			path, _ := startTestSSOLink(t, client, local, codes[0])
			callback := flint.AdminSSOCallback + "?state=" + stub.authorizationState
			submitTestSSOForm(t, client, local, path).AssertRedirect(callback)
			linkTarget := stub.returnPath
			_, query, _ := strings.Cut(path, "?")
			retry := ssotestPath + "?fresh=1&" + query
			sendAdminCookieRequest(t, client, http.MethodGet, callback, nil, local).AssertStatus(http.StatusUnauthorized).
				AssertSeeHTML(`href="` + strings.ReplaceAll(retry, "&", "&amp;") + `"`)
			stub.mfa, stub.authorizationState = true, "retry-provider-mfa-state-for-linking"
			callback = flint.AdminSSOCallback + "?state=" + stub.authorizationState
			retry = switchSSOAppearance(t, client, local, retry)
			submitTestSSOForm(t, client, local, retry).AssertRedirect(callback)
			if !stub.fresh || stub.returnPath != linkTarget || linkTarget == "/" {
				t.Fatal("fresh link did not keep the same intent")
			}
			sendAdminCookieRequest(t, client, http.MethodGet, callback, nil, local).AssertRedirect(ssotestAccountPath)
			sendAdminCookieRequest(t, client, http.MethodGet, ssotestAccountPath, nil, local).AssertOK().AssertSee("Unlink AuthHub")
		})
	}
}

func (p *testSSOProvider) Verify(*http.Request) (flint.SSOProof, error) {
	if p.beforeVerify != nil {
		p.beforeVerify()
	}
	if p.verified.Binding == "" {
		return flint.SSOProof{}, errors.New("test provider session is closed")
	}
	result := p.verified
	result.Transient = nil
	return result, nil
}

func (p *testSSOProvider) Check(_ context.Context, proof flint.SSOProof) error {
	if proof.Login != p.verified.Login || proof.Binding != p.verified.Binding || proof.Subject != p.verified.Subject ||
		proof.Issuer != p.verified.Issuer || !proof.Deadline.Equal(p.verified.Deadline) {
		return errors.New("test provider proof no longer matches its login")
	}
	return nil
}

func (p *testSSOProvider) Discard(ctx context.Context, proof flint.SSOProof) error {
	if err := p.Check(ctx, proof); err != nil {
		return err
	}
	p.discarded = append(p.discarded, proof)
	p.verified = flint.SSOProof{}
	return nil
}

func TestIndependentSSOLinkAndRequiredMFA(t *testing.T) {
	stub := &testSSOProvider{}
	client := newSSOBrowser(t, stub)
	page := sendAdminCookieRequest(t, client, http.MethodGet, ssotestPath, nil).AssertOK()
	guest := flintWireCookie(t, page)
	form := url.Values{"csrf": {stubCSRF}, "_token": {"invalid-flint-csrf"}}
	sendAdminCookieRequest(t, client, http.MethodPost, ssotestPath, form, guest).AssertStatus(419)
	if stub.starts != 0 {
		t.Fatal("the server started provider login without Flint CSRF")
	}

	sendTestSSOBegin(t, client, guest, false)
	denied := sendAdminCookieRequest(t, client, http.MethodGet, flint.AdminSSOCallback, nil, guest)
	denied.AssertStatus(http.StatusUnauthorized).AssertHeaderMissing("Location")
	if !strings.Contains(denied.Body, stub.FactorSettingsURL()) || len(stub.discarded) != 0 {
		t.Fatal("password-only provider denial should offer settings and have no completed proof")
	}
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, guest).AssertRedirect(recoveryLogin)

	stub.mfa = true
	sendTestSSOBegin(t, client, guest, true)
	sendAdminCookieRequest(t, client, http.MethodGet, flint.AdminSSOCallback, nil, guest).AssertStatus(http.StatusForbidden)
	assertSSODiscard(t, stub, "test-login-2", "/")
	if !stub.fresh {
		t.Fatal("explicit fresh retry did not ask the provider for fresh sign-in")
	}

	local, recoveryCodes := enrollSSOBrowserTOTP(t, client)
	linkPage, _ := startTestSSOLink(t, client, local, recoveryCodes[0])
	submitTestSSOForm(t, client, local, linkPage).AssertRedirect(flint.AdminSSOCallback)
	target, err := url.Parse(stub.returnPath)
	if err != nil || target.Path != "/" || target.Query().Get("flint_sso_intent") == "" {
		t.Fatalf("provider did not receive a valid root-relative link intent: %v", err)
	}
	sendAdminCookieRequest(t, client, http.MethodGet, flint.AdminSSOCallback, nil, local).AssertRedirect(ssotestAccountPath)
	assertSSODiscard(t, stub, "test-login-3", target.RequestURI())
	page = sendAdminCookieRequest(t, client, http.MethodGet, ssotestAccountPath, nil, local).AssertOK()
	if !strings.Contains(page.Body, "Unlink AuthHub") {
		t.Fatal("the verified local account did not receive the explicit link")
	}

	const targetPage = "/admin/settings/profile?page=2"
	const targetWithAnchor = targetPage + "#profile-details"
	loginURL := recoveryLogin + "?return_to=" + url.QueryEscape(targetWithAnchor)
	loginForm := sendAdminCookieRequest(t, client, http.MethodGet, loginURL, nil, guest).AssertOK()
	attempt := renderedAttempt.FindStringSubmatch(loginForm.Body)
	if len(attempt) != 2 {
		t.Fatal("SSO login form lost its destination")
	}
	form = url.Values{
		"_token": {loginForm.Request.Session().Token()}, "csrf": {stubCSRF}, "attempt": {attempt[1]},
		"flow": {"sign-in"}, "remember": {"1"},
	}
	stale := url.Values{"_token": {"stale-token"}, "attempt": {attempt[1]}, "fresh": {"1"}}
	browser := client.WithHeader("Accept", "text/html").WithHeader("Sec-Fetch-Site", "same-origin")
	sendAdminCookieRequest(t, browser, http.MethodPost, ssotestPath, stale, guest).
		AssertRedirect(ssotestPath + "?attempt=" + attempt[1] + "&fresh=1")
	stub.mfa, stub.authorizationState = false, "provider-state-for-exact-attempt"
	callback := flint.AdminSSOCallback + "?state=" + stub.authorizationState
	sendAdminCookieRequest(t, client, http.MethodPost, ssotestPath, form, guest).AssertRedirect(callback)
	unmatched := sendAdminCookieRequest(t, client, http.MethodGet,
		flint.AdminSSOCallback+"?state=state-for-another-attempt", nil, guest).AssertStatus(http.StatusUnauthorized)
	if strings.Contains(unmatched.Body, attempt[1]) {
		t.Fatal("an unrelated provider state obtained the originating deep link")
	}

	sendAdminCookieRequest(t, client, http.MethodPost, ssotestPath, form, guest).AssertRedirect(callback)
	denied = sendAdminCookieRequest(t, client, http.MethodGet, callback, nil, guest).AssertStatus(http.StatusUnauthorized)
	retry := ssotestPath + "?attempt=" + attempt[1] + "&fresh=1"
	if !strings.Contains(denied.Body, strings.ReplaceAll(retry, "&", "&amp;")) {
		t.Fatal("MFA-required response lost the server-side attempt")
	}

	stub.mfa, stub.authorizationState = true, ""
	prepared := sendAdminCookieRequest(t, client, http.MethodGet, retry, nil, guest).AssertOK()
	form.Del("flow")
	form.Set("_token", prepared.Request.Session().Token())
	form.Set("fresh", "1")
	sendAdminCookieRequest(t, client, http.MethodPost, ssotestPath, form, guest).AssertRedirect(flint.AdminSSOCallback)
	signed := sendAdminCookieRequest(t, client, http.MethodGet, flint.AdminSSOCallback, nil, guest).AssertRedirect(targetWithAnchor)
	if !stub.fresh {
		t.Fatal("MFA retry did not ask the provider for fresh sign-in")
	}
	ssoCookie := flintWireCookie(t, signed)
	if ssoCookie.MaxAge != 0 || !ssoCookie.Expires.IsZero() {
		t.Fatal("SSO accepted a local remember flag")
	}
	sendAdminCookieRequest(t, client, http.MethodGet, targetPage, nil, ssoCookie).AssertOK()
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, ssoCookie).AssertOK()
	if len(stub.discarded) != 2 {
		t.Fatal("successful linked sign-in was unexpectedly discarded")
	}

	unlink := url.Values{
		"action": {"unlink_sso"}, "current": {recoveryPassword}, "code": {recoveryCodes[1]},
		"_token": {page.Request.Session().Token()},
	}
	sendAdminCookieRequest(t, client, http.MethodPost, ssotestAccountPath, unlink, local).AssertRedirect(recoveryLogin)
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, ssoCookie).AssertRedirect(recoveryLogin)
	newGuest := sendAdminCookieRequest(t, client, http.MethodGet, ssotestPath, nil).AssertOK()
	guest = flintWireCookie(t, newGuest)
	sendTestSSOBegin(t, client, guest, false)
	sendAdminCookieRequest(t, client, http.MethodGet, flint.AdminSSOCallback, nil, guest).AssertStatus(http.StatusForbidden)
	assertSSODiscard(t, stub, "test-login-"+strconv.Itoa(stub.starts), "/")
}

func TestIndependentSSODeniesRemovedPanelAccess(t *testing.T) {
	var blocked atomic.Bool
	stub := &testSSOProvider{mfa: true}
	client := newSSOBrowser(t, stub, func(context.Context, flint.Principal) error {
		if blocked.Load() {
			return resource.ErrForbidden
		}
		return nil
	})
	local, codes := enrollSSOBrowserTOTP(t, client)
	linkPage, _ := startTestSSOLink(t, client, local, codes[0])
	submitTestSSOForm(t, client, local, linkPage).AssertRedirect(flint.AdminSSOCallback)
	sendAdminCookieRequest(t, client, http.MethodGet, flint.AdminSSOCallback, nil, local).AssertRedirect(ssotestAccountPath)

	blocked.Store(true)
	page := sendAdminCookieRequest(t, client, http.MethodGet, ssotestPath, nil).AssertOK()
	guest := flintWireCookie(t, page)
	sendTestSSOBegin(t, client, guest, false)
	denied := sendAdminCookieRequest(t, client, http.MethodGet, flint.AdminSSOCallback, nil, guest)
	denied.AssertForbidden().AssertHeaderMissing("Location")
	assertSSODiscard(t, stub, "test-login-2", "/")
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, guest).AssertRedirect(recoveryLogin)
}

func TestIndependentSSOLinkRequiresOriginalLiveSession(t *testing.T) {
	stub := &testSSOProvider{mfa: true}
	client := newSSOBrowser(t, stub)
	local, codes := enrollSSOBrowserTOTP(t, client)
	linkPage, csrf := startTestSSOLink(t, client, local, codes[0])
	// A callback without provider state must not perturb the local link intent.
	sendAdminCookieRequest(t, client, http.MethodGet, flint.AdminSSOCallback, nil, local).AssertStatus(http.StatusBadRequest)
	submitTestSSOForm(t, client, local, linkPage).AssertRedirect(flint.AdminSSOCallback)
	if stub.returnPath == "/" {
		t.Fatal("invalid callback removed the local linking attempt")
	}
	stub.beforeCallback = func() {
		// The linking HTTP request has already loaded the local session. End it
		// before the provider callback returns to the Flint admission flow.
		logout := url.Values{"_token": {csrf}}
		sendAdminCookieRequest(t, client, http.MethodPost, "/admin/logout", logout, local).AssertRedirect(recoveryLogin)
	}
	sendAdminCookieRequest(t, client, http.MethodGet, flint.AdminSSOCallback, nil, local).AssertForbidden()
	assertSSODiscard(t, stub, "test-login-1", stub.returnPath)
}

func startTestSSOLink(t *testing.T, client *webtest.Client, local *http.Cookie, code string) (path, csrf string) {
	t.Helper()
	page := sendAdminCookieRequest(t, client, http.MethodGet, ssotestAccountPath, nil, local).AssertOK()
	csrf = page.Request.Session().Token()
	link := url.Values{"action": {"link_sso"}, "current": {recoveryPassword}, "code": {code}, "_token": {csrf}}
	started := sendAdminCookieRequest(t, client, http.MethodPost, ssotestAccountPath, link, local).
		AssertRedirectContains(ssotestPath + "?linkIntent=")
	return started.Header.Get("Location"), csrf
}

func newSSOBrowser(
	t *testing.T, stub *testSSOProvider, authorize ...func(context.Context, flint.Principal) error,
) *webtest.Client {
	t.Helper()
	cfg := flint.Config{
		IndependentAuth: true, AdminSecurity: flint.AdminSecurityConfig{MFA: flint.MFARequired}, AdminSSO: stub,
	}
	if len(authorize) > 0 {
		cfg.AuthorizePrincipal = authorize[0]
	}
	p := flint.NewWithModules(cfg)
	app := laraveltest.New(t, appearanceAppOptions(t, p, "test_sso_"), laraveltest.Env(map[string]string{
		"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4",
	}))
	app.Command("migrate --force").AssertSuccessful()
	app.Command("flint:admin:create "+recoveryEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword),
	).AssertSuccessful()
	return app.Client.WithoutRedirects()
}

func sendTestSSOBegin(t *testing.T, client *webtest.Client, cookie *http.Cookie, fresh bool) {
	t.Helper()
	path := ssotestPath
	if fresh {
		path += "?fresh=1"
	}
	submitTestSSOForm(t, client, cookie, path).AssertRedirect(flint.AdminSSOCallback)
}

func switchSSOAppearance(t *testing.T, client *webtest.Client, cookie *http.Cookie, path string) string {
	t.Helper()
	for _, prefix := range []string{"lang=en", "theme="} {
		page := sendAdminCookieRequest(t, client, http.MethodGet, path, nil, cookie).AssertOK()
		_, tail, found := strings.Cut(page.Body, `href="?`+prefix)
		query, _, closed := strings.Cut(tail, `"`)
		if !found || !closed {
			t.Fatalf("SSO page has no switch link for %s", prefix)
		}
		path = ssotestPath + "?" + html.UnescapeString(prefix+query)
	}
	return path
}

func submitTestSSOForm(t *testing.T, client *webtest.Client, cookie *http.Cookie, path string) *webtest.Response {
	t.Helper()
	location, err := url.Parse(path)
	if err != nil {
		t.Fatal(err)
	}
	prepared := sendAdminCookieRequest(t, client, http.MethodGet, path, nil, cookie).AssertOK()
	form := url.Values{
		"_token": {prepared.Request.Session().Token()}, "csrf": {stubCSRF},
		"return": {"/attacker-supplied-path"},
	}
	if location.Query().Get("fresh") == "1" {
		if !strings.Contains(prepared.Body, `name="fresh" value="1"`) {
			t.Fatal("fresh sign-in page did not preserve the explicit choice")
		}
		form.Set("fresh", "1")
	}
	if attempt := location.Query().Get("attempt"); attempt != "" {
		prepared.AssertSeeHTML(`name="attempt" value="` + attempt + `"`)
		form.Set("attempt", attempt)
	}
	if link := location.Query().Get("linkIntent"); link != "" {
		prepared.AssertSee("Link AuthHub account").AssertSeeHTML(`name="linkIntent" value="` + link + `"`)
		form.Set("linkIntent", link)
	}
	return sendAdminCookieRequest(t, client, http.MethodPost, ssotestPath, form, cookie)
}

func assertSSODiscard(t *testing.T, stub *testSSOProvider, login, target string) {
	t.Helper()
	for _, proof := range stub.discarded {
		suffix := strings.TrimPrefix(login, "test-login-")
		if proof.Login == login && proof.Binding == "test-binding-"+suffix && proof.ReturnPath == target &&
			proof.Issuer == stubIssuer && proof.Subject == stubSubject && proof.Transient == "test-callback-"+suffix {
			return
		}
	}
	t.Fatalf("callback %s was not discarded with its exact proof", login)
}

func enrollSSOBrowserTOTP(t *testing.T, client *webtest.Client) (*http.Cookie, []string) {
	t.Helper()
	const factor = "/admin/auth/factor"
	page := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	guest := flintWireCookie(t, page)
	form := adminCredentials(page.Request.Session().Token())
	login := sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin, form, guest).AssertRedirect(factor)
	pending := flintWireCookie(t, login)
	page = sendAdminCookieRequest(t, client, http.MethodGet, factor, nil, pending).AssertOK()
	form = url.Values{"action": {"setup"}, "kind": {"totp"}, "_token": {page.Request.Session().Token()}}
	sendAdminCookieRequest(t, client, http.MethodPost, factor, form, pending).AssertRedirect(factor)
	page = sendAdminCookieRequest(t, client, http.MethodGet, factor, nil, pending).AssertOK()
	secret := testTOTPSecret.FindStringSubmatch(page.Body)
	if len(secret) != 2 {
		t.Fatal("test administrator did not get a TOTP seed")
	}
	form = url.Values{"action": {"confirm"}, "code": {browserTOTP(t, secret[1])}, "_token": {page.Request.Session().Token()}}
	completed := sendAdminCookieRequest(t, client, http.MethodPost, factor, form, pending).AssertOK()
	codes := testRecoveryCode.FindAllStringSubmatch(completed.Body, 2)
	if len(codes) != 2 {
		t.Fatal("test administrator did not get two recovery codes")
	}
	return flintWireCookie(t, completed), []string{codes[0][1], codes[1][1]}
}
