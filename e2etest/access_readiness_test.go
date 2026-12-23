package e2etest_test

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

type startupAccessSource struct {
	snapshot flint.AccessSnapshot
	failed   chan struct{}
	online   atomic.Bool
}

func (source *startupAccessSource) Load(context.Context) (flint.AccessSnapshot, error) {
	if source.online.Load() {
		return source.snapshot, nil
	}
	select {
	case source.failed <- struct{}{}:
	default:
	}
	return flint.AccessSnapshot{}, errors.New("test source unavailable")
}

func TestAccessReadinessRecoversAfterColdLoadFailure(t *testing.T) {
	t.Parallel()
	manager := flint.Principal{Namespace: "staff", Subject: "manager"}
	source := &startupAccessSource{
		failed: make(chan struct{}, 1),
		snapshot: flint.AccessSnapshot{
			Generation:  1,
			Members:     []flint.Principal{manager},
			Roles:       []flint.AccessRole{{ID: "manager", Name: "Manager", Permissions: []string{flint.AccessManage}}},
			Assignments: []flint.AccessAssignment{{Principal: manager, RoleID: "manager"}},
		},
	}
	panel := flint.New(flint.Config{
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return manager, true, nil },
	}, flint.Access(flint.AccessConfig{Source: source, RefreshInterval: 20 * time.Millisecond}))
	options := appearanceAppOptions(t, panel, "readiness_")
	options.Routes.Bare = func(r *routing.Router, _ *config.Config) {
		r.Get("/livez", func(*web.Request) *web.Response { return web.NoContent() })
		r.Get("/readyz", func(*web.Request) *web.Response {
			if !panel.Access().Ready() {
				return web.Abort(http.StatusServiceUnavailable)
			}
			return web.NoContent()
		})
	}
	client := laraveltest.New(t, options)
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	select {
	case <-source.failed:
	case <-time.After(3 * time.Second):
		t.Fatal("the loader did not attempt to read the access source")
	}

	client.Get("/livez").AssertStatus(http.StatusNoContent)
	client.Get("/readyz").AssertStatus(http.StatusServiceUnavailable)
	client.GetJSON("/admin").AssertStatus(http.StatusServiceUnavailable)
	client.GetJSON("/admin/access").AssertStatus(http.StatusServiceUnavailable)
	client.PostJSON("/admin/access", flint.AccessChange{}).AssertStatus(http.StatusServiceUnavailable)
	ctx := flint.WithPrincipal(client.Context(), manager)
	if _, err := panel.Access().Read(ctx); !errors.Is(err, flint.ErrAccessUnavailable) {
		t.Fatalf("management source opened before readiness: %v", err)
	}

	waitCtx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	ready := make(chan error, 1)
	go func() { ready <- panel.Access().WaitReady(waitCtx) }()
	source.online.Store(true)
	if err := <-ready; err != nil {
		t.Fatal(err)
	}
	client.Get("/readyz").AssertStatus(http.StatusNoContent)
	client.Get("/admin").AssertOK()
	client.GetJSON("/admin/access").AssertOK().AssertJSONPath("snapshot.generation", "1")
}

func TestIndependentSignInWaitsForAccessInitialization(t *testing.T) {
	t.Parallel()
	source := readOnlyAccessSource{}
	panel := flint.New(flint.Config{}, flint.IndependentAuth(), flint.Access(flint.AccessConfig{Headless: true, Source: source}))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "readiness_"))
	client.Get("/admin/login").AssertStatus(http.StatusServiceUnavailable)
	client.PostJSON("/admin/login", map[string]string{}).AssertStatus(http.StatusServiceUnavailable)

	client.Command("migrate --force").AssertSuccessful()
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	client.Get("/admin/login").AssertOK()
}

func TestAccessManagementCanRecoverAnExpiredSnapshot(t *testing.T) {
	t.Parallel()
	manager := flint.Principal{Namespace: "staff", Subject: "manager"}
	source := readOnlyAccessSource{flint.AccessSnapshot{
		Generation:  1,
		Members:     []flint.Principal{manager},
		Roles:       []flint.AccessRole{{ID: "manager", Name: "Manager", Permissions: []string{flint.AccessManage}}},
		Assignments: []flint.AccessAssignment{{Principal: manager, RoleID: "manager"}},
	}}
	panel := flint.New(flint.Config{
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return manager, true, nil },
	}, flint.Access(flint.AccessConfig{Source: source, MaxAge: 100 * time.Millisecond, RefreshInterval: time.Hour}))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "readiness_"))
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)

	time.Sleep(time.Until(panel.Access().Status().LoadedAt.Add(100 * time.Millisecond)))
	if panel.Access().Ready() {
		t.Fatal("expired access snapshot still reports ready")
	}
	client.GetJSON("/admin").AssertStatus(http.StatusServiceUnavailable)
	client.GetJSON("/admin/access").AssertOK().AssertJSONPath("snapshot.generation", "1")
}
