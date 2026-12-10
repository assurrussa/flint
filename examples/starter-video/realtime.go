package main

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/assurrussa/gouploads/host"
	"github.com/assurrussa/gowebsocket/pusher"
	"github.com/google/uuid"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/realtime"
	"github.com/assurrussa/flint/resource"
)

const (
	uploadLivePattern = "flint-upload.{actor}"
	uploadLivePrefix  = "flint-upload."
	uploadLiveEvent   = "UploadUpdated"
)

var uploadPublicKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

type uploadRealtime struct {
	panel  *flint.Panel
	app    *laravel.App
	module *realtime.Module
	config pusher.Config

	mu      sync.Mutex
	gateway *pusher.Server
	closed  bool
}

func (p *uploadRealtime) wire(opts *laravel.Options) {
	p.panel, _ = opts.Packages[0].(*flint.Panel)
	opts.Env = opts.Env.With(map[string]string{
		"BROADCAST_CONNECTION": "reverb",
		"REVERB_APP_ID":        opts.Env.String("REVERB_APP_ID", "starter"),
		"REVERB_APP_KEY":       opts.Env.String("REVERB_APP_KEY", "starter-live"),
	})
	baseRegister := opts.Register
	opts.Register = func(r *laravel.Registrar) error {
		if err := baseRegister(r); err != nil {
			return err
		}
		return p.boot(r.Config())
	}
	baseServices := opts.Services
	opts.Services = func(env *config.Env, app *laravel.App) any {
		p.app = app
		if baseServices != nil {
			return baseServices(env, app)
		}
		return p
	}
	baseBare := opts.Routes.Bare
	opts.Routes.Bare = func(router *routing.Router, cfg *config.Config) {
		baseBare(router, cfg)
		channels := &routing.Channels{}
		p.module.RegisterPrivate(channels, uploadLivePattern)
		// A successful WebSocket upgrade owns the connection after hijacking.
		router.Handle("GET /app/{key}", http.HandlerFunc(p.connect)).Timeout(0)
		router.Middleware(web.MiddlewareFunc(p.panel.IndependentSessionMiddleware)).
			Post(p.authURL(), channels.Authorize)
	}
}

func (p *uploadRealtime) boot(cfg *config.Config) error {
	connection := cfg.Broadcasting.Connections[cfg.Broadcasting.Connection]
	if connection.Driver != "reverb" || !uploadPublicKey.MatchString(connection.Key) ||
		connection.Secret == "" || connection.Secret == connection.Key {
		return errors.New("starter upload realtime requires Reverb with a valid public key and separate app secret")
	}
	origin, err := bootstrap.RealtimeBrowserOrigin(cfg.App.URL)
	if err != nil {
		return err
	}
	module, err := realtime.New(realtime.Config{
		AppID: connection.AppID, Panel: p.panel, MaxRevocationDelay: 55 * time.Second,
		DisableInvalidationSignals: true,
		AppContext:                 func(ctx context.Context) context.Context { return p.app.Context(ctx) },
		Identity:                   p.identity, ReadSession: p.readSession, Channel: uploadChannelAccess, RegisterBinding: p.register,
	})
	if err != nil {
		return err
	}
	p.module = module
	p.config = pusher.Config{
		AllowedOrigins: []string{origin}, RefreshInterval: 500 * time.Millisecond,
		Apps: []pusher.App{{
			ID: connection.AppID, Key: connection.Key, Secret: connection.Secret, Protected: true,
			Authorize: p.authorize,
		}},
	}
	return nil
}

func (p *uploadRealtime) identity(r *web.Request) (realtime.Identity, error) {
	current, err := p.panel.IndependentRealtimeIdentity(r)
	return realtime.Identity{Principal: current.Principal, SessionRef: current.SessionRef}, err
}

func (p *uploadRealtime) readSession(ctx context.Context, ref string) (realtime.Session, error) {
	current, err := p.panel.ReadIndependentRealtimeSession(ctx, ref)
	// The panel snapshot may be older; the session is always read from the
	// writer. Cap the socket lease separately so logout takes effect quickly.
	deadline := current.ObservedAt.Add(5 * time.Second)
	return realtime.Session{
		Principal: current.Principal, ObservedAt: current.ObservedAt, ExpiresAt: minTime(current.ExpiresAt, deadline),
	}, err
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func (p *uploadRealtime) authURL() string {
	return p.panel.URL("/broadcasting/auth")
}

func uploadChannelAccess(_ context.Context, name string) (realtime.ChannelAccess, error) {
	raw, ok := strings.CutPrefix(name, "private-"+uploadLivePrefix)
	id, err := uuid.Parse(raw)
	if !ok || err != nil || id == uuid.Nil || id.String() != raw {
		return realtime.ChannelAccess{}, resource.ErrForbidden
	}
	return realtime.ChannelAccess{
		Permission: bootstrap.UploadLivePermission,
		CheckEvent: true,
		MatchPrincipal: func(principal flint.Principal) bool {
			actor, err := uploadActor(principal, nil)
			return err == nil && actor.UserUUID.String() == raw
		},
	}, nil
}

func (p *uploadRealtime) connect(w http.ResponseWriter, r *http.Request) {
	gateway, err := p.startGateway()
	if err != nil {
		http.Error(w, "WebSocket gateway unavailable", http.StatusServiceUnavailable)
		return
	}
	gateway.ServeHTTP(w, r)
}

func (p *uploadRealtime) startGateway() (*pusher.Server, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil, pusher.ErrUnavailable
	}
	if p.gateway == nil {
		gateway, err := pusher.New(p.config)
		if err != nil {
			return nil, err
		}
		p.gateway = gateway
	}
	return p.gateway, nil
}

func (p *uploadRealtime) runningGateway() *pusher.Server {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.gateway
}

func (p *uploadRealtime) close() error {
	p.mu.Lock()
	p.closed = true
	gateway := p.gateway
	p.mu.Unlock()
	if gateway == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return gateway.Shutdown(ctx)
}

func (p *uploadRealtime) register(_ context.Context, binding realtime.Binding) error {
	gateway := p.runningGateway()
	if gateway == nil {
		return pusher.ErrUnknownSocket
	}
	return gateway.Register(pusher.Binding(binding))
}

func (p *uploadRealtime) authorize(ctx context.Context, requests []pusher.AccessRequest) ([]pusher.AccessDecision, error) {
	return bootstrap.AuthorizeRealtimeGateway(ctx, p.module, requests)
}

// Publish deliberately discards the domain event body. The UI can only use
// this signal to read its existing actor- and slot-bound upload receipt again.
func (p *uploadRealtime) Publish(ctx context.Context, actor host.UserID, event host.Event) error {
	if actor.IsZero() || event == nil || event.EventName() != "files.upload.status" {
		return nil
	}
	return p.wake(ctx, actor)
}

func (p *uploadRealtime) wake(ctx context.Context, actor host.UserID) error {
	if p == nil || actor.IsZero() {
		return nil
	}
	gateway := p.runningGateway()
	if gateway == nil {
		return nil
	}
	return gateway.Publish(ctx, p.config.Apps[0].ID, []string{"private-" + uploadLivePrefix + actor.String()},
		pusher.Event{Name: uploadLiveEvent, Data: "{}"}, "")
}

func (v *videoRuntime) Prepare(ctx context.Context, target resource.UploadTarget) (resource.TusClient, error) {
	client, err := v.bridge.Prepare(ctx, target)
	if err != nil {
		return client, err
	}
	if v.processing != nil && v.processing.allows(slotType(target)) {
		strategy, err := v.processing.strategy()
		if err != nil {
			return resource.TusClient{}, err
		}
		client.ProcessingMetadata = map[string]string{"context": strategy}
	}
	if v.live == nil {
		return client, nil
	}
	actor, err := v.uploadActor(ctx, nil)
	if err != nil {
		return resource.TusClient{}, err
	}
	client.Live = &resource.TusLive{
		Key: v.live.config.Apps[0].Key, Channel: uploadLivePrefix + actor.UserUUID.String(), AuthURL: v.live.authURL(),
		ClientURL: view.VendorAsset(ctx, "starter", "upload-live.js"),
	}
	return client, nil
}

func (v *videoRuntime) Resolve(
	ctx context.Context, target resource.UploadTarget, receipt string,
) (resource.CompletedUpload, error) {
	return v.bridge.Resolve(ctx, target, receipt)
}
