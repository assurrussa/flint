package commands

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"text/template"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/assurrussa/flint/internal/panelweb"
)

type installCommand struct {
	defaultClient string
	scaffoldFiles fs.FS
	client        string
	basePath      string
	dir           string
	pkg           string
	ui            bool
	force         bool
}

type installTemplateData struct {
	Package     string
	Client      string
	ClientConst string
	BasePath    string
	CustomUI    bool
	UIDir       string
}

var installGoTemplate = template.Must(template.New("install-go").Parse(`package {{.Package}}

import (
	"context"
{{if .CustomUI}}	"os"

	"go.laravel.com/vite"
{{end}}
	"github.com/assurrussa/flint"{{if not .CustomUI}}
	flintassets "github.com/assurrussa/flint-assets/{{.Client}}"{{end}}
)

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
	flags.StringVar(&c.client, "client", "", "UI stack: react or vue (defaults to configured panel client)")
	flags.StringVar(&c.basePath, "base-path", panelweb.PanelPath, "Panel mount path prefix")
	flags.StringVar(&c.dir, "dir", "internal/panel", "Output directory for panel.go")
	flags.StringVar(&c.pkg, "pkg", "", "Go package name (defaults to directory basename)")
	flags.BoolVar(&c.ui, "ui", false, "Also prepare flint-ui/<client> for custom pages, fields, widgets and Vite HMR")
	flags.BoolVar(&c.force, "force", false, "Overwrite existing generated files")
}

func (c *installCommand) Run(ctx context.Context, output *console.Console) error {
	client, err := resolveClient(c.client, c.defaultClient)
	if err != nil {
		return err
	}
	basePath := strings.TrimSpace(c.basePath)
	if basePath == "" {
		basePath = panelweb.PanelPath
	}
	if !strings.HasPrefix(basePath, "/") {
		return fmt.Errorf("flint: --base-path %q must start with '/'", basePath)
	}
	pkg, err := resolvePackageName(c.dir, c.pkg)
	if err != nil {
		return err
	}

	clientConst := "React"
	if client == ClientVue {
		clientConst = "Vue"
	}
	uiDir := path.Join(scaffoldDirectory, client)
	data := installTemplateData{
		Package:     pkg,
		Client:      client,
		ClientConst: clientConst,
		BasePath:    basePath,
		CustomUI:    c.ui,
		UIDir:       uiDir,
	}

	var buf bytes.Buffer
	if err := installGoTemplate.Execute(&buf, data); err != nil {
		return fmt.Errorf("flint: render panel template: %w", err)
	}
	target := generatedFile{dir: c.dir, name: "panel.go", data: buf.Bytes()}
	if err := writeGeneratedFiles(c.force, target); err != nil {
		return err
	}
	output.Line("Created " + target.path())

	if c.ui {
		if err := PrepareUI(ctx, panelweb.Client(client), c.scaffoldFiles); err != nil {
			return err
		}
		output.Line("Prepared " + uiDir + ".")
		output.Line("Next steps:")
		output.Line("  1. cd " + uiDir + " && npm install")
		output.Line("  2. Local HMR: APP_ENV=local go run . serve  &  npm --prefix " + uiDir + " run dev")
		output.Line("  3. Production build: npm --prefix " + uiDir + " run build")
		output.Line("  4. Verify wiring: go run . flint:doctor")
		return nil
	}

	output.Line("Next steps:")
	output.Line("  1. go get github.com/assurrussa/flint-assets@latest")
	output.Line("  2. Register " + pkg + ".NewPanel(authorize) in laravel.Options.Packages")
	output.Line("  3. Quick SQLite start: DATABASE_URL=sqlite:./panel.sqlite go run . migrate && go run . serve")
	output.Line("  4. Verify wiring: go run . flint:doctor")
	return nil
}
