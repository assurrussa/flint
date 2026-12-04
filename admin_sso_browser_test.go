package flint_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
)

const (
	stubIssuer         = "https://authhub.example.test"
	stubSubject        = "provider-user-63"
	stubCSRF           = "sdk-test-csrf"
	ssotestPath        = "/admin/auth/sso"
	ssotestAccountPath = "/admin/auth/account"
)

type testSSOProvider struct {
	requireMFA, mfa, pending, fresh bool
	starts                          int
	returnPath                      string
	verified                        flint.SSOProof
	discarded                       []flint.SSOProof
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

func (*testSSOProvider) Prepare(http.ResponseWriter, *http.Request) string { return stubCSRF }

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
	w.Header().Set("Location", flint.AdminSSOCallback)
	w.WriteHeader(http.StatusSeeOther)
}

func (p *testSSOProvider) Callback(w http.ResponseWriter, _ *http.Request) (flint.SSOProof, error) {
	if !p.pending {
		w.WriteHeader(http.StatusBadRequest)
		return flint.SSOProof{}, errors.New("test provider login is not pending")
	}
	p.pending = false
	if p.requireMFA && !p.mfa {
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

func (p *testSSOProvider) Verify(*http.Request) (flint.SSOProof, error) {
	if p.verified.Binding == "" {
		return flint.SSOProof{}, errors.New("test provider session is closed")
	}
	result := p.verified
	result.Transient = nil
	return result, nil
}

func (p *testSSOProvider) Check(_ context.Context, proof flint.SSOProof) error {
	if proof != p.verified {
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
	page = sendAdminCookieRequest(t, client, http.MethodGet, ssotestAccountPath, nil, local).AssertOK()
	link := url.Values{
		"action": {"link_sso"}, "current": {recoveryPassword}, "code": {recoveryCodes[0]},
		"_token": {page.Request.Session().Token()},
	}
	sendAdminCookieRequest(t, client, http.MethodPost, ssotestAccountPath, link, local).AssertRedirect(ssotestPath)
	sendTestSSOBegin(t, client, local, false)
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

	sendTestSSOBegin(t, client, guest, false)
	signed := sendAdminCookieRequest(t, client, http.MethodGet, flint.AdminSSOCallback, nil, guest).AssertRedirect("/admin")
	ssoCookie := flintWireCookie(t, signed)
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
	assertSSODiscard(t, stub, "test-login-5", "/")
}

func newSSOBrowser(t *testing.T, stub *testSSOProvider) *webtest.Client {
	t.Helper()
	p := flint.NewWithModules(flint.Config{
		IndependentAuth: true, AdminSecurity: flint.AdminSecurityConfig{MFA: flint.MFARequired}, AdminSSO: stub,
	})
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
	prepared := sendAdminCookieRequest(t, client, http.MethodGet, path, nil, cookie).AssertOK()
	form := url.Values{
		"_token": {prepared.Request.Session().Token()}, "csrf": {stubCSRF},
		"return": {"/attacker-supplied-path"},
	}
	if fresh {
		if !strings.Contains(prepared.Body, `name="fresh" value="1"`) {
			t.Fatal("fresh sign-in page did not preserve the explicit choice")
		}
		form.Set("fresh", "1")
	}
	sendAdminCookieRequest(t, client, http.MethodPost, ssotestPath, form, cookie).AssertRedirect(flint.AdminSSOCallback)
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
