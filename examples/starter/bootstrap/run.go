package bootstrap

import (
	"context"
	"errors"
	"os"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/console"
)

// Run executes Laravel's commands and closes the optional embedded gateway
// before closing the database it uses to renew protected subscriptions.
func Run(env *config.Env) int {
	options, panel := Build(env, DemoVideo{})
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

func (p *categoryLivePilot) serverRuntime(ctx context.Context, serve func(context.Context) error) error {
	runErr := serve(ctx)
	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return errors.Join(runErr, p.shutdown(stop))
}
