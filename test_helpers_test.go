package flint_test

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/internal/flinttest"
	"github.com/assurrussa/flint/profile"
)

type accessFixtureSource struct {
	snapshot access.Snapshot
	loads    atomic.Int64
}

func (s *accessFixtureSource) Load(context.Context) (access.Snapshot, error) {
	s.loads.Add(1)
	return s.snapshot, nil
}

type changingAccessSource struct {
	current atomic.Pointer[access.Snapshot]
}

func (s *changingAccessSource) Load(context.Context) (access.Snapshot, error) {
	return *s.current.Load(), nil
}

func appearanceAppOptions(t *testing.T, panel *flint.Panel, prefix string) laravel.Options {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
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

func newSettingsClient(t *testing.T, modules ...flint.Module) *laraveltest.Client {
	t.Helper()
	modules = append(modules, profile.Module(profile.Options{
		Identity: func(*web.Request) (profile.Identity, error) {
			return profile.Identity{Name: "Settings viewer", Email: "viewer@example.test"}, nil
		},
	}))

	return flinttest.New(t, flint.New(panelConfig(), modules...)).Client
}

func waitForAccess(t *testing.T, panel *flint.Panel) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := panel.Access().WaitReady(ctx); err != nil {
		t.Fatalf("access snapshot not ready: %v", err)
	}
}

func waitAccessGeneration(t *testing.T, panel *flint.Panel, generation uint64) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	for updates := panel.Access().WatchChanges(ctx); ; {
		select {
		case <-ctx.Done():
			t.Fatalf("generation %d never applied: %+v", generation, panel.Access().Status())
		case change, ok := <-updates:
			if !ok {
				t.Fatalf("generation %d observation stopped", generation)
			}
			if change.Generation >= generation {
				return
			}
		}
	}
}

func execConnectionFixture(t *testing.T, ctx context.Context, queries ...string) {
	t.Helper()
	for _, statement := range queries {
		if _, err := db.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
}
