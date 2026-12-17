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

type makeFieldCommand struct {
	defaultClient string
	dir           string
	pkg           string
	uiDir         string
	client        string
	key           string
	component     string
	force         bool
}

type fieldTemplateData struct {
	Package   string
	FuncName  string
	Key       string
	Title     string
	Component string
}

var (
	fieldGoTemplate = template.Must(template.New("field-go").Parse(`package {{.Package}}

import (
	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource/fields"
)

// {{.FuncName}} declares the {{.Title}} text field and its custom editor.
func {{.FuncName}}() flint.Field {
	return {{.FuncName}}For({{printf "%q" .Key}}, {{printf "%q" .Title}})
}

// {{.FuncName}}For reuses the same editor with resource-specific options.
func {{.FuncName}}For(key, label string, options ...fields.Option) flint.Field {
	defaults := []fields.Option{
		fields.Editable(),
		fields.Component({{printf "%q" .Component}}),
	}
	return fields.Text(key, label, append(defaults, options...)...)
}
`))

	fieldReactTemplate = template.Must(template.New("field-react").Parse(
		`import type { ReactFieldProps } from '@assurrussa/flint-react'

export default function {{.FuncName}}({ id, field, disabled, invalid, errorId, value, onChange }: ReactFieldProps) {
  return (
    <input
      id={id}
      type="text"
      disabled={disabled}
      aria-required={field.required}
      aria-invalid={invalid}
      aria-describedby={errorId}
      value={typeof value === 'string' ? value : ''}
      onChange={event => onChange(event.currentTarget.value)}
    />
  )
}
`))

	fieldVueTemplate = template.Must(template.New("field-vue").Parse(`<script setup lang="ts">
import type { FieldValue, VueFieldProps } from '@assurrussa/flint-vue'

defineProps<VueFieldProps>()
const emit = defineEmits<{ 'update:modelValue': [value: FieldValue] }>()
</script>

<template>
  <input
    :id="id"
    type="text"
    :disabled="disabled"
    :aria-required="field.required"
    :aria-invalid="invalid"
    :aria-describedby="errorId"
    :value="typeof modelValue === 'string' ? modelValue : ''"
    @input="emit('update:modelValue', ($event.target as HTMLInputElement).value)"
  />
</template>
`))
)

// MakeFieldCommand returns the flint:make:field Artisan command.
func MakeFieldCommand(defaultClient string) laravel.Command {
	return &makeFieldCommand{defaultClient: defaultClient}
}

func (*makeFieldCommand) Name() string { return "flint:make:field" }

func (*makeFieldCommand) Description() string {
	return "Generate a reusable Flint resource field with React, Vue or both editors."
}

func (*makeFieldCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{
		Name:        argName,
		Description: "Field name (for example StockCode).",
		Required:    true,
	}}
}

func (c *makeFieldCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.dir, "dir", "internal/panel/fields", "Output directory for the Go file")
	flags.StringVar(&c.pkg, "pkg", "", "Go package name (defaults to directory basename)")
	flags.StringVar(&c.uiDir, "ui-dir", "", "Editor directory (with --client both, writes react/ and vue/ subdirectories)")
	flags.StringVar(&c.client, "client", "", "UI stack: react, vue or both (defaults to configured panel client)")
	flags.StringVar(&c.key, "key", "", "Model field key (defaults to snake_case)")
	flags.StringVar(&c.component, "component", "", "Client field component ID (defaults to app.field.<name>)")
	flags.BoolVar(&c.force, "force", false, "Overwrite existing files")
}

func (c *makeFieldCommand) targets() ([]clientTarget, error) {
	if strings.TrimSpace(c.client) != "both" {
		client, err := resolveClient(c.client, c.defaultClient)
		if err != nil {
			return nil, err
		}
		return []clientTarget{{client: client, dir: componentDir(c.uiDir, client, "fields")}}, nil
	}
	if dir := strings.TrimSpace(c.uiDir); dir != "" {
		return []clientTarget{
			{client: ClientReact, dir: dir, subdir: ClientReact},
			{client: ClientVue, dir: dir, subdir: ClientVue},
		}, nil
	}
	return []clientTarget{
		{client: ClientReact, dir: componentDir("", ClientReact, "fields")},
		{client: ClientVue, dir: componentDir("", ClientVue, "fields")},
	}, nil
}

func (c *makeFieldCommand) Run(_ context.Context, output *console.Console) error {
	entity, err := parseEntityName(output.Args[0])
	if err != nil {
		return err
	}
	pkg, err := resolvePackageName(c.dir, c.pkg)
	if err != nil {
		return err
	}
	targets, err := c.targets()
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
		component = "app.field." + entity.Kebab
	}
	if !identifier.Module.MatchString(component) || strings.HasPrefix(component, "flint.") {
		return fmt.Errorf("flint: invalid or reserved field component ID %q", component)
	}

	data := fieldTemplateData{
		Package: pkg, FuncName: entity.Pascal + "Field", Key: key, Title: entity.Title, Component: component,
	}
	files := componentFiles{
		goDir: c.dir, goName: entity.Snake, uiName: data.FuncName,
		goSource: fieldGoTemplate, react: fieldReactTemplate, vue: fieldVueTemplate,
	}
	paths, err := files.writeClients(output, data, c.force, targets)
	if err != nil {
		return err
	}
	output.Line(fmt.Sprintf("Add %s.%s() or %s.%sFor(key, label, options...) to Resource.Fields.",
		pkg, data.FuncName, pkg, data.FuncName))
	for _, target := range targets {
		output.Line(fmt.Sprintf("Register fields: { %q: %q } in flintBuild for %s, then rebuild the client.",
			component, componentImport(target.client, paths[target.client]), target.client))
	}
	return nil
}
