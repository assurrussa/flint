package bootstrap

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"

	"github.com/assurrussa/flint"
)

// Run executes Laravel's commands and closes the optional embedded gateway
// before closing the database it uses to renew protected subscriptions.
func Run(env *config.Env) int {
	options := Options(env)
	var err error
	switch {
	case options.Env.Bool("FLINT_REALTIME", false):
		err = runCategoryPilot(options)
	case independentAuth(options.Env) && ServesHTTP(os.Args[1:]):
		err = runIndependentStarter(options)
	default:
		laravel.Run(options)
	}
	return reportRunError(err)
}

// ServesHTTP reports whether Laravel will run the HTTP server for these arguments.
// The optional video starter uses the same command boundary for its finalizer.
func ServesHTTP(args []string) bool {
	for _, arg := range args {
		if arg == "--help" || arg == "-help" || arg == "-h" {
			return false
		}
	}
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			return arg == "serve"
		}
		name, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
		switch name {
		case "q", "quiet", "v", "vv", "vvv", "verbose", "n", "no-interaction":
			continue
		default:
			// Laravel treats a serve-specific flag before a command as implicit serve.
			return true
		}
	}
	return true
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

func runIndependentStarter(options laravel.Options) (err error) {
	app, err := laravel.New(options)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, app.Close()) }()

	panel, ok := options.Packages[0].(*flint.Panel)
	if !ok {
		return errors.New("flint: panel package is missing from the starter")
	}
	return panel.RunServerRuntime(app.Context(context.Background()), app.Run)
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
