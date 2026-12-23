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
)

type makeActionCommand struct {
	dir       string
	pkg       string
	modelType string
	withForm  bool
	danger    bool
	force     bool
}

type actionTemplateData struct {
	Package   string
	FuncName  string
	InputType string
	ModelType string
	Key       string
	Label     string
	WithForm  bool
	Danger    bool
}

var actionGoTemplate = template.Must(template.New("action-go").Parse(`package {{.Package}}

import (
	"context"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"{{if .WithForm}}
	"github.com/assurrussa/flint/resource/fields"{{end}}
)
{{if .WithForm}}
// {{.InputType}} captures operator inputs for the {{.Label}} action.
type {{.InputType}} struct {
	Reason string
}
{{end}}
// {{.FuncName}} declares the {{.Label}} record action for flint.Resource[YourModel].Actions.
func {{.FuncName}}[T any](
	authorize func(context.Context, T) error,
	handle func(context.Context, T{{if .WithForm}}, {{.InputType}}{{end}}) (map[string]any, error),
) flint.RecordAction[T] {
	if authorize == nil {
		authorize = func(context.Context, T) error { return resource.ErrForbidden }
	}
	action := flint.{{if .WithForm}}FormAction[T, {{.InputType}}]{{else}}Action[T]{{end}}(
		{{printf "%q" .Key}},
		{{printf "%q" .Label}},
	){{if .Danger}}.
		Danger().
		Confirm({{printf "%q" (printf "Run %s on this record?" .Label)}}){{end}}{{if .WithForm}}.
		Fields(
			fields.Text("reason", "Reason", fields.Editable(), fields.Required()),
		){{end}}.
		Authorize(authorize).
		Writes("status").
		Handle(handle)
	return action
}
`))

// MakeActionCommand returns the flint:make:action Artisan command.
func MakeActionCommand() laravel.Command {
	return &makeActionCommand{}
}

func (*makeActionCommand) Name() string { return "flint:make:action" }

func (*makeActionCommand) Description() string {
	return "Generate a typed Flint record Action or FormAction for flint.Resource[YourModel].Actions."
}

func (*makeActionCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{
		Name:        argName,
		Description: "Action name (for example ApproveOrder or ArchiveRecord).",
		Required:    true,
	}}
}

func (c *makeActionCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.dir, "dir", "internal/panel/actions", "Output directory for the Go file")
	flags.StringVar(&c.pkg, "pkg", "", "Go package name (defaults to directory basename)")
	flags.StringVar(&c.modelType, "model", "", "Optional comment hint for the target model type")
	flags.BoolVar(&c.withForm, "form", false, "Generate a FormAction with a typed input form")
	flags.BoolVar(&c.danger, "danger", false, "Mark the action as destructive with confirmation")
	flags.BoolVar(&c.force, "force", false, "Overwrite existing files")
}

func (c *makeActionCommand) Run(_ context.Context, output *console.Console) error {
	entity, err := parseEntityName(output.Args[0])
	if err != nil {
		return err
	}
	pkg, err := resolvePackageName(c.dir, c.pkg)
	if err != nil {
		return err
	}

	data := actionTemplateData{
		Package:   pkg,
		FuncName:  entity.Pascal + "Action",
		InputType: entity.Pascal + "Input",
		ModelType: strings.TrimSpace(c.modelType),
		Key:       entity.Kebab,
		Label:     entity.Title,
		WithForm:  c.withForm,
		Danger:    c.danger,
	}
	var buf bytes.Buffer
	if err := actionGoTemplate.Execute(&buf, data); err != nil {
		return fmt.Errorf("flint: render action template: %w", err)
	}
	file := generatedFile{dir: c.dir, name: goSourceName(entity.Snake + "_action"), data: buf.Bytes()}
	if err := writeGeneratedFiles(c.force, file); err != nil {
		return err
	}
	output.Line("Created " + file.path())
	output.Line(fmt.Sprintf("Add %s.%s[YourModel](authorize, handle) to flint.Resource[YourModel].Actions.", pkg, data.FuncName))
	output.Line("Update Writes(...) to list the exact model field keys returned by handle.")
	return nil
}
