package e2etest_test

import (
	"net/http"
	"net/url"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	flintadminauth "github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
)

func TestEmailVerificationBeforeMandatoryEnrollment(t *testing.T) {
	t.Parallel()
	box := make(accountRecoveryMailbox, 8)
	app := policyBrowser(t, flintadminauth.SecurityConfig{
		MFA: flintadminauth.MFARequired, EmailVerification: flintadminauth.EmailVerificationRequired, Mail: box,
	})
	ctx := panelstore.WithPrefix(app.Context(), policyPrefix)
	client := app.Client.WithoutRedirects()
	const verify = "/admin/auth/verify-email"
	login := policyLogin(t, client, recoveryLogin, false).AssertRedirect(verify)
	pending := flintWireCookie(t, login)
	sendAdminCookieRequest(t, client, http.MethodGet, realtimeFactorEndpoint, nil, pending).AssertRedirect(recoveryLogin)
	page := sendAdminCookieRequest(t, client, http.MethodGet, verify, nil, pending).AssertOK()
	form := url.Values{"action": {"send"}, "_token": {page.Request.Session().Token()}}
	sendAdminCookieRequest(t, client, http.MethodPost, verify, form, pending).AssertOK()
	form.Set("action", "confirm")
	form.Set("code", pendingSocialCode(t, ctx, box, "verify_email_code"))
	verified := sendAdminCookieRequest(t, client, http.MethodPost, verify, form, pending).AssertRedirect(realtimeFactorEndpoint)
	enrolling := flintWireCookie(t, verified)
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, enrolling).AssertRedirect(recoveryLogin)
	assertConnectionCount(t, ctx, policyPrefix+adminauth.AdminFactors, 0)
	confirm := prepareEnrollmentTOTP(t, client, enrolling)
	completed := sendAdminCookieRequest(t, client, http.MethodPost, realtimeFactorEndpoint, confirm, enrolling).AssertOK()
	assertConnectionCount(t, ctx, policyPrefix+adminauth.AdminFactors, 1)
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, flintWireCookie(t, completed)).AssertOK()
}

func TestEmailPolicyRejectsPendingEnrollment(t *testing.T) {
	t.Parallel()
	security := flintadminauth.SecurityConfig{MFA: flintadminauth.MFARequired}
	p := flint.New(flint.Config{}, flintadminauth.Module(flintadminauth.Config{Security: security}))
	options := appearanceAppOptions(t, p, policyPrefix)
	client := startPolicyBrowser(t, options, false).Client.WithoutRedirects()
	login := policyLogin(t, client, recoveryLogin, false).AssertRedirect(realtimeFactorEndpoint)
	pending := flintWireCookie(t, login)
	confirm := prepareEnrollmentTOTP(t, client, pending)

	security.EmailVerification, security.Mail = flintadminauth.EmailVerificationRequired, make(accountRecoveryMailbox, 1)
	p = flint.New(flint.Config{}, flintadminauth.Module(flintadminauth.Config{Security: security}))
	options.Packages = []laravel.Package{p}
	app := laraveltest.New(t, options, laraveltest.Env(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"}))
	client = app.Client.WithoutRedirects()
	sendAdminCookieRequest(t, client, http.MethodPost, realtimeFactorEndpoint, confirm, pending).AssertRedirect(recoveryLogin)
	assertConnectionCount(t, app.Context(), policyPrefix+adminauth.AdminFactors, 0)
}

func prepareEnrollmentTOTP(t *testing.T, client *webtest.Client, pending *http.Cookie) url.Values {
	t.Helper()
	const factor = realtimeFactorEndpoint
	page := sendAdminCookieRequest(t, client, http.MethodGet, factor, nil, pending).AssertOK()
	form := url.Values{"action": {"setup"}, "kind": {"totp"}, "_token": {page.Request.Session().Token()}}
	sendAdminCookieRequest(t, client, http.MethodPost, factor, form, pending).AssertRedirect(factor)
	page = sendAdminCookieRequest(t, client, http.MethodGet, factor, nil, pending).AssertOK()
	secret := guestDocumentData(t, page.Body).View.Key
	if !testTOTPSecret.MatchString(secret) {
		t.Fatal("missing initial TOTP secret")
	}
	return url.Values{"action": {"confirm"}, "code": {browserTOTP(t, secret)}, "_token": {page.Request.Session().Token()}}
}
