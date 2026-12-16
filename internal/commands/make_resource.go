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

type makeResourceCommand struct {
	dir   string
	pkg   string
	key   string
	table string
	force bool
}

type resourceTemplateData struct {
	Package     string
	StructName  string
	FuncName    string
	TableName   string
	ResourceKey string
	Title       string
}

var resourceGoTemplate = template.Must(template.New("resource").Parse(`package {{.Package}}

import (
	"context"

	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

// {{.StructName}} is the starter model backing the {{.ResourceKey}} resource.
// Replace this stub with your application's model type.
type {{.StructName}} struct {
	ID       int64  ` + "`db:\"id\"`" + `
	Name     string ` + "`db:\"name\"`" + `
	Active   bool   ` + "`db:\"active\"`" + `
	Revision int64  ` + "`db:\"revision\"`" + `
}

// TableName returns the database table for {{.StructName}}.
func ({{.StructName}}) TableName() string { return {{printf "%q" .TableName}} }

// {{.FuncName}} declares the {{.Title}} CRUD resource for Flint.
func {{.FuncName}}() flint.Registration {
	return flint.Model(flint.Resource[{{.StructName}}]{
		Key:   {{printf "%q" .ResourceKey}},
		Title: {{printf "%q" .Title}},
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required(), fields.Sortable()),
			fields.Boolean("active", "Active", fields.Editable(), fields.Initial(true)),
		},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
	}, flint.ModelOptions[{{.StructName}}]{
		Scope: func(_ context.Context, query *model.Builder[{{.StructName}}]) *model.Builder[{{.StructName}}] {
			// Restrict visible rows here before granting access.
			return query
		},
		Authorize: func(_ context.Context, _ resource.Operation, _ *{{.StructName}}) error {
			// Replace with an explicit authorization policy before enabling access.
			return resource.ErrForbidden
		},
	})
}
`))

// MakeResourceCommand returns the flint:make:resource Artisan command.
func MakeResourceCommand() laravel.Command {
	return &makeResourceCommand{}
}

func (*makeResourceCommand) Name() string { return "flint:make:resource" }

func (*makeResourceCommand) Description() string {
	return "Generate a typed Flint CRUD resource declaration."
}

func (*makeResourceCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{
		Name:        argName,
		Description: "Model or resource name (for example Invoice or OrderItem).",
		Required:    true,
	}}
}

func (c *makeResourceCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.dir, "dir", "internal/panel/resources", "Output directory for the Go file")
	flags.StringVar(&c.pkg, "pkg", "", "Go package name (defaults to directory basename)")
	flags.StringVar(&c.key, "key", "", "URL resource key (defaults to plural kebab-case)")
	flags.StringVar(&c.table, "table", "", "Database table name (defaults to plural snake_case)")
	flags.BoolVar(&c.force, "force", false, "Overwrite existing files")
}

func (c *makeResourceCommand) Run(_ context.Context, output *console.Console) error {
	entity, err := parseEntityName(output.Args[0])
	if err != nil {
		return err
	}
	pkg, err := resolvePackageName(c.dir, c.pkg)
	if err != nil {
		return err
	}

	key := strings.TrimSpace(c.key)
	if key == "" {
		key = entity.PluralKebab
	}
	if !identifier.Resource.MatchString(key) {
		return fmt.Errorf("flint: invalid resource key %q", key)
	}

	table := strings.TrimSpace(c.table)
	if table == "" {
		table = entity.PluralSnake
	}

	data := resourceTemplateData{
		Package:     pkg,
		StructName:  entity.Pascal,
		FuncName:    entity.Pascal + "Resource",
		TableName:   table,
		ResourceKey: key,
		Title:       entity.PluralTitle,
	}

	var buf bytes.Buffer
	if err := resourceGoTemplate.Execute(&buf, data); err != nil {
		return fmt.Errorf("flint: render resource template: %w", err)
	}
	file := generatedFile{c.dir, goSourceName(entity.Snake), buf.Bytes()}
	if err := writeGeneratedFiles(c.force, file); err != nil {
		return err
	}

	output.Line("Created " + file.path())
	output.Line(fmt.Sprintf("Register with flint.CRUD(%s.%s()) or a module's Resources slice.", pkg, data.FuncName))
	return nil
}
