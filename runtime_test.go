package flint_test

import (
	"context"
	"errors"
	"path/filepath"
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
	panel := flint.NewWithModules(flint.Config{Access: &flint.AccessConfig{}})
	options := laravel.Options{Packages: []laravel.Package{panel}, Drivers: []db.Driver{sqlite.Driver}}
	client := laraveltest.New(t, options, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "runtime.sqlite"),
	}))
	client.Command("migrate --force").AssertSuccessful()
	if panel.AccessReady() {
		t.Fatal("register and migrate started an access runtime")
	}
	stop := errors.New("stopped by host")
	ctx, cancel := context.WithTimeout(client.Context(), 5*time.Second)
	defer cancel()
	err := panel.RunServerRuntime(ctx, func(running context.Context) error {
		if err := panel.WaitAccessReady(running); err != nil {
			return err
		}
		if !panel.AccessReady() {
			return errors.New("no usable access snapshot")
		}
		return stop
	})
	if !errors.Is(err, stop) || panel.AccessReady() {
		t.Fatalf("server result %v, access ready %v", err, panel.AccessReady())
	}
}

func TestServerRuntimeWithoutFeaturesUsesHost(t *testing.T) {
	panel := flint.NewWithModules(flint.Config{AuthorizePrincipal: func(context.Context, flint.Principal) error {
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
