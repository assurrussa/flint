// Command starter-video runs the real Flint starter with an optional TUS video field on products or demo messages.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/assurrussa/flint"
)

func main() {
	log.SetFlags(0)
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() (err error) {
	env := config.ReadEnv(".")
	video, err := newVideo(env)
	if err != nil {
		return err
	}
	options := video.starterOptions(env)
	panel, ok := options.Packages[0].(*flint.Panel)
	if !ok {
		return errors.New("the starter panel is not registered")
	}
	video.panel = panel
	// This opt-in example supports Laravel commands and the plain serve command.
	// Other commands must not start a second server or upload worker.
	if len(os.Args) > 1 && os.Args[1] != "serve" {
		first := os.Args[1]
		if strings.HasPrefix(first, "-") && first != "-h" && first != "--help" && first != "-help" {
			return errors.New("put the Laravel command first, for example: starter-video serve")
		}
		laravel.Run(options)
		return nil
	}
	app, err := laravel.New(options)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, app.Close()) }()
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
