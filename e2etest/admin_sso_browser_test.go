package e2etest_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/validation"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/internal/panelweb"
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
	verified                        adminauth.SSOProof
	discarded                       []adminauth.SSOProof
	beforeCallback                  func()
	beforeVerify                    func()
	verifyErr                       error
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
	location := adminauth.SSOCallback
	if p.authorizationState != "" {
		location += "?" + url.Values{"state": {p.authorizationState}}.Encode()
	}
	w.Header().Set("Location", location)
	w.WriteHeader(http.StatusSeeOther)
}

func (p *testSSOProvider) Callback(w http.ResponseWriter, _ *http.Request) (adminauth.SSOProof, error) {
	w.Header().Set("Content-Security-Policy", stubCallbackCSP)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !p.pending {
		w.WriteHeader(http.StatusBadRequest)
		return adminauth.SSOProof{}, errors.New("test provider login is not pending")
	}
	p.pending = false
	if p.beforeCallback != nil {
		p.beforeCallback()
	}
	if p.requireMFA && !p.mfa && !p.returnPasswordOnlyProof {
		w.WriteHeader(http.StatusUnauthorized)
		return adminauth.SSOProof{}, adminauth.ErrSSOMFA
	}
	login := strconv.Itoa(p.starts)
	p.verified = adminauth.SSOProof{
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
		AssertCookiePresent(stubBrowserCookie).AssertHeaderMissing("Content-Security-Policy")
	prepared := guestDocumentData(t, page.Body).View.form("sso")
	if prepared.Action != ssotestPath || prepared.Hidden["csrf"] != stubCSRF {
		t.Fatal("missing prepared SSO action and token")
	}
	if stub.starts != 0 {
		t.Fatal("rendering the login page started an SSO attempt")
	}
	attempt := guestDocumentData(t, page.Body).View.form("login").Hidden["attempt"]
	if attempt == "" {
		t.Fatal("direct SSO form did not render a return attempt")
	}
	guest := flintWireCookie(t, page)
	form := url.Values{"_token": {"stale"}, "csrf": {stubCSRF}, "attempt": {attempt}, "flow": {"sign-in"}}
	sendAdminCookieRequest(t, client, http.MethodPost, ssotestPath, form, guest).
		AssertRedirect(recoveryLogin + "?attempt=" + url.QueryEscape(attempt))
	form.Set("_token", page.Request.Session().Token())
	sendAdminCookieRequest(t, client, http.MethodPost, ssotestPath, form, guest).AssertRedirect(adminauth.SSOCallback)
	if stub.starts != 1 || stub.returnPath != "/?flint_login_attempt="+attempt {
		t.Fatal("direct login did not start SSO with the original return attempt")
	}
	sendAdminCookieRequest(t, client, http.MethodGet, ssotestPath, nil, guest).AssertOK().
		AssertCookiePresent(stubBrowserCookie).AssertHeaderMissing("Content-Security-Policy").AssertInertia("Flint/Guest")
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
			denied := followSSOGuestFailure(t, client, guest, adminauth.SSOCallback+"?code="+callbackMarker, http.StatusUnauthorized)
			denied.AssertInertia("Flint/Guest")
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
	fallback := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil, local).AssertOK()
	fallbackView := guestDocumentData(t, fallback.Body).View
	if fallbackView.Provider.URL != ssotestPath || fallbackView.form("sso").Hidden["csrf"] != "" {
		t.Fatal("SSO login fallback missing")
	}
	stub.prepareUnavailable = false
	sendAdminCookieRequest(t, client, http.MethodGet, ssotestPath, nil, local).AssertOK().AssertInertia("Flint/Guest")
	page := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil, local).AssertOK()
	form := url.Values{"_token": {page.Request.Session().Token()}, "csrf": {stubCSRF}, "flow": {"sign-in"}}
	callback := adminauth.SSOCallback + "?state=" + stub.authorizationState
	sendAdminCookieRequest(t, client, http.MethodPost, ssotestPath, form, local).AssertRedirect(callback)
	retry := ssotestPath + "?fresh=1"
	denied := followSSOGuestFailure(t, client, local, callback, http.StatusUnauthorized)
	if !guestDocumentData(t, denied.Body).View.linksTo(retry) {
		t.Fatal("wrong SSO retry URL")
	}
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
	attempt := guestDocumentData(t, login.Body).View.form("login").Hidden["attempt"]
	if attempt == "" {
		t.Fatal("login form has no return attempt")
	}
	cookie := flintWireCookie(t, login)
	path := ssotestPath + "?" + url.Values{"attempt": {attempt}, "lang": {"ru"}}.Encode()
	path = switchSSOAppearance(t, client, cookie, path)
	submitTestSSOForm(t, client, cookie, path).AssertRedirect(adminauth.SSOCallback)
	want := "/?" + url.Values{"flint_login_attempt": {attempt}}.Encode()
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
			callback := adminauth.SSOCallback + "?state=" + stub.authorizationState
			submitTestSSOForm(t, client, local, path).AssertRedirect(callback)
			linkTarget := stub.returnPath
			_, query, _ := strings.Cut(path, "?")
			retry := ssotestPath + "?fresh=1&" + query
			denied := followSSOGuestFailure(t, client, local, callback, http.StatusUnauthorized)
			if !guestDocumentData(t, denied.Body).View.linksTo(retry) {
				t.Fatal("wrong SSO retry URL")
			}
			stub.mfa, stub.authorizationState = true, "retry-provider-mfa-state-for-linking"
			callback = adminauth.SSOCallback + "?state=" + stub.authorizationState
			retry = switchSSOAppearance(t, client, local, retry)
			submitTestSSOForm(t, client, local, retry).AssertRedirect(callback)
			if !stub.fresh || stub.returnPath != linkTarget || linkTarget == "/" {
				t.Fatal("fresh link did not keep the same intent")
			}
			sendAdminCookieRequest(t, client, http.MethodGet, callback, nil, local).AssertRedirect(ssotestAccountPath)
			sendAdminCookieRequest(t, client, http.MethodGet, ssotestAccountPath, nil, local).AssertOK().AssertSee("Unlink SSO")
		})
	}
}

func (p *testSSOProvider) Verify(*http.Request) (adminauth.SSOProof, error) {
	if p.beforeVerify != nil {
		p.beforeVerify()
	}
	if p.verifyErr != nil {
		return adminauth.SSOProof{}, p.verifyErr
	}
	if p.verified.Binding == "" {
		return adminauth.SSOProof{}, errors.New("test provider session is closed")
	}
	result := p.verified
	result.Transient = nil
	return result, nil
}

func TestIndependentSSORejectsWritesUntilTheOriginalLoginCanBeVerified(t *testing.T) {
	stub := &testSSOProvider{mfa: true}
	client := newSSOBrowser(t, stub)
	local, codes := enrollSSOBrowserTOTP(t, client)
	linkPage, _ := startTestSSOLink(t, client, local, codes[0])
	submitTestSSOForm(t, client, local, linkPage).AssertRedirect(adminauth.SSOCallback)
	sendAdminCookieRequest(t, client, http.MethodGet, adminauth.SSOCallback, nil, local).AssertRedirect(ssotestAccountPath)
	page := sendAdminCookieRequest(t, client, http.MethodGet, ssotestPath, nil).AssertOK()
	guest := flintWireCookie(t, page)
	sendTestSSOBegin(t, client, guest, false)
	signed := sendAdminCookieRequest(t, client, http.MethodGet, adminauth.SSOCallback, nil, guest).AssertRedirect("/admin")
	cookie := flintWireCookie(t, signed)

	const profile = "/admin/settings/profile"
	const rejected = "X-Flint-Auth-Rejected"
	editor := sendAdminCookieRequest(t, client, http.MethodGet, profile, nil, cookie).AssertOK()
	assertSSOFailureHidesSession(t, editor.Request)
	enhanced := csrfRecoveryClient(client, findCSRFSessionBinding(t, editor))
	form := url.Values{"_token": {editor.Request.Session().Token()}, "name": {"Unsubmitted draft"}}
	stub.verifyErr = errors.Join(adminauth.ErrSSOUnavailable, errors.New("private provider material"))
	sendAdminCookieRequest(t, enhanced, http.MethodPost, profile, form, cookie).
		AssertStatus(http.StatusServiceUnavailable).AssertHeader(rejected, "sso-unavailable").
		AssertHeaderMissing("X-Flint-CSRF-Recovery")
	assertSSORecovery(t, client, cookie, profile)
	const security = ssotestAccountPath + "?section=security"
	sendAdminCookieRequest(t, client.WithHeader("X-Inertia", "true"), http.MethodGet, security, nil, cookie).
		AssertStatus(http.StatusServiceUnavailable).AssertInertia("Flint/Error").AssertProp("error.retryUrl", security).
		AssertProp("error.loginUrl", "/admin/login?return_to="+url.QueryEscape(security)).AssertHeaderMissing(rejected)
	sendAdminCookieRequest(t, enhanced, http.MethodPost, security, form, cookie).
		AssertStatus(http.StatusServiceUnavailable).AssertHeader(rejected, "sso-unavailable")
	stub.verifyErr = nil
	stub.verified.Binding = "refreshed-test-binding"
	stub.verified.Deadline = stub.verified.Deadline.Add(time.Minute)
	resumed := sendAdminCookieRequest(t, client, http.MethodGet, profile, nil, cookie).AssertOK()
	if findCSRFSessionBinding(t, resumed) != findCSRFSessionBinding(t, editor) || strings.Contains(resumed.Body, form.Get("name")) {
		t.Fatal("renewing SSO changed the panel login or committed the rejected draft")
	}
	stub.verified.Login = "different-login"
	sendAdminCookieRequest(t, enhanced, http.MethodPost, profile, form, cookie).
		AssertStatus(http.StatusUnauthorized).AssertHeader("X-Flint-CSRF-Recovery", "session-changed").
		AssertHeaderMissing(rejected).AssertHeaderMissing("X-Flint-CSRF-Token")
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, cookie).AssertRedirect(recoveryLogin)
}

func assertSSOFailureHidesSession(t *testing.T, r *web.Request) {
	t.Helper()
	request := r.Clone(r.Context())
	request.Header.Set("X-Inertia", "true")
	request.Header.Del("X-Inertia-Version")
	request.URL.RawQuery = "token=private-query"
	request.RequestURI = request.URL.RequestURI()
	visit := r.WithHTTP(request)
	original := visit.Session()
	inertia.Flash(visit, "flintForm", map[string]string{"conflict": "private-record"})
	original.FlashErrors("default", validation.Errors{{Field: "title", Messages: []string{"private-validation"}}})
	res := (panelweb.FailureHandler{}).SSOFailure(visit, "/admin/login", "")
	if res.Status != http.StatusServiceUnavailable || !bytes.Contains(res.Body, []byte("Flint/Error")) ||
		bytes.Contains(res.Body, []byte("private-")) || original != visit.Session() {
		t.Fatal("unverified Inertia response leaked or lost the original session")
	}
}

func assertSSORecovery(t *testing.T, client *webtest.Client, cookie *http.Cookie, profile string) {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	defer slog.SetDefault(previous)

	const login = "/admin/login"
	visit := client.WithHeader(web.RequestIDHeader, "sso-visit-42").WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", "stale")
	blocked := sendAdminCookieRequest(t, visit, http.MethodGet, profile, nil, cookie)
	blocked.AssertStatus(http.StatusServiceUnavailable).AssertHeaderMissing("X-Flint-Auth-Rejected").
		AssertHeader("Cache-Control", "private, no-store").AssertInertia("Flint/Error").
		AssertProp("error.requestId", "sso-visit-42").AssertProp("error.loginUrl", login+"?return_to="+url.QueryEscape(profile)).
		AssertProp("error.retryUrl", profile).AssertPropMissing("error.diagnostic")
	api := client.WithHeader("Accept", "application/json").WithHeader(web.RequestIDHeader, "sso-json-42")
	rejected := sendAdminCookieRequest(t, api, http.MethodGet, profile+"?token=private-query", nil, cookie)
	rejected.AssertStatus(http.StatusServiceUnavailable).AssertJSONPath("requestId", "sso-json-42").
		AssertJSONPath("loginUrl", login).AssertJSONMissingPath("retryUrl").AssertJSONMissingPath("diagnostic")
	html := client.WithHeader("Accept-Language", "ru").WithHeader(web.RequestIDHeader, "sso-document-42")
	document := sendAdminCookieRequest(t, html, http.MethodGet, profile+"?token=private-query", nil, cookie)
	document.AssertStatus(http.StatusServiceUnavailable).AssertInertia("Flint/Error").AssertProp("locale", "ru").
		AssertProp("error.loginUrl", login).AssertPropMissing("error.retryUrl")
	for _, id := range []string{"sso-visit-42", "sso-json-42", "sso-document-42"} {
		if strings.Count(logs.String(), `"requestId":"`+id+`"`) != 1 {
			t.Fatalf("expected one warning for %s", id)
		}
	}
	if strings.Count(logs.String(), `"reason":"sso_unavailable"`) != 3 {
		t.Fatal("missing safe SSO failure reason")
	}
	for _, secret := range []string{"private provider material", "private-query", cookie.Value, stubSubject} {
		if strings.Contains(logs.String()+blocked.Body+rejected.Body+document.Body, secret) {
			t.Fatal("unexpected sensitive SSO data in logs or recovery response")
		}
	}
}

func (p *testSSOProvider) Check(_ context.Context, proof adminauth.SSOProof) error {
	if proof.Login != p.verified.Login || proof.Binding != p.verified.Binding || proof.Subject != p.verified.Subject ||
		proof.Issuer != p.verified.Issuer || !proof.Deadline.Equal(p.verified.Deadline) {
		return errors.New("test provider proof no longer matches its login")
	}
	return nil
}

func (p *testSSOProvider) Discard(ctx context.Context, proof adminauth.SSOProof) error {
	if err := p.Check(ctx, proof); err != nil {
		return err
	}
	p.discarded = append(p.discarded, proof)
	p.verified = adminauth.SSOProof{}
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
	denied := followSSOGuestFailure(t, client, guest, adminauth.SSOCallback, http.StatusUnauthorized)
	if !strings.Contains(denied.Body, stub.FactorSettingsURL()) || len(stub.discarded) != 0 {
		t.Fatal("password-only provider denial should offer settings and have no completed proof")
	}
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, guest).AssertRedirect(recoveryLogin)

	stub.mfa = true
	sendTestSSOBegin(t, client, guest, true)
	followSSOGuestFailure(t, client, guest, adminauth.SSOCallback, http.StatusForbidden)
	assertSSODiscard(t, stub, "test-login-2", "/")
	if !stub.fresh {
		t.Fatal("explicit fresh retry did not ask the provider for fresh sign-in")
	}

	local, recoveryCodes := enrollSSOBrowserTOTP(t, client)
	linkPage, _ := startTestSSOLink(t, client, local, recoveryCodes[0])
	submitTestSSOForm(t, client, local, linkPage).AssertRedirect(adminauth.SSOCallback)
	target, err := url.Parse(stub.returnPath)
	if err != nil || target.Path != "/" || target.Query().Get("flint_sso_intent") == "" {
		t.Fatalf("provider did not receive a valid root-relative link intent: %v", err)
	}
	sendAdminCookieRequest(t, client, http.MethodGet, adminauth.SSOCallback, nil, local).AssertRedirect(ssotestAccountPath)
	assertSSODiscard(t, stub, "test-login-3", target.RequestURI())
	page = sendAdminCookieRequest(t, client, http.MethodGet, ssotestAccountPath, nil, local).AssertOK()
	if !strings.Contains(page.Body, "Unlink SSO") {
		t.Fatal("the verified local account did not receive the explicit link")
	}

	const targetPage = "/admin/settings/profile?page=2"
	const targetWithAnchor = targetPage + "#profile-details"
	loginURL := recoveryLogin + "?return_to=" + url.QueryEscape(targetWithAnchor)
	loginForm := sendAdminCookieRequest(t, client, http.MethodGet, loginURL, nil, guest).AssertOK()
	attempt := guestDocumentData(t, loginForm.Body).View.form("login").Hidden["attempt"]
	if attempt == "" {
		t.Fatal("SSO login form lost its destination")
	}
	form = url.Values{
		"_token": {loginForm.Request.Session().Token()}, "csrf": {stubCSRF}, "attempt": {attempt},
		"flow": {"sign-in"}, "remember": {"1"},
	}
	stale := url.Values{"_token": {"stale-token"}, "attempt": {attempt}, "fresh": {"1"}}
	browser := client.WithHeader("Accept", "text/html").WithHeader("Sec-Fetch-Site", "same-origin")
	sendAdminCookieRequest(t, browser, http.MethodPost, ssotestPath, stale, guest).
		AssertRedirect(ssotestPath + "?attempt=" + attempt + "&fresh=1")
	stub.mfa, stub.authorizationState = false, "provider-state-for-exact-attempt"
	callback := adminauth.SSOCallback + "?state=" + stub.authorizationState
	sendAdminCookieRequest(t, client, http.MethodPost, ssotestPath, form, guest).AssertRedirect(callback)
	unmatched := followSSOGuestFailure(t, client, guest,
		adminauth.SSOCallback+"?state=state-for-another-attempt", http.StatusUnauthorized)
	if strings.Contains(unmatched.Body, attempt) {
		t.Fatal("an unrelated provider state obtained the originating deep link")
	}

	sendAdminCookieRequest(t, client, http.MethodPost, ssotestPath, form, guest).AssertRedirect(callback)
	denied = followSSOGuestFailure(t, client, guest, callback, http.StatusUnauthorized)
	retry := ssotestPath + "?attempt=" + attempt + "&fresh=1"
	if !guestDocumentData(t, denied.Body).View.linksTo(retry) {
		t.Fatal("MFA-required response lost the server-side attempt")
	}

	stub.mfa, stub.authorizationState = true, ""
	prepared := sendAdminCookieRequest(t, client, http.MethodGet, retry, nil, guest).AssertOK()
	form.Del("flow")
	form.Set("_token", prepared.Request.Session().Token())
	form.Set("fresh", "1")
	sendAdminCookieRequest(t, client, http.MethodPost, ssotestPath, form, guest).AssertRedirect(adminauth.SSOCallback)
	signed := sendAdminCookieRequest(t, client, http.MethodGet, adminauth.SSOCallback, nil, guest).AssertRedirect(targetWithAnchor)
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
	followSSOGuestFailure(t, client, guest, adminauth.SSOCallback, http.StatusForbidden)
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
	submitTestSSOForm(t, client, local, linkPage).AssertRedirect(adminauth.SSOCallback)
	sendAdminCookieRequest(t, client, http.MethodGet, adminauth.SSOCallback, nil, local).AssertRedirect(ssotestAccountPath)

	blocked.Store(true)
	page := sendAdminCookieRequest(t, client, http.MethodGet, ssotestPath, nil).AssertOK()
	guest := flintWireCookie(t, page)
	sendTestSSOBegin(t, client, guest, false)
	followSSOGuestFailure(t, client, guest, adminauth.SSOCallback, http.StatusForbidden)
	assertSSODiscard(t, stub, "test-login-2", "/")
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, guest).AssertRedirect(recoveryLogin)
}

func TestIndependentSSOLinkRequiresOriginalLiveSession(t *testing.T) {
	stub := &testSSOProvider{mfa: true}
	client := newSSOBrowser(t, stub)
	local, codes := enrollSSOBrowserTOTP(t, client)
	linkPage, csrf := startTestSSOLink(t, client, local, codes[0])
	// A callback without provider state must not perturb the local link intent.
	sendAdminCookieRequest(t, client, http.MethodGet, adminauth.SSOCallback, nil, local).AssertStatus(http.StatusBadRequest)
	submitTestSSOForm(t, client, local, linkPage).AssertRedirect(adminauth.SSOCallback)
	if stub.returnPath == "/" {
		t.Fatal("invalid callback removed the local linking attempt")
	}
	stub.beforeCallback = func() {
		// The linking HTTP request has already loaded the local session. End it
		// before the provider callback returns to the Flint admission flow.
		logout := url.Values{"_token": {csrf}}
		sendAdminCookieRequest(t, client, http.MethodPost, "/admin/logout", logout, local).AssertRedirect(recoveryLogin)
	}
	sendAdminCookieRequest(t, client, http.MethodGet, adminauth.SSOCallback, nil, local).
		AssertRedirect(ssotestPath).AssertStatus(http.StatusSeeOther)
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
	var cfg flint.Config
	if len(authorize) > 0 {
		cfg.Authorize = authorize[0]
	}
	p := flint.New(cfg, adminauth.Module(adminauth.Config{
		Security:  adminauth.SecurityConfig{MFA: adminauth.MFARequired},
		Providers: []adminauth.SSOProvider{{Key: "default", Label: "SSO", Adapter: stub}},
	}))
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
	submitTestSSOForm(t, client, cookie, path).AssertRedirect(adminauth.SSOCallback)
}

func switchSSOAppearance(t *testing.T, client *webtest.Client, cookie *http.Cookie, path string) string {
	t.Helper()
	for i := range 2 {
		page := sendAdminCookieRequest(t, client, http.MethodGet, path, nil, cookie).AssertOK()
		state := guestDocumentData(t, page.Body)
		query := state.View.Utilities.English
		if i == 1 {
			query = state.View.Utilities.Theme
		}
		if !strings.HasPrefix(query, "?") {
			t.Fatal("SSO page lost guest appearance switch")
		}
		path = ssotestPath + query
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
		if guestDocumentData(t, prepared.Body).View.form("sso").Hidden["fresh"] != "1" {
			t.Fatal("fresh sign-in page did not preserve the explicit choice")
		}
		form.Set("fresh", "1")
	}
	if attempt := location.Query().Get("attempt"); attempt != "" {
		if guestDocumentData(t, prepared.Body).View.form("sso").Hidden["attempt"] != attempt {
			t.Fatal("prepared form changed attempt")
		}
		form.Set("attempt", attempt)
	}
	if link := location.Query().Get("linkIntent"); link != "" {
		if guestDocumentData(t, prepared.Body).View.form("sso").Hidden["linkIntent"] != link {
			t.Fatal("prepared form changed link intent")
		}
		form.Set("linkIntent", link)
	}
	action := ssotestPath
	if provider := location.Query().Get("provider"); provider != "" {
		action += "?provider=" + url.QueryEscape(provider)
	}
	return sendAdminCookieRequest(t, client, http.MethodPost, action, form, cookie)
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
	secret := guestDocumentData(t, page.Body).View.Key
	if !testTOTPSecret.MatchString(secret) {
		t.Fatal("test administrator did not get a TOTP seed")
	}
	form = url.Values{"action": {"confirm"}, "code": {browserTOTP(t, secret)}, "_token": {page.Request.Session().Token()}}
	completed := sendAdminCookieRequest(t, client, http.MethodPost, factor, form, pending).AssertOK()
	codes := guestDocumentData(t, completed.Body).View.Codes
	if len(codes) < 2 {
		t.Fatal("test administrator did not get two recovery codes")
	}
	return flintWireCookie(t, completed), []string{codes[0], codes[1]}
}

func followSSOGuestFailure(
	t *testing.T, client *webtest.Client, guest *http.Cookie, callback string, status int,
) *webtest.Response {
	t.Helper()
	sendAdminCookieRequest(t, client, http.MethodGet, callback, nil, guest).
		AssertRedirect(ssotestPath).AssertStatus(http.StatusSeeOther).
		AssertHeader("Content-Security-Policy", stubCallbackCSP).
		AssertHeader("X-Content-Type-Options", "nosniff")
	return sendAdminCookieRequest(t, client, http.MethodGet, ssotestPath, nil, guest).
		AssertStatus(status).AssertHeaderMissing("Content-Security-Policy").AssertHeaderMissing("Location").AssertInertia("Flint/Guest")
}

type callbackProvider struct {
	testSSOProvider
	callback string
}

func (p *callbackProvider) ValidateCallback(origin, path string, required bool) error {
	p.callback = path
	return p.Validate(origin, required)
}

func TestCustomPanelSSORegistration(t *testing.T) {
	const base = "/office"
	for _, required := range []bool{true, false} {
		provider := new(callbackProvider)
		settings := adminauth.Config{
			Providers: []adminauth.SSOProvider{{Key: "default", Label: "SSO", Adapter: provider}},
		}
		if required {
			settings.Security.MFA = adminauth.MFARequired
		}
		p := flint.New(flint.Config{BasePath: base}, adminauth.Module(settings))
		laraveltest.New(t, appearanceAppOptions(t, p, "custom_sso_"), laraveltest.Env(map[string]string{"APP_URL": recoveryOrigin}))
		if provider.callback != "/office/auth/sso/callback" || provider.requireMFA != required {
			t.Fatalf("callback %q, required MFA %v, want %v", provider.callback, provider.requireMFA, required)
		}
	}
	legacy := flint.New(flint.Config{BasePath: base}, adminauth.Module(adminauth.Config{
		Providers: []adminauth.SSOProvider{{Key: "default", Label: "SSO", Adapter: new(testSSOProvider)}},
	}))
	assertStartupError(t, legacy, "requires an SSO provider that accepts the callback path")
	conflict := flint.New(panelConfig(), access.Module(access.Config{
		Policies: &access.Policies{Admission: bootstrapStaffAdmission("manager")},
	}))
	assertStartupError(t, conflict, "configure one panel admission policy")
}
