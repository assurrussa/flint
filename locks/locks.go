// Package locks adds lease-based distributed locks to a Laravel application.
package locks

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"sync"
	"time"

	"github.com/assurrussa/locker"
	lockerredis "github.com/assurrussa/locker/redis"
	laravel "go.laravel.com"
	laravelredis "go.laravel.com/redis"
)

// Package installs distributed locks through laravel.Options.Packages.
// Its zero value uses Laravel's default Redis connection.
type Package struct {
	// RedisConnection selects a configured connection when Store is nil.
	// An empty value reads FLINT_LOCKS_REDIS_CONNECTION, then uses "default".
	RedisConnection string
	// Namespace separates lock keys of applications that share a store.
	// An empty value reads FLINT_LOCKS_NAMESPACE, then uses the app URL and environment.
	Namespace string
	// Store overrides Redis with a host-provided adapter.
	Store locker.Store
	// Options configures the locker lease and retry behavior.
	Options []locker.Option
}

type service struct {
	locks     *locker.Locker
	bindRedis func(context.Context)
}

// From returns the locker installed on ctx's Laravel application. It panics if
// ctx has no application scope or the application did not install Package.
func From(ctx context.Context) *locker.Locker {
	service := laravel.ServicesOf[*service](ctx)
	if service.bindRedis != nil {
		service.bindRedis(ctx)
	}
	return service.locks
}

// Register installs one locker for this application without opening a Redis connection.
func (p Package) Register(app *laravel.Registrar) error {
	store, bindRedis, err := p.store(app)
	if err != nil {
		return err
	}
	namespace := p.Namespace
	if namespace == "" {
		cfg := app.Config().App
		appNamespace := strconv.Itoa(len(cfg.URL)) + ":" + cfg.URL + ":" + string(cfg.Env)
		namespace = cmp.Or(app.Env().String("FLINT_LOCKS_NAMESPACE", ""), appNamespace)
	}
	// Include the namespace length so that a colon in either part cannot
	// collapse two different namespace/key pairs into the same storage key.
	prefix := "flint:" + strconv.Itoa(len(namespace)) + ":" + namespace + ":"
	locks, err := locker.New(namespacedStore{Store: store, prefix: prefix}, p.Options...)
	if err != nil {
		return fmt.Errorf("flint locks: %w", err)
	}
	app.Services(&service{locks: locks, bindRedis: bindRedis})
	return nil
}

func (p Package) store(app *laravel.Registrar) (locker.Store, func(context.Context), error) {
	if p.Store != nil {
		if p.RedisConnection != "" {
			return nil, nil, errors.New("flint locks: use either Store or RedisConnection")
		}
		if nilStore(p.Store) {
			return nil, nil, errors.New("flint locks: Store must not be nil")
		}
		return p.Store, nil, nil
	}
	connection := p.RedisConnection
	if connection == "" {
		connection = cmp.Or(app.Env().String("FLINT_LOCKS_REDIS_CONNECTION", ""), "default")
	}
	if _, ok := app.Config().Redis.Connections[connection]; !ok {
		return nil, nil, fmt.Errorf("flint locks: Redis connection %q is missing from config.Redis.Connections", connection)
	}
	return redisStore(connection)
}

func redisStore(connection string) (locker.Store, func(context.Context), error) {
	var bindOnce sync.Once
	var manager *laravelredis.Connections
	var mu sync.Mutex
	var client lockerredis.Client
	store, err := lockerredis.NewSharded(func(context.Context, string) (lockerredis.Client, error) {
		mu.Lock()
		defer mu.Unlock()
		if client == nil {
			pooled, err := manager.Client(connection)
			if err != nil {
				return nil, fmt.Errorf("flint locks: invalid Redis connection %q", connection)
			}
			// Once selected, every operation must use the same Redis pool.
			client = pooled
		}
		return client, nil
	})
	// From captures the Laravel manager. Resolve its named pool on use so a
	// configuration error can be corrected before the first successful selection.
	bind := func(ctx context.Context) {
		bindOnce.Do(func() {
			manager = laravelredis.Manager(ctx)
		})
	}
	return store, bind, err
}

func nilStore(store locker.Store) bool {
	value := reflect.ValueOf(store)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

type namespacedStore struct {
	locker.Store
	prefix string
}

func (s namespacedStore) Acquire(ctx context.Context, key, token string, ttl time.Duration) (bool, error) {
	return s.Store.Acquire(ctx, s.prefix+key, token, ttl)
}

func (s namespacedStore) Refresh(ctx context.Context, key, token string, ttl time.Duration) (bool, error) {
	return s.Store.Refresh(ctx, s.prefix+key, token, ttl)
}

func (s namespacedStore) Release(ctx context.Context, key, token string) (bool, error) {
	return s.Store.Release(ctx, s.prefix+key, token)
}
