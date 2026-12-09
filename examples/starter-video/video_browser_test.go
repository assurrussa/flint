package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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
		t.Run(client, func(t *testing.T) { checkVideoAfterSignIn(t, client, playwright, target) })
	}
}

func checkVideoAfterSignIn(t *testing.T, client, playwright, target string) {
	t.Helper()
	var app *laravel.App
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		app.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	origin := "http://" + server.Listener.Addr().String()
	root := t.TempDir()
	env := videoBrowserEnv(root, origin, client).With(map[string]string{"FLINT_STARTER_VIDEO_TARGET": target})
	seedVideoBrowser(t, env, target)
	video, err := newVideo(env)
	if err != nil {
		t.Fatal(err)
	}
	opts := video.starterOptions(env)
	video.panel = videoPanel(t, opts)
	app, err = laravel.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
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
	go func() { done <- worker.Run(ctx) }()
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
	runVideoBrowser(t, client, playwright, origin, target, root)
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
	fixture := writeVideoFixture(t, root)
	command := exec.CommandContext(t.Context(), "node", "testdata/resume.mjs", playwright, origin, fixture, target)
	command.Env = append(os.Environ(), "FLINT_VIDEO_TEST_PASSWORD="+browserPassword)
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
	opts := v.starterOptions(env)
	v.panel = videoPanel(t, opts)
	return opts
}

func videoPanel(t *testing.T, opts laravel.Options) *flint.Panel {
	t.Helper()
	panel, ok := opts.Packages[0].(*flint.Panel)
	if !ok {
		t.Fatal("missing Flint panel")
	}
	return panel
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
	size := 2*videoChunk + 32
	var fixture bytes.Buffer
	fixture.Write(video)
	if err := binary.Write(&fixture, binary.BigEndian, uint32(size)); err != nil {
		t.Fatal(err)
	}
	fixture.WriteString("free")
	fixture.Write(make([]byte, size-8))
	path := filepath.Join(root, "fixture-"+strconv.Itoa(size)+".mp4")
	if err := os.WriteFile(path, fixture.Bytes(), 0o600); err != nil {
		t.Fatal(fmt.Errorf("write video fixture: %w", err))
	}
	return path
}
