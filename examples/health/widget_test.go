package healthpanel_test

import (
	"context"
	"errors"
	"testing"
	"time"

	health "github.com/spatie/laravel-health-go"
	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	healthpanel "github.com/assurrussa/flint/examples/health"
	"github.com/assurrussa/flint/resource"
)

// This identity and header are test fixtures only. The host owns both policies.
func panel(client flint.Client, enabled bool, age time.Duration, modules ...flint.Module) *flint.Panel {
	cfg := flint.Config{
		Client: client, BasePath: "/office",
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "test", Subject: string(client) + "-employee"}, true, nil
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}
	canView := func(r *web.Request) error {
		if r.Header.Get("X-Test-Role") != "operator" {
			return resource.ErrForbidden
		}
		return nil
	}
	if enabled {
		modules = append(modules, healthpanel.Module(canView, age))
	}
	return flint.New(cfg, flint.Shell(modules...)...)
}

type observedStore struct {
	health.MemoryStore
	reads int
	err   error
}

func (s *observedStore) Latest(ctx context.Context) (*health.Snapshot, error) {
	s.reads++
	if s.err != nil {
		return nil, s.err
	}
	return s.MemoryStore.Latest(ctx)
}

func TestOnlyAuthorizedReads(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) {
			store := new(observedStore)
			checks := health.New(func(cfg *health.Config) {
				cfg.Stores = []health.ResultStore{store}
				cfg.Checks = []health.Registration{
					health.Register("Queue", health.CheckFunc(func(context.Context) (health.Result, error) {
						t.Error("opening the dashboard executed a check")
						return health.Result{}, nil
					})),
				}
			})
			app := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{checks, panel(client, true, time.Hour)}})
			if err := store.Save(app.Context(), health.Snapshot{FinishedAt: time.Now().Unix(), CheckResults: []health.Result{
				{Name: "Schedule", Status: health.Failed, NotificationMessage: "private exception"},
				{Name: "Queue", Status: health.OK, Meta: map[string]any{"address": "private host"}},
				{Name: "private check", Status: health.Failed},
			}}); err != nil {
				t.Fatal(err)
			}
			app.Get("/office").AssertOK().AssertPropMissing("dashboardWidgets.0")
			if store.reads != 0 {
				t.Fatal("read before checking permission")
			}
			operator := app.WithHeader("X-Test-Role", "operator")
			operator.Get("/office").AssertOK().AssertProp("dashboardWidgets.0.items.0.detail", "Job completed").
				AssertProp("dashboardWidgets.0.items.1.detail", "No recent signal").
				AssertDontSee("private check").AssertDontSee("private exception").AssertDontSee("private host")
			if store.reads != 1 {
				t.Fatalf("got %d reads for one authorized request", store.reads)
			}
			store.err = errors.New("private store failure")
			operator.Get("/office").AssertOK().AssertProp("dashboardWidgets.0.failed", true).
				AssertPropMissing("dashboardWidgets.0.items.0").AssertDontSee("private store failure")
		})
	}
}
