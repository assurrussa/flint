package commands

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"
	"text/template"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/assurrussa/flint/internal/identifier"
	"github.com/assurrussa/flint/internal/rbac"
)

type makeModuleCommand struct {
	hasAccess bool
	dir       string
	pkg       string
	id        string
	kind      string
	auth      string
	force     bool
}

type moduleTemplateData struct {
	Package    string
	FuncName   string
	ModuleID   string
	Permission string
	RoutePath  string
	Title      string
	HostAuth   bool
}

const resourceModuleKind = "resources"

var resourceModuleGoTemplate = template.Must(template.New("resource-module").Parse(`package {{.Package}}

import (
	"slices"

	"github.com/assurrussa/flint"
)

// {{.FuncName}} contributes resources to the panel's existing CRUD module.
func {{.FuncName}}(resources ...flint.Registration) flint.Module {
	return flint.Module{
		ID:        {{printf "%q" .ModuleID}},
		Resources: slices.Clone(resources),
	}
}
`))

var moduleGoTemplate = template.Must(template.New("module").Parse(`package {{.Package}}

import (
	"net/http"

	"go.laravel.com/web"

	"github.com/assurrussa/flint"{{if .HostAuth}}
	"github.com/assurrussa/flint/resource"{{end}}
)

{{if .HostAuth -}}
// {{.FuncName}} uses the application's policy for both navigation and the route.
func {{.FuncName}}(authorize func(*web.Request) error) flint.Module {
	if authorize == nil {
		authorize = func(*web.Request) error { return resource.ErrForbidden }
	}
{{else -}}
// {{.FuncName}} returns a self-contained Flint module contributing routes, navigation and permissions.
func {{.FuncName}}() flint.Module {
{{end}}	const id = {{printf "%q" .ModuleID}}
	return flint.Module{
{{if .HostAuth}}		ID: id,
{{else}}		ID:          id,
		Permissions: []string{{printf "{%q}" .Permission}},
{{end}}		Routes: []flint.Route{(flint.Route{
			Method:     http.MethodGet,
			Path:       {{printf "%q" .RoutePath}},
			Page:       flint.InfoPage,
{{if .HostAuth}}			Authorize:  authorize,
{{else}}			Permission: {{printf "%q" .Permission}},
{{end}}			Handler: func(r *web.Request) *web.Response {
				return flint.Info(r, {{printf "%q" .Title}}, "Module ready. Add Resources, Widgets, SearchProviders, or custom pages here.")
			},
		}).WithNavigation(flint.Navigation{
			ID:    id,
			Title: {{printf "%q" .Title}},
		})},
	}
}
`))

// MakeModuleCommand returns the flint:make:module Artisan command.
func MakeModuleCommand(hasAccess bool) laravel.Command {
	return &makeModuleCommand{hasAccess: hasAccess}
}

func (*makeModuleCommand) Name() string { return "flint:make:module" }

func (*makeModuleCommand) Description() string {
	return "Generate a decentralized Flint module skeleton."
}

func (*makeModuleCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{
		Name:        argName,
		Description: "Module name (for example Billing or InventorySync).",
		Required:    true,
	}}
}

func (c *makeModuleCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.dir, "dir", "internal/panel/modules", "Output directory for the Go file")
	flags.StringVar(&c.pkg, "pkg", "", "Go package name (defaults to directory basename)")
	flags.StringVar(&c.id, "id", "", "Module ID (defaults to app.<name>)")
	flags.StringVar(&c.kind, "kind", "page", "Module kind: page or resources")
	c.auth = ""
	flags.Func("auth", "Page authorization source: rbac (default) or host", func(mode string) error {
		if mode != authRBAC && mode != authHost {
			return fmt.Errorf("flint: invalid --auth %q (expected rbac or host)", mode)
		}
		c.auth = mode
		return nil
	})
	flags.BoolVar(&c.force, "force", false, "Overwrite existing files")
}

func (c *makeModuleCommand) Run(_ context.Context, output *console.Console) error {
	entity, err := parseEntityName(output.Args[0])
	if err != nil {
		return err
	}
	pkg, err := resolvePackageName(c.dir, c.pkg)
	if err != nil {
		return err
	}

	id := strings.TrimSpace(c.id)
	if id == "" {
		id = entity.ModuleID
	}
	tpl := moduleGoTemplate
	switch c.kind {
	case "page":
		if c.auth == "" {
			c.auth = authRBAC
		}
	case resourceModuleKind:
		if c.auth != "" {
			return errors.New("flint: --kind=resources uses each resource's policy and cannot be combined with --auth")
		}
		tpl = resourceModuleGoTemplate
	default:
		return fmt.Errorf("flint: invalid --kind %q (expected page or resources)", c.kind)
	}
	if !identifier.Module.MatchString(id) || strings.HasPrefix(id, "flint.") ||
		c.auth == authRBAC && !rbac.ValidPermission(id+".view") {
		return fmt.Errorf("flint: invalid or reserved module ID %q", id)
	}

	data := moduleTemplateData{
		Package:    pkg,
		FuncName:   entity.Pascal + "Module",
		ModuleID:   id,
		Permission: id + ".view",
		RoutePath:  entity.RoutePath,
		Title:      entity.Title,
		HostAuth:   c.auth == authHost,
	}

	var buf bytes.Buffer
	if err := tpl.Execute(&buf, data); err != nil {
		return fmt.Errorf("flint: render module template: %w", err)
	}
	file := generatedFile{c.dir, goSourceName(entity.Snake), buf.Bytes()}
	if err := writeGeneratedFiles(c.force, file); err != nil {
		return err
	}

	output.Line("Created " + file.path())
	if c.kind == resourceModuleKind {
		output.Line(fmt.Sprintf("Append %s.%s(items) to flint.StandardModules(), which already includes CRUD.", pkg, data.FuncName))
		return nil
	}
	if data.HostAuth {
		output.Line(fmt.Sprintf("Register %s.%s(authorize) in flint.New with your application's route policy.", pkg, data.FuncName))
		return nil
	}
	if !c.hasAccess {
		output.Line("This panel has no Access module. For an application policy, generate with --auth=host before registration.")
	}
	output.Line(fmt.Sprintf(
		"Register %s.%s() alongside flint.Access(...) in flint.New and grant %q to the intended roles.",
		pkg, data.FuncName, data.Permission,
	))
	return nil
}
