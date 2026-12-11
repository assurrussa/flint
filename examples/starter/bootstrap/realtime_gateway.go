package bootstrap

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"net/http"
	"regexp"
	"sync"
	"time"

	"github.com/assurrussa/gowebsocket/pusher"
	laravel "go.laravel.com"
	"go.laravel.com/broadcast"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/realtime"
)

const reverbDriver = "reverb"

var reverbPublicKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// RealtimeGateway wires the starter's protected channels to an embedded or
// standalone server. The host's authentication mode supplies the access checks.
type RealtimeGateway struct {
	app      *laravel.App
	key      string
	config   pusher.Config
	external *externalUploadGateway

	mu     sync.Mutex
	server *pusher.Server
	closed bool
}

// Wire installs the gateway once, with the channel and session policy for the
// active starter mode. The independent panel session uses its own cookie path.
func (g *RealtimeGateway) Wire(options *laravel.Options, cfg realtime.Config, pattern string, independent bool) {
	env := options.Env
	external := independent && env.Bool("FLINT_UPLOAD_REALTIME_EXTERNAL", false)
	connection := reverbDriver
	if external {
		connection = env.String("BROADCAST_CONNECTION", reverbDriver)
	} else {
		configure := options.Configure
		options.Configure = func(app *config.Config, env *config.Env) {
			if configure != nil {
				configure(app, env)
			}
			configureRealtimeSecret(app)
		}
	}
	options.Env = env.With(map[string]string{
		"BROADCAST_CONNECTION": connection,
		"REVERB_APP_ID":        env.String("REVERB_APP_ID", "starter"),
		"REVERB_APP_KEY":       env.String("REVERB_APP_KEY", "starter-live"),
	})
	var module *realtime.Module
	register := options.Register
	options.Register = func(r *laravel.Registrar) error {
		if register != nil {
			if err := register(r); err != nil {
				return err
			}
		}
		var err error
		module, err = g.boot(r.Config(), r.Env(), cfg, external)
		return err
	}
	services := options.Services
	options.Services = func(env *config.Env, app *laravel.App) any {
		g.app = app
		if services != nil {
			return services(env, app)
		}
		return g
	}
	registerPrivate := func(channels *routing.Channels) { module.RegisterPrivate(channels, pattern) }
	if !independent {
		channels := options.Routes.Channels
		options.Routes.Channels = func(r *routing.Channels) {
			if channels != nil {
				channels(r)
			}
			registerPrivate(r)
		}
	}
	bare := options.Routes.Bare
	options.Routes.Bare = func(router *routing.Router, app *config.Config) {
		if bare != nil {
			bare(router, app)
		}
		if g.external == nil {
			// After hijacking the WebSocket owns its connection.
			router.Handle("GET /app/{key}", http.HandlerFunc(g.connect)).Timeout(0)
		} else {
			router.Handle("POST "+g.external.authorizePath, g.external.authorize)
		}
		if independent {
			channels := &routing.Channels{}
			registerPrivate(channels)
			router.Middleware(web.MiddlewareFunc(cfg.Panel.IndependentSessionMiddleware)).
				Post(cfg.Panel.URL("/broadcasting/auth"), channels.Authorize)
		}
	}
}

func configureRealtimeSecret(cfg *config.Config) {
	name := cfg.Broadcasting.Connection
	connection := cfg.Broadcasting.Connections[name]
	if connection.Driver != reverbDriver || connection.Secret != "" || cfg.App.Key == "" {
		return
	}
	signer := hmac.New(sha256.New, []byte(cfg.App.Key))
	_, _ = signer.Write([]byte("flint.starter.realtime.pusher-signing.v1"))
	connection.Secret = hex.EncodeToString(signer.Sum(nil))
	cfg.Broadcasting.Connections = maps.Clone(cfg.Broadcasting.Connections)
	cfg.Broadcasting.Connections[name] = connection
}

func (g *RealtimeGateway) boot(
	cfg *config.Config, env *config.Env, channel realtime.Config, external bool,
) (*realtime.Module, error) {
	connection := cfg.Broadcasting.Connections[cfg.Broadcasting.Connection]
	if external && connection.Secret == "" {
		return nil, errors.New("flint starter external upload realtime requires REVERB_APP_SECRET")
	}
	if connection.Driver != reverbDriver || connection.Secret == "" || connection.Secret == connection.Key {
		return nil, errors.New("flint starter realtime requires Reverb and an application signing key")
	}
	if !reverbPublicKey.MatchString(connection.Key) {
		return nil, errors.New("REVERB_APP_KEY must contain up to 128 ASCII letters, digits, underscores or hyphens")
	}
	origin, err := RealtimeBrowserOrigin(cfg.App.URL)
	if err != nil {
		return nil, err
	}
	channel.AppID = connection.AppID
	channel.AppContext = func(ctx context.Context) context.Context { return g.app.Context(ctx) }
	channel.RegisterBinding = g.register
	channel.DisableInvalidationSignals = true
	module, err := realtime.New(channel)
	if err != nil {
		return nil, err
	}
	g.key = connection.Key
	if external {
		g.external, err = newExternalUploadGateway(env, connection, origin, module)
		return module, err
	}
	g.config = pusher.Config{
		AllowedOrigins: []string{origin}, RefreshInterval: 500 * time.Millisecond,
		Apps: []pusher.App{{
			ID: connection.AppID, Key: connection.Key, Secret: connection.Secret, Protected: true,
			Authorize: func(ctx context.Context, requests []pusher.AccessRequest) ([]pusher.AccessDecision, error) {
				return AuthorizeRealtimeGateway(ctx, module, requests)
			},
		}},
	}
	return module, nil
}

// Key is the public connection key after Laravel registers the application.
func (g *RealtimeGateway) Key() string { return g.key }

// ExternalOrigin is the browser endpoint in standalone mode.
func (g *RealtimeGateway) ExternalOrigin() string {
	if g.external == nil {
		return ""
	}
	return g.external.publicOrigin
}

// Publish sends an invalidation hint for a protected channel. Readers fetch
// the actual resource through its ordinary authenticated HTTP route.
func (g *RealtimeGateway) Publish(ctx context.Context, channel broadcast.Channel, event string) error {
	if g.external != nil {
		ctx, cancel := context.WithTimeout(g.app.Context(ctx), 2*time.Second)
		defer cancel()
		return broadcast.SendNow(ctx, channel, event, struct{}{})
	}
	server := g.running()
	if server == nil {
		return nil
	}
	return server.Publish(ctx, g.config.Apps[0].ID, []string{channel.String()}, pusher.Event{Name: event, Data: "{}"}, "")
}

func (g *RealtimeGateway) connect(w http.ResponseWriter, r *http.Request) {
	server, err := g.start()
	if err != nil {
		http.Error(w, "WebSocket gateway unavailable", http.StatusServiceUnavailable)
		return
	}
	server.ServeHTTP(w, r)
}

func (g *RealtimeGateway) start() (*pusher.Server, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return nil, pusher.ErrUnavailable
	}
	if g.server == nil {
		server, err := pusher.New(g.config)
		if err != nil {
			return nil, err
		}
		g.server = server
	}
	return g.server, nil
}

func (g *RealtimeGateway) running() *pusher.Server {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.server
}

func (g *RealtimeGateway) register(ctx context.Context, binding realtime.Binding) error {
	if g.external != nil {
		return g.external.control.Register(ctx, binding)
	}
	server := g.running()
	if server == nil {
		return pusher.ErrUnknownSocket
	}
	return server.Register(pusher.Binding(binding))
}

// Close stops WebSocket authorization while Laravel's session store is live.
func (g *RealtimeGateway) Close(ctx context.Context) error {
	g.mu.Lock()
	g.closed = true
	server := g.server
	g.mu.Unlock()
	if server == nil {
		return nil
	}
	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return server.Shutdown(stop)
}
