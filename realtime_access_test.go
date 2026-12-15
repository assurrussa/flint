package flint_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/realtime"
	"github.com/assurrussa/flint/resource"
)

func TestRealtimeAccessErrorClassification(t *testing.T) {
	const permission = "orders.view"
	actor := flint.Principal{Namespace: "staff", Subject: "test"}
	policy := func(_ context.Context, request flint.AccessRequest, _ flint.SnapshotView) (flint.AccessDecision, error) {
		if request.Socket.Channel == "private-policy-unavailable" {
			// EvaluateAccess wraps this policy failure in ErrAccessUnavailable.
			return flint.AccessDecision{}, flint.ErrUnauthenticated
		}
		return flint.AccessDecision{}, resource.ErrForbidden
	}
	panel := flint.New(flint.Config{}, flint.Access(flint.AccessConfig{
		Headless: true,
		Source: readOnlyAccessSource{snapshot: flint.AccessSnapshot{
			Generation: 1, Members: []flint.Principal{actor},
		}},
		Permissions: []string{permission},
		Policies:    &flint.AccessPolicies{Default: policy},
	}))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "realtime_"))
	ctx := client.Context()
	if err := panel.StartAccess(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.StopAccess)
	waitForAccess(t, panel)

	cfg := realtimeConfig(t, panel)
	cfg.Channel = func(_ context.Context, channel string) (realtime.ChannelAccess, error) {
		switch channel {
		case "private-channel-unavailable":
			return realtime.ChannelAccess{}, errors.Join(flint.ErrAccessDenied, flint.ErrAccessUnavailable)
		case "private-channel-denied":
			return realtime.ChannelAccess{}, flint.ErrAccessDenied
		default:
			return realtime.ChannelAccess{Permission: permission, CheckEvent: true}, nil
		}
	}
	cfg.ReadSession = func(_ context.Context, ref string) (realtime.Session, error) {
		switch ref {
		case "unavailable":
			return realtime.Session{}, errors.Join(resource.ErrForbidden, flint.ErrAccessUnavailable)
		case "revoked":
			return realtime.Session{}, resource.ErrForbidden
		default:
			return realtime.Session{Principal: actor, ObservedAt: time.Now()}, nil
		}
	}
	module, err := realtime.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name          string
		channel       string
		session       string
		minGeneration uint64
		unavailable   bool
	}{
		{"policy unavailable", "private-policy-unavailable", "active", 1, true},
		{"policy denied", "private-policy-denied", "active", 1, false},
		{"channel unavailable", "private-channel-unavailable", "active", 1, true},
		{"channel denied", "private-channel-denied", "active", 1, false},
		{"session unavailable", "private-policy-denied", "unavailable", 2, true},
		{"session revoked", "private-policy-denied", "revoked", 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			subscribe := realtime.AccessRequest{
				AppID: cfg.AppID, SocketID: "1.1", Channel: tc.channel,
				Principal: realtime.PrincipalKey(actor), SessionRef: tc.session, MinGeneration: tc.minGeneration,
			}
			event := subscribe
			event.Event = &realtime.Event{Name: "updated", Data: "{}"}
			decisions, err := module.Authorize(ctx, []realtime.AccessRequest{subscribe, event})
			if err != nil || len(decisions) != 2 {
				t.Fatalf("Authorize returned %v, %v, want two decisions and no error", decisions, err)
			}
			for i, action := range []string{"subscribe", "deliver"} {
				decision := decisions[i]
				if decision.Allowed || decision.Unavailable != tc.unavailable || decision.TTL != 0 {
					t.Errorf("%s: got %+v, want denied with unavailable=%t and zero TTL", action, decision, tc.unavailable)
				}
				if !tc.unavailable && decision.Generation != tc.minGeneration {
					t.Errorf("%s: denial generation = %d, want %d", action, decision.Generation, tc.minGeneration)
				}
			}
		})
	}
}

type realtimePolicyErrorCase struct {
	permission string
	err        error
	status     int
}

func TestRealtimeBusinessPolicyErrorClassification(t *testing.T) {
	const unavailable = http.StatusServiceUnavailable
	cases := []realtimePolicyErrorCase{
		{"orders.forbidden", resource.ErrForbidden, http.StatusForbidden},
		{"orders.denied", flint.ErrAccessDenied, http.StatusForbidden},
		{"orders.unavailable_forbidden", errors.Join(flint.ErrAccessUnavailable, resource.ErrForbidden), unavailable},
		{"orders.forbidden_unavailable", errors.Join(resource.ErrForbidden, flint.ErrAccessUnavailable), unavailable},
		{"orders.unavailable_denied", errors.Join(flint.ErrAccessUnavailable, flint.ErrAccessDenied), unavailable},
		{"orders.denied_unavailable", errors.Join(flint.ErrAccessDenied, flint.ErrAccessUnavailable), unavailable},
	}
	actor := flint.Principal{Namespace: "staff", Subject: "test"}
	for _, implementation := range []string{"business", "delegated"} {
		t.Run(implementation, func(t *testing.T) {
			access := &flint.AccessConfig{Source: readOnlyAccessSource{snapshot: flint.AccessSnapshot{
				Generation: 1, Members: []flint.Principal{actor},
			}}}
			if implementation == "business" {
				access.Policies = &flint.AccessPolicies{ByPermission: make(map[string]flint.BusinessAccessPolicy)}
			} else {
				access.Delegated = make(map[string]flint.AccessPolicy)
			}
			for _, tc := range cases {
				access.Permissions = append(access.Permissions, tc.permission)
				if access.Policies != nil {
					policy := func(context.Context, flint.AccessRequest, flint.SnapshotView) (flint.AccessDecision, error) {
						return flint.AccessDecision{}, tc.err
					}
					access.Policies.ByPermission[tc.permission] = policy
				} else {
					access.Delegated[tc.permission] = func(context.Context, flint.Principal) ([]flint.ScopeRef, error) {
						return nil, tc.err
					}
				}
			}
			access.Headless = true
			panel := flint.New(flint.Config{}, flint.Access(*access))
			cfg := realtimeConfig(t, panel)
			cfg.Identity = func(*web.Request) (realtime.Identity, error) {
				return realtime.Identity{Principal: actor, SessionRef: "active"}, nil
			}
			cfg.Channel = func(_ context.Context, channel string) (realtime.ChannelAccess, error) {
				return realtime.ChannelAccess{Permission: strings.TrimPrefix(channel, "private-"), CheckEvent: true}, nil
			}
			cfg.ReadSession = func(context.Context, string) (realtime.Session, error) {
				return realtime.Session{Principal: actor, ObservedAt: time.Now()}, nil
			}
			module, err := realtime.New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			options := appearanceAppOptions(t, panel, "realtime_policy_")
			options.Routes.Bare = func(router *routing.Router, _ *config.Config) {
				router.Post("/broadcasting/auth", func(r *web.Request) *web.Response {
					allowed, err := module.Private(r)
					if allowed {
						return web.NoContent()
					}
					return web.Fail(err)
				})
			}
			client := laraveltest.New(t, options)
			if err := panel.StartAccess(client.Context()); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(panel.StopAccess)
			waitForAccess(t, panel)
			for _, tc := range cases {
				t.Run(tc.permission, func(t *testing.T) {
					checkRealtimePolicyError(t, client, panel, module, cfg.AppID, actor, tc)
				})
			}
		})
	}
}

func checkRealtimePolicyError(
	t *testing.T, client *laraveltest.Client, panel *flint.Panel, module *realtime.Module,
	appID string, actor flint.Principal, tc realtimePolicyErrorCase,
) {
	t.Helper()
	ctx := client.Context()
	wantUnavailable := tc.status == http.StatusServiceUnavailable
	if wantUnavailable {
		err := panel.CheckAccess(flint.WithPrincipal(ctx, actor), tc.permission)
		if !errors.Is(err, flint.ErrAccessUnavailable) ||
			(!errors.Is(err, resource.ErrForbidden) && !errors.Is(err, flint.ErrAccessDenied)) {
			t.Errorf("CheckAccess returned %v, want both unavailability and the underlying denial", err)
		}
	}
	channel := "private-" + tc.permission
	subscribe := realtime.AccessRequest{
		AppID: appID, SocketID: "1.1", Channel: channel, MinGeneration: 1,
		Principal: realtime.PrincipalKey(actor), SessionRef: "active",
	}
	event := subscribe
	event.Event = &realtime.Event{Name: "updated", Data: "{}"}
	decisions, err := module.Authorize(ctx, []realtime.AccessRequest{subscribe, event})
	if err != nil || len(decisions) != 2 {
		t.Fatalf("Authorize returned %v, %v, want two decisions and no error", decisions, err)
	}
	for i, action := range []string{"subscribe", "deliver"} {
		decision := decisions[i]
		if decision.Allowed || decision.Unavailable != wantUnavailable || decision.TTL != 0 {
			t.Errorf("%s: got %+v, want denied with unavailable=%t and zero TTL", action, decision, wantUnavailable)
		}
	}
	client.PostJSON("/broadcasting/auth", map[string]string{"socket_id": "1.1", "channel_name": channel}).
		AssertStatus(tc.status)
}

func TestRealtimeBrowserIdentityErrorClassification(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
	}{
		{"unavailable", errors.Join(flint.ErrUnauthenticated, flint.ErrAccessUnavailable), http.StatusServiceUnavailable},
		{"denied", flint.ErrUnauthenticated, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := realtimeConfig(t, new(flint.Panel))
			cfg.Identity = func(*web.Request) (realtime.Identity, error) { return realtime.Identity{}, tc.err }
			module, err := realtime.New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/broadcasting/auth",
				strings.NewReader(`{"socket_id":"1.1","channel_name":"private-orders"}`))
			request.Header.Set("Content-Type", "application/json")
			allowed, err := module.Private(web.NewRequest(request))
			if allowed || web.StatusOf(err) != tc.status {
				t.Fatalf("Private returned %t, %v (HTTP %d), want false, HTTP %d", allowed, err, web.StatusOf(err), tc.status)
			}
			if tc.status == http.StatusServiceUnavailable && !errors.Is(err, flint.ErrAccessUnavailable) {
				t.Fatalf("Private returned %v, want ErrAccessUnavailable in error chain", err)
			}
		})
	}
}

func TestRealtimeInvalidationSignalsAreOptOut(t *testing.T) {
	config := realtimeConfig(t, new(flint.Panel))
	config.NotifyInvalidation = nil
	if _, err := realtime.New(config); err == nil {
		t.Fatal("expected a missing notifier to fail with default options")
	}

	config.DisableInvalidationSignals = true
	module, err := realtime.New(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := module.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := module.RevokeSession(t.Context(), "session"); err != nil {
		t.Fatal(err)
	}
	if err := module.RevokeSession(t.Context(), ""); err == nil {
		t.Fatal("expected invalid session reference to fail")
	}

	withoutRegistration := config
	withoutRegistration.RegisterBinding = nil
	if _, err := realtime.New(withoutRegistration); err == nil {
		t.Fatal("subscription binding still requires registration")
	}

	config.Autonomous = false
	if _, err := realtime.New(config); !errors.Is(err, flint.ErrAccessInvalid) {
		t.Fatalf("expected RCU configuration validation with signals disabled, got %v", err)
	}
}

func realtimeConfig(t *testing.T, panel *flint.Panel) realtime.Config {
	t.Helper()
	return realtime.Config{
		Panel: panel, AppID: "test", Autonomous: true,
		AppContext: func(ctx context.Context) context.Context { return ctx },
		Identity: func(*web.Request) (realtime.Identity, error) {
			t.Error("unexpected browser identity resolution")
			return realtime.Identity{}, nil
		},
		Channel: func(context.Context, string) (realtime.ChannelAccess, error) {
			t.Error("unexpected channel resolution")
			return realtime.ChannelAccess{}, nil
		},
		ReadSession: func(context.Context, string) (realtime.Session, error) {
			t.Error("unexpected session read")
			return realtime.Session{}, nil
		},
		RegisterBinding: func(context.Context, realtime.Binding) error {
			t.Error("unexpected binding registration")
			return nil
		},
		NotifyInvalidation: func(context.Context, realtime.Invalidation) error {
			t.Error("unexpected invalidation")
			return nil
		},
	}
}
