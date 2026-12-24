package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
)

func TestVideoRuntimeFlagOnSharedBinary(t *testing.T) {
	t.Parallel()
	binary := os.Getenv("FLINT_STARTER_VIDEO_BINARY")
	if binary == "" {
		t.Skip("set FLINT_STARTER_VIDEO_BINARY to the shared starter executable")
	}
	for _, tc := range []struct {
		name, enabled, override string
		wantRoute               bool
	}{
		{name: "default", wantRoute: true},
		{name: "disabled", enabled: "false"},
		{name: "messages disabled", override: "FLINT_DEMO_MESSAGES=false", wantRoute: true},
		{name: "catalog disabled", override: "FLINT_DEMO_CATALOG=false", wantRoute: true},
		{name: "photos disabled", override: "FLINT_DEMO_PRODUCT_UPLOADS=false", wantRoute: true},
		{name: "access disabled", override: "FLINT_ACCESS=false"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			env := videoBrowserEnv(root, "https://localhost", "react").With(map[string]string{
				"APP_ENV": "production", "APP_DEBUG": "false", "DATABASE_URL": "sqlite:" + filepath.Join(root, "flag.sqlite"),
			})
			// #nosec G204 G702 -- test-only executable explicitly selected by the operator.
			cmd := exec.CommandContext(t.Context(), binary, "route:list")
			cmd.Dir, cmd.Env = root, videoProcessEnv(env)
			if tc.enabled != "" {
				cmd.Env = append(cmd.Env, "FLINT_STARTER_VIDEO="+tc.enabled)
			}
			if tc.override != "" {
				cmd.Env = append(cmd.Env, tc.override)
			}
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(out), "healthz") ||
				strings.Contains(string(out), "media/tus") != tc.wantRoute {
				t.Fatalf("shared starter routes: %v\n%s", err, out)
			}
			if _, err := os.Stat(filepath.Join(root, "storage", "app", "video-spool")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("CLI should not start the upload runtime: %v", err)
			}
		})
	}
}

func TestVideoAcrossProcessRestart(t *testing.T) {
	t.Parallel()
	binary, playwright := os.Getenv("FLINT_STARTER_VIDEO_BINARY"), os.Getenv("FLINT_PLAYWRIGHT_PACKAGE")
	if binary == "" || playwright == "" {
		t.Skip("set FLINT_STARTER_VIDEO_BINARY and FLINT_PLAYWRIGHT_PACKAGE for the two-process browser test")
	}
	for _, target := range []string{"products", "messages", "sellers"} {
		for _, client := range []string{"react", "vue"} {
			t.Run(target+"/"+client, func(t *testing.T) {
				t.Parallel()
				checkVideoAcrossProcessRestart(t, binary, playwright, target, client)
			})
		}
	}
}

func checkVideoAcrossProcessRestart(t *testing.T, binary, playwright, target, client string) {
	t.Helper()
	backend := reserveVideoBackend(t)
	peer := reserveVideoBackend(t)
	for peer.Host == backend.Host {
		peer = reserveVideoBackend(t)
	}
	var upstream atomic.Pointer[url.URL]
	upstream.Store(backend)
	proxy := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(upstream.Load())
		r.Out.Host = r.In.Host
		r.SetXForwarded()
	}}
	token := crypt.GenerateKey(crypt.AES256CBC)
	root := t.TempDir()
	logPath := filepath.Join(root, "starter.log")
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = log.Close() })
	var processes, replacement restartableVideoProcess
	var mu sync.Mutex
	var replacements int
	const restartRoute = "/__flint-video-fixture/restart"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != restartRoute {
			proxy.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("X-Fixture-Restart") != token {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if err := replacement.start(r.Context()); err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		// Both processes still run their HTTP and finalizer runtime against the
		// same writer and spool while the browser resumes on the other port.
		upstream.Store(peer)
		replacements++
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	env := videoBrowserEnv(root, server.URL, client).With(map[string]string{
		"APP_ENV": "production", "APP_DEBUG": "false", "FLINT_STARTER_VIDEO": "true",
		"FLINT_MFA_MODE": "off", "FLINT_ADMIN_INVITATIONS": "false", "TRUSTED_PROXIES": "127.0.0.1",
		"SERVER_HOST": backend.Hostname(), "SERVER_PORT": backend.Port(),
	})
	if os.Getenv("FLINT_TEST_STARTER_VIDEO_NO_PHOTOS") == "true" {
		env = env.With(map[string]string{"FLINT_DEMO_PRODUCT_UPLOADS": "false"})
	}
	seedVideoBrowser(t, env, "all")
	processes = restartableVideoProcess{
		binary: binary, root: root, env: videoProcessEnv(env),
		backend: backend, publicHost: server.Listener.Addr().String(), log: log,
	}
	replacement = restartableVideoProcess{
		binary: binary, root: root, env: videoProcessEnv(env.With(map[string]string{"SERVER_PORT": peer.Port()})),
		backend: peer, publicHost: server.Listener.Addr().String(), log: log,
	}
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		if err := errors.Join(replacement.stop(), processes.stop()); err != nil {
			t.Error(err)
		}
		if t.Failed() {
			data, _ := os.ReadFile(logPath)
			t.Log(string(data))
		}
	})
	if err := processes.start(t.Context()); err != nil {
		t.Fatal(err)
	}
	runVideoBrowser(t, client, playwright, server.URL, target, root,
		"FLINT_VIDEO_TEST_RESTART_TOKEN="+token, "FLINT_VIDEO_TEST_CROSS_TARGET=true")
	mu.Lock()
	defer mu.Unlock()
	if replacements != 1 {
		t.Fatalf("expected one replacement process, got %d", replacements)
	}
}

func reserveVideoBackend(t *testing.T) *url.URL {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	return &url.URL{Scheme: "http", Host: address}
}

func videoProcessEnv(env *config.Env) []string {
	var entries []string
	for _, name := range []string{
		"APP_BASE_PATH", "APP_ENV", "APP_KEY", "APP_URL", "APP_DEBUG", "DATABASE_URL", "FLINT_CLIENT",
		"BCRYPT_ROUNDS", "FLINT_STARTER_VIDEO", "FLINT_MFA_MODE", "FLINT_ADMIN_INVITATIONS",
		"FLINT_DEMO_PRODUCT_UPLOADS", "TRUSTED_PROXIES", "SERVER_HOST", "SERVER_PORT",
		"FILESYSTEM_DISK", "AWS_BUCKET", "AWS_DEFAULT_REGION",
		"AWS_ENDPOINT", "AWS_USE_PATH_STYLE_ENDPOINT", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY",
	} {
		if value, ok := env.Lookup(name); ok {
			entries = append(entries, name+"="+value)
		}
	}
	return entries
}

type restartableVideoProcess struct {
	binary, root string
	env          []string
	backend      *url.URL
	publicHost   string
	log          io.Writer
	cmd          *exec.Cmd
	done         chan error
}

func (p *restartableVideoProcess) start(ctx context.Context) error {
	if p.cmd != nil {
		return errors.New("fixture already started")
	}
	// The serving process outlives the restart request; stop owns its lifetime.
	cmd := exec.CommandContext(context.WithoutCancel(ctx), p.binary, "serve") // #nosec G204 -- explicit opt-in fixture executable.
	cmd.Dir, cmd.Env = p.root, p.env
	cmd.Stdout, cmd.Stderr = p.log, p.log
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	p.cmd, p.done = cmd, done
	go func() { done <- cmd.Wait() }()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	client := &http.Client{Timeout: time.Second}
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.backend.String()+"/healthz", nil)
		if err != nil {
			return err
		}
		req.Host = p.publicHost
		req.Header.Set("X-Forwarded-Proto", "https")
		if response, err := client.Do(req); err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusNoContent {
				return nil
			}
		}
		select {
		case err := <-done:
			p.cmd = nil
			if err == nil {
				return errors.New("video server stopped before readiness")
			}
			return fmt.Errorf("video server stopped before readiness: %w", err)
		case <-ctx.Done():
			return fmt.Errorf("video server did not become ready: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}

func (p *restartableVideoProcess) stop() error {
	if p.cmd == nil {
		return nil
	}
	cmd, done := p.cmd, p.done
	p.cmd = nil
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		return errors.Join(errors.New("video process did not stop"), <-done)
	}
}
