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

type makeRelationManagerCommand struct {
	dir         string
	pkg         string
	relation    string
	target      string
	allowCreate bool
	allowEdit   bool
	force       bool
}

type relationManagerTemplateData struct {
	Package     string
	FuncName    string
	Title       string
	Relation    string
	Target      string
	AllowCreate bool
	AllowEdit   bool
}

var relationManagerGoTemplate = template.Must(template.New("relation-manager-go").Parse(`package {{.Package}}

import "github.com/assurrussa/flint"

// {{.FuncName}} binds the {{.Relation}} native model relationship to the {{.Target}} resource.
func {{.FuncName}}[Parent, Child any](columns ...string) flint.RelationManager[Parent] {
	manager := flint.Related[Parent, Child]({{printf "%q" .Relation}}, {{printf "%q" .Target}}).
		Title({{printf "%q" .Title}}){{if .AllowCreate}}.
		AllowCreate(){{end}}{{if .AllowEdit}}.
		AllowEdit(){{end}}
	if len(columns) > 0 {
		manager = manager.Columns(columns...)
	}
	return manager
}
`))

// MakeRelationManagerCommand returns the flint:make:relation-manager Artisan command.
func MakeRelationManagerCommand() laravel.Command {
	return &makeRelationManagerCommand{}
}

func (*makeRelationManagerCommand) Name() string { return "flint:make:relation-manager" }

func (*makeRelationManagerCommand) Description() string {
	return "Generate a Flint RelationManager binding a parent model relation to a child resource."
}

func (*makeRelationManagerCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{
		Name:        argName,
		Description: "Relation manager name (for example OrderItems or PostAttachments).",
		Required:    true,
	}}
}

func (c *makeRelationManagerCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.dir, "dir", "internal/panel/relations", "Output directory for the Go file")
	flags.StringVar(&c.pkg, "pkg", "", "Go package name (defaults to directory basename)")
	flags.StringVar(&c.relation, "relation", "", "Parent model relationship field name (defaults to PascalCase name)")
	flags.StringVar(&c.target, "target", "", "Target Flint resource key (defaults to plural kebab-case name)")
	flags.BoolVar(&c.allowCreate, "allow-create", false, "Allow creating child records from the parent tab")
	flags.BoolVar(&c.allowEdit, "allow-edit", false, "Allow editing child records from the parent tab")
	flags.BoolVar(&c.force, "force", false, "Overwrite existing files")
}

func (c *makeRelationManagerCommand) Run(_ context.Context, output *console.Console) error {
	entity, err := parseEntityName(output.Args[0])
	if err != nil {
		return err
	}
	pkg, err := resolvePackageName(c.dir, c.pkg)
	if err != nil {
		return err
	}
	relation := strings.TrimSpace(c.relation)
	if relation == "" {
		relation = entity.Pascal
	}
	if !isGoIdentifier(relation) {
		return fmt.Errorf("flint: invalid --relation Go field name %q", relation)
	}
	target := strings.TrimSpace(c.target)
	if target == "" {
		target = entity.PluralKebab
	}
	if !identifier.Resource.MatchString(target) {
		return fmt.Errorf("flint: invalid --target resource key %q", target)
	}

	data := relationManagerTemplateData{
		Package:     pkg,
		FuncName:    entity.Pascal + "RelationManager",
		Title:       entity.Title,
		Relation:    relation,
		Target:      target,
		AllowCreate: c.allowCreate,
		AllowEdit:   c.allowEdit,
	}
	var buf bytes.Buffer
	if err := relationManagerGoTemplate.Execute(&buf, data); err != nil {
		return fmt.Errorf("flint: render relation manager template: %w", err)
	}
	file := generatedFile{dir: c.dir, name: goSourceName(entity.Snake + "_relation_manager"), data: buf.Bytes()}
	if err := writeGeneratedFiles(c.force, file); err != nil {
		return err
	}
	output.Line("Created " + file.path())
	output.Line(fmt.Sprintf(
		"Add %s.%s[ParentModel, ChildModel]() to flint.Resource[ParentModel].RelationManagers.",
		pkg, data.FuncName,
	))
	return nil
}
