package flint

import (
	"context"
	"errors"

	"go.laravel.com/config"
)

// RunServerRuntime runs the enabled Flint services around a host's server.
// Pass the registered Laravel application's context and the host's normal
// server function (for example app.Run after selecting serve, or a closure
// around app.Serve). Call it once after migrations and before closing the
// application. Package registration and ordinary CLI commands never start it.
func (p *Panel) RunServerRuntime(ctx context.Context, serve func(context.Context) error) (result error) {
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return ErrPanelNotRegistered
	}
	if serve == nil {
		return errors.New("flint: server runtime requires a serve function")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if p.config.IndependentAuth {
		if err := p.ReportAdminSetup(ctx); err != nil {
			return err
		}
		if err := p.ReportAdminRecovery(ctx); err != nil {
			return err
		}
		if err := p.ReadyAdminSSO(ctx); err != nil {
			return err
		}
	}
	if p.config.Access != nil {
		if err := p.StartAccess(ctx); err != nil {
			return err
		}
		defer p.StopAccess()
	}
	if !p.config.IndependentAuth {
		return serve(ctx)
	}

	maintain := p.RunAuthMailCleanup
	if p.config.AdminSecurity.Mail != nil {
		maintain = p.RunAuthMail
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
