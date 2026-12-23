package flint

import (
	"context"

	"github.com/assurrussa/flint/internal/commands"
)

// InstallOptions configures standalone Flint panel scaffolding via [Install] or cmd/flint.
type InstallOptions struct {
	Client   Client
	Auth     string
	BasePath string
	Dir      string
	Package  string
	UI       bool
	Force    bool
}

// Install scaffolds a starter panel.go file and optional Vite + npm UI workspace
// without requiring Flint to be wired into the host application yet.
func Install(ctx context.Context, opts InstallOptions) ([]string, error) {
	return commands.RunInstall(ctx, commands.InstallConfig{
		Client:   string(opts.Client),
		Auth:     opts.Auth,
		BasePath: opts.BasePath,
		Dir:      opts.Dir,
		Package:  opts.Package,
		UI:       opts.UI,
		Force:    opts.Force,
	}, scaffoldFiles)
}

// PrepareUI materializes a Vite + npm SDK scaffold under flint-ui/<client>.
// It can run before Laravel starts, including while a custom bundle is absent.
func PrepareUI(ctx context.Context, client Client) error {
	return commands.PrepareUI(ctx, client, scaffoldFiles)
}
