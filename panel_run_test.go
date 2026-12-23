//go:build !flintfast

//nolint:testpackage // Exercise Laravel's real command dispatcher with an explicit command context.
package flint

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/resource"
)

func TestStandardModulesAndRunCommand(t *testing.T) {
	modules := StandardModules()
	ids := make([]string, 0, len(modules))
	for _, module := range modules {
		ids = append(ids, module.ID)
	}
	if !slices.Equal(ids, []string{Dashboard().ID, CRUD().ID, Sidebar().ID, Breadcrumbs().ID, Search().ID}) {
		t.Fatalf("unexpected standard modules %v", ids)
	}
	modules = append(modules, Module{ID: "test.worker", ServerRuntime: func(context.Context, func(context.Context) error) error {
		t.Error("command started the module's server runtime")
		return nil
	}})
	panel := New(Config{Authorize: denyRunTestPrincipal}, modules...)
	options := runTestOptions(t)
	options.Packages = []laravel.Package{panel} // Existing registrations may select their own order.
	for _, args := range [][]string{{"migrate", "--force"}, {"serve", "--help"}} {
		err := panel.run(t.Context(), options, func(app *laravel.App, ctx context.Context) error {
			if From(app.Context(ctx)) != panel {
				t.Fatal("commands must resolve the installed panel from the Laravel application")
			}
			return app.Call(ctx, console.New(nil, io.Discard, io.Discard), args...)
		})
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
}

func TestRunActivatesModulesOnlyOnHTTPAndJoins(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	starting, admit, stopped := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var panel *Panel
	module := Module{ID: "test.worker", ServerRuntime: func(ctx context.Context, serve func(context.Context) error) error {
		if installed, ok := PanelFromContext(ctx); !ok || installed != panel {
			return errors.New("runtime did not receive its registered panel")
		}
		close(starting)
		defer close(stopped)
		select {
		case <-admit:
		case <-ctx.Done():
			return ctx.Err()
		}
		return serve(ctx)
	}}
	panel = New(Config{BasePath: "/", Authorize: denyRunTestPrincipal}, module)
	options := runTestOptions(t)
	options.Routes.Web = func(r *routing.Router, _ *config.Config) {
		r.Get("/site", func(*web.Request) *web.Response { return web.NoContent() })
	}
	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()
	finished := make(chan error, 1)
	go func() {
		finished <- panel.run(ctx, options, func(app *laravel.App, serving context.Context) error { return app.Serve(serving, addr) })
	}()
	select {
	case <-starting:
	case err := <-finished:
		t.Fatalf("server exited before init: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	client := &http.Client{
		Timeout:       time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	get := func(path string) int {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept", "application/json")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}
	if got := get("/site"); got != http.StatusNoContent {
		t.Fatalf("host during startup = %d", got)
	}
	if got := get("/"); got != http.StatusServiceUnavailable {
		t.Fatalf("panel during startup = %d", got)
	}
	close(admit)
	status := get("/")
	for status == http.StatusServiceUnavailable {
		select {
		case <-time.After(10 * time.Millisecond):
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		status = get("/")
	}
	if status != http.StatusUnauthorized {
		t.Fatalf("ready panel did not run its authorization: %d", status)
	}
	stop()
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	select {
	case <-stopped:
	default:
		t.Fatal("module still running after HTTP exit")
	}
}

func TestRunStopsHTTPOnServiceStartupFailure(t *testing.T) {
	want := errors.New("storage initialization failed")
	panel := New(Config{Authorize: denyRunTestPrincipal}, Module{
		ID: "test.unavailable", ServerRuntime: func(context.Context, func(context.Context) error) error { return want },
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err := panel.run(ctx, runTestOptions(t), func(app *laravel.App, serving context.Context) error {
		return app.Serve(serving, "127.0.0.1:0")
	})
	if !errors.Is(err, want) || ctx.Err() != nil {
		t.Fatalf("startup failure returned %v, parent context = %v", err, ctx.Err())
	}
}

func runTestOptions(t *testing.T) laravel.Options {
	t.Helper()
	return laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "SESSION_DRIVER": "cookie",
			"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "runtime.sqlite"),
		}),
		Drivers: []db.Driver{sqlite.Driver},
	}
}

func denyRunTestPrincipal(context.Context, Principal) error { return resource.ErrForbidden }

type runTestPackage func(*laravel.Registrar) error

func (register runTestPackage) Register(r *laravel.Registrar) error { return register(r) }

func TestModulePackagesWaitForPanelValidation(t *testing.T) {
	want := errors.New("invalid module")
	panel := New(Config{Authorize: denyRunTestPrincipal},
		Module{ID: "extension", Package: runTestPackage(func(*laravel.Registrar) error {
			t.Fatal("package registered before every module passed validation")
			return nil
		})},
		Module{ID: "invalid", Validate: func() error { return want }},
	)
	options := runTestOptions(t)
	options.Packages = []laravel.Package{panel}
	app, err := laravel.New(options)
	if app != nil {
		defer app.Close()
	}
	if !errors.Is(err, want) {
		t.Fatalf("registration error = %v, want %v", err, want)
	}
}

func TestRunRejectsTypedNilModulePackage(t *testing.T) {
	options := runTestOptions(t)
	for _, pkg := range []laravel.Package{(*Panel)(nil), runTestPackage(nil)} {
		p := New(Config{Authorize: denyRunTestPrincipal}, Module{ID: "invalid", Package: pkg})
		err := p.run(t.Context(), options, func(*laravel.App, context.Context) error {
			t.Fatal("ran with nil module package")
			return nil
		})
		if err == nil {
			t.Fatal("accepted typed nil Laravel package")
		}
	}
	var absent *Panel
	if err := absent.Run(options); !errors.Is(err, ErrPanelNotRegistered) {
		t.Fatalf("nil panel: %v", err)
	}
	if absent.ServerReady() {
		t.Fatal("nil panel ready")
	}
}

func TestRunRejectsSilentServiceExit(t *testing.T) {
	var closed int
	var writer *sql.DB
	panel := New(Config{Authorize: denyRunTestPrincipal}, Module{
		ID: "test.silent",
		ServerRuntime: func(ctx context.Context, _ func(context.Context) error) error {
			defer func() { closed++ }()
			return ctx.Err()
		},
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err := panel.run(ctx, runTestOptions(t), func(app *laravel.App, serving context.Context) error {
		writer = db.From(app.Context(serving)).Pool()
		if err := writer.PingContext(serving); err != nil {
			t.Fatal(err)
		}
		if panel.ServerReady() {
			t.Fatal("reported ready before starting services")
		}
		return app.Serve(serving, "127.0.0.1:0")
	})
	if err == nil || !strings.Contains(err.Error(), "HTTP service returned without serving") || ctx.Err() != nil ||
		closed != 1 || panel.ServerReady() {
		t.Fatalf("exit %v, context %v, closed %d, ready %v", err, ctx.Err(), closed, panel.ServerReady())
	}
	if writer.PingContext(t.Context()) == nil {
		t.Fatal("Laravel writer still open after the module and server stopped")
	}
}

func TestRunServerRuntimeRejectsUnboundHost(t *testing.T) {
	var absent *Panel
	p := New(Config{Authorize: denyRunTestPrincipal})
	serve := func(context.Context) error { t.Fatal("invalid runtime started serving"); return nil }
	for _, panel := range []*Panel{absent, p} {
		if panel.ServerReady() || !errors.Is(panel.RunServerRuntime(t.Context(), serve), ErrPanelNotRegistered) {
			t.Fatal("unregistered panel accepted")
		}
	}
	options := runTestOptions(t)
	options.Packages = []laravel.Package{p}
	app := laraveltest.New(t, options)
	other := laraveltest.New(t, runTestOptions(t))
	if err := p.RunServerRuntime(other.Context(), serve); !errors.Is(err, ErrPanelNotRegistered) {
		t.Fatalf("foreign host: %v", err)
	}
	if err := p.RunServerRuntime(app.Context(), nil); err == nil || !strings.Contains(err.Error(), "requires a serve function") {
		t.Fatalf("missing serve: %v", err)
	}
}
