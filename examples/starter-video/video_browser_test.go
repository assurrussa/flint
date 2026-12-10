package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
)

const browserPassword = "local fixture video password"

func TestProductVideoAfterSignIn(t *testing.T) { testVideoAfterSignIn(t, "products") }

func TestMessageVideoAfterSignIn(t *testing.T) { testVideoAfterSignIn(t, "messages") }

func testVideoAfterSignIn(t *testing.T, target string) {
	t.Helper()
	playwright := os.Getenv("FLINT_PLAYWRIGHT_PACKAGE")
	if playwright == "" {
		t.Skip("set FLINT_PLAYWRIGHT_PACKAGE to the test Playwright module")
	}
	for _, client := range []string{"react", "vue"} {
		t.Run(client, func(t *testing.T) { checkVideoAfterSignIn(t, client, playwright, target, "", nil) })
	}
}

func TestUploadRealtimeAfterSignIn(t *testing.T) {
	playwright := os.Getenv("FLINT_PLAYWRIGHT_PACKAGE")
	if playwright == "" {
		t.Skip("set FLINT_PLAYWRIGHT_PACKAGE to the test Playwright module")
	}
	for _, client := range []string{"react", "vue"} {
		for _, mode := range []string{"delivered", "lost-hint"} {
			t.Run(client+"/"+mode, func(t *testing.T) {
				checkVideoAfterSignIn(t, client, playwright, "products", mode, nil)
			})
		}
	}
}

type browserMediaProcessor struct {
	endpoint string
	token    string
}

func (processor *browserMediaProcessor) configure(env *config.Env) *config.Env {
	if processor == nil {
		return env
	}
	return env.With(map[string]string{
		"FLINT_VIDEO_PROCESSING": "true", "FLINT_VIDEO_PROCESSING_FIELDS": "demo-products.video",
		"FLINT_VIDEO_PROCESSING_NAMESPACE": "flint-acceptance-" + crypt.GenerateKey(crypt.AES256CBC),
		"FLINT_VIDEO_RESIZER_URL":          processor.endpoint, "FLINT_VIDEO_RESIZER_TOKEN": processor.token,
		"FLINT_VIDEO_PROCESSING_WIDTH": "32", "FLINT_VIDEO_PROCESSING_HEIGHT": "24",
	})
}

func TestBrowserRealMediaProcessing(t *testing.T) {
	playwright := os.Getenv("FLINT_PLAYWRIGHT_PACKAGE")
	endpoint := os.Getenv("FLINT_TEST_MEDIA_RESIZER_URL")
	token := os.Getenv("FLINT_TEST_MEDIA_RESIZER_TOKEN")
	if playwright == "" || endpoint == "" || token == "" {
		t.Skip("requires Playwright and a disposable local Media Resizer with a test token")
	}
	u := videoFixtureLoopbackURL(t, endpoint)
	if u.Path == "" || u.Path == "/" {
		u.Path = "/jobs"
	}
	if os.Getenv("FLINT_TEST_STARTER_VIDEO_FILESYSTEM_DISK") == "s3" {
		videoFixtureLoopbackURL(t, os.Getenv("FLINT_TEST_STARTER_VIDEO_AWS_ENDPOINT"))
	}
	if dsn := os.Getenv("FLINT_TEST_STARTER_VIDEO_DATABASE_URL"); dsn != "" && !strings.HasPrefix(dsn, "sqlite:") {
		videoFixtureLoopbackURL(t, dsn)
	}
	processor := &browserMediaProcessor{endpoint: u.String(), token: token}
	for _, client := range []string{"react", "vue"} {
		t.Run(client, func(t *testing.T) { checkVideoAfterSignIn(t, client, playwright, "products", "", processor) })
	}
}

func videoFixtureLoopbackURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		t.Fatal("real media acceptance requires loopback fixture URLs")
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		t.Fatal("real media acceptance requires loopback fixture URLs")
	}
	return u
}

func checkVideoAfterSignIn(t *testing.T, client, playwright, target, liveMode string, processor *browserMediaProcessor) {
	t.Helper()
	var app *laravel.App
	var gate *uploadFixtureGate
	if liveMode != "" {
		gate = &uploadFixtureGate{token: crypt.GenerateKey(crypt.AES256CBC), released: make(chan struct{})}
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gate != nil && gate.handle(w, r) {
			return
		}
		app.ServeHTTP(w, r)
	}))
	if gate != nil {
		server.Config.ErrorLog = log.New(uploadFixtureLog(func(line []byte) (int, error) {
			if bytes.Contains(line, []byte("hijacked connection")) || bytes.Contains(line, []byte("panic serving")) {
				t.Errorf("WebSocket upgrade must not flush the hijacked HTTP response: %s", bytes.SplitN(line, []byte("\n"), 2)[0])
			}
			return len(line), nil
		}), "", 0)
	}
	t.Cleanup(server.Close)
	origin := "http://" + server.Listener.Addr().String()
	root := t.TempDir()
	env := processor.configure(videoBrowserEnv(root, origin, client))
	if liveMode != "" {
		linkUploadLiveAssets(t, root)
		env = env.With(map[string]string{
			"FLINT_UPLOAD_REALTIME": "true", "REVERB_APP_SECRET": crypt.GenerateKey(crypt.AES256CBC),
		})
	}
	seedVideoBrowser(t, env, target)
	video, err := optionalVideo(env)
	if err != nil {
		t.Fatal(err)
	}
	opts := video.starterOptions(env)
	app, err = laravel.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	if video.live != nil {
		t.Cleanup(func() { _ = video.live.close() })
	}
	ctx, stop := context.WithCancel(app.Context(t.Context()))
	if err := video.panel.StartAccess(ctx); err != nil {
		stop()
		t.Fatal(err)
	}
	t.Cleanup(video.panel.StopAccess)
	t.Cleanup(stop)
	worker, closeRuntime, err := video.start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		if gate != nil {
			select {
			case <-gate.released:
			case <-ctx.Done():
				done <- ctx.Err()
				return
			}
		}
		done <- worker.Run(ctx)
	}()
	t.Cleanup(func() {
		stop()
		select {
		case err := <-done:
			if err != nil && !errors.Is(err, context.Canceled) {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("video worker did not stop")
		}
		if err := closeRuntime(); err != nil {
			t.Error(err)
		}
	})
	server.Start()
	t.Cleanup(server.Close)
	if processor != nil {
		runVideoBrowserScript(t, "testdata/video-processing.mjs", client, playwright, origin, target, root,
			"FLINT_TEST_PROCESSING_SOCKET=real")
		return
	}
	if gate == nil {
		runVideoBrowser(t, client, playwright, origin, target, root)
		return
	}
	runVideoBrowserScript(t, "testdata/upload-realtime.mjs", client, playwright, origin, target, root,
		"FLINT_TEST_UPLOAD_RELEASE_TOKEN="+gate.token,
		"FLINT_TEST_UPLOAD_DROP_HINT="+strconv.FormatBool(liveMode == "lost-hint"))
}

func linkUploadLiveAssets(t *testing.T, root string) {
	t.Helper()
	dist, err := filepath.Abs(filepath.Join("..", "starter", "web", "dist"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dist, "upload-live.js")); err != nil {
		t.Fatalf("build the starter web assets before the upload realtime fixture (examples/starter/web, npm run build): %v", err)
	}
	webRoot := filepath.Join(root, "web")
	if err := os.MkdirAll(webRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dist, filepath.Join(webRoot, "dist")); err != nil {
		t.Fatal(err)
	}
}

type uploadFixtureLog func([]byte) (int, error)

func (l uploadFixtureLog) Write(line []byte) (int, error) { return l(line) }

type uploadFixtureGate struct {
	token    string
	released chan struct{}
	once     sync.Once
}

func (g *uploadFixtureGate) handle(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != "/__flint-video-fixture/release" {
		return false
	}
	if r.Method != http.MethodPost || r.Header.Get("X-Fixture-Release") != g.token {
		http.NotFound(w, r)
		return true
	}
	g.once.Do(func() { close(g.released) })
	w.WriteHeader(http.StatusNoContent)
	return true
}

func seedVideoBrowser(t *testing.T, env *config.Env, target string) {
	t.Helper()
	setup := laraveltest.New(t, browserVideoOptions(t, env))
	setup.Command("migrate --force").AssertSuccessful()
	if target != "messages" {
		setup.Command("db:seed demo-catalog --force").AssertSuccessful()
	}
	if target != "products" {
		setup.Command("db:seed demo-message --force").AssertSuccessful()
	}
	for _, email := range []string{"video-owner@example.test", "other-video-owner@example.test"} {
		setup.Command("flint:admin:create "+email, laraveltest.Answer("Administrator password", browserPassword),
			laraveltest.Answer("Repeat the administrator password", browserPassword)).AssertSuccessful()
		setup.Command("flint:admin:owner " + email).AssertSuccessful()
	}
}

func runVideoBrowser(t *testing.T, client, playwright, origin, target, root string, environment ...string) {
	t.Helper()
	runVideoBrowserScript(t, "testdata/resume.mjs", client, playwright, origin, target, root, environment...)
}

func runVideoBrowserScript(t *testing.T, script, client, playwright, origin, target, root string, environment ...string) {
	t.Helper()
	fixture := writeVideoFixture(t, root)
	//nolint:gosec // Fixed Node invocation of the repository fixture; fixture inputs are passed as arguments.
	command := exec.CommandContext(t.Context(), "node", script, playwright, origin, fixture, target)
	command.Env = append(os.Environ(), "FLINT_VIDEO_TEST_PASSWORD="+browserPassword, "FLINT_FILE_FIELD_CAPTURE_CLIENT="+client)
	command.Env = append(command.Env, environment...)
	data, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%s browser: %v\n%s", client, err, data)
	}
	t.Log(string(data))
}

func browserVideoOptions(t *testing.T, env *config.Env) laravel.Options {
	t.Helper()
	v, err := newVideo(env)
	if err != nil {
		t.Fatal(err)
	}
	return v.starterOptions(env)
}

func videoPanel(t *testing.T, opts laravel.Options) *flint.Panel {
	t.Helper()
	for _, pkg := range opts.Packages {
		if panel, ok := pkg.(*flint.Panel); ok {
			return panel
		}
	}
	t.Fatal("missing Flint panel")
	return nil
}

func videoBrowserEnv(root, origin, client string) *config.Env {
	values := map[string]string{
		"APP_BASE_PATH": root, "APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"APP_URL": origin, "DATABASE_URL": "sqlite:" + filepath.Join(root, "video.sqlite"),
		"FLINT_CLIENT": client, "BCRYPT_ROUNDS": "4",
	}
	for _, key := range []string{
		"DATABASE_URL", "FILESYSTEM_DISK", "AWS_BUCKET", "AWS_DEFAULT_REGION", "AWS_ENDPOINT",
		"AWS_USE_PATH_STYLE_ENDPOINT", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY",
	} {
		if value, ok := os.LookupEnv("FLINT_TEST_STARTER_VIDEO_" + key); ok {
			values[key] = value
		}
	}
	return config.NewEnv(values)
}

func writeVideoFixture(t *testing.T, root string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/clip.mp4.b64")
	if err != nil {
		t.Fatal(err)
	}
	video, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	// A valid MP4 free box supplies deterministic bytes beyond the first chunk.
	size := videoChunk + videoChunk/2
	fixture := make([]byte, 0, len(video)+size)
	fixture = append(fixture, video...)
	fixture = binary.BigEndian.AppendUint32(fixture, uint32(size))
	fixture = append(fixture, "free"...)
	fixture = append(fixture, make([]byte, size-8)...)
	dir, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dir.Close() }()
	name := "fixture-" + strconv.Itoa(size) + ".mp4"
	if err := dir.WriteFile(name, fixture, 0o600); err != nil {
		t.Fatal(fmt.Errorf("write video fixture: %w", err))
	}
	return filepath.Join(root, name)
}
