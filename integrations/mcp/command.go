package flintmcp

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/internal/mcpwire"
)

const (
	maxInput  = mcpwire.MaxInput
	maxResult = mcpwire.MaxResult
	timeout   = 5 * time.Second
)

type command struct {
	invalid      error
	processToken bool
}

func (cmd command) Register(app *laravel.Registrar) error {
	if cmd.invalid != nil {
		return cmd.invalid
	}
	// Laravel App.Run exports .env into the process after registration.
	// Remember only whether the launcher supplied a secret before that export.
	cmd.processToken = os.Getenv("FLINT_MCP_TOKEN") != ""
	app.Commands(&cmd)
	return nil
}

func (command) Name() string        { return "flint:mcp" }
func (command) Description() string { return "Serve permitted Flint resources over MCP stdio." }
func (command) LongRunning() bool   { return true }

func (cmd command) Run(ctx context.Context, c *console.Console) error {
	for _, ch := range config.From(ctx).Log.Channels {
		if ch.Name == "stdout" {
			return errors.New("flint: configure LOG_CHANNEL=stderr before starting MCP")
		}
	}
	token := os.Getenv("FLINT_MCP_TOKEN")
	if !cmd.processToken || token == "" {
		return errors.New("flint: set FLINT_MCP_TOKEN in the MCP process environment")
	}
	open, cancel := context.WithTimeout(ctx, timeout)
	reader, err := ext.MCP(flint.From(ctx)).Open(open, token)
	cancel()
	if err != nil {
		return errors.New("flint: cannot open MCP session")
	}
	log := slog.New(slog.NewTextHandler(c.Stderr(), nil))
	server := newServer(ctx, reader, log)
	if err := server.Run(ctx, stdioTransport(os.Stdin, os.Stdout)); err != nil && ctx.Err() == nil {
		return errors.New("flint: MCP transport failed")
	}
	return ctx.Err()
}
