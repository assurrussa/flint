// Command flint scaffolds a Flint panel entry file and custom UI workspace
// before the host application has registered Flint in main.go.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	_ "github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/commands"
	"github.com/assurrussa/flint/internal/panelweb"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	if err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			_, _ = fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		printUsage(stderr)
		return flag.ErrHelp
	}
	switch args[0] {
	case "install":
		return runInstall(ctx, args[1:], stdout, stderr)
	case "prepare-ui":
		return runPrepareUI(ctx, args[1:], stdout, stderr)
	case "-h", "--help", "help":
		printUsage(stdout)
		return nil
	default:
		printUsage(stderr)
		return fmt.Errorf("flint: unknown command %q (expected install or prepare-ui)", args[0])
	}
}

func runInstall(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("flint install", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var opts commands.InstallConfig
	var client string
	fs.StringVar(&client, "client", string(panelweb.React), "UI stack: react or vue")
	fs.StringVar(&opts.Auth, "auth", "host", "Authentication mode: host or independent")
	fs.StringVar(&opts.BasePath, "base-path", "/admin", "Panel mount path prefix")
	fs.StringVar(&opts.Dir, "dir", "internal/panel", "Output directory for panel.go")
	fs.StringVar(&opts.Package, "pkg", "", "Go package name (defaults to directory basename)")
	fs.BoolVar(&opts.UI, "ui", false, "Also prepare flint-ui/<client> for custom pages, fields, cells, widgets and Vite HMR")
	fs.BoolVar(&opts.Force, "force", false, "Overwrite existing generated files")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("flint install: unexpected argument %q", fs.Arg(0))
	}
	opts.Client = client
	lines, err := commands.InstallDefault(ctx, opts)
	if err != nil {
		return err
	}
	for _, line := range lines {
		_, _ = fmt.Fprintln(stdout, line)
	}
	return nil
}

func runPrepareUI(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("flint prepare-ui", flag.ContinueOnError)
	fs.SetOutput(stderr)
	client := fs.String("client", string(panelweb.React), "UI stack: react or vue")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("flint prepare-ui: unexpected argument %q", fs.Arg(0))
	}
	if err := commands.PrepareUIDefault(ctx, panelweb.Client(*client)); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "Prepared flint-ui/%s.\n", *client)
	return nil
}

func printUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage:")
	_, _ = fmt.Fprintln(w, "  go run github.com/assurrussa/flint/cmd/flint install "+
		"[--client=react|vue] [--auth=host|independent] [--base-path=/admin] [--dir=internal/panel] [--ui] [--force]")
	_, _ = fmt.Fprintln(w, "  go run github.com/assurrussa/flint/cmd/flint prepare-ui [--client=react|vue]")
}
