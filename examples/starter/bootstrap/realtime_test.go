package bootstrap //nolint:testpackage // Verify browser Origin normalization without opening a gateway listener.

import (
	"errors"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/assurrussa/flint/realtime"
)

func TestCategoryBrowserOrigin(t *testing.T) {
	t.Parallel()
	tests := []struct {
		address string
		origin  string
	}{
		{address: "https://Admin.Example.test:443/", origin: "https://admin.example.test"},
		{address: "http://localhost:80", origin: "http://localhost"},
		{address: "http://127.0.0.1:8080", origin: "http://127.0.0.1:8080"},
		{address: "https://[2001:0db8::1]:8443", origin: "https://[2001:db8::1]:8443"},
		{address: "https://[::1]:443", origin: "https://[::1]"},
		{address: "https://*.example.test"},
		{address: "https://admin.example.test/path"},
		{address: "https://admin.example.test/?"},
		{address: "https://admin.example.test/#"},
		{address: "https://user@admin.example.test"},
		{address: "https://admin.example.test:"},
		{address: "https://admin.example.test:0"},
		{address: "https://admin.example.test:65536"},
	}
	for _, tc := range tests {
		t.Run(tc.address, func(t *testing.T) {
			t.Parallel()
			got, err := RealtimeBrowserOrigin(tc.address)
			if tc.origin == "" {
				if !errors.Is(err, errCategoryOrigin) {
					t.Fatalf("expected an invalid origin error, got %q and %v", got, err)
				}
				return
			}
			if err != nil || got != tc.origin {
				t.Fatalf("got %q and %v, want %q", got, err, tc.origin)
			}
		})
	}
}

func TestRealtimeGatewayBootRejectsInvalidPublicKey(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"contains/slash", strings.Repeat("x", 129)} {
		env := config.NewEnv(map[string]string{
			"APP_URL":              "https://admin.example.test",
			"BROADCAST_CONNECTION": "reverb",
			"REVERB_APP_ID":        "starter",
			"REVERB_APP_KEY":       key,
			"REVERB_APP_SECRET":    "server-side-test-secret",
			"SESSION_DRIVER":       "database",
		})
		if _, err := new(RealtimeGateway).boot(config.FromEnv(env), env, realtime.Config{}, false); err == nil ||
			!strings.Contains(err.Error(), "REVERB_APP_KEY") {
			t.Fatalf("boot accepted an invalid app key or gave the wrong error: %v", err)
		}
	}
}

func TestExternalRealtimeRequiresExplicitSecret(t *testing.T) {
	t.Parallel()
	options := laravel.Options{Env: config.NewEnv(map[string]string{
		"APP_KEY":                        "local-test-application-key",
		"FLINT_UPLOAD_REALTIME_EXTERNAL": "true",
	})}
	gateway := new(RealtimeGateway)
	gateway.Wire(&options, realtime.Config{}, "flint-upload.{actor}", true)
	cfg := config.FromEnv(options.Env)
	if options.Configure != nil {
		options.Configure(cfg, options.Env)
	}
	_, err := gateway.boot(cfg, options.Env, realtime.Config{}, true)
	if err == nil || !strings.Contains(err.Error(), "requires REVERB_APP_SECRET") {
		t.Fatalf("external gateway must require its own secret: %v", err)
	}
}

func TestExternalUploadOrigin(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, origin, app, want string
	}{
		{"remote TLS", "https://sockets.example.test:443", "https://flint.example.test", "https://sockets.example.test"},
		{"local fixture", "http://127.0.0.1:5412", "http://localhost", "http://127.0.0.1:5412"},
		{"remote HTTP", "http://sockets.example.test:8080", "http://localhost", ""},
		{"mixed content", "http://127.0.0.1:5412", "https://flint.example.test", ""},
		{"path", "https://sockets.example.test/pusher", "https://flint.example.test", ""},
		{"userinfo", "https://user@sockets.example.test", "https://flint.example.test", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := externalUploadOrigin(tc.origin, tc.app)
			if got != tc.want || (err != nil) != (tc.want == "") {
				t.Fatalf("external origin = %q, %v; expected %q", got, err, tc.want)
			}
		})
	}
}

func TestRealtimeSigningKeyUsesAppKeyAndRespectsOverride(t *testing.T) {
	t.Parallel()
	secret := func(appKey, override string) string {
		cfg := config.FromEnv(config.NewEnv(map[string]string{
			"APP_KEY": appKey, "BROADCAST_CONNECTION": "reverb", "REVERB_APP_SECRET": override,
		}))
		configureRealtimeSecret(cfg)
		return cfg.Broadcasting.Connections["reverb"].Secret
	}
	key, other := "test-app-secret", "other-test-app-secret"
	first := secret(key, "")
	if first == "" || first == key || first != secret(key, "") || first == secret(other, "") {
		t.Fatal("embedded signing key must be purpose-specific and stable for the same app key")
	}
	if got := secret(key, "existing-reverb-secret"); got != "existing-reverb-secret" {
		t.Fatal("explicit signing key was overwritten")
	}
}
