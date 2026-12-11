package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
)

func TestExternalUploadOrigin(t *testing.T) {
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
			got, err := externalUploadOrigin(tc.origin, tc.app)
			if got != tc.want || (err != nil) != (tc.want == "") {
				t.Fatalf("external origin = %q, %v; expected %q", got, err, tc.want)
			}
		})
	}
}

func TestExternalUploadRealtimeAfterSignIn(t *testing.T) {
	playwright, gateway := os.Getenv("FLINT_PLAYWRIGHT_PACKAGE"), os.Getenv("FLINT_TEST_UPLOAD_GATEWAY_BIN")
	if playwright == "" || gateway == "" {
		t.Skip("set FLINT_PLAYWRIGHT_PACKAGE and FLINT_TEST_UPLOAD_GATEWAY_BIN")
	}
	for _, client := range []string{"react", "vue"} {
		for _, mode := range []string{"delivered", "lost-hint", "revoked"} {
			t.Run(client+"/"+mode, func(t *testing.T) {
				checkVideoAfterSignIn(t, client, playwright, "products", "external/"+mode, nil)
			})
		}
	}
}

func launchUploadGateway(t *testing.T, env *config.Env, origin string) (*config.Env, string) {
	t.Helper()
	public, control := unusedLoopback(t), unusedLoopback(t)
	_, port, err := net.SplitHostPort(public)
	if err != nil {
		t.Fatal(err)
	}
	controlToken, authorizerToken := crypt.GenerateKey(crypt.AES256CBC), crypt.GenerateKey(crypt.AES256CBC)
	cfg, err := json.Marshal(map[string]any{
		"public": map[string]string{"address": public}, "control": map[string]string{"address": control},
		"allowedOrigins": []string{origin}, "allowMissingOrigin": true,
		"apps": []map[string]string{{
			"id": "starter", "key": "starter-live", "secret": env.String("REVERB_APP_SECRET", ""),
			"controlToken": controlToken, "authorizerOrigin": origin, "authorizerToken": authorizerToken,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "gateway.json")
	if err := os.WriteFile(path, cfg, 0o600); err != nil {
		t.Fatal(err)
	}
	log, err := os.Create(filepath.Join(dir, "gateway.log"))
	if err != nil {
		t.Fatal(err)
	}
	//nolint:gosec // The test runner explicitly supplies the locally built gateway executable.
	process := exec.CommandContext(t.Context(), os.Getenv("FLINT_TEST_UPLOAD_GATEWAY_BIN"), "-config", path)
	process.Stdout, process.Stderr = log, log
	if err := process.Start(); err != nil {
		_ = log.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = process.Process.Kill()
		_ = process.Wait()
		_ = log.Close()
		if t.Failed() {
			if lines, err := os.ReadFile(log.Name()); err == nil {
				t.Logf("standalone gateway: %s", lines)
			}
		}
	})
	for _, address := range []string{public, control} {
		if err := waitUploadGatewayPort(t.Context(), address); err != nil {
			t.Fatal(err)
		}
	}
	return env.With(map[string]string{
		"FLINT_UPLOAD_REALTIME_EXTERNAL": "true", "BROADCAST_CONNECTION": "reverb",
		"REVERB_APP_ID": "starter", "REVERB_APP_KEY": "starter-live",
		"REVERB_SCHEME": "http", "REVERB_HOST": "127.0.0.1", "REVERB_PORT": port,
		"FLINT_UPLOAD_REALTIME_CONTROL_URL": "http://" + control, "FLINT_UPLOAD_REALTIME_CONTROL_TOKEN": controlToken,
		"FLINT_UPLOAD_REALTIME_AUTH_TOKEN": authorizerToken,
	}), "http://" + public
}

func unusedLoopback(t *testing.T) string {
	t.Helper()
	var listen net.ListenConfig
	ln, err := listen.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

func waitUploadGatewayPort(ctx context.Context, address string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		dialer := net.Dialer{Timeout: 100 * time.Millisecond}
		if conn, err := dialer.DialContext(ctx, "tcp", address); err == nil {
			return conn.Close()
		}
		select {
		case <-ctx.Done():
			return errors.Join(ctx.Err(), errors.New("standalone upload gateway did not listen"))
		case <-tick.C:
		}
	}
}
