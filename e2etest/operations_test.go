package e2etest_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func TestDirectOperationsBelongToRegisteredApplication(t *testing.T) {
	t.Parallel()
	want := flint.Principal{Namespace: "staff", Subject: "employee-42"}
	cfg := panelConfig()
	cfg.ResolvePrincipal = func(*web.Request) (flint.Principal, bool, error) { return want, true, nil }
	policyCalls := 0
	cfg.Authorize = func(ctx context.Context, principal flint.Principal) error {
		policyCalls++
		if _, isRequest := ctx.(*web.Request); isRequest {
			t.Error("the shared panel policy received an HTTP request")
		}
		if inContext, ok := flint.PrincipalFrom(ctx); !ok || inContext != want || principal != want {
			t.Errorf("shared panel policy received %v in context and %v as argument", inContext, principal)
		}

		return nil
	}
	const prefix = "staff_"
	panel := flint.New(cfg, flint.ProjectAppearance(nil))
	options := appearanceAppOptions(t, panel, prefix)
	client := laraveltest.New(t, options)
	client.Command("migrate --force").AssertSuccessful()
	client.Get("/admin").AssertOK()

	otherCfg := panelConfig()
	otherCfg.Authorize = func(context.Context, flint.Principal) error { return resource.ErrForbidden }
	other := flint.New(otherCfg, flint.ProjectAppearance(nil))
	foreign := laraveltest.New(t, appearanceAppOptions(t, other, prefix))
	foreign.Command("migrate --force").AssertSuccessful()
	ctx := flint.WithPrincipal(foreign.Context(), want)
	if _, err := panel.Records().Read(ctx, "products", "1"); !errors.Is(err, flint.ErrPanelNotRegistered) {
		t.Fatalf("record read from another installation: %v", err)
	}
	if _, err := panel.Records().Read(client.Context(), "products", "1"); !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatalf("anonymous record read: %v", err)
	}
	if _, err := panel.Records().Count(ctx, "products"); !errors.Is(err, flint.ErrPanelNotRegistered) {
		t.Fatalf("record count from another installation: %v", err)
	}
	if _, err := panel.Records().Count(client.Context(), "products"); !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatalf("anonymous record count: %v", err)
	}
	if _, err := other.Records().Count(ctx, "products"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("denied policy admitted a direct count: %v", err)
	}
	if _, err := panel.Appearance().Read(ctx); !errors.Is(err, flint.ErrPanelNotRegistered) {
		t.Fatalf("read with context from another installation: %v", err)
	}
	if _, err := other.Appearance().Read(ctx); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("denied policy admitted a direct call: %v", err)
	}
	if _, err := panel.Appearance().Read(t.Context()); !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatalf("anonymous direct call: %v", err)
	}
	if policyCalls != 1 {
		t.Fatalf("denied calls ran the policy, called %d times after one allowed web request", policyCalls)
	}

	// Migration discovery uses a separate registrar and can read a different
	// prefix. It must leave the live panel's application and prefix intact.
	options.Env = options.Env.With(map[string]string{"FLINT_TABLE_PREFIX": "migrate_"})
	if _, err := laravel.Migrations(options); err != nil {
		t.Fatal(err)
	}
	project, err := panel.Appearance().Read(flint.WithPrincipal(client.Context(), want))
	if err != nil || project.Revision == "" {
		t.Fatalf("read after collecting migration metadata = %+v, %v", project, err)
	}
}

func appearanceAppOptions(t *testing.T, panel *flint.Panel, prefix string) laravel.Options {
	t.Helper()
	return laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "testing", "FLINT_TABLE_PREFIX": prefix,
			"APP_KEY":      crypt.GenerateKey(crypt.AES256CBC),
			"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "appearance.sqlite"),
		}),
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{panel},
	}
}
