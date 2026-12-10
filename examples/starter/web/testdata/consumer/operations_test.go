package main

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

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/appearance"
	"github.com/assurrussa/flint/resource"
)

func TestConsumerProjectAppearance(t *testing.T) {
	panel := flint.NewWithModules(flint.Config{AuthorizePrincipal: allowPanel},
		flint.ProjectAppearanceWithPolicy(func(_ context.Context, principal flint.Principal) error {
			if principal.Subject != "owner" {
				return resource.ErrForbidden
			}

			return nil
		}),
	)
	_, err := panel.ReadProjectAppearance(t.Context())
	requireError(t, err, flint.ErrPanelNotRegistered)

	client := openConsumer(t, panel, nil)
	ctx := client.Context()
	_, err = panel.ReadProjectAppearance(ctx)
	requireError(t, err, flint.ErrUnauthenticated)
	_, err = panel.ReadProjectAppearance(asAccount(ctx, "blocked"))
	requireError(t, err, resource.ErrForbidden)

	editor := asAccount(ctx, "editor")
	state, err := panel.ReadProjectAppearance(editor)
	if err != nil {
		t.Fatal(err)
	}
	state.Palette = "graphite"
	_, err = panel.SaveProjectAppearance(editor, state)
	requireError(t, err, resource.ErrForbidden)

	owner := asAccount(ctx, "owner")
	saved, err := panel.SaveProjectAppearance(owner, state)
	if err != nil || !saved.Changed || saved.Project.Palette != state.Palette || saved.Project.Revision == state.Revision {
		t.Fatalf("save = %#v, %v", saved, err)
	}

	_, err = panel.SaveProjectAppearance(owner, state)
	var conflict *appearance.ConflictError
	if !errors.As(err, &conflict) || conflict.Current.Revision != saved.Project.Revision {
		t.Fatalf("save with stale revision = %v", err)
	}
	unchanged, err := panel.SaveProjectAppearance(owner, saved.Project)
	if err != nil || unchanged.Changed || unchanged.Project.Revision != saved.Project.Revision {
		t.Fatalf("unchanged save = %#v, %v", unchanged, err)
	}

	current, err := panel.ReadProjectAppearance(owner)
	if err != nil || current.Palette != saved.Project.Palette || current.Revision != saved.Project.Revision {
		t.Fatalf("persisted appearance = %#v, %v", current, err)
	}
}

func openConsumer(
	t *testing.T, panel *flint.Panel, migrations []db.Migration, options ...laraveltest.Option,
) *laraveltest.Client {
	t.Helper()

	client := laraveltest.New(t, laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV":            "testing",
			"APP_URL":            "http://example.test",
			"APP_KEY":            crypt.GenerateKey(crypt.AES256CBC),
			"DATABASE_URL":       "sqlite:" + filepath.Join(t.TempDir(), "consumer.sqlite"),
			"SESSION_DRIVER":     "memory",
			"FLINT_TABLE_PREFIX": "consumer_",
		}),
		Packages:   []laravel.Package{panel},
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: migrations,
	}, options...)
	client.Command("migrate --force").AssertSuccessful()

	return client
}

func allowPanel(_ context.Context, principal flint.Principal) error {
	if principal.Namespace != "consumer" || principal.Subject == "blocked" {
		return resource.ErrForbidden
	}

	return nil
}

func asAccount(ctx context.Context, subject string) context.Context {
	return flint.WithPrincipal(ctx, flint.Principal{Namespace: "consumer", Subject: subject})
}

func requireError(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("error = %v, want %v", got, want)
	}
}
