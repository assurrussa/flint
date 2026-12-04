package flint_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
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
	panel := flint.NewWithModules(flint.Config{Access: &flint.AccessConfig{
		Source: readOnlyAccessSource{snapshot: flint.AccessSnapshot{
			Generation: 1, Members: []flint.Principal{actor},
		}},
		Permissions: []string{permission},
		Policies:    &flint.AccessPolicies{Default: policy},
	}})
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
