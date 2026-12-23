package flint

import (
	"context"
	"errors"
	"os/signal"
	"slices"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
)

type serverPanelKey struct{}

// PanelFromContext returns the panel supplied to a command by Panel.Run or to a module's ServerRuntime.
func PanelFromContext(ctx context.Context) (*Panel, bool) {
	p, ok := ctx.Value(serverPanelKey{}).(*Panel)
	return p, ok
}

// ServerReady reports whether the serving runtime has started its configured
// services. A registered panel managed directly by a host is ready here;
// that host may also check the services it starts itself.
func (p *Panel) ServerReady() bool {
	if p == nil {
		return false
	}
	ops := p.operations.Load()
	return ops != nil && !ops.serverUnavailable.Load()
}

// Run registers the panel alongside the host's packages and runs Laravel's
// normal command dispatcher. Only an actual HTTP server starts the panel's
// services. It returns Laravel command errors (including console.ExitError)
// to the host and waits for services before closing the Laravel application.
func (p *Panel) Run(options laravel.Options) error {
	return p.run(context.Background(), options, (*laravel.App).Run)
}

func (p *Panel) run(
	parent context.Context, options laravel.Options, run func(*laravel.App, context.Context) error,
) (result error) {
	if p == nil {
		return ErrPanelNotRegistered
	}
	if err := p.config.adminSSO.ValidateSocialDrivers(options.SocialProviders); err != nil {
		return err
	}
	if !slices.Contains(options.Packages, laravel.Package(p)) {
		options.Packages = append(slices.Clone(options.Packages), p)
	}
	ctx, stop := context.WithCancel(context.WithValue(parent, serverPanelKey{}, p))
	defer stop()
	var app *laravel.App
	services := new(serverRun)
	moduleRuntime := slices.ContainsFunc(p.modules, func(m Module) bool { return m.ServerRuntime != nil })
	if p.config.access != nil || p.config.independentAuth || moduleRuntime {
		services.stopped = make(chan struct{})
		services.finished = make(chan error, 1)
		options.Ticks = append(slices.Clone(options.Ticks), laravel.Tick{
			Name: "flint.server", Every: time.Hour, Immediately: true,
			When: func(h laravel.Host) bool { return h.Kind == laravel.HostServer },
			Run: func(context.Context) error {
				services.once.Do(func() { go services.supervise(app.Context(ctx), p, stop) })
				return nil
			},
		})
	}
	var err error
	app, err = laravel.New(options)
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, app.Close()) }()
	if services.stopped != nil {
		ops := p.operations.Load()
		if ops == nil || ops.app != app.Config() {
			return ErrPanelNotRegistered
		}
		ops.serverUnavailable.Store(true)
	}
	err = run(app, ctx)
	if services.stopped == nil {
		return err
	}
	// If no HTTP lifecycle began (e.g. migrate), prevent a late tick from
	// starting anything. If it did, join its goroutine before closing the DB.
	services.once.Do(func() { services.finished <- nil })
	close(services.stopped)
	stop()
	return errors.Join(err, <-services.finished)
}

type serverRun struct {
	once     sync.Once
	stopped  chan struct{}
	finished chan error
}

func (s *serverRun) supervise(ctx context.Context, panel *Panel, stopApp context.CancelFunc) {
	// Subscribe only inside the real HTTP lifecycle. In particular a custom
	// command keeps full ownership of its own signal handling.
	serving, release := signal.NotifyContext(ctx, console.ShutdownSignals()...)
	defer release()
	stopListening := context.AfterFunc(serving, release)
	defer stopListening()
	operations := panel.operations.Load()
	err := panel.RunServerRuntime(serving, func(healthy context.Context) error {
		operations.serverUnavailable.Store(false)
		select {
		case <-healthy.Done():
			operations.serverUnavailable.Store(true)
			stopApp()
			// Let the HTTP server drain in-flight requests before module-owned
			// services and clients are closed.
			<-s.stopped
		case <-s.stopped:
			operations.serverUnavailable.Store(true)
		}
		return nil
	})
	// A startup failure never calls serve. Wake Laravel so its exit reports
	// the module's error and an open listener cannot outlive its services.
	if err == nil && serving.Err() == nil {
		select {
		case <-s.stopped:
		default:
			err = errors.New("flint: HTTP service returned without serving")
		}
	}
	stopApp()
	s.finished <- err
}

// RunServerRuntime runs the enabled Flint services around a host's server.
// Pass the registered Laravel application's context and the host's normal
// server function (for example app.Run after selecting serve, or a closure
// around app.Serve). Call it once after migrations and before closing the
// application. Package registration and ordinary CLI commands never start it.
func (p *Panel) RunServerRuntime(ctx context.Context, serve func(context.Context) error) (result error) {
	if p == nil {
		return ErrPanelNotRegistered
	}
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return ErrPanelNotRegistered
	}
	if serve == nil {
		return errors.New("flint: server runtime requires a serve function")
	}
	ops.serverRuntimeStarted.Store(true)
	for _, run := range slices.Backward(ops.serverRuntimes) {
		next := serve
		serve = func(ctx context.Context) error { return run(ctx, next) }
	}
	ctx = context.WithValue(ctx, serverPanelKey{}, p)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if p.config.independentAuth {
		if err := p.Auth().ReportSetup(ctx); err != nil {
			return err
		}
		if err := p.Auth().ReportRecovery(ctx); err != nil {
			return err
		}
		if err := p.Auth().ReadySSO(ctx); err != nil {
			return err
		}
	}
	if p.config.access != nil {
		if err := p.Access().Start(ctx); err != nil {
			return err
		}
		defer p.Access().Stop()
	}
	if !p.config.independentAuth {
		return serve(ctx)
	}

	maintain := p.Auth().RunMailCleanup
	if p.config.adminSecurity.Mail != nil {
		maintain = p.Auth().RunMail
	}
	stopped := make(chan error, 1)
	go func() {
		err := maintain(ctx)
		if err == nil && ctx.Err() == nil {
			err = errors.New("flint: auth mail maintenance stopped unexpectedly")
		}
		stopped <- err
		cancel()
	}()
	defer func() {
		cancel()
		workerErr := <-stopped
		if !errors.Is(workerErr, context.Canceled) {
			result = errors.Join(result, workerErr)
		}
	}()
	return serve(ctx)
}
