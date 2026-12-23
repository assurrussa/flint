package commands

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"text/template"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/assurrussa/flint/internal/panelweb"
)

// InstallConfig configures standalone or Artisan Flint panel scaffolding.
type InstallConfig struct {
	Client   string
	Auth     string
	BasePath string
	Dir      string
	Package  string
	UI       bool
	Force    bool
}

type installCommand struct {
	defaultClient string
	scaffoldFiles fs.FS
	cfg           InstallConfig
}

type installTemplateData struct {
	Package     string
	Client      string
	ClientConst string
	BasePath    string
	Independent bool
	CustomUI    bool
	UIDir       string
}

var installGoTemplate = template.Must(template.New("install-go").Parse(`package {{.Package}}

import (
{{if not .Independent}}	"context"
{{end}}{{if .CustomUI}}	"os"

	"go.laravel.com/vite"
{{end}}
	"github.com/assurrussa/flint"{{if .Independent}}
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"{{end}}{{if not .CustomUI}}
	flintassets "github.com/assurrussa/flint-assets/{{.Client}}"{{end}}
)

{{if .Independent -}}
// NewPanel assembles a Flint administrative panel with independent admin
// accounts, sessions, and built-in RBAC. Start HTTP servers with panel.Run(opts).
func NewPanel(modules ...flint.Module) *flint.Panel {
	base := append(flint.Shell(
		adminauth.Module(adminauth.Config{}),
		access.Module(access.Config{}),
	), modules...)
	return flint.New(flint.Config{
		Client:   flint.{{.ClientConst}},
		BasePath: {{printf "%q" .BasePath}},
{{if .CustomUI}}		ClientFS: os.DirFS({{printf "%q" (printf "%s/dist" .UIDir)}}),
		Vite:     vite.New({{printf "%q" .UIDir}}),
{{else}}		ClientFS: flintassets.FS(),
{{end}}	}, base...)
}
{{else -}}
// NewPanel assembles the Flint administrative panel for this Laravel Go application.
func NewPanel(authorize func(context.Context, flint.Principal) error, modules ...flint.Module) *flint.Panel {
	base := append(flint.Shell(), modules...)
	return flint.New(flint.Config{
		Client:    flint.{{.ClientConst}},
		BasePath:  {{printf "%q" .BasePath}},
{{if .CustomUI}}		ClientFS:  os.DirFS({{printf "%q" (printf "%s/dist" .UIDir)}}),
		Vite:      vite.New({{printf "%q" .UIDir}}),
{{else}}		ClientFS:  flintassets.FS(),
{{end}}		Authorize: authorize,
	}, base...)
}
{{end -}}
`))

// InstallCommand returns the flint:install onboarding command.
func InstallCommand(defaultClient panelweb.Client, scaffoldFiles fs.FS) laravel.Command {
	return &installCommand{defaultClient: string(defaultClient), scaffoldFiles: scaffoldFiles}
}

func (*installCommand) Name() string { return "flint:install" }

func (*installCommand) Description() string {
	return "Scaffold a Flint panel entry file and optional Vite + npm UI workspace."
}

func (c *installCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.cfg.Client, "client", "", "UI stack: react or vue (defaults to configured panel client)")
	flags.StringVar(&c.cfg.Auth, "auth", authHost, "Authentication mode: host or independent")
	flags.StringVar(&c.cfg.BasePath, "base-path", panelweb.PanelPath, "Panel mount path prefix")
	flags.StringVar(&c.cfg.Dir, "dir", "internal/panel", "Output directory for panel.go")
	flags.StringVar(&c.cfg.Package, "pkg", "", "Go package name (defaults to directory basename)")
	flags.BoolVar(&c.cfg.UI, "ui", false, "Also prepare flint-ui/<client> for custom pages, fields, cells, widgets and Vite HMR")
	flags.BoolVar(&c.cfg.Force, "force", false, "Overwrite existing generated files")
}

func (c *installCommand) Run(ctx context.Context, output *console.Console) error {
	cfg := c.cfg
	if strings.TrimSpace(cfg.Client) == "" {
		cfg.Client = c.defaultClient
	}
	lines, err := RunInstall(ctx, cfg, c.scaffoldFiles)
	if err != nil {
		return err
	}
	for _, line := range lines {
		output.Line(line)
	}
	return nil
}

// RunInstall materializes a starter panel.go file and optional UI workspace.
// It is shared between the standalone cmd/flint CLI and Artisan flint:install.
func RunInstall(ctx context.Context, cfg InstallConfig, scaffoldFiles fs.FS) ([]string, error) {
	client, err := resolveClient(cfg.Client, ClientReact)
	if err != nil {
		return nil, err
	}
	authMode := strings.ToLower(strings.TrimSpace(cfg.Auth))
	if authMode == "" {
		authMode = authHost
	}
	if authMode != authHost && authMode != "independent" {
		return nil, fmt.Errorf("flint: --auth must be host or independent (got %q)", cfg.Auth)
	}
	basePath := strings.TrimSpace(cfg.BasePath)
	if basePath == "" {
		basePath = panelweb.PanelPath
	}
	if !strings.HasPrefix(basePath, "/") {
		return nil, fmt.Errorf("flint: --base-path %q must start with '/'", basePath)
	}
	dir := strings.TrimSpace(cfg.Dir)
	if dir == "" {
		dir = "internal/panel"
	}
	pkg, err := resolvePackageName(dir, cfg.Package)
	if err != nil {
		return nil, err
	}

	clientConst := "React"
	if client == ClientVue {
		clientConst = "Vue"
	}
	uiDir := path.Join(scaffoldDirectory, client)
	independent := authMode == "independent"
	data := installTemplateData{
		Package:     pkg,
		Client:      client,
		ClientConst: clientConst,
		BasePath:    basePath,
		Independent: independent,
		CustomUI:    cfg.UI,
		UIDir:       uiDir,
	}

	var buf bytes.Buffer
	if err := installGoTemplate.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("flint: render panel template: %w", err)
	}

	var lines []string
	target := generatedFile{dir: dir, name: "panel.go", data: buf.Bytes()}
	panelExists := false
	if _, statErr := os.Stat(filepath.FromSlash(target.path())); statErr == nil {
		panelExists = true
	}

	if cfg.UI && panelExists && !cfg.Force {
		lines = append(lines, "Kept existing "+target.path()+" (pass --force to overwrite).")
	} else {
		if err := writeGeneratedFiles(cfg.Force, target); err != nil {
			if errors.Is(err, fs.ErrExist) {
				return nil, fmt.Errorf("%w (pass --force to overwrite)", err)
			}
			return nil, err
		}
		lines = append(lines, "Created "+target.path())
	}

	if cfg.UI {
		if err := PrepareUI(ctx, panelweb.Client(client), scaffoldFiles); err != nil {
			return nil, err
		}
		lines = append(lines,
			"Prepared "+uiDir+".",
			"Next steps:",
			"  1. cd "+uiDir+" && npm install",
		)
		if independent {
			lines = append(lines,
				"  2. Start the app with "+pkg+".NewPanel().Run(options) so Access and IndependentAuth runtimes boot",
				"  3. Bootstrap DB & first owner: DATABASE_URL=sqlite:./panel.sqlite go run . migrate && "+
					"go run . flint:admin:create owner@example.com",
				"  4. Local HMR: APP_ENV=local go run . serve  &  npm --prefix "+uiDir+" run dev",
				"  5. Production build: npm --prefix "+uiDir+" run build",
				"  6. Verify wiring: go run . flint:doctor",
			)
		} else {
			lines = append(lines,
				"  2. Register "+pkg+".NewPanel(authorize) in laravel.Options.Packages",
				"  3. Local HMR: APP_ENV=local go run . serve  &  npm --prefix "+uiDir+" run dev",
				"  4. Production build: npm --prefix "+uiDir+" run build",
				"  5. Verify wiring: go run . flint:doctor",
			)
		}
		return lines, nil
	}

	lines = append(lines,
		"Next steps:",
		"  1. go get github.com/assurrussa/flint-assets@"+assetsModuleTag(currentFlintVersion()),
	)
	if independent {
		lines = append(lines,
			"  2. Start the app with "+pkg+".NewPanel().Run(options) so Access and IndependentAuth runtimes boot",
			"  3. Quick SQLite start: DATABASE_URL=sqlite:./panel.sqlite go run . migrate && "+
				"go run . flint:admin:create owner@example.com && go run . serve",
		)
	} else {
		lines = append(lines,
			"  2. Register "+pkg+".NewPanel(authorize) in laravel.Options.Packages",
			"  3. Quick SQLite start: DATABASE_URL=sqlite:./panel.sqlite go run . migrate && go run . serve",
		)
	}
	lines = append(lines, "  4. Verify wiring: go run . flint:doctor")
	return lines, nil
}
