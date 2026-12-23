package flint

import (
	"context"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"go.laravel.com/config"

	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/internal/commands"
)

type (
	clientBundle = clientbundle.Bundle

	// InstallOptions configures standalone Flint panel scaffolding via [Install] or cmd/flint.
	InstallOptions struct {
		Client   Client
		Auth     string
		BasePath string
		Dir      string
		Package  string
		UI       bool
		Force    bool
	}
)

//go:embed views/app.html
var embeddedViews embed.FS

var panelViews = clientbundle.MustSub(embeddedViews, "views")

//go:embed ui/scaffold/*/*.json ui/scaffold/*/*.ts
var scaffoldFiles embed.FS

//go:embed ui/src/native/csrf-native.js ui/src/native/csrf-worker.js ui/src/native/session-history.js
var nativeFormScripts embed.FS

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

// localClientFS locates a locally built ui/dist/<client> directory in a Flint
// source checkout or via FLINT_UI_DIST. External Go consumers import
// github.com/assurrussa/flint-assets/{react,vue} or pass their own ClientFS.
func localClientFS(client Client) (fs.FS, bool) {
	if !clientbundle.Supported(client) {
		return nil, false
	}
	if root := strings.TrimSpace(os.Getenv("FLINT_UI_DIST")); root != "" {
		dir := filepath.Join(root, string(client))
		if hasClientManifest(dir) {
			return os.DirFS(dir), true
		}
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return nil, false
	}
	dir := filepath.Join(filepath.Dir(file), "ui", "dist", string(client))
	if hasClientManifest(dir) {
		return os.DirFS(dir), true
	}
	return nil, false
}

func hasClientManifest(dir string) bool {
	info, err := fs.Stat(os.DirFS(dir), "flint-manifest.json")
	return err == nil && info.Mode().IsRegular()
}

func (p *Panel) loadClientBundle(env config.Environment) (clientBundle, error) {
	hot := false
	if env == config.Local && p.config.Vite != nil {
		_, hot = p.config.Vite.HotURL()
	}

	files := p.config.ClientFS
	if files == nil {
		if local, ok := localClientFS(p.config.Client); ok {
			files = local
		}
	}
	if files == nil {
		if hot {
			return clientbundle.Dev(p.config.Client), nil
		}
		return clientBundle{}, fmt.Errorf(
			"flint: no client assets configured for %q; set Config.ClientFS to github.com/assurrussa/flint-assets/%s.FS() "+
				"or os.DirFS(\"flint-ui/%s/dist\")",
			p.config.Client, p.config.Client, p.config.Client,
		)
	}

	bundle, err := clientbundle.Load(p.config.Client, files)
	if err != nil {
		if hot {
			return clientbundle.Dev(p.config.Client), nil
		}
		return clientBundle{}, err
	}
	if hot {
		bundle.DevHMR = true
	}
	return bundle, nil
}

// viteDevTags renders Vite HMR script/style tags strictly when Config.Vite is set,
// the application environment is config.Local, and the dev server hot file is active.
// Outside APP_ENV=local it always returns empty HTML (fail-closed).
func (h *panelHandler) viteDevTags(ctx context.Context) (template.HTML, error) {
	if h.config.Vite == nil {
		return "", nil
	}
	cfg, ok := safeAppConfig(ctx)
	if !ok || cfg.App.Env != config.Local {
		return "", nil
	}
	if _, running := h.config.Vite.HotURL(); !running {
		return "", nil
	}
	entries := h.config.ViteEntries
	if len(entries) == 0 {
		entries = []string{"app.ts"}
	}
	tags, err := h.config.Vite.Tags(ctx, entries...)
	if err != nil {
		return "", err
	}
	if h.config.Client == React {
		if refresh := h.config.Vite.ReactRefresh(ctx); refresh != "" {
			tags = refresh + "\n" + tags
		}
	}
	return tags, nil
}

func safeAppConfig(ctx context.Context) (cfg *config.Config, ok bool) {
	defer func() {
		if recover() != nil {
			cfg, ok = nil, false
		}
	}()
	return config.From(ctx), true
}
