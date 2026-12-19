package commands

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strconv"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/internal/panelweb"
)

const scaffoldDirectory = "flint-ui"

// PrepareCommand creates the scaffold command for the embedded SDK.
func PrepareCommand(client panelweb.Client, files fs.FS) laravel.Command {
	return &prepareCommand{client: client, files: files}
}

type prepareCommand struct {
	files  fs.FS
	client panelweb.Client
}

func (*prepareCommand) Name() string { return "flint:prepare-ui" }

func (*prepareCommand) Description() string {
	return "Prepare a Flint client build for custom fields, pages and shell components."
}

func (c *prepareCommand) Run(ctx context.Context, output *console.Console) error {
	if err := PrepareUI(ctx, c.client, c.files); err != nil {
		return err
	}

	output.Line("Prepared " + path.Join(scaffoldDirectory, string(c.client)) + ".")
	output.Line("If the SDK changed, match its Vite peer and run npm install --package-lock-only ./flint-sdk.tgz.")
	output.Line("Run npm ci and npm run build in the client directory.")

	return nil
}

// PrepareUI materializes the SDK and a Vite scaffold under flint-ui/<client>.
// It can run before Laravel starts, including while a custom bundle is absent.
func PrepareUI(ctx context.Context, client panelweb.Client, browserFiles fs.FS) error {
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

	template := clientbundle.MustSub(browserFiles, "ui/scaffold/"+string(client))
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

	return replaceSDK(target, client, browserFiles)
}

func writeScaffoldFile(target *os.Root, template fs.FS, name string) error {
	data, err := fs.ReadFile(template, name)
	if err != nil {
		return err
	}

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

func replaceSDK(target *os.Root, client panelweb.Client, browserFiles fs.FS) error {
	const sdkFilename = "flint-sdk.tgz"
	archive, err := fs.ReadFile(browserFiles, path.Join("ui/sdk", "flint-"+string(client)+".tgz"))
	if err != nil {
		return err
	}

	if current, err := target.ReadFile(sdkFilename); err == nil && bytes.Equal(current, archive) {
		return nil
	}

	tempName := ".flint-sdk-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	file, err := target.OpenFile(tempName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}

	defer func() { _ = target.Remove(tempName) }()

	_, writeErr := file.Write(archive)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}

	if err := target.Rename(tempName, sdkFilename); err != nil {
		return fmt.Errorf("replace Flint SDK: %w", err)
	}

	return nil
}
