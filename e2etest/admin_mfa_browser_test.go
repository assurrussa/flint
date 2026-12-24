package e2etest_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1" // #nosec G505 -- The test generates a standard RFC 6238 authenticator code.
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	flintadminauth "github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
)

const testTOTPQRSource = "data:image/png;base64,"

var testTOTPSecret = regexp.MustCompile(`^[A-Z2-7]{32}$`)

func guestInertiaPayload(t *testing.T, html string) string {
	t.Helper()
	const marker = `<script data-page="app" type="application/json">`
	_, suffix, found := strings.Cut(html, marker)
	payload, _, closed := strings.Cut(suffix, "</script>")
	if !found || !closed {
		t.Fatal("guest document has no Inertia page payload")
	}
	return payload
}

func TestRequiredMFARotatesSessionAndBlocksAPIUntilVerified(t *testing.T) {
	t.Parallel()
	const factorPath = "/admin/auth/factor"
	p := flint.New(flint.Config{}, flintadminauth.Module(flintadminauth.Config{
		Security: flintadminauth.SecurityConfig{MFA: flintadminauth.MFARequired},
	}))
	setup := laraveltest.New(t, appearanceAppOptions(t, p, "required_mfa_"), laraveltest.Env(map[string]string{
		"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4",
	}))
	setup.Command("migrate --force").AssertSuccessful()
	setup.Command("flint:admin:create "+recoveryEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword),
	).AssertSuccessful()
	client := setup.Client.WithoutRedirects()
	page := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	guest := flintWireCookie(t, page)
	form := adminCredentials(page.Request.Session().Token())
	login := sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin, form, guest)
	login.AssertRedirect(factorPath)
	pending := flintWireCookie(t, login)
	if guest.Value == pending.Value {
		t.Fatal("password did not rotate guest session")
	}
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, pending).AssertRedirect(recoveryLogin)
	api := httptest.NewRequestWithContext(t.Context(), http.MethodGet, recoveryOrigin+"/admin", nil)
	api.Header.Set("Accept", "application/json")
	api.AddCookie(pending)
	client.Do(api).AssertStatus(http.StatusUnauthorized)

	page = sendAdminCookieRequest(t, client, http.MethodGet, factorPath, nil, pending).AssertOK()
	assertNoTOTPSetup(t, page.Body)
	selectFactor := url.Values{"action": {"setup"}, "kind": {"totp"}, "_token": {page.Request.Session().Token()}}
	sendAdminCookieRequest(t, client, http.MethodPost, factorPath, selectFactor, pending).AssertRedirect(factorPath)
	page = sendAdminCookieRequest(t, client, http.MethodGet, factorPath, nil, pending).AssertOK().
		AssertHeader("Cache-Control", "private, no-store")
	page.AssertInertia("Flint/Guest")
	secret := guestDocumentData(t, page.Body).View.Key
	if !testTOTPSecret.MatchString(secret) {
		t.Fatal("TOTP enrollment did not render the test factor seed")
	}
	payload := guestInertiaPayload(t, page.Body)
	if strings.Contains(payload, secret) || strings.Contains(payload, testTOTPQRSource) {
		t.Fatal("TOTP enrollment secrets must not enter the Inertia payload/history")
	}
	qr := guestDocumentData(t, page.Body).View.QR
	encoded, ok := strings.CutPrefix(qr, testTOTPQRSource)
	if !ok {
		t.Fatal("TOTP enrollment document did not contain QR data")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal("TOTP QR image is not valid base64")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Empty() || img.Bounds().Dx() != img.Bounds().Dy() {
		t.Fatal("TOTP QR image is not a square PNG")
	}
	confirm := url.Values{"action": {"confirm"}, "code": {"wrong"}, "_token": {page.Request.Session().Token()}}
	bad := sendAdminCookieRequest(t, client, http.MethodPost, factorPath, confirm, pending).
		AssertStatus(http.StatusUnprocessableEntity)
	assertNoTOTPSetup(t, bad.Body)
	if guestDocumentData(t, bad.Body).View.form("").Operation != "confirm" || strings.Contains(bad.Body, secret) {
		t.Fatal("retry must keep the form and avoid echoing the enrollment seed")
	}
	confirm.Set("code", browserTOTP(t, secret))
	completed := sendAdminCookieRequest(t, client, http.MethodPost, factorPath, confirm, pending).AssertOK()
	authenticated := flintWireCookie(t, completed)
	if pending.Value == authenticated.Value || authenticated.Value == guest.Value {
		t.Fatal("successful factor did not rotate pending session")
	}
	code := guestDocumentData(t, completed.Body).View.Codes
	if len(code) == 0 {
		t.Fatal("successful TOTP enrollment did not show recovery codes")
	}
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, pending).AssertRedirect(recoveryLogin)
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, authenticated).AssertOK()
	account := sendAdminCookieRequest(t, client, http.MethodGet, "/admin/auth/account?section=security", nil, authenticated).
		AssertOK()
	sections := accountSecuritySections(t, account)
	codeForms, disable := 0, false
	for _, section := range sections {
		if section.requiresCode() {
			codeForms++
		}
		disable = disable || section.hasAction("disable_factor")
	}
	if codeForms != 2 || disable {
		t.Fatalf("required MFA must require a code for password and factor changes and cannot be disabled: %+v", sections)
	}

	for attempt := range 2 {
		page = sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
		guest = flintWireCookie(t, page)
		form = adminCredentials(page.Request.Session().Token())
		login = sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin, form, guest)
		login.AssertRedirect(factorPath)
		pending = flintWireCookie(t, login)
		page = sendAdminCookieRequest(t, client, http.MethodGet, factorPath, nil, pending).AssertOK()
		assertNoTOTPSetup(t, page.Body)
		recoverLogin := url.Values{"action": {"confirm"}, "code": {code[0]}, "_token": {page.Request.Session().Token()}}
		response := sendAdminCookieRequest(t, client, http.MethodPost, factorPath, recoverLogin, pending)
		if attempt == 0 {
			response.AssertRedirect("/admin")
			sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, flintWireCookie(t, response)).AssertOK()
		} else {
			response.AssertStatus(http.StatusUnprocessableEntity)
			sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, pending).AssertRedirect(recoveryLogin)
		}
	}
}

func assertNoTOTPSetup(t *testing.T, body string) {
	t.Helper()
	if strings.Contains(body, testTOTPQRSource) || guestDocumentData(t, body).View.Key != "" {
		t.Fatal("factor page exposed TOTP setup material outside enrollment")
	}
}

func TestOptionalMFARejectsOldPasswordOnlySessionForEnrolledAccount(t *testing.T) {
	t.Parallel()
	const prefix = "policy_transition_"
	initial := flint.New(flint.Config{}, flintadminauth.Module(flintadminauth.Config{
		Security: flintadminauth.SecurityConfig{MFA: flintadminauth.MFAOff},
	}))
	options := appearanceAppOptions(t, initial, prefix)
	env := laraveltest.Env(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"})
	off := laraveltest.New(t, options, env)
	off.Command("migrate --force").AssertSuccessful()
	off.Command("flint:admin:create "+recoveryEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword),
	).AssertSuccessful()
	ctx := panelstore.WithPrefix(off.Context(), prefix)
	account, err := adminauth.FindEmail(ctx, recoveryEmail)
	if err != nil {
		t.Fatal(err)
	}
	challenge, err := adminauth.BeginFactor(ctx, account)
	if err != nil {
		t.Fatal(err)
	}
	secret := adminauth.NewTOTP()
	if _, err := adminauth.CompleteFactor(ctx, adminauth.Settings{MFA: adminauth.Optional},
		account, challenge, adminauth.FactorTOTP, secret, browserTOTP(t, secret), ""); err != nil {
		t.Fatal(err)
	}

	cookie := loginForCookie(t, off.Client.WithoutRedirects())
	next := flint.New(flint.Config{}, flintadminauth.Module(flintadminauth.Config{
		Security: flintadminauth.SecurityConfig{MFA: flintadminauth.MFAOptional},
	}))
	options.Packages = []laravel.Package{next}
	optional := laraveltest.New(t, options, env).Client.WithoutRedirects()
	sendAdminCookieRequest(t, optional, http.MethodGet, "/admin", nil, cookie).AssertRedirect(recoveryLogin)
}

func TestAccountSettingsWithoutEnrolledMFA(t *testing.T) {
	for _, tt := range []struct {
		name    string
		policy  flintadminauth.MFAPolicy
		message string
		setup   bool
	}{
		{"off", flintadminauth.MFAOff, "Two-step verification is disabled for this project.", false},
		{"optional", flintadminauth.MFAOptional, "Two-step verification is not set up.", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			site := flint.New(flint.Config{}, flintadminauth.Module(flintadminauth.Config{
				Security: flintadminauth.SecurityConfig{MFA: tt.policy},
			}))
			app := laraveltest.New(t, appearanceAppOptions(t, site, "account_mfa_"), laraveltest.Env(map[string]string{
				"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4",
			}))
			app.Command("migrate --force").AssertSuccessful()
			app.Command("flint:admin:create "+recoveryEmail,
				laraveltest.Answer("Administrator password", recoveryPassword),
				laraveltest.Answer("Repeat the administrator password", recoveryPassword),
			).AssertSuccessful()
			client := app.Client.WithoutRedirects()
			cookie := loginForCookie(t, client)
			const securityPath = "/admin/auth/account?section=security"
			settings := sendAdminCookieRequest(t, client, http.MethodGet, securityPath, nil, cookie).AssertOK()
			sections := accountSecuritySections(t, settings)
			setup, status := false, false
			for _, section := range sections {
				status = status || slices.Contains(section.Text, tt.message)
				if section.requiresCode() {
					t.Fatal("security settings unexpectedly require a verification code")
				}
				for _, button := range section.Buttons {
					if button.Action == "disable_factor" {
						t.Fatal("security settings unexpectedly allow disabling the factor")
					}
					setup = setup || button.Action == "setup_factor"
				}
			}
			if !status || setup != tt.setup {
				t.Fatalf("security settings must reflect the effective local factor state: %+v", sections)
			}
			form := url.Values{
				"action": {"password"}, "current": {recoveryPassword}, "password": {"replacement-test-password"},
				"confirm": {"replacement-test-password"}, "_token": {settings.Request.Session().Token()},
			}
			sendAdminCookieRequest(t, client, http.MethodPost, securityPath, form, cookie).AssertRedirect(recoveryLogin)
		})
	}
}

func browserTOTP(t *testing.T, base32Secret string) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(base32Secret)
	if err != nil {
		t.Fatal(err)
	}
	var message [8]byte
	binary.BigEndian.PutUint64(message[:], uint64(time.Now().Unix()/30))
	mac := hmac.New(sha1.New, key) // RFC 6238 HOTP used only for test credentials.
	_, _ = mac.Write(message[:])
	sum := mac.Sum(nil)
	start := int(sum[19] & 15)
	code := (binary.BigEndian.Uint32(sum[start:start+4]) & 0x7fffffff) % 1000000
	return fmt.Sprintf("%06d", code)
}

type securityCheckInput struct {
	Name string `json:"name"`
}
type securityCheckButton struct {
	Action string `json:"action"`
}
type securityCheckSection struct {
	Text    []string              `json:"text"`
	Inputs  []securityCheckInput  `json:"inputs"`
	Buttons []securityCheckButton `json:"buttons"`
}

func accountSecuritySections(t *testing.T, page *webtest.Response) []securityCheckSection {
	t.Helper()
	page.AssertPropMissing("accountHTML")
	page.AssertPropMissing("accountSecurity._token")
	return page.Prop[[]securityCheckSection]("accountSecurity.sections")
}

func (s securityCheckSection) requiresCode() bool {
	return len(s.Buttons) != 0 && slices.ContainsFunc(s.Inputs, func(input securityCheckInput) bool { return input.Name == "code" })
}

func (s securityCheckSection) hasAction(action string) bool {
	return slices.ContainsFunc(s.Buttons, func(button securityCheckButton) bool { return button.Action == action })
}
