package commands

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"strings"
	"text/template"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/assurrussa/flint/internal/identifier"
)

type makeGridCommand struct {
	hasAccess bool
	auth      string
	dir       string
	pkg       string
	route     string
	force     bool
}

type gridTemplateData struct {
	componentAccess
	Package   string
	FuncName  string
	ModuleID  string
	Title     string
	RoutePath string
}

var gridGoTemplate = template.Must(template.New("grid-go").Parse(`package {{.Package}}

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/form"{{if .Host}}
	"github.com/assurrussa/flint/resource"{{end}}
)

// {{.FuncName}} declares the {{.Title}} standalone DataGrid module (without CRUD).
func {{.FuncName}}({{if .Host}}authorize func(*web.Request) error{{end}}) flint.Module {
{{if .Host}}	if authorize == nil {
		authorize = func(*web.Request) error { return resource.ErrForbidden }
	}
{{else if not .Permission}}	// All admitted panel members can view this grid.
{{end}}	route := flint.GetGrid({{printf "%q" .RoutePath}}, web.Handler(func(r *web.Request) *web.Response {
		grid := flint.Grid{
			Title:      {{printf "%q" .Title}},
			Searchable: true,
			PageSizes:  []int{25, 50, 100},
			Filters: []form.Field{
				form.Select(
					"status",
					"Status",
					form.Choice{Value: "", Label: "All"},
					form.Choice{Value: "active", Label: "Active"},
				),
			},
			Columns: []flint.GridColumn{
				{Key: "name", Label: "Name", Sortable: true},
				{Key: "status", Label: "Status", Sortable: true},
			},
			Rows: []flint.GridRow{},
		}
		if err := grid.ReadQuery(r, {{printf "%q" .RoutePath}}); err != nil {
			return web.Fail(err)
		}
		return flint.RenderGrid(r, grid)
	})).Menu({{printf "%q" .ModuleID}}, {{printf "%q" .Title}})
{{if .Host}}	route = route.Policy(authorize)
{{else if .Permission}}	route = route.Can({{printf "%q" .Permission}})
{{end}}

	return flint.Module{
		ID:     {{printf "%q" .ModuleID}},
		Routes: []flint.Route{route},
	}
}
`))

// MakeGridCommand returns the flint:make:grid Artisan command.
func MakeGridCommand(hasAccess bool) laravel.Command {
	return &makeGridCommand{hasAccess: hasAccess}
}

func (*makeGridCommand) Name() string { return "flint:make:grid" }

func (*makeGridCommand) Description() string {
	return "Generate a standalone Flint DataGrid screen without CRUD registration."
}

func (*makeGridCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{
		Name:        argName,
		Description: "Grid name (for example Orders or Reports/Sales).",
		Required:    true,
	}}
}

func (c *makeGridCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.dir, "dir", "internal/panel/grids", "Output directory for the Go file")
	flags.StringVar(&c.pkg, "pkg", "", "Go package name (defaults to directory basename)")
	flags.StringVar(&c.auth, "auth", "panel", "Authorization policy: host, rbac or panel")
	flags.StringVar(&c.route, "route", "", "Panel-relative route path (defaults to /<name>)")
	flags.BoolVar(&c.force, "force", false, "Overwrite existing files")
}

func (c *makeGridCommand) Run(_ context.Context, output *console.Console) error {
	entity, err := parseEntityName(output.Args[0])
	if err != nil {
		return err
	}
	pkg, err := resolvePackageName(c.dir, c.pkg)
	if err != nil {
		return err
	}
	access, err := resolveComponentAccess(c.auth, "app.grid."+entity.Kebab+".view", c.hasAccess)
	if err != nil {
		return err
	}
	routePath := strings.TrimSpace(c.route)
	if routePath == "" {
		routePath = entity.RoutePath
	}
	if !strings.HasPrefix(routePath, "/") {
		return fmt.Errorf("flint: --route %q must start with '/'", routePath)
	}
	moduleID := entity.ModuleID + ".grid"
	if !identifier.Module.MatchString(moduleID) {
		return fmt.Errorf("flint: invalid generated module ID %q", moduleID)
	}

	data := gridTemplateData{
		componentAccess: access,
		Package:         pkg,
		FuncName:        entity.Pascal + "GridModule",
		ModuleID:        moduleID,
		Title:           entity.Title,
		RoutePath:       routePath,
	}
	var buf bytes.Buffer
	if err := gridGoTemplate.Execute(&buf, data); err != nil {
		return fmt.Errorf("flint: render grid template: %w", err)
	}
	file := generatedFile{dir: c.dir, name: goSourceName(entity.Snake + "_grid"), data: buf.Bytes()}
	if err := writeGeneratedFiles(c.force, file); err != nil {
		return err
	}
	output.Line("Created " + file.path())
	output.Line("Register " + access.registration(pkg, data.FuncName) + " in flint.New(cfg, ...).")
	access.guidance(output)
	return nil
}
