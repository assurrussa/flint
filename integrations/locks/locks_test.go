package locks_test

import (
	"context"
	"crypto/rand"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/assurrussa/locker"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	laravelredis "go.laravel.com/redis"

	"github.com/assurrussa/flint/integrations/locks"
)

func TestLaravelPackageUsesCustomStore(t *testing.T) {
	store := &recordingStore{}
	app := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{locks.Package{Store: store}}},
		laraveltest.Env(map[string]string{
			"FLINT_LOCKS_REDIS_CONNECTION": "not-configured",
			"FLINT_LOCKS_NAMESPACE":        "test:installation",
		}))
	mutex := locks.From(app.Context())
	if mutex != locks.From(app.Context()) {
		t.Fatal("the application did not reuse its locker")
	}
	lease, err := mutex.Acquire(t.Context(), "index:rebuild")
	if err != nil {
		t.Fatal(err)
	}
	if err := lease.Release(t.Context()); err != nil {
		t.Fatal(err)
	}
	if lease.Key() != "index:rebuild" || store.acquired != store.released ||
		!strings.HasSuffix(store.acquired, ":test:installation:index:rebuild") {
		t.Fatal("the custom store did not receive the same namespaced key for acquire and release")
	}
}

func TestLaravelPackageRejectsInvalidSetup(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pkg     locks.Package
		wantErr string
	}{
		{
			name: "unknown connection", pkg: locks.Package{RedisConnection: "unconfigured"},
			wantErr: "missing from config.Redis.Connections",
		},
		{name: "nil store", pkg: locks.Package{Store: (*recordingStore)(nil)}, wantErr: "Store must not be nil"},
		{
			name: "invalid lease options", pkg: locks.Package{Options: []locker.Option{locker.WithLeaseTTL(0)}},
			wantErr: "lease TTL must be positive",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := laravel.Migrations(laravel.Options{
				Packages: []laravel.Package{tc.pkg},
				Env:      config.ReadEnv(t.TempDir()).With(map[string]string{"FLINT_LOCKS_REDIS_CONNECTION": "default"}),
			})
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestLaravelRedisCoordinatesApplications(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	redisURL := os.Getenv("FLINT_TEST_LOCKS_REDIS_URL")
	if redisURL == "" {
		t.Skip("set FLINT_TEST_LOCKS_REDIS_URL to a disposable Redis server")
	}
	const connection = "flint-locks-test"
	newApp := func(namespace string) context.Context {
		t.Helper()
		return laraveltest.New(t, laravel.Options{
			Packages: []laravel.Package{locks.Package{Namespace: namespace}},
			Configure: func(cfg *config.Config, _ *config.Env) {
				cfg.Redis.Connections[connection] = config.RedisConnection{URL: redisURL}
			},
		}, laraveltest.Env(map[string]string{"FLINT_LOCKS_REDIS_CONNECTION": connection})).Context()
	}
	namespace := "flint-locks-test:" + rand.Text()
	first, second, unrelated := newApp(namespace), newApp(namespace), newApp(namespace+":unrelated")
	const key = "imports:catalog"
	noop := func(context.Context) error { return nil }
	connections := laravelredis.Manager(first)
	connections.Add(connection, config.RedisConnection{URL: "invalid"})
	mutex := locks.From(first)
	if acquired, err := mutex.WithTryLock(t.Context(), key, noop); acquired || err == nil {
		t.Fatalf("expected an invalid connection error, got acquired=%v err=%v", acquired, err)
	}
	connections.Add(connection, config.RedisConnection{URL: redisURL})
	if err := mutex.WithLock(t.Context(), key, func(ctx context.Context) error {
		if acquired, err := locks.From(second).WithTryLock(ctx, key, func(context.Context) error {
			t.Error("another application acquired the same live lease")
			return nil
		}); err != nil || acquired {
			t.Errorf("expected normal contention, got acquired=%v err=%v", acquired, err)
		}
		if acquired, err := locks.From(unrelated).WithTryLock(ctx, key, noop); err != nil || !acquired {
			t.Errorf("a different namespace should remain independent, got acquired=%v err=%v", acquired, err)
		}
		// A reconfigured Laravel connection cannot move an existing lease.
		connections.Add(connection, config.RedisConnection{URL: "invalid"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if acquired, err := locks.From(second).WithTryLock(t.Context(), key, noop); err != nil || !acquired {
		t.Fatalf("the lease was not reusable after release, acquired=%v err=%v", acquired, err)
	}
}

type recordingStore struct{ acquired, released string }

func (s *recordingStore) Acquire(_ context.Context, key, _ string, _ time.Duration) (bool, error) {
	s.acquired = key
	return true, nil
}

func (*recordingStore) Refresh(context.Context, string, string, time.Duration) (bool, error) {
	return true, nil
}

func (s *recordingStore) Release(_ context.Context, key, _ string) (bool, error) {
	s.released = key
	return true, nil
}
