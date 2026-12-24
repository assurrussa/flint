package echo_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/assurrussa/gowebsocket/pusher"
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/broadcast"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/realtime"
	"github.com/assurrussa/flint/resource"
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
	checkOrderEvents bool
}

func who(subject string) flint.Principal {
	return flint.Principal{Namespace: "fixture", Subject: subject}
}

func (s *accessSource) Load(context.Context) (access.Snapshot, error) {
	generation := uint64(1)
	assignments := []access.Assignment{
		{Principal: who("anna"), RoleID: "personal"},
		{Principal: who("boris"), RoleID: "personal"},
		{Principal: who("boris"), RoleID: "order"},
	}
	if s.revoked.Load() {
		generation = 2
	} else {
		assignments = append(assignments, access.Assignment{Principal: who("anna"), RoleID: "order"})
	}
	return access.Snapshot{
		Generation: generation,
		Members:    []flint.Principal{who("anna"), who("boris")},
		Roles: []access.Role{
			{ID: "personal", Name: "Personal", Permissions: []string{"personal"}},
			{ID: "order", Name: "Order", Permissions: []string{"orders"}},
		},
		Assignments: assignments,
	}, nil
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

func buildReplica(t *testing.T, source *accessSource, sessions fixtureSessions, host, socket string,
	register func(context.Context, realtime.Binding) error,
	notify func(context.Context, realtime.Invalidation) error,
	handleRevoke bool,
	extraWeb func(*routing.Router),
) *replica {
	t.Helper()
	store := &replica{}
	store.panel = flint.New(flint.Config{}, access.Module(access.Config{
		Headless: true, Source: source, Permissions: []string{"orders", "personal"}, RefreshInterval: time.Second,
	}))
	wsURL, err := url.Parse(socket)
	if err != nil || (wsURL.Scheme != "http" && wsURL.Scheme != "https") ||
		wsURL.Hostname() == "" || wsURL.Port() == "" {
		t.Fatalf("invalid gateway origin %q: %v", socket, err)
	}
	store.module, err = realtime.New(realtime.Config{
		Panel: store.panel, AppID: appID, MaxRevocationDelay: revocationWindow,
		AppContext: func(ctx context.Context) context.Context { return store.app.Context(ctx) },
		Identity: func(r *web.Request) (realtime.Identity, error) {
			user := auth.ID(r)
			target := r.PathValue("user")
			if user == "" || target != "" && target != user {
				return realtime.Identity{}, resource.ErrForbidden
			}
			return realtime.Identity{Principal: who(user), SessionRef: fixtureSessionRef(r.Session().ID())}, nil
		},
		ReadSession: readFixtureSession,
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
		RegisterBinding: register, NotifyInvalidation: notify, DisableInvalidationSignals: notify == nil,
	})
	if err != nil {
		t.Fatal(err)
	}
	store.app, err = laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "testing", "APP_URL": host, "APP_KEY": sessions.key,
			"DATABASE_URL": sessions.databaseURL, "SESSION_DRIVER": "database", "BCRYPT_ROUNDS": "4",
			"SESSION_COOKIE":       "echo_fixture_session",
			"BROADCAST_CONNECTION": "reverb", "REVERB_APP_ID": appID, "REVERB_APP_KEY": appKey,
			"REVERB_APP_SECRET": appSecret, "REVERB_HOST": wsURL.Hostname(),
			"REVERB_PORT": wsURL.Port(), "REVERB_SCHEME": wsURL.Scheme,
		}),
		Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{store.panel},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[fixtureUser]{})
		},
		Routes: laravel.Routes{
			Channels: func(c *routing.Channels) {
				store.module.RegisterPrivate(c, "user.{user}")
				store.module.RegisterPresence(c, "order.42")
			},
			Web: func(r *routing.Router, _ *config.Config) {
				fixtureSessionRoutes(r, store.module.RevokeSession, handleRevoke)
				if extraWeb != nil {
					extraWeb(r)
				}
			},
			Bare: func(r *routing.Router, _ *config.Config) {
				r.Get("/generation", func(*web.Request) *web.Response {
					return web.JSON(store.panel.Access().Status().Generation)
				})
				r.Post("/publish", func(r *web.Request) *web.Response {
					var channel broadcast.Channel
					switch r.URL.Query().Get("channel") {
					case "order":
						channel = broadcast.Presence("order.42")
					case "anna":
						channel = broadcast.Private("user.anna")
					case "boris":
						channel = broadcast.Private("user.boris")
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
						if err := store.panel.Access().NotifyChange(r, 2); err != nil {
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
	initializeFixtureSessions(t, store.app.Context(t.Context()))
	accessCtx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	if err := store.panel.Access().Start(store.app.Context(accessCtx)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.panel.Access().Stop)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := store.panel.Access().WaitReady(ctx); err != nil {
		t.Fatal(err)
	}
	if handleRevoke && notify != nil {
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

type revocationMode int

const (
	withSignals revocationMode = iota
	lostSignal
	withoutSignals
)

func TestEcho(t *testing.T) {
	t.Run("embedded", func(t *testing.T) { testEcho(t, true, withSignals) })
	t.Run("standalone", func(t *testing.T) { testEcho(t, false, withSignals) })
	t.Run("standalone_lost_invalidation", func(t *testing.T) { testEcho(t, false, lostSignal) })
	t.Run("embedded_lease_only", func(t *testing.T) {
		t.Parallel()
		testEcho(t, true, withoutSignals)
	})
	t.Run("standalone_lease_only", func(t *testing.T) {
		t.Parallel()
		testEcho(t, false, withoutSignals)
	})
	t.Run("standalone_restart", testStandaloneRestart)
}

func testEcho(t *testing.T, embedded bool, revocation revocationMode) {
	t.Helper()
	testEchoAt(t, embedded, revocation, nil)
}

func testEchoAt(t *testing.T, embedded bool, revocation revocationMode, browserSocket func(*testing.T, string) string) {
	t.Helper()
	source := &accessSource{}
	sessions := newFixtureSessions(t)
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
		mode := "retry"
		notify := func(_ context.Context, inv realtime.Invalidation) error {
			return server.Invalidate(pusher.Invalidation(inv))
		}
		if revocation == withoutSignals {
			notify = nil
			mode = "lease-only-retry"
		}
		store = buildReplica(t, source, sessions, first.URL, first.URL,
			func(_ context.Context, b realtime.Binding) error { return server.Register(pusher.Binding(b)) },
			notify, true, nil)
		mux := http.NewServeMux()
		mux.Handle("/app/", server)
		mux.Handle("/apps/", server)
		mux.Handle("/", store.handler)
		first.mount(mux)
		runBrowser(t, first.URL, first.URL, first.URL, mode)
		return
	}
	second := listen(t)
	gateway := startGateway(t, first.URL, second.URL, gatewayAddresses{})
	control, err := realtime.NewControlClient("http://"+gateway.control, appID, controlToken)
	if err != nil {
		t.Fatal(err)
	}
	loggedOut := make(chan string, 1)
	var dropped atomic.Int64
	notify := func(ctx context.Context, change realtime.Invalidation) error {
		// Simulate a lost control-plane notification after Flint applies
		// the new RCU generation. Session invalidations still work.
		if revocation == lostSignal && change.MinGeneration == 2 {
			dropped.Add(1)
			return nil
		}
		if change.SessionRef != "" {
			loggedOut <- change.SessionRef
		}
		return control.Invalidate(ctx, change)
	}
	mode := "signal"
	switch revocation {
	case lostSignal:
		mode = "lease"
	case withoutSignals:
		mode = "lease-only"
		notify = nil
	}
	socket := "http://" + gateway.public
	podOne := buildReplica(t, source, sessions, first.URL, socket, control.Register, notify, false, nil)
	podTwo := buildReplica(t, source, sessions, second.URL, socket, control.Register, notify, true, nil)
	first.mount(podOne.handler)
	second.mount(podTwo.handler)
	browserURL := socket
	if browserSocket != nil {
		browserURL = browserSocket(t, socket)
	}
	runBrowser(t, first.URL, browserURL, second.URL, mode)
	if revocation == withoutSignals {
		return
	}
	select {
	case ref := <-loggedOut:
		if _, err := readFixtureSession(podOne.app.Context(t.Context()), ref); !errors.Is(err, resource.ErrForbidden) {
			t.Fatalf("the first replica still recognizes the session ended on the second: %v", err)
		}
	default:
		t.Fatal("the second replica did not signal session revocation")
	}
	if revocation == lostSignal && dropped.Load() == 0 {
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
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
