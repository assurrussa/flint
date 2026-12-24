package e2etest_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/authmail"
	"github.com/assurrussa/flint/resource"
)

type accountRecoveryMailbox chan authmail.Delivery

func (accountRecoveryMailbox) Validate() error { return nil }

func (m accountRecoveryMailbox) Send(ctx context.Context, delivery authmail.Delivery) error {
	select {
	case m <- delivery:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m accountRecoveryMailbox) requireEvent(t *testing.T, event string) authmail.Delivery {
	t.Helper()
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case msg := <-m:
			if msg.Event == event {
				return msg
			}
		case <-timeout.C:
			t.Fatalf("mail worker did not deliver %s", event)
		}
	}
}

func startAccountRecoveryTest(t *testing.T) (*laraveltest.Client, accountRecoveryMailbox) {
	t.Helper()
	return startVerificationTest(t, "")
}

func startVerificationTest(t *testing.T, policy adminauth.EmailVerificationPolicy) (*laraveltest.Client, accountRecoveryMailbox) {
	t.Helper()
	mailbox := make(accountRecoveryMailbox, 8)
	panel := flint.New(flint.Config{}, adminauth.Module(adminauth.Config{
		Security: adminauth.SecurityConfig{Mail: mailbox, EmailVerification: policy},
	}))
	app := laraveltest.New(t, appearanceAppOptions(t, panel, "recovery_forms_"), laraveltest.Env(map[string]string{
		"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4",
	}))
	app.Command("migrate --force").AssertSuccessful()
	app.Command("flint:admin:create "+recoveryEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword),
	).AssertSuccessful()
	ctx, cancel := context.WithCancel(app.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = panel.Auth().RunMail(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return app, mailbox
}

func TestEmailConfirmationCanResumeAndRetry(t *testing.T) {
	t.Parallel()
	app, mailbox := startAccountRecoveryTest(t)
	client := app.Client.WithoutRedirects()
	page := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	guest := flintWireCookie(t, page)
	loginForm := adminCredentials(page.Request.Session().Token())
	login := sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin, loginForm, guest).AssertRedirect("/admin")
	authenticated := flintWireCookie(t, login)

	const path = "/admin/auth/account"
	const target = "changed-owner@example.test"
	account := sendAdminCookieRequest(t, client, http.MethodGet, path, nil, authenticated).AssertOK()
	account.AssertHeader("Cache-Control", "private, no-store").AssertInertia("Flint/Settings/Security")
	request := url.Values{
		"action": {"email"}, "current": {recoveryPassword}, "email": {target}, "_token": {account.Request.Session().Token()},
	}
	sendAdminCookieRequest(t, client, http.MethodPost, path, request, authenticated).
		AssertRedirect(path + "#confirm-email")
	codeMail := mailbox.requireEvent(t, "email_change_code")
	code := strings.TrimSuffix(strings.TrimPrefix(codeMail.Text, "Your Flint confirmation code is "), ".")
	page = sendAdminCookieRequest(t, client, http.MethodGet, path, nil, authenticated).AssertOK()
	if !strings.Contains(page.Body, target) || !strings.Contains(page.Body, "confirm_email") {
		t.Fatal("returning to account settings lost the pending confirmation form")
	}

	confirm := url.Values{"action": {"confirm_email"}, "code": {"invalid"}, "_token": {page.Request.Session().Token()}}
	retry := sendAdminCookieRequest(t, client, http.MethodPost, path, confirm, authenticated).
		AssertStatus(http.StatusUnprocessableEntity)
	retry.AssertInertia("Flint/Settings/Security")
	if !strings.Contains(retry.Body, "confirm_email") {
		t.Fatal("a wrong code removed the confirmation form")
	}
	confirm.Set("code", code)
	sendAdminCookieRequest(t, client, http.MethodPost, path, confirm, authenticated).AssertRedirect(recoveryLogin)
}

func TestPasswordResetRetryKeepsBearerOutOfURLAndHTML(t *testing.T) {
	t.Parallel()
	app, mailbox := startAccountRecoveryTest(t)
	client := app.Client.WithoutRedirects()
	const forgotPath = "/admin/auth/forgot"
	const manualPath = "/admin/auth/reset?manual=1"
	page := sendAdminCookieRequest(t, client, http.MethodGet, forgotPath, nil).AssertOK()
	if !guestDocumentData(t, page.Body).View.linksTo(manualPath) {
		t.Fatal("forgot password form has no path for entering an existing code")
	}
	guest := flintWireCookie(t, page)
	forgot := url.Values{"email": {recoveryEmail}, "_token": {page.Request.Session().Token()}}
	accepted := sendAdminCookieRequest(t, client, http.MethodPost, forgotPath, forgot, guest).AssertStatus(http.StatusAccepted)
	if !guestDocumentData(t, accepted.Body).View.linksTo(manualPath) {
		t.Fatal("reset request confirmation has no path for entering the emailed code")
	}
	forgot.Set("email", "unlisted-reset-recipient@example.test")
	unknown := sendAdminCookieRequest(t, client, http.MethodPost, forgotPath, forgot, guest).AssertStatus(http.StatusAccepted)
	if unknown.Body != accepted.Body {
		t.Fatal("reset request renders a different response for an unknown account")
	}
	message := mailbox.requireEvent(t, "password_reset")
	line, _, _ := strings.Cut(message.Text, "\n")
	link, err := url.Parse(strings.TrimPrefix(line, "Open this one-time link to reset your Flint password: "))
	if err != nil || link.RawQuery != "" {
		t.Fatal("reset link contains a bearer in the HTTP query")
	}
	fragment, err := url.ParseQuery(link.Fragment)
	if err != nil {
		t.Fatal(err)
	}
	token := fragment.Get("token")
	if len(token) != 52 {
		t.Fatal("reset link has no usable fragment bearer")
	}
	const newPassword = "different-reset-password"
	page = sendAdminCookieRequest(t, client, http.MethodGet, link.Path, nil, guest).AssertOK()
	form := url.Values{
		"password": {newPassword}, "confirm": {"mistyped"}, "token": {token}, "_token": {page.Request.Session().Token()},
	}
	retry := sendAdminCookieRequest(t, client, http.MethodPost, link.Path, form, guest).
		AssertStatus(http.StatusUnprocessableEntity)
	if !strings.Contains(retry.Body, "Passwords do not match.") ||
		guestDocumentData(t, retry.Body).View.form("").field("token").Name != "token" {
		t.Fatal("a password mismatch removed the reset form")
	}
	if strings.Contains(retry.Body, token) || strings.Contains(retry.Body, newPassword) {
		t.Fatal("retry HTML exposed the reset bearer or new password")
	}

	form.Del("token")
	form.Set("confirm", newPassword)
	manual := sendAdminCookieRequest(t, client, http.MethodGet, manualPath, nil, guest).AssertOK()
	if guestDocumentData(t, manual.Body).View.form("").Action != manualPath ||
		guestDocumentData(t, manual.Body).View.form("").field("token").Name != "token" ||
		guestDocumentData(t, manual.Body).View.form("").field("token").Concealed || strings.Contains(manual.Body, token) {
		t.Fatal("manual entry did not display an empty, required code field")
	}
	missing := sendAdminCookieRequest(t, client, http.MethodPost, manualPath, form, guest).
		AssertStatus(http.StatusUnprocessableEntity)
	if !strings.Contains(missing.Body, "Enter the reset code from your email.") {
		t.Fatal("manual entry accepted an empty code with a reset bearer stored in the session")
	}
	sendAdminCookieRequest(t, client, http.MethodPost, link.Path, form, guest).AssertRedirect(recoveryLogin)
}

func TestIndependentEmailBeforeAdmission(t *testing.T) {
	for _, mode := range []adminauth.EmailVerificationPolicy{adminauth.EmailVerificationNew, adminauth.EmailVerificationRequired} {
		t.Run(string(mode), func(t *testing.T) {
			app, mailbox := startVerificationTest(t, mode)
			client := app.Client.WithoutRedirects()
			const verify = "/admin/auth/verify-email"
			page := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
			login := sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin,
				adminCredentials(page.Request.Session().Token()), flintWireCookie(t, page)).AssertRedirect(verify)
			pending := flintWireCookie(t, login)
			sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, pending).AssertRedirect(recoveryLogin)
			form := sendAdminCookieRequest(t, client, http.MethodGet, verify, nil, pending).AssertOK()
			values := url.Values{"action": {"send"}, "_token": {form.Request.Session().Token()}}
			sendAdminCookieRequest(t, client, http.MethodPost, verify, values, pending).AssertOK()
			msg := mailbox.requireEvent(t, "verify_email_code")
			code := strings.TrimSuffix(strings.TrimPrefix(msg.Text, "Your Flint confirmation code is "), ".")
			values.Set("action", "confirm")
			values.Set("code", "wrong")
			sendAdminCookieRequest(t, client, http.MethodPost, verify, values, pending).AssertStatus(http.StatusUnprocessableEntity)
			values.Set("code", code)
			verified := sendAdminCookieRequest(t, client, http.MethodPost, verify, values, pending).AssertRedirect("/admin")
			sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, flintWireCookie(t, verified)).AssertOK()
			sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, pending).AssertRedirect(recoveryLogin)
		})
	}
}

func TestEmailPolicyUpgradeWithSession(t *testing.T) {
	t.Parallel()
	initialPanel := flint.New(flint.Config{}, adminauth.Module())
	options := appearanceAppOptions(t, initialPanel, "email_upgrade_")
	var binding adminauth.RealtimeSession
	initialOptions := options
	initialOptions.Routes.Bare = func(router *routing.Router, _ *config.Config) {
		group := router.Middleware(web.MiddlewareFunc(initialPanel.Auth().SessionMiddleware))
		group.Post(realtimeAuthEndpoint, func(r *web.Request) *web.Response {
			identity, err := initialPanel.Auth().RealtimeIdentity(r)
			if err != nil {
				return web.Abort(http.StatusForbidden)
			}
			binding = identity
			return web.NoContent()
		})
	}
	env := laraveltest.Env(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"})
	initial := laraveltest.New(t, initialOptions, env)
	initial.Command("migrate --force").AssertSuccessful()
	initial.Command("flint:admin:create "+recoveryEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword)).AssertSuccessful()
	browser := initial.Client.WithoutRedirects()
	cookie := loginForCookie(t, browser)
	page := sendAdminCookieRequest(t, browser, http.MethodGet, "/admin", nil, cookie).AssertOK()
	form := url.Values{"_token": {page.Request.Session().Token()}}
	sendAdminCookieRequest(t, browser, http.MethodPost, realtimeAuthEndpoint, form, cookie).AssertNoContent()
	for _, mode := range []adminauth.EmailVerificationPolicy{
		adminauth.EmailVerificationNew, adminauth.EmailVerificationOff,
		adminauth.EmailVerificationNew, adminauth.EmailVerificationRequired,
	} {
		panel := flint.New(flint.Config{}, adminauth.Module(adminauth.Config{
			Security: adminauth.SecurityConfig{EmailVerification: mode, Mail: make(accountRecoveryMailbox, 1)},
		}))
		options.Packages = []laravel.Package{panel}
		app := laraveltest.New(t, options, env)
		// Check delivery before the HTTP guard can invalidate the old session.
		current, err := panel.Auth().ReadRealtimeSession(app.Context(), binding.SessionRef)
		if mode == adminauth.EmailVerificationRequired {
			if !errors.Is(err, resource.ErrForbidden) {
				t.Fatalf("unverified realtime session under required policy: got %v, want forbidden", err)
			}
		} else if err != nil || current.Principal != binding.Principal || current.SessionRef != binding.SessionRef {
			t.Fatalf("existing realtime session changed under %q policy: %v", mode, err)
		}
		res := sendAdminCookieRequest(t, app.Client.WithoutRedirects(), http.MethodGet, "/admin", nil, cookie)
		if mode == adminauth.EmailVerificationRequired {
			res.AssertRedirect(recoveryLogin)
		} else {
			res.AssertOK()
		}
	}
}
