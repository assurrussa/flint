package e2etest_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"go.laravel.com/auth/social"
	"go.laravel.com/db"

	"github.com/assurrussa/flint"
	flintadminauth "github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/resource"
)

func TestPendingSocialCodeRequiresCurrentAccess(t *testing.T) {
	for _, step := range []struct{ path, event string }{
		{realtimeFactorEndpoint, "factor_code"},
		{"/admin/auth/verify-email", "verify_email_code"},
	} {
		for _, tc := range []struct {
			name            string
			confirm, retire bool
		}{
			{name: "retired before send", retire: true},
			{name: "retired before confirm", retire: true, confirm: true},
			{name: "access denied before send"},
			{name: "access denied before confirm", confirm: true},
		} {
			t.Run(step.event+"/"+tc.name, func(t *testing.T) {
				checkPendingSocialCode(t, step.path, step.event, tc.confirm, tc.retire)
			})
		}
	}
}

func checkPendingSocialCode(t *testing.T, path, event string, confirm, retire bool) {
	t.Helper()
	var denied atomic.Bool
	cfg := flint.Config{Authorize: func(context.Context, flint.Principal) error {
		if denied.Load() {
			return resource.ErrForbidden
		}
		return nil
	}}
	box := make(accountRecoveryMailbox, 8)
	settings := flintadminauth.SecurityConfig{Mail: box}
	if path == realtimeFactorEndpoint {
		settings.MFA, settings.EmailFactor = flintadminauth.MFARequired, true
	} else {
		settings.EmailVerification = flintadminauth.EmailVerificationRequired
	}
	provider := flintadminauth.SocialProvider{Driver: social.GitHub, Label: "GitHub"}
	app, ctx, account := sessionBackend{}.newSocialLoginBrowser(t, provider, cfg, settings, true)
	client := app.Client.WithoutRedirects()
	if path == realtimeFactorEndpoint {
		// Start with an enrolled account, without spending its email send budget.
		if err := db.Table(panelstore.Table(ctx, adminauth.AdminFactors)).Insert(ctx, db.Values{
			"account_id": account.ID, "kind": adminauth.FactorEmail, "revision": "fixture", "secret": "",
		}); err != nil {
			t.Fatal(err)
		}
	}
	guest, _ := beginSocialExchange(t, client, false)
	login := sendAdminCookieRequest(t, client, http.MethodGet, socialReturn, nil, guest).AssertRedirect(path)
	cookie := flintWireCookie(t, login)
	page := sendAdminCookieRequest(t, client, http.MethodGet, path, nil, cookie).AssertOK()
	form := url.Values{"_token": {page.Request.Session().Token()}, "action": {"send"}}
	if confirm {
		sent := sendAdminCookieRequest(t, client, http.MethodPost, path, form, cookie)
		if path == realtimeFactorEndpoint {
			sent.AssertRedirect(path)
		} else {
			sent.AssertOK()
		}
		form.Set("action", "confirm")
		form.Set("code", pendingSocialCode(t, ctx, box, event))
	}
	if retire {
		retireSocialProvider(t, ctx)
	} else {
		denied.Store(true)
	}
	response := sendAdminCookieRequest(t, client, http.MethodPost, path, form, cookie)
	if retire && path != realtimeFactorEndpoint {
		response.AssertRedirect(recoveryLogin)
	} else {
		response.AssertForbidden()
	}
	denied.Store(false)
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil, cookie).AssertRedirect(recoveryLogin)
	if !confirm {
		queued, err := db.Table(panelstore.Table(ctx, adminauth.AdminOutbox)).WhereEq("event", event).Exists(ctx)
		if err != nil || queued {
			t.Fatalf("revoked login queued %s: %v, %v", event, queued, err)
		}
	}
	current, err := adminauth.Find(ctx, account.ID)
	if err != nil || current != account {
		t.Fatalf("revoked login changed account or lookup failed: %v", err)
	}
}

func pendingSocialCode(t *testing.T, ctx context.Context, box accountRecoveryMailbox, event string) string {
	t.Helper()
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = adminauth.RunMail(ctx, box, func(bool) {})
	}()
	defer func() { cancel(); <-done }()
	msg := box.requireEvent(t, event)
	return strings.TrimSuffix(strings.TrimPrefix(msg.Text, "Your Flint confirmation code is "), ".")
}
