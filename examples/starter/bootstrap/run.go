package bootstrap

import (
	"context"
	"errors"
	"os"

	"go.laravel.com/config"
	"go.laravel.com/console"
)

// Run executes Laravel's commands and closes the optional embedded gateway
// before closing the database it uses to renew protected subscriptions.
func Run(env *config.Env) int {
	return RunWithDemoVideo(env, DemoVideo{})
}

// RunWithDemoVideo executes the starter with the supplied media bindings.
func RunWithDemoVideo(env *config.Env, video DemoVideo) int {
	options, panel := Build(env, video)
	return reportRunError(panel.Run(options))
}

func reportRunError(err error) int {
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
