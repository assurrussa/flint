package bootstrap

import (
	"context"
	"errors"
	"os"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"

	"github.com/assurrussa/flint"
)

// Run executes Laravel's commands and closes the optional embedded gateway
// before closing the database it uses to renew protected subscriptions.
func Run(env *config.Env) int {
	return RunWithDemoVideo(env, DemoVideo{})
}

// RunWithDemoVideo executes the starter with the supplied media bindings.
func RunWithDemoVideo(env *config.Env, video DemoVideo) int {
	return RunPanel(Build(env, video))
}

// RunPanel preserves Laravel exit codes and reports command errors directly
// to stderr, even when the host filters informational log messages.
func RunPanel(options laravel.Options, panel *flint.Panel) int {
	err := panel.Run(options)
	if err == nil {
		return 0
	}
	code := 1
	if exit, ok := errors.AsType[*console.ExitError](err); ok {
		code, err = exit.Code, exit.Err
	}
	if err != nil {
		console.New(nil, os.Stdout, os.Stderr).Error(err.Error())
	}
	return code
}

func (g *RealtimeGateway) serverRuntime(ctx context.Context, serve func(context.Context) error) error {
	runErr := serve(ctx)
	return errors.Join(runErr, g.Close(ctx))
}
