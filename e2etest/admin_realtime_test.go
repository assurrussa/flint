package e2etest_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	flintaccess "github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/realtime"
)

const (
	realtimeAuthEndpoint   = "/admin/broadcasting/auth"
	realtimeFactorEndpoint = "/admin/auth/factor"
	realtimeTestPrefix     = "realtime_independent_"
)

func TestIndependentMFAControlsBroadcastAndDelivery(t *testing.T) {
	t.Parallel()
	const permission = "chat.read"
	p := flint.New(flint.Config{},
		adminauth.Module(adminauth.Config{
			Security: adminauth.SecurityConfig{MFA: adminauth.MFARequired},
		}),
		flintaccess.Module(flintaccess.Config{Headless: true, Permissions: []string{permission}}),
	)
	cfg := realtimeConfig(t, p)
	var captured realtime.Binding
	cfg.RegisterBinding = func(_ context.Context, binding realtime.Binding) error {
		captured = binding
		return nil
	}
	cfg.Channel = func(_ context.Context, channel string) (realtime.ChannelAccess, error) {
		access := realtime.ChannelAccess{Permission: permission, CheckEvent: true}
		if channel == "private-chat.8" {
			access.MatchPrincipal = func(principal flint.Principal) bool { return principal.Subject == "2" }
		}
		return access, nil
	}
	cfg.Identity = func(r *web.Request) (realtime.Identity, error) {
		identity, err := p.Auth().RealtimeIdentity(r)
		return realtime.Identity{Principal: identity.Principal, SessionRef: identity.SessionRef}, err
	}
	cfg.ReadSession = func(ctx context.Context, ref string) (realtime.Session, error) {
		current, err := p.Auth().ReadRealtimeSession(ctx, ref)
		return realtime.Session{Principal: current.Principal, ObservedAt: current.ObservedAt, ExpiresAt: current.ExpiresAt}, err
	}
	module, err := realtime.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	options := appearanceAppOptions(t, p, realtimeTestPrefix)
	channels := &routing.Channels{}
	module.RegisterPrivate(channels, "chat.{id}")
	options.Routes.Bare = func(router *routing.Router, _ *config.Config) {
		router.Middleware(web.MiddlewareFunc(p.Auth().SessionMiddleware)).Post(realtimeAuthEndpoint, channels.Authorize)
	}
	setup := laraveltest.New(t, options, laraveltest.Env(map[string]string{
		"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4",
		"BROADCAST_CONNECTION": "reverb", "REVERB_APP_ID": "test",
		"REVERB_APP_KEY": "test-key", "REVERB_APP_SECRET": "test-secret",
	}))
	setup.Command("migrate --force").AssertSuccessful()
	setup.Command("flint:admin:create "+recoveryEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword),
	).AssertSuccessful()
	setup.Command("flint:admin:owner " + recoveryEmail).AssertSuccessful()
	if err := p.Access().Start(setup.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Access().Stop)
	waitForAccess(t, p)

	exerciseIndependentRealtime(t, setup, module, &captured)
}

func TestIndependentRealtimeRenewsOnlyTheSameSSOLogin(t *testing.T) {
	t.Parallel()
	stub := &testSSOProvider{mfa: true}
	p := flint.New(flint.Config{}, adminauth.Module(adminauth.Config{
		Security:  adminauth.SecurityConfig{MFA: adminauth.MFARequired},
		Providers: []adminauth.SSOProvider{{Key: "default", Label: "SSO", Adapter: stub}},
	}))
	app := newRealtimeSSOBrowser(t, p, recoveryEmail)
	client := app.Client.WithoutRedirects()
	local, codes := enrollSSOBrowserTOTP(t, client)
	linkPage, _ := startTestSSOLink(t, client, local, codes[0])
	submitTestSSOForm(t, client, local, linkPage).AssertRedirect(adminauth.SSOCallback)
	sendAdminCookieRequest(t, client, http.MethodGet, adminauth.SSOCallback, nil, local).AssertRedirect(ssotestAccountPath)
	page := sendAdminCookieRequest(t, client, http.MethodGet, ssotestPath, nil).AssertOK()
	guest := flintWireCookie(t, page)
	sendTestSSOBegin(t, client, guest, false)
	signed := sendAdminCookieRequest(t, client, http.MethodGet, adminauth.SSOCallback, nil, guest).AssertRedirect("/admin")
	cookie := flintWireCookie(t, signed)
	form := url.Values{"_token": {signed.Request.Session().Token()}}
	sendAdminCookieRequest(t, client, http.MethodPost, realtimeAuthEndpoint, form, cookie).AssertNoContent()

	fresh := stub.verified
	app.TravelTo(fresh.Deadline.Add(time.Second))
	fresh.Deadline = fresh.Deadline.Add(time.Minute)
	fresh.Binding = "refreshed-test-binding"
	stub.verified = fresh
	stub.verified.Login = "different-provider-login"
	sendAdminCookieRequest(t, client, http.MethodPost, realtimeAuthEndpoint, form, cookie).AssertForbidden()
	stub.verified = fresh
	sendAdminCookieRequest(t, client, http.MethodPost, realtimeAuthEndpoint, form, cookie).AssertNoContent()

	app.TravelTo(fresh.Deadline.Add(time.Second))
	stub.verified.Deadline = fresh.Deadline.Add(time.Minute)
	stub.beforeVerify = func() {
		stub.beforeVerify = nil
		sendAdminCookieRequest(t, client, http.MethodPost, "/admin/logout", form, cookie).AssertRedirect(recoveryLogin)
	}
	sendAdminCookieRequest(t, client, http.MethodPost, realtimeAuthEndpoint, form, cookie).AssertForbidden()
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, cookie).AssertRedirect(recoveryLogin)
}

func newRealtimeSSOBrowser(t *testing.T, p *flint.Panel, initialEmail string) *laraveltest.Client {
	t.Helper()
	options := appearanceAppOptions(t, p, "test_realtime_sso_")
	options.Routes.Bare = func(router *routing.Router, _ *config.Config) {
		group := router.Middleware(web.MiddlewareFunc(p.Auth().SessionMiddleware))
		group.Post(realtimeAuthEndpoint, func(r *web.Request) *web.Response {
			identity, err := p.Auth().RealtimeIdentity(r)
			if err != nil {
				return web.Abort(http.StatusForbidden)
			}
			// The production channel authorizer reads durable state again in the
			// same request, before the ordinary session middleware can save it.
			current, err := p.Auth().ReadRealtimeSession(r.Context(), identity.SessionRef)
			if err != nil || current.Principal != identity.Principal {
				return web.Abort(http.StatusForbidden)
			}
			return web.NoContent()
		})
	}
	app := laraveltest.New(t, options, laraveltest.Env(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"}))
	app.Command("migrate --force").AssertSuccessful()
	app.Command("flint:admin:create "+initialEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword),
	).AssertSuccessful()
	return app
}

func exerciseIndependentRealtime(t *testing.T, setup *laraveltest.Client, module *realtime.Module, captured *realtime.Binding) {
	t.Helper()
	client := setup.Client.WithoutRedirects()
	page := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	guest := flintWireCookie(t, page)
	credentials := adminCredentials(page.Request.Session().Token())
	login := sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin, credentials, guest)
	login.AssertRedirect(realtimeFactorEndpoint)
	pending := flintWireCookie(t, login)
	page = sendAdminCookieRequest(t, client, http.MethodGet, realtimeFactorEndpoint, nil, pending).AssertOK()
	pendingSessionID := page.Request.Session().ID()
	form := url.Values{"channel_name": {"private-chat.7"}, "socket_id": {"123.456"}, "_token": {page.Request.Session().Token()}}
	sendAdminCookieRequest(t, client, http.MethodPost, realtimeAuthEndpoint, form, pending).AssertForbidden()
	if captured.SessionRef != "" {
		t.Fatal("pending MFA created a socket binding")
	}
	pendingRequest := realtime.AccessRequest{
		AppID: "test", SocketID: form.Get("socket_id"), Channel: form.Get("channel_name"),
		Principal:  realtime.PrincipalKey(flint.Principal{Namespace: "flint-admin", Subject: "1"}),
		SessionRef: "flint-session:" + realtimeTestPrefix + "admin_sessions:" + pendingSessionID,
		Event:      &realtime.Event{Name: "Updated"},
	}
	decisions, err := module.Authorize(setup.Context(), []realtime.AccessRequest{pendingRequest})
	if err != nil || len(decisions) != 1 || decisions[0].Allowed || decisions[0].Unavailable {
		t.Fatalf("existing pending session authorized delivery: %+v, %v", decisions, err)
	}

	verified := completeIndependentRealtimeTOTP(t, client, pending, page.Request.Session().Token())
	active := flintWireCookie(t, verified)
	form.Set("_token", verified.Request.Session().Token())
	form.Set("channel_name", "private-chat.8")
	sendAdminCookieRequest(t, client, http.MethodPost, realtimeAuthEndpoint, form, active).AssertForbidden()
	if captured.SessionRef != "" {
		t.Fatal("owner gained a binding for another principal")
	}
	form.Set("channel_name", "private-chat.7")
	grant := sendAdminCookieRequest(t, client, http.MethodPost, realtimeAuthEndpoint, form, active).AssertOK()
	if !strings.Contains(grant.Body, "test-key:") || !strings.Contains(captured.SessionRef, realtimeTestPrefix) ||
		strings.Contains(grant.Body, captured.SessionRef) {
		t.Fatal("invalid signed grant or wrong public/private session references")
	}
	request := realtime.AccessRequest{
		AppID: captured.AppID, SocketID: captured.SocketID, Channel: captured.Channel,
		Principal: captured.Principal, SessionRef: captured.SessionRef, Event: &realtime.Event{Name: "Updated"},
	}
	other := request
	other.Channel = "private-chat.8"
	decisions, err = module.Authorize(setup.Context(), []realtime.AccessRequest{request, pendingRequest, other})
	if err != nil || len(decisions) != 3 || !decisions[0].Allowed || decisions[0].TTL <= 0 || decisions[1].Allowed ||
		decisions[1].Unavailable || decisions[2].Allowed || decisions[2].Unavailable {
		t.Fatalf("expected active delivery and definite pending denial: %+v, %v", decisions, err)
	}

	logout := url.Values{"_token": {verified.Request.Session().Token()}}
	sendAdminCookieRequest(t, client, http.MethodPost, "/admin/logout", logout, active).AssertRedirect(recoveryLogin)
	decisions, err = module.Authorize(setup.Context(), []realtime.AccessRequest{request})
	if err != nil || len(decisions) != 1 || decisions[0].Allowed || decisions[0].Unavailable {
		t.Fatalf("logged-out session retained an existing subscription: %+v, %v", decisions, err)
	}
}

func completeIndependentRealtimeTOTP(t *testing.T, client *webtest.Client, pending *http.Cookie, csrf string) *webtest.Response {
	t.Helper()
	selectFactor := url.Values{"action": {"setup"}, "kind": {"totp"}, "_token": {csrf}}
	selected := sendAdminCookieRequest(t, client, http.MethodPost, realtimeFactorEndpoint, selectFactor, pending)
	selected.AssertRedirect(realtimeFactorEndpoint)
	page := sendAdminCookieRequest(t, client, http.MethodGet, realtimeFactorEndpoint, nil, pending).AssertOK()
	secret := guestDocumentData(t, page.Body).View.Key
	if !testTOTPSecret.MatchString(secret) {
		t.Fatal("TOTP enrollment did not render the test factor seed")
	}
	confirm := url.Values{"action": {"confirm"}, "code": {browserTOTP(t, secret)}, "_token": {page.Request.Session().Token()}}
	return sendAdminCookieRequest(t, client, http.MethodPost, realtimeFactorEndpoint, confirm, pending).AssertOK()
}
