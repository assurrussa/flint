package flintmcp

import (
	"context"
	"crypto/sha256"
	"errors"
	"log/slog"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ext"
)

const developerTokenEnv = "FLINT_MCP_DEV_TOKEN" // #nosec G101 -- name of an environment variable.

type developerCommand struct {
	invalid  bool
	launcher [sha256.Size]byte
}

func (cmd developerCommand) Register(app *laravel.Registrar) error {
	if cmd.invalid {
		return errors.New("flint: specify each Developer MCP option once with a nonempty value")
	}
	// Bind to the launcher's token before App.Run exports the project's .env.
	// Other commands, including command discovery, require no credential.
	cmd.launcher = sha256.Sum256([]byte(os.Getenv(developerTokenEnv)))
	app.Commands(&cmd)
	return nil
}

func (developerCommand) Name() string { return "flint:mcp-dev" }
func (developerCommand) Description() string {
	return "Describe permitted Flint declarations over local MCP stdio."
}
func (developerCommand) LongRunning() bool { return true }

func (cmd developerCommand) Run(ctx context.Context, c *console.Console) error {
	for _, ch := range config.From(ctx).Log.Channels {
		if ch.Name == "stdout" {
			return errors.New("flint: configure LOG_CHANNEL=stderr before starting Developer MCP")
		}
	}
	token := os.Getenv(developerTokenEnv)
	if token == "" || sha256.Sum256([]byte(token)) != cmd.launcher {
		return errors.New("flint: set FLINT_MCP_DEV_TOKEN in the developer process environment")
	}
	open, cancel := context.WithTimeout(ctx, timeout)
	session, err := ext.MCP(flint.From(ctx)).OpenDeveloper(open, token)
	cancel()
	if err != nil {
		return errors.New("flint: cannot open Developer MCP session")
	}
	log := slog.New(slog.NewTextHandler(c.Stderr(), nil))
	return serveDeveloper(ctx, session, log, stdioTransport(os.Stdin, os.Stdout))
}

func serveDeveloper(ctx context.Context, session developerReader, log *slog.Logger, transport mcp.Transport) error {
	run, cancel := context.WithCancel(ctx)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		select {
		case <-session.Done():
			cancel()
		case <-run.Done():
		}
	}()
	defer func() {
		cancel()
		<-stopped
	}()
	server := developerServer(run, session, log)
	if err := server.Run(run, transport); err != nil && ctx.Err() == nil {
		return errors.New("flint: Developer MCP session closed")
	}
	return ctx.Err()
}
