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

type makeFormCommand struct {
	hasAccess bool
	auth      string
	dir       string
	pkg       string
	route     string
	force     bool
}

type formTemplateData struct {
	componentAccess
	Package   string
	FuncName  string
	InputType string
	ModuleID  string
	Title     string
	RoutePath string
}

var formGoTemplate = template.Must(template.New("form-go").Parse(`package {{.Package}}

import (
	"encoding/json"
	"net/http"

	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/form"{{if .Host}}
	"github.com/assurrussa/flint/resource"{{end}}
)

// {{.InputType}} decodes the JSON payload submitted by the {{.Title}} form.
type {{.InputType}} struct {
	Title string ` + "`json:\"title\"`" + `
	Notes string ` + "`json:\"notes\"`" + `
}

// {{.FuncName}} declares the {{.Title}} standalone Form module.
func {{.FuncName}}({{if .Host}}authorize func(*web.Request) error{{end}}) flint.Module {
{{if .Host}}	if authorize == nil {
		authorize = func(*web.Request) error { return resource.ErrForbidden }
	}
{{else if not .Permission}}	// All admitted panel members can view and submit this form.
{{end}}	show := flint.GetForm({{printf "%q" .RoutePath}}, web.Handler(func(r *web.Request) *web.Response {
		return flint.RenderForm(r, http.MethodPost, {{printf "%q" .RoutePath}}, form.Form{
			Title:  {{printf "%q" .Title}},
			Submit: "Save",
			Fields: []form.Field{
				form.Text("title", "Title"),
				form.Textarea("notes", "Notes"),
			},
			Values: map[string]any{"title": "", "notes": ""},
		})
	})).Menu({{printf "%q" .ModuleID}}, {{printf "%q" .Title}})

	submit := flint.Post({{printf "%q" .RoutePath}}, web.Handler(func(r *web.Request) *web.Response {
		var input {{.InputType}}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			return web.Abort(http.StatusBadRequest)
		}
		if input.Title == "" {
			return web.JSON(map[string]any{
				"errors": map[string]string{"title": "Title is required."},
			}).WithStatus(http.StatusUnprocessableEntity)
		}
		return web.JSON(map[string]any{"ok": true})
	}))
{{if .Host}}	show = show.Policy(authorize)
	submit = submit.Policy(authorize)
{{else if .Permission}}	show = show.Can({{printf "%q" .Permission}})
	submit = submit.Can({{printf "%q" .Permission}})
{{end}}

	return flint.Module{
		ID:     {{printf "%q" .ModuleID}},
		Routes: []flint.Route{show, submit},
	}
}
`))

// MakeFormCommand returns the flint:make:form Artisan command.
func MakeFormCommand(hasAccess bool) laravel.Command {
	return &makeFormCommand{hasAccess: hasAccess}
}

func (*makeFormCommand) Name() string { return "flint:make:form" }

func (*makeFormCommand) Description() string {
	return "Generate a standalone Flint Form screen and JSON submit handler."
}

func (*makeFormCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{
		Name:        argName,
		Description: "Form name (for example InvitePartner or Billing/Settings).",
		Required:    true,
	}}
}

func (c *makeFormCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.dir, "dir", "internal/panel/forms", "Output directory for the Go file")
	flags.StringVar(&c.pkg, "pkg", "", "Go package name (defaults to directory basename)")
	flags.StringVar(&c.auth, "auth", "panel", "Authorization policy: host, rbac or panel")
	flags.StringVar(&c.route, "route", "", "Panel-relative route path (defaults to /<name>)")
	flags.BoolVar(&c.force, "force", false, "Overwrite existing files")
}

func (c *makeFormCommand) Run(_ context.Context, output *console.Console) error {
	entity, err := parseEntityName(output.Args[0])
	if err != nil {
		return err
	}
	pkg, err := resolvePackageName(c.dir, c.pkg)
	if err != nil {
		return err
	}
	access, err := resolveComponentAccess(c.auth, "app.form."+entity.Kebab+".submit", c.hasAccess)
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
	moduleID := entity.ModuleID + ".form"
	if !identifier.Module.MatchString(moduleID) {
		return fmt.Errorf("flint: invalid generated module ID %q", moduleID)
	}

	data := formTemplateData{
		componentAccess: access,
		Package:         pkg,
		FuncName:        entity.Pascal + "FormModule",
		InputType:       entity.Pascal + "Input",
		ModuleID:        moduleID,
		Title:           entity.Title,
		RoutePath:       routePath,
	}
	var buf bytes.Buffer
	if err := formGoTemplate.Execute(&buf, data); err != nil {
		return fmt.Errorf("flint: render form template: %w", err)
	}
	file := generatedFile{dir: c.dir, name: goSourceName(entity.Snake + "_form"), data: buf.Bytes()}
	if err := writeGeneratedFiles(c.force, file); err != nil {
		return err
	}
	output.Line("Created " + file.path())
	output.Line("Register " + access.registration(pkg, data.FuncName) + " in flint.New(cfg, ...).")
	access.guidance(output)
	return nil
}
