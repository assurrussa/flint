//go:build !flintfast

package flint_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	flintaccess "github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/resource"
)

func TestServerRuntimeIsExplicitAndStopsAccess(t *testing.T) {
	panel := flint.New(flint.Config{}, flintaccess.Module(flintaccess.Config{Headless: true}))
	options := laravel.Options{Packages: []laravel.Package{panel}, Drivers: []db.Driver{sqlite.Driver}}
	client := laraveltest.New(t, options, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "runtime.sqlite"),
	}))
	client.Command("migrate --force").AssertSuccessful()
	if panel.Access().Ready() {
		t.Fatal("register and migrate started an access runtime")
	}
	stop := errors.New("stopped by host")
	ctx, cancel := context.WithTimeout(client.Context(), 5*time.Second)
	defer cancel()
	err := panel.RunServerRuntime(ctx, func(running context.Context) error {
		if err := panel.Access().WaitReady(running); err != nil {
			return err
		}
		if !panel.Access().Ready() {
			return errors.New("no usable access snapshot")
		}
		return stop
	})
	if !errors.Is(err, stop) || panel.Access().Ready() {
		t.Fatalf("server result %v, access ready %v", err, panel.Access().Ready())
	}
}

func TestServerRuntimeWithoutFeaturesUsesHost(t *testing.T) {
	panel := flint.New(flint.Config{Authorize: func(context.Context, flint.Principal) error {
		return resource.ErrForbidden
	}})
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	want := errors.New("host ended")
	calls := 0
	err := panel.RunServerRuntime(client.Context(), func(context.Context) error {
		calls++
		return want
	})
	if !errors.Is(err, want) || calls != 1 {
		t.Fatalf("server returned %v after %d calls", err, calls)
	}
}

func TestAccessWithoutServerRuntimeLogsActionableGuidance(t *testing.T) {
	panel := flint.New(flint.Config{}, flintaccess.Module(flintaccess.Config{Headless: true}))
	options := laravel.Options{Packages: []laravel.Package{panel}, Drivers: []db.Driver{sqlite.Driver}}
	client := laraveltest.New(t, options, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "missing_runtime.sqlite"),
	}))
	client.Command("migrate --force").AssertSuccessful()

	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(prev)

	client.Get("/admin").AssertStatus(http.StatusServiceUnavailable)
	client.Get("/admin").AssertStatus(http.StatusServiceUnavailable)

	logged := logs.String()
	if !strings.Contains(logged, "panel.Run(options)") || strings.Count(logged, "panel.Run(options)") != 1 {
		t.Fatalf("expected one actionable missing-runtime error log, got:\n%s", logged)
	}
}

func TestServerRuntimeWithIndependentAuthRunsMailCleanup(t *testing.T) {
	t.Parallel()

	panel := flint.New(flint.Config{BasePath: "/staff"}, adminauth.Module(), flintaccess.Module(flintaccess.Config{Headless: true}))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "indrt_"))
	client.Command("migrate --force").AssertSuccessful()

	if got := panel.Auth().SSOCallbackPath(); !strings.HasPrefix(got, "/staff") {
		t.Fatalf("SSOCallbackPath() = %q, want /staff prefix", got)
	}
	_ = panel.Auth().MailReady()

	stop := errors.New("server stopped")
	ctx, cancel := context.WithTimeout(client.Context(), 5*time.Second)
	defer cancel()
	err := panel.RunServerRuntime(ctx, func(running context.Context) error {
		if waitErr := panel.Access().WaitReady(running); waitErr != nil {
			return waitErr
		}
		return stop
	})
	if !errors.Is(err, stop) {
		t.Fatalf("RunServerRuntime returned %v, want %v", err, stop)
	}

	// Host-auth panel rejects independent realtime lookup, and unregistered independent panel returns ErrPanelNotRegistered.
	hostPanel := flint.New(flint.Config{Authorize: func(context.Context, flint.Principal) error { return nil }})
	if _, rtErr := hostPanel.Auth().ReadRealtimeSession(client.Context(), "ref"); !errors.Is(rtErr, resource.ErrForbidden) {
		t.Fatalf("host panel ReadRealtimeSession = %v, want ErrForbidden", rtErr)
	}
	unregistered := flint.New(flint.Config{}, adminauth.Module())
	if _, rtErr := unregistered.Auth().ReadRealtimeSession(client.Context(), "ref"); !errors.Is(rtErr, flint.ErrPanelNotRegistered) {
		t.Fatalf("unregistered ReadRealtimeSession = %v, want ErrPanelNotRegistered", rtErr)
	}
}
