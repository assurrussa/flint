package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/assurrussa/gowebsocket/pusher/control"
	"go.laravel.com/broadcast"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
)

func TestExternalUploadRealtimeAfterSignIn(t *testing.T) {
	playwright, gateway := os.Getenv("FLINT_PLAYWRIGHT_PACKAGE"), os.Getenv("FLINT_TEST_UPLOAD_GATEWAY_BIN")
	if playwright == "" || gateway == "" {
		t.Skip("set FLINT_PLAYWRIGHT_PACKAGE and FLINT_TEST_UPLOAD_GATEWAY_BIN")
	}
	for _, client := range []string{"react", "vue"} {
		for _, mode := range []string{"delivered", "lost-hint", "revoked", "foreign-denied", "socket-offline"} {
			t.Run(client+"/"+mode, func(t *testing.T) {
				checkVideoAfterSignIn(t, client, playwright, "products", "external/"+mode, nil)
			})
		}
	}
}

func publishRevocationFixtureHint(
	t *testing.T, w http.ResponseWriter, r *http.Request, token string, live *uploadRealtime, env *config.Env,
) {
	t.Helper()
	if r.Method != http.MethodPost || r.Header.Get("X-Fixture-Release") != token {
		http.NotFound(w, r)
		return
	}
	payload, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 512))
	values, parseErr := url.ParseQuery(string(payload))
	channel := values.Get("channel")
	if err != nil || parseErr != nil || !strings.HasPrefix(channel, uploadLivePrefix) {
		http.Error(w, "invalid fixture channel", http.StatusBadRequest)
		return
	}
	if err := live.gateway.Publish(r.Context(), broadcast.Private(channel), uploadLiveEvent); err != nil {
		t.Errorf("publish fixture hint: %v", err)
		http.Error(w, "fixture publish failed", http.StatusBadGateway)
		return
	}
	// A successful publish may still have a pending recipient check. Drain
	// this isolated gateway before the browser fences in-flight writes with ping.
	if err := waitUploadGatewayQueue(r.Context(), env); err != nil {
		t.Errorf("drain fixture publication: %v", err)
		http.Error(w, "fixture drain failed", http.StatusBadGateway)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func waitUploadGatewayQueue(ctx context.Context, env *config.Env) error {
	client, err := control.NewClient(env.String("FLINT_UPLOAD_REALTIME_CONTROL_URL", ""),
		env.String("REVERB_APP_ID", ""), env.String("FLINT_UPLOAD_REALTIME_CONTROL_TOKEN", ""))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		stats, err := client.QueueStats(ctx)
		if err != nil || stats.QueuedFrames == 0 {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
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
	appSecret := crypt.GenerateKey(crypt.AES256CBC)
	controlToken, authorizerToken := crypt.GenerateKey(crypt.AES256CBC), crypt.GenerateKey(crypt.AES256CBC)
	cfg, err := json.Marshal(map[string]any{
		"public": map[string]string{"address": public}, "control": map[string]string{"address": control},
		"allowedOrigins": []string{origin}, "allowMissingOrigin": true,
		"apps": []map[string]string{{
			"id": "starter", "key": "starter-live", "secret": appSecret,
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
		"REVERB_APP_ID": "starter", "REVERB_APP_KEY": "starter-live", "REVERB_APP_SECRET": appSecret,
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
