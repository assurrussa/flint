package commands

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"
	"text/template"
	"unicode"
	"unicode/utf8"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"golang.org/x/mod/module"

	"github.com/assurrussa/flint/internal/identifier"
)

type makeResourceCommand struct {
	dir             string
	pkg             string
	key             string
	table           string
	model           string
	revisionColumn  string
	columns         []string
	generateColumns bool
	checkColumns    bool
	suggest         bool
	force           bool
}

type resourceTemplateData struct {
	Package        string
	StructName     string
	ModelPath      string
	FuncName       string
	TableName      string
	ResourceKey    string
	Title          string
	RevisionColumn string
	Fields         []modelField
}

func (d resourceTemplateData) ModelType() string {
	if d.ModelPath != "" {
		return "models." + d.StructName
	}
	return d.StructName
}

var existingModelGoTemplate = template.Must(template.New("existing-model").Parse(`package {{.Package}}

import (
	models {{printf "%q" .ModelPath}}

	"github.com/assurrussa/flint"
)

// {{.FuncName}} registers the application's existing model with its fields, concurrency policy and scoped access.
func {{.FuncName}}(
{{if .RevisionColumn}}	configure func(*flint.Resource[models.{{.StructName}}]),
	fields ...flint.Field,
{{else}}	fields []flint.Field,
	concurrency flint.Concurrency,
	configure func(*flint.Resource[models.{{.StructName}}]),
{{end}}) flint.Registration {
	res := flint.Resource[models.{{.StructName}}]{
		Key:         {{printf "%q" .ResourceKey}},
		Title:       {{printf "%q" .Title}},
		Fields:      fields,
{{if .RevisionColumn}}		Concurrency: flint.Revision({{printf "%q" .RevisionColumn}}),
{{else}}		Concurrency: concurrency,
{{end}}	}
	if configure != nil {
		configure(&res)
	}
	return flint.Model(res)
}
`))

var resourceGoTemplate = template.Must(template.New("resource").Parse(`package {{.Package}}

import (
	"context"
{{if .ModelPath}}
	models {{printf "%q" .ModelPath}}
{{end}}
	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

{{if not .ModelPath}}// {{.StructName}} is the starter model backing the {{.ResourceKey}} resource.
// Replace this stub with your application's model type.
type {{.StructName}} struct {
	ID       int64  ` + "`db:\"id\"`" + `
	Name     string ` + "`db:\"name\"`" + `
	Active   bool   ` + "`db:\"active\"`" + `
	Revision int64  ` + "`db:\"revision\"`" + `
}

// TableName returns the database table for {{.StructName}}.
func ({{.StructName}}) TableName() string { return {{printf "%q" .TableName}} }

{{end}}// {{.FuncName}} declares the {{.Title}} CRUD resource for Flint.
func {{.FuncName}}({{if and .ModelPath (not .RevisionColumn)}}concurrency flint.Concurrency{{end}}) flint.Registration {
	return flint.Model(flint.Resource[{{.ModelType}}]{
		Key:   {{printf "%q" .ResourceKey}},
		Title: {{printf "%q" .Title}},
		Fields: []flint.Field{
{{if .Fields}}			// Review each column before enabling writes.
{{range .Fields}}			{{.Declaration}}
{{end}}{{else}}			fields.Text("name", "Name", fields.Editable(), fields.Required(), fields.Sortable()),
			fields.Boolean("active", "Active", fields.Editable(), fields.Initial(true)),
{{end}}		},
{{if .RevisionColumn}}		Concurrency: flint.Revision({{printf "%q" .RevisionColumn}}),
{{else}}		Concurrency: concurrency,
{{end}}		// Replace AllRows with the host's scope for a tenant or personal list.
		Scope: crud.AllRows[{{.ModelType}}],
		Authorize: func(_ context.Context, _ resource.Operation, _ *{{.ModelType}}) error {
			// Replace with flint.AuthorizeRBAC[{{.ModelType}}]({{printf "%q" .ResourceKey}}) or an explicit policy.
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
	flags.StringVar(&c.dir, "dir", "internal/panel/resources", "Output directory for the resource and its test")
	flags.StringVar(&c.pkg, "pkg", "", "Go package name (defaults to directory basename)")
	flags.StringVar(&c.key, "key", "", "URL resource key (defaults to plural kebab-case)")
	flags.StringVar(&c.table, "table", "", "Database table name (defaults to plural snake_case)")
	flags.StringVar(&c.model, "model", "", "Use an existing model (for example example.com/shop/models.Product)")
	flags.BoolVar(&c.suggest, "suggest", false, "Print field suggestions for --model without writing a file")
	flags.BoolVar(&c.generateColumns, "generate-columns", false, "Generate only model column names for editor completion")
	flags.BoolVar(&c.checkColumns, "check-columns", false, "Verify generated column names without changing files")
	c.columns = nil
	flags.Func("fields", "Generate read-only fields for these comma-separated model `columns`", func(columns string) error {
		c.columns = append(c.columns, strings.Split(columns, ",")...)
		return nil
	})
	c.revisionColumn = ""
	flags.Func("revision-column", "Use the model's int64 revision `column` (requires --model)", func(column string) error {
		if !sqlIdentifier.MatchString(column) {
			return errors.New("flint: --revision-column requires an unqualified column name")
		}
		c.revisionColumn = column
		return nil
	})
	flags.BoolVar(&c.force, "force", false, "Overwrite existing files")
}

func (c *makeResourceCommand) Run(ctx context.Context, output *console.Console) error {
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
		Package:        pkg,
		StructName:     entity.Pascal,
		FuncName:       entity.Pascal + "Resource",
		TableName:      table,
		ResourceKey:    key,
		Title:          entity.PluralTitle,
		RevisionColumn: "revision",
	}

	if err := c.configureModel(ctx, &data); err != nil {
		return err
	}
	if c.generateColumns || c.checkColumns {
		file, err := data.columnFile(c.dir, entity.Snake)
		if err != nil {
			return err
		}
		if err := file.syncColumns(c.checkColumns); err != nil {
			return err
		}
		output.Line("Column names are current in " + file.path())
		return nil
	}
	if c.suggest {
		output.Line("Suggested read-only fields. Choose columns with --fields. No file written.")
		for _, field := range data.Fields {
			output.Line(fmt.Sprintf("// %s.%s (%s) -> %s", data.StructName, field.GoName, field.GoType, field.Column))
			output.Line(field.Declaration())
		}
		return nil
	}

	tpl, args := data.factory()
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, data); err != nil {
		return fmt.Errorf("flint: render resource template: %w", err)
	}
	file := generatedFile{c.dir, goSourceName(entity.Snake), buf.Bytes()}
	files := []generatedFile{file}
	// A factory with host-supplied arguments cannot be booted until the host
	// chooses its fields, revision strategy and permissions.
	if args == "" {
		var test bytes.Buffer
		if err := resourceTestTemplate.Execute(&test, data); err != nil {
			return fmt.Errorf("flint: render resource test: %w", err)
		}
		name := strings.TrimSuffix(file.name, ".go") + "_test.go"
		files = append(files, generatedFile{c.dir, name, test.Bytes()})
	}
	if err := writeGeneratedFiles(c.force, files...); err != nil {
		return err
	}

	for _, created := range files {
		output.Line("Created " + created.path())
	}
	if len(data.Fields) > 0 || data.ModelPath == "" {
		output.Line("Access is denied. Review Scope and Authorize before granting access.")
	}
	output.Line(fmt.Sprintf("Register with flint.CRUD(%s.%s(%s)) or a module's Resources slice.", pkg, data.FuncName, args))
	return nil
}

func (c *makeResourceCommand) configureModel(ctx context.Context, data *resourceTemplateData) error {
	names := c.generateColumns || c.checkColumns
	if names && (c.generateColumns && c.checkColumns || c.suggest || c.force) {
		return errors.New("flint: choose either --generate-columns or --check-columns, without --suggest or --force")
	}
	inspect := c.suggest || names || len(c.columns) > 0
	if c.model == "" {
		if c.revisionColumn != "" {
			return errors.New("flint: --revision-column requires --model")
		}
		if inspect {
			return errors.New("flint: --suggest, --fields, --generate-columns and --check-columns require --model")
		}
		return nil
	}
	if c.table != "" {
		return errors.New("flint: --model uses the application's table mapping and cannot be combined with --table")
	}
	if err := data.useModel(c.model); err != nil {
		return err
	}
	data.RevisionColumn = c.revisionColumn
	if inspect {
		return data.prepareFields(ctx, c.columns)
	}
	return nil
}

func (d resourceTemplateData) factory() (*template.Template, string) {
	if d.ModelPath == "" || len(d.Fields) > 0 {
		if d.RevisionColumn == "" {
			return resourceGoTemplate, "concurrency"
		}
		return resourceGoTemplate, ""
	}
	if d.RevisionColumn == "" {
		return existingModelGoTemplate, "fields, concurrency, options"
	}
	return existingModelGoTemplate, "options, fields..."
}

func (d *resourceTemplateData) useModel(reference string) error {
	dot := strings.LastIndexByte(reference, '.')
	if dot > 0 {
		path, name := reference[:dot], reference[dot+1:]
		first, _ := utf8.DecodeRuneInString(name)
		if module.CheckImportPath(path) == nil && isGoIdentifier(name) && unicode.IsUpper(first) {
			d.ModelPath, d.StructName = path, name
			return nil
		}
	}
	return fmt.Errorf("flint: invalid --model %q (expected an import path and exported type, e.g. example.com/shop/models.Product)",
		reference)
}
