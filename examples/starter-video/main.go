// Command starter-video runs the real Flint starter with an optional TUS video field on products or demo messages.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

func main() {
	log.SetFlags(0)
	env := config.ReadEnv(".")
	video, err := optionalVideo(env)
	if err != nil {
		log.Fatal(err)
	}
	if video == nil {
		os.Exit(bootstrap.Run(env))
	}
	if err := runVideo(env, video); err != nil {
		log.Fatal(err)
	}
}

// The full starter enables video by default; false leaves the standard Laravel
// bootstrap untouched and does not configure the upload module.
func optionalVideo(env *config.Env) (*videoRuntime, error) {
	enabled := env.Bool("FLINT_STARTER_VIDEO", true) && env.Bool("FLINT_INDEPENDENT_AUTH", true) && env.Bool("FLINT_ACCESS", true)
	live := env.Bool("FLINT_UPLOAD_REALTIME", false)
	if live && env.Bool("FLINT_REALTIME", false) {
		return nil, errors.New("enable upload or category realtime, not both")
	}
	hasDemo := env.Bool("FLINT_DEMO_CATALOG", true) || env.Bool("FLINT_DEMO_MESSAGES", true)
	if err := env.Err(); err != nil || !enabled || !hasDemo {
		return nil, err
	}
	processing, err := configuredVideoProcessing(env)
	if err != nil {
		return nil, err
	}
	video, err := newVideoWithProcessing(env, processing)
	if err == nil && live {
		video.live = new(uploadRealtime)
	}
	return video, err
}

func runVideo(env *config.Env, video *videoRuntime) (err error) {
	options := video.starterOptions(env)
	panel, ok := options.Packages[0].(*flint.Panel)
	if !ok {
		return errors.New("the starter panel is not registered")
	}
	video.panel = panel
	// Only a serving process owns the upload finalizer.
	if !bootstrap.ServesHTTP(os.Args[1:]) {
		laravel.Run(options)
		return nil
	}
	app, err := laravel.New(options)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, app.Close()) }()
	if video.live != nil {
		defer func() { err = errors.Join(err, video.live.close()) }()
	}
	ctx, cancel := context.WithCancel(app.Context(context.Background()))
	defer cancel()
	worker, closeRuntime, err := video.start(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, closeRuntime()) }()
	return panel.RunServerRuntime(ctx, func(ctx context.Context) error {
		workerCtx, stop := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() {
			runErr := worker.Run(workerCtx)
			if runErr == nil && workerCtx.Err() == nil {
				runErr = errors.New("worker stopped unexpectedly")
			}
			done <- runErr
			cancel()
		}()
		serveErr := app.Run(ctx)
		stop()
		workerErr := <-done
		if errors.Is(workerErr, context.Canceled) {
			workerErr = nil
		}
		if workerErr != nil {
			workerErr = fmt.Errorf("starter video finalizer: %w", workerErr)
		}
		return errors.Join(serveErr, workerErr)
	})
}
