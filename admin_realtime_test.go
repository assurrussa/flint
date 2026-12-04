package flint_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/realtime"
)

const (
	realtimeAuthEndpoint   = "/admin/broadcasting/auth"
	realtimeFactorEndpoint = "/admin/auth/factor"
	realtimeTestPrefix     = "realtime_independent_"
)

func TestIndependentMFAControlsBroadcastAndDelivery(t *testing.T) {
	const permission = "chat.read"
	p := flint.NewWithModules(flint.Config{
		IndependentAuth: true,
		AdminSecurity:   flint.AdminSecurityConfig{MFA: flint.MFARequired},
		Access:          &flint.AccessConfig{Permissions: []string{permission}},
	})
	cfg := realtimeConfig(t, p)
	var captured realtime.Binding
	cfg.RegisterBinding = func(_ context.Context, binding realtime.Binding) error {
		captured = binding
		return nil
	}
	cfg.Channel = func(context.Context, string) (realtime.ChannelAccess, error) {
		return realtime.ChannelAccess{Permission: permission, CheckEvent: true}, nil
	}
	cfg.Identity = func(r *web.Request) (realtime.Identity, error) {
		identity, err := p.IndependentRealtimeIdentity(r)
		return realtime.Identity{Principal: identity.Principal, SessionRef: identity.SessionRef}, err
	}
	cfg.ReadSession = func(ctx context.Context, ref string) (realtime.Session, error) {
		current, err := p.ReadIndependentRealtimeSession(ctx, ref)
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
		router.Middleware(web.MiddlewareFunc(p.IndependentSessionMiddleware)).Post(realtimeAuthEndpoint, channels.Authorize)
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
	if err := p.StartAccess(setup.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.StopAccess)
	waitForAccess(t, p)

	exerciseIndependentRealtime(t, setup, module, &captured)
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
	grant := sendAdminCookieRequest(t, client, http.MethodPost, realtimeAuthEndpoint, form, active).AssertOK()
	if !strings.Contains(grant.Body, "test-key:") || !strings.Contains(captured.SessionRef, realtimeTestPrefix) ||
		strings.Contains(grant.Body, captured.SessionRef) {
		t.Fatal("invalid signed grant or wrong public/private session references")
	}
	request := realtime.AccessRequest{
		AppID: captured.AppID, SocketID: captured.SocketID, Channel: captured.Channel,
		Principal: captured.Principal, SessionRef: captured.SessionRef, Event: &realtime.Event{Name: "Updated"},
	}
	decisions, err = module.Authorize(setup.Context(), []realtime.AccessRequest{request, pendingRequest})
	if err != nil || len(decisions) != 2 || !decisions[0].Allowed || decisions[0].TTL <= 0 || decisions[1].Allowed ||
		decisions[1].Unavailable {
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
	secret := testTOTPSecret.FindStringSubmatch(page.Body)
	if len(secret) != 2 {
		t.Fatal("TOTP enrollment did not render the test factor seed")
	}
	confirm := url.Values{"action": {"confirm"}, "code": {browserTOTP(t, secret[1])}, "_token": {page.Request.Session().Token()}}
	return sendAdminCookieRequest(t, client, http.MethodPost, realtimeFactorEndpoint, confirm, pending).AssertOK()
}
