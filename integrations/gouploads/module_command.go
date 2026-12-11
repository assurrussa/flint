package gouploads

import (
	"context"
	"errors"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/assurrussa/flint"
)

type uploadPackage struct{ uploads *Uploads }

func (p uploadPackage) Register(r *laravel.Registrar) error {
	if err := p.uploads.validate(); err != nil {
		return err
	}
	r.Commands(workerCommand(p))
	if extension, ok := p.uploads.options.Processing.(laravel.Package); ok {
		return extension.Register(r)
	}
	return nil
}

type workerCommand struct{ uploads *Uploads }

func (workerCommand) Name() string { return "flint:uploads:work" }
func (c workerCommand) Description() string {
	if c.uploads.options.ProcessingOnly {
		return "Run media processing jobs."
	}
	return "Run GoUploads finalization and TUS cleanup."
}
func (workerCommand) LongRunning() bool { return true }
func (c workerCommand) Run(ctx context.Context, _ *console.Console) error {
	panel, ok := flint.PanelFromContext(ctx)
	if !ok {
		return errors.New("flint:uploads:work requires panel.Run(options) or a custom entry point using uploads.RunWorker(ctx, panel)")
	}
	if !c.uploads.options.ExternalWorker {
		return errors.New("flint:uploads:work requires ExternalWorker to move consumption out of the HTTP process")
	}
	return c.uploads.RunWorker(ctx, panel)
}
