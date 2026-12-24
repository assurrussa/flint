package commands

import (
	"context"
	"flag"
	"fmt"
	"strings"
	"text/template"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/assurrussa/flint/internal/identifier"
)

type makeCellCommand struct {
	defaultClient string
	dir           string
	pkg           string
	uiDir         string
	client        string
	key           string
	component     string
	indexOnly     bool
	force         bool
}

type cellTemplateData struct {
	Package   string
	FuncName  string
	Key       string
	Title     string
	Component string
	IndexOnly bool
}

var (
	cellGoTemplate = template.Must(template.New("cell-go").Parse(`package {{.Package}}

import (
	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource/fields"
)

// {{.FuncName}} declares the {{.Title}} field with a custom cell renderer.
func {{.FuncName}}() flint.Field {
	return {{.FuncName}}For({{printf "%q" .Key}}, {{printf "%q" .Title}})
}

// {{.FuncName}}For reuses the same cell renderer with resource-specific options.
func {{.FuncName}}For(key, label string, options ...fields.Option) flint.Field {
	defaults := []fields.Option{
{{if .IndexOnly}}		fields.IndexComponent({{printf "%q" .Component}}),
{{else}}		fields.DisplayComponent({{printf "%q" .Component}}),
{{end}}	}
	return fields.Text(key, label, append(defaults, options...)...)
}
`))

	cellReactTemplate = template.Must(template.New("cell-react").Parse(
		`import type { FieldDisplayProps } from '@assurrussa/flint-react'

export default function {{.FuncName}}({ value, mode }: FieldDisplayProps) {
  const text = value == null ? '—' : String(value)
  return (
    <span data-cell-mode={mode}>
      {text}
    </span>
  )
}
`))

	cellVueTemplate = template.Must(template.New("cell-vue").Parse(`<script setup lang="ts">
import type { FieldDisplayProps } from '@assurrussa/flint-vue'

const props = defineProps<FieldDisplayProps>()
</script>

<template>
  <span :data-cell-mode="props.mode">
    {{` + "`{{ props.value == null ? '—' : String(props.value) }}`" + `}}
  </span>
</template>
`))
)

// MakeCellCommand returns the flint:make:cell Artisan command.
func MakeCellCommand(defaultClient string) laravel.Command {
	return &makeCellCommand{defaultClient: defaultClient}
}

func (*makeCellCommand) Name() string { return "flint:make:cell" }

func (*makeCellCommand) Description() string {
	return "Generate a custom Flint CRUD cell renderer with React, Vue or both components."
}

func (*makeCellCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{
		Name:        argName,
		Description: "Cell name (for example OrderStatus).",
		Required:    true,
	}}
}

func (c *makeCellCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.dir, "dir", "internal/panel/cells", "Output directory for the Go file")
	flags.StringVar(&c.pkg, "pkg", "", "Go package name (defaults to directory basename)")
	flags.StringVar(&c.uiDir, "ui-dir", "", "Cell directory (with --client both, writes react/ and vue/ subdirectories)")
	flags.StringVar(&c.client, "client", "", "UI stack: react, vue or both (defaults to configured panel client)")
	flags.StringVar(&c.key, "key", "", "Model field key (defaults to snake_case)")
	flags.StringVar(&c.component, "component", "", "Client cell component ID (defaults to app.cell.<name>)")
	flags.BoolVar(&c.indexOnly, "index-only", false, "Use fields.IndexComponent instead of fields.DisplayComponent")
	flags.BoolVar(&c.force, "force", false, "Overwrite existing files")
}

func (c *makeCellCommand) Run(_ context.Context, output *console.Console) error {
	entity, err := parseEntityName(output.Args[0])
	if err != nil {
		return err
	}
	pkg, err := resolvePackageName(c.dir, c.pkg)
	if err != nil {
		return err
	}
	targets, err := componentTargets(c.client, c.defaultClient, c.uiDir, "cells")
	if err != nil {
		return err
	}
	key := strings.TrimSpace(c.key)
	if key == "" {
		key = entity.Snake
	}
	if !identifier.Field.MatchString(key) {
		return fmt.Errorf("flint: invalid field key %q", key)
	}
	component := strings.TrimSpace(c.component)
	if component == "" {
		component = "app.cell." + entity.Kebab
	}
	if !identifier.Module.MatchString(component) || strings.HasPrefix(component, "flint.") {
		return fmt.Errorf("flint: invalid or reserved cell component ID %q", component)
	}

	data := cellTemplateData{
		Package:   pkg,
		FuncName:  entity.Pascal + "Cell",
		Key:       key,
		Title:     entity.Title,
		Component: component,
		IndexOnly: c.indexOnly,
	}
	files := componentFiles{
		goDir: c.dir, goName: entity.Snake, uiName: data.FuncName,
		goSource: cellGoTemplate, react: cellReactTemplate, vue: cellVueTemplate,
	}
	paths, err := files.writeClients(output, data, c.force, targets)
	if err != nil {
		return err
	}
	output.Line(fmt.Sprintf("Add %s.%s() or %s.%sFor(key, label, options...) to Resource.Fields.",
		pkg, data.FuncName, pkg, data.FuncName))
	for _, target := range targets {
		output.Line(fmt.Sprintf(
			"Auto-discovered when cellsDir: './cells' is configured, or register cells: { %q: %q } in flintBuild for %s.",
			component, componentImport(target.client, paths[target.client]), target.client,
		))
	}
	return nil
}
