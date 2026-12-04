package bootstrap

import (
	"context"
	"errors"
	"os"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
)

// Run executes Laravel's commands and closes the optional embedded gateway
// before closing the database it uses to renew protected subscriptions.
func Run(env *config.Env) int {
	options := Options(env)
	if !options.Env.Bool("FLINT_REALTIME", false) {
		laravel.Run(options)
		return 0
	}
	err := runCategoryPilot(options)
	if err == nil {
		return 0
	}
	code := 1
	if exit, ok := errors.AsType[*console.ExitError](err); ok {
		code = exit.Code
	}
	if err.Error() != "" {
		console.New(nil, os.Stdout, os.Stderr).Error(err.Error())
	}
	return code
}

func runCategoryPilot(options laravel.Options) error {
	app, err := laravel.New(options)
	if err != nil {
		return err
	}
	ctx := context.Background()
	pilot := laravel.ServicesOf[*categoryLivePilot](app.Context(ctx))
	runErr := app.Run(ctx)
	stop, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	stopErr := pilot.shutdown(stop)
	return errors.Join(runErr, stopErr, app.Close())
}
