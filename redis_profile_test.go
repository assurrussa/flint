package flint_test

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/redis"

	"github.com/assurrussa/flint/internal/rbacredis"
)

// TestRedisProfile measures acknowledged commands on a warm Unix socket.
// The isolated channel has no subscribers or application-side reload costs.
func TestRedisProfile(t *testing.T) {
	samples := profileSamples(t)
	socket := os.Getenv("FLINT_TEST_REDIS_SOCKET")
	if socket == "" {
		t.Log("FLINT_PROFILE_STATUS redis not-configured")
		return
	}
	endpoint := (&url.URL{Scheme: "unix", Path: socket}).String()
	registry := redis.New(config.Redis{Connections: map[string]config.RedisConnection{"profile": {URL: endpoint}}})
	t.Cleanup(func() { _ = registry.Close() })
	client, err := registry.Client("profile")
	if err != nil {
		t.Log("FLINT_PROFILE_STATUS redis unavailable")
		return
	}
	bus, err := rbacredis.New(client, "profile-"+rand.Text())
	if err != nil {
		t.Fatal(err)
	}
	for i := range samples + 1 {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		start := time.Now()
		err = client.Ping(ctx).Err()
		ping := time.Since(start)
		start = time.Now()
		if err == nil {
			err = bus.Publish(ctx, uint64(i+1))
		}
		publish := time.Since(start)
		cancel()
		if err != nil {
			t.Log("FLINT_PROFILE_STATUS redis unavailable")
			return
		}
		if i > 0 {
			t.Logf("FLINT_PROFILE redis/ping wall_ns=%d", ping.Nanoseconds())
			t.Logf("FLINT_PROFILE redis/publish wall_ns=%d", publish.Nanoseconds())
		}
	}
	t.Log("FLINT_PROFILE_STATUS redis measured")
}
