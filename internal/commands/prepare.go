package commands

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/internal/panelweb"
)

const scaffoldDirectory = "flint-ui"

// PrepareCommand creates the scaffold command for custom Flint client builds.
func PrepareCommand(client panelweb.Client, files fs.FS) laravel.Command {
	return &prepareCommand{client: client, files: files}
}

type prepareCommand struct {
	files  fs.FS
	client panelweb.Client
}

func (*prepareCommand) Name() string { return "flint:prepare-ui" }

func (*prepareCommand) Description() string {
	return "Prepare a Flint client build for custom fields, pages, widgets and shell components."
}

func (c *prepareCommand) Run(ctx context.Context, output *console.Console) error {
	if err := PrepareUI(ctx, c.client, c.files); err != nil {
		return err
	}

	dir := path.Join(scaffoldDirectory, string(c.client))
	output.Line("Prepared " + dir + ".")
	output.Line("Run `npm install` in " + dir + ", then `npm run dev` (local Vite HMR) or `npm run build` (production dist/).")

	return nil
}

// PrepareUI materializes a Vite + npm SDK scaffold under flint-ui/<client>.
// It can run before Laravel starts, including while a custom bundle is absent.
func PrepareUI(ctx context.Context, client panelweb.Client, scaffoldFiles fs.FS) error {
	if client == "" {
		client = panelweb.React
	}

	if !clientbundle.Supported(client) {
		return fmt.Errorf("flint: unknown client %q", client)
	}

	root, err := os.OpenRoot(".")
	if err != nil {
		return err
	}
	defer root.Close()

	if err := root.Mkdir(scaffoldDirectory, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}

	targetPath := path.Join(scaffoldDirectory, string(client))
	if err := root.Mkdir(targetPath, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}

	target, err := root.OpenRoot(targetPath)
	if err != nil {
		return err
	}
	defer target.Close()

	template := clientbundle.MustSub(scaffoldFiles, "ui/scaffold/"+string(client))
	entries, err := fs.ReadDir(template, ".")
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}

		if err := writeScaffoldFile(target, template, entry.Name()); err != nil {
			return err
		}
	}

	return writeScaffoldBytes(target, ".gitignore", []byte(scaffoldGitignore))
}

const scaffoldGitignore = "node_modules/\ndist/\nhot\n.flint-typecheck-*.json\n"

var scaffoldSDKDepPattern = regexp.MustCompile(`(?m)("@assurrussa/flint-(?:react|vue)"\s*:\s*)"[^"]*"`)

func writeScaffoldFile(target *os.Root, template fs.FS, name string) error {
	data, err := fs.ReadFile(template, name)
	if err != nil {
		return err
	}
	if name == "package.json" {
		data = rewriteScaffoldPackageJSON(data, sdkDependencySpec(currentFlintVersion()))
	}

	return writeScaffoldBytes(target, name, data)
}

func rewriteScaffoldPackageJSON(data []byte, spec string) []byte {
	escaped := strings.ReplaceAll(spec, "$", "$$")
	return scaffoldSDKDepPattern.ReplaceAll(data, []byte(`${1}"`+escaped+`"`))
}

func writeScaffoldBytes(target *os.Root, name string, data []byte) error {
	file, err := target.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}

	if err != nil {
		return err
	}

	_, writeErr := file.Write(data)

	return errors.Join(writeErr, file.Close())
}
