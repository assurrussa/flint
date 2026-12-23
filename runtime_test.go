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
	"github.com/assurrussa/flint/resource"
)

func TestServerRuntimeIsExplicitAndStopsAccess(t *testing.T) {
	panel := flint.New(flint.Config{}, flint.Access(flint.AccessConfig{Headless: true}))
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
	panel := flint.New(flint.Config{}, flint.Access(flint.AccessConfig{Headless: true}))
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
