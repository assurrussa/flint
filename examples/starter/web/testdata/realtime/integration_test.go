package echo_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/realtime"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/gowebsocket/pusher"
	"go.laravel.com"
	"go.laravel.com/broadcast"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

const (
	appID        = "fixture"
	appKey       = "fixture-key"
	appSecret    = "fixture-secret"
	controlToken = "fixture-binding-Control-token-2026"
	authToken    = "fixture-app-Authorization-token-2026"
	// Allow a read already in progress, a fresh read and the renewal reserve
	// without bypassing production configuration checks.
	revocationWindow = 40 * time.Second
)

type accessSource struct {
	revoked          atomic.Bool
	sessionEnded     atomic.Bool
	checkOrderEvents bool
}

func who(subject string) flint.Principal {
	return flint.Principal{Namespace: "fixture", Subject: subject}
}

func (s *accessSource) Load(context.Context) (flint.AccessSnapshot, error) {
	generation := uint64(1)
	assignments := []flint.AccessAssignment{
		{Principal: who("anna"), RoleID: "personal"},
		{Principal: who("boris"), RoleID: "personal"},
		{Principal: who("boris"), RoleID: "order"},
	}
	if s.revoked.Load() {
		generation = 2
	} else {
		assignments = append(assignments, flint.AccessAssignment{Principal: who("anna"), RoleID: "order"})
	}
	return flint.AccessSnapshot{
		Generation: generation,
		Members:    []flint.Principal{who("anna"), who("boris")},
		Roles: []flint.AccessRole{
			{ID: "personal", Name: "Personal", Permissions: []string{"personal"}},
			{ID: "order", Name: "Order", Permissions: []string{"orders"}},
		},
		Assignments: assignments,
	}, nil
}

func (s *accessSource) readSession(_ context.Context, ref string) (realtime.Session, error) {
	observedAt := time.Now()
	user, index, _ := strings.Cut(ref, "-")
	if ref == "anna-1" && s.sessionEnded.Load() {
		return realtime.Session{}, resource.ErrForbidden
	}
	if (user != "anna" && user != "boris") || (index != "0" && index != "1" && index != "2") {
		return realtime.Session{}, resource.ErrForbidden
	}
	return realtime.Session{Principal: who(user), ObservedAt: observedAt}, nil
}

type replica struct {
	app     *laravel.App
	panel   *flint.Panel
	module  *realtime.Module
	handler http.Handler
}

type listener struct {
	*httptest.Server
	delegate atomic.Pointer[http.Handler]
}

func listen(t *testing.T) *listener {
	t.Helper()
	result := &listener{}
	result.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if handler := result.delegate.Load(); handler != nil {
			(*handler).ServeHTTP(w, r)
		} else {
			http.Error(w, "starting", http.StatusServiceUnavailable)
		}
	}))
	t.Cleanup(result.Close)
	return result
}

func (l *listener) mount(handler http.Handler) {
	l.delegate.Store(&handler)
}

func buildReplica(t *testing.T, source *accessSource, host, socket string,
	register func(context.Context, realtime.Binding) error,
	notify func(context.Context, realtime.Invalidation) error,
	handleRevoke bool,
) *replica {
	t.Helper()
	store := &replica{}
	store.panel = flint.NewWithModules(flint.Config{Access: &flint.AccessConfig{
		Source: source, Permissions: []string{"orders", "personal"}, RefreshInterval: time.Second,
	}})
	wsURL := strings.TrimPrefix(socket, "http://")
	wsHost, wsPort, err := net.SplitHostPort(wsURL)
	if err != nil {
		t.Fatal(err)
	}
	store.module, err = realtime.New(realtime.Config{
		Panel: store.panel, AppID: appID, MaxRevocationDelay: revocationWindow,
		AppContext: func(ctx context.Context) context.Context { return store.app.Context(ctx) },
		Identity: func(r *web.Request) (realtime.Identity, error) {
			ref := r.Header.Get("X-Test-Session")
			user, _, _ := strings.Cut(ref, "-")
			target := r.PathValue("user")
			if (user != "anna" && user != "boris") || target != "" && target != user {
				return realtime.Identity{}, resource.ErrForbidden
			}
			return realtime.Identity{Principal: who(user), SessionRef: ref}, nil
		},
		ReadSession: source.readSession,
		Channel: func(_ context.Context, channel string) (realtime.ChannelAccess, error) {
			switch channel {
			case "presence-order.42":
				return realtime.ChannelAccess{Permission: "orders", CheckEvent: source.checkOrderEvents}, nil
			case "private-user.anna", "private-user.boris":
				return realtime.ChannelAccess{Permission: "personal"}, nil
			default:
				return realtime.ChannelAccess{}, resource.ErrForbidden
			}
		},
		RegisterBinding: register, NotifyInvalidation: notify,
	})
	if err != nil {
		t.Fatal(err)
	}
	store.app, err = laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "testing", "APP_URL": host, "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
			"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "echo.sqlite"), "SESSION_DRIVER": "memory",
			"BROADCAST_CONNECTION": "reverb", "REVERB_APP_ID": appID, "REVERB_APP_KEY": appKey,
			"REVERB_APP_SECRET": appSecret, "REVERB_HOST": wsHost, "REVERB_PORT": wsPort, "REVERB_SCHEME": "http",
		}),
		Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{store.panel},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Replace(middleware.ValidateCSRFToken{Except: []string{"broadcasting/auth"}})
		},
		Routes: laravel.Routes{
			Channels: func(c *routing.Channels) {
				store.module.RegisterPrivate(c, "user.{user}")
				store.module.RegisterPresence(c, "order.42")
			},
			Bare: func(r *routing.Router, _ *config.Config) {
				r.Get("/", func(*web.Request) *web.Response { return web.Text("echo compatibility fixture") })
				r.Get("/generation", func(*web.Request) *web.Response {
					return web.JSON(store.panel.AccessStatus().Generation)
				})
				r.Post("/publish", func(r *web.Request) *web.Response {
					var channel broadcast.Channel
					switch r.URL.Query().Get("channel") {
					case "order":
						channel = broadcast.Presence("order.42")
					case "anna":
						channel = broadcast.Private("user.anna")
					case "public":
						channel = broadcast.Public("public")
					default:
						return web.Abort(http.StatusBadRequest)
					}
					if err := broadcast.SendNow(broadcast.ToOthers(r), channel, "Fixture", map[string]string{"id": r.URL.Query().Get("id")}); err != nil {
						return web.Fail(err)
					}
					return web.NoContent()
				})
				if handleRevoke {
					r.Post("/revoke", func(r *web.Request) *web.Response {
						source.revoked.Store(true)
						if err := store.panel.NotifyAccessChange(r, 2); err != nil {
							return web.Fail(err)
						}
						return web.NoContent()
					})
					r.Post("/logout-anna", func(r *web.Request) *web.Response {
						source.sessionEnded.Store(true)
						if err := store.module.RevokeSession(r, "anna-1"); err != nil {
							return web.Fail(err)
						}
						return web.NoContent()
					})
				}
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.app.Close() })
	accessCtx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	if err := store.panel.StartAccess(store.app.Context(accessCtx)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.panel.StopAccess)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := store.panel.WaitAccessReady(ctx); err != nil {
		t.Fatal(err)
	}
	if handleRevoke {
		go func() { _ = store.module.Run(accessCtx) }()
	}
	private, err := store.module.AuthorizationHandler(authToken)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/_gowebsocket/", private)
	mux.Handle("/", store.app)
	store.handler = mux
	return store
}

func TestEcho(t *testing.T) {
	t.Run("embedded", func(t *testing.T) { testEcho(t, true, false) })
	t.Run("standalone", func(t *testing.T) { testEcho(t, false, false) })
	t.Run("standalone_lost_invalidation", func(t *testing.T) { testEcho(t, false, true) })
	t.Run("standalone_restart", testStandaloneRestart)
}

func testEcho(t *testing.T, embedded, dropInvalidation bool) {
	source := &accessSource{}
	first := listen(t)
	if embedded {
		var store *replica
		var failedOnce atomic.Bool
		server, err := pusher.New(pusher.Config{
			AllowedOrigins: []string{first.URL},
			Apps: []pusher.App{{
				ID: appID, Key: appKey, Secret: appSecret, Protected: true,
				Authorize: func(ctx context.Context, requests []pusher.AccessRequest) ([]pusher.AccessDecision, error) {
					if failedOnce.CompareAndSwap(false, true) {
						return nil, errors.New("fixture: transient authorization failure")
					}
					return authorize(ctx, store.module, requests)
				},
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = server.Shutdown(context.Background()) })
		store = buildReplica(t, source, first.URL, first.URL,
			func(_ context.Context, b realtime.Binding) error { return server.Register(pusher.Binding(b)) },
			func(_ context.Context, inv realtime.Invalidation) error {
				return server.Invalidate(pusher.Invalidation(inv))
			}, true)
		mux := http.NewServeMux()
		mux.Handle("/app/", server)
		mux.Handle("/apps/", server)
		mux.Handle("/", store.handler)
		first.mount(mux)
		runBrowser(t, first.URL, first.URL, first.URL, "retry")
		return
	}
	second := listen(t)
	gateway := startGateway(t, first.URL, second.URL, gatewayAddresses{})
	control, err := realtime.NewControlClient("http://"+gateway.control, appID, controlToken)
	if err != nil {
		t.Fatal(err)
	}
	notify := control.Invalidate
	var dropped atomic.Int64
	if dropInvalidation {
		notify = func(ctx context.Context, change realtime.Invalidation) error {
			// Simulate a lost control-plane notification after Flint applies
			// the new RCU generation. Session invalidations still work.
			if change.MinGeneration == 2 {
				dropped.Add(1)
				return nil
			}
			return control.Invalidate(ctx, change)
		}
	}
	socket := "http://" + gateway.public
	podOne := buildReplica(t, source, first.URL, socket, control.Register, notify, false)
	podTwo := buildReplica(t, source, second.URL, socket, control.Register, notify, true)
	first.mount(podOne.handler)
	second.mount(podTwo.handler)
	mode := "signal"
	if dropInvalidation {
		mode = "lease"
	}
	runBrowser(t, first.URL, socket, second.URL, mode)
	if dropInvalidation && dropped.Load() == 0 {
		t.Fatal("the fixture did not drop the generation 2 notification")
	}
}

func authorize(ctx context.Context, module *realtime.Module, requests []pusher.AccessRequest) ([]pusher.AccessDecision, error) {
	input := make([]realtime.AccessRequest, len(requests))
	for i, req := range requests {
		var event *realtime.Event
		if req.Event != nil {
			event = &realtime.Event{Name: req.Event.Name, Data: req.Event.Data}
		}
		input[i] = realtime.AccessRequest{
			AppID: req.AppID, SocketID: req.SocketID, Channel: req.Channel,
			Principal: req.Principal, SessionRef: req.SessionRef, Event: event,
			MinGeneration: req.MinGeneration, PresenceUserID: req.PresenceUserID,
		}
	}
	res, err := module.Authorize(ctx, input)
	out := make([]pusher.AccessDecision, len(res))
	for i := range res {
		out[i] = pusher.AccessDecision(res[i])
	}
	return out, err
}

func runBrowser(t *testing.T, args ...string) {
	t.Helper()
	args = append(args, strconv.FormatInt(revocationWindow.Milliseconds(), 10))
	cmd := exec.CommandContext(t.Context(), "node", append([]string{"echo.mjs"}, args...)...)
	data, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Echo browser: %v\n%s", err, data)
	}
}

type gatewayAddresses struct {
	public, control string
}

type gatewayProcess struct {
	gatewayAddresses
	cmd    *exec.Cmd
	done   chan struct{}
	err    error
	killed bool
}

func (p *gatewayProcess) kill() error {
	if err := p.cmd.Process.Kill(); err != nil {
		return err
	}
	p.killed = true
	<-p.done
	return nil
}

func startGateway(t *testing.T, browserOrigin, authorizerOrigin string, addresses gatewayAddresses) *gatewayProcess {
	t.Helper()
	output, err := os.CreateTemp(t.TempDir(), "gateway-*.log")
	if err != nil {
		t.Fatal(err)
	}
	path := output.Name()
	process := &gatewayProcess{
		cmd:  exec.Command("./gowebsocket", "-config", gatewayConfig(t, browserOrigin, authorizerOrigin, addresses)),
		done: make(chan struct{}),
	}
	process.cmd.Stderr = output
	err = process.cmd.Start()
	_ = output.Close()
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		process.err = process.cmd.Wait()
		close(process.done)
	}()
	t.Cleanup(func() {
		select {
		case <-process.done:
		default:
			_ = process.cmd.Process.Signal(os.Interrupt)
			select {
			case <-process.done:
			case <-time.After(12 * time.Second):
				_ = process.cmd.Process.Kill()
				<-process.done
				t.Error("gateway did not shut down")
			}
		}
		if process.err != nil && !process.killed && !t.Failed() {
			t.Errorf("gateway exited: %v", process.err)
		}
		if t.Failed() {
			data, _ := os.ReadFile(path)
			t.Log(string(data))
		}
	})

	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-process.done:
			t.Fatalf("gateway exited before opening its listeners: %v", process.err)
		default:
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var origins []string
		for _, field := range strings.Fields(string(data)) {
			if address, ok := strings.CutPrefix(field, "address="); ok && strings.HasPrefix(address, "127.0.0.1:") {
				origins = append(origins, address)
			}
		}
		if len(origins) == 2 {
			process.gatewayAddresses = gatewayAddresses{public: origins[0], control: origins[1]}
			return process
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("gowebsocket did not open its two listeners")
	return nil
}

func gatewayConfig(t *testing.T, browser, authorizer string, addresses gatewayAddresses) string {
	t.Helper()
	if addresses == (gatewayAddresses{}) {
		addresses = gatewayAddresses{public: "127.0.0.1:0", control: "127.0.0.1:0"}
	}
	data, err := json.Marshal(map[string]any{
		"public":         map[string]string{"address": addresses.public},
		"control":        map[string]string{"address": addresses.control},
		"allowedOrigins": []string{browser},
		"apps": []map[string]string{{
			"id": appID, "key": appKey, "secret": appSecret, "controlToken": controlToken,
			"authorizerOrigin": authorizer, "authorizerToken": authToken,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "gateway.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
