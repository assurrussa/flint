package commands

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"path"
	"strings"
	"text/template"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/assurrussa/flint/internal/identifier"
)

type makeWidgetCommand struct {
	defaultClient string
	dir           string
	pkg           string
	uiDir         string
	client        string
	key           string
	component     string
	force         bool
}

type widgetTemplateData struct {
	Package    string
	DataStruct string
	FuncName   string
	WidgetKey  string
	Title      string
	Component  string
}

var (
	widgetGoTemplate = template.Must(template.New("widget-go").Parse(`package {{.Package}}

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/dashboard"
)

// {{.DataStruct}} is the typed payload delivered to the {{.Component}} widget.
type {{.DataStruct}} struct {
	Label  string ` + "`json:\"label\"`" + `
	Value  int    ` + "`json:\"value\"`" + `
	Status string ` + "`json:\"status\"`" + `
}

// {{.FuncName}} declares the {{.Title}} custom dashboard widget.
func {{.FuncName}}() flint.DashboardWidget {
	return dashboard.Custom[{{.DataStruct}}](
		{{printf "%q" .WidgetKey}},
		{{printf "%q" .Title}},
		{{printf "%q" .Component}},
	).Span(6).Load(func(_ *web.Request) ({{.DataStruct}}, error) {
		return {{.DataStruct}}{
			Label:  {{printf "%q" .Title}},
			Value:  0,
			Status: "ok",
		}, nil
	})
}
`))

	widgetReactTemplate = template.Must(template.New("widget-react").Parse(
		`import { Badge, useLocale, type CustomWidgetProps } from '@assurrussa/flint-react'

interface {{.DataStruct}} {
  label: string
  value: number
  status: string
}

export default function {{.FuncName}}({ data }: CustomWidgetProps<{{.DataStruct}}>) {
  const { t } = useLocale()
  if (!data) return <p className="flint-empty">{t('No data yet.')}</p>

  return (
    <div className="flint-profile">
      <p>
        <strong>{data.value}</strong> {data.label}
      </p>
      <Badge tone="info">{data.status}</Badge>
    </div>
  )
}
`))

	widgetVueTemplate = template.Must(template.New("widget-vue").Parse(`<script setup lang="ts">
import { Badge, useLocale, type CustomWidgetProps } from '@assurrussa/flint-vue'

interface {{.DataStruct}} {
  label: string
  value: number
  status: string
}

defineProps<CustomWidgetProps<{{.DataStruct}}>>()
const { t } = useLocale()
</script>

<template>
  <p v-if="!data" class="flint-empty">{{ "{{ t('No data yet.') }}" }}</p>
  <div v-else class="flint-profile">
    <p>
      <strong>{{ "{{ data.value }}" }}</strong> {{ "{{ data.label }}" }}
    </p>
    <Badge tone="info">{{ "{{ data.status }}" }}</Badge>
  </div>
</template>
`))
)

// MakeWidgetCommand returns the flint:make:widget Artisan command.
func MakeWidgetCommand(defaultClient string) laravel.Command {
	return &makeWidgetCommand{defaultClient: defaultClient}
}

func (*makeWidgetCommand) Name() string { return "flint:make:widget" }

func (*makeWidgetCommand) Description() string {
	return "Generate a custom Flint dashboard widget (Go declaration + React or Vue component)."
}

func (*makeWidgetCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{
		Name:        argName,
		Description: "Widget name (for example RevenuePulse or ActiveOrders).",
		Required:    true,
	}}
}

func (c *makeWidgetCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.dir, "dir", "internal/panel/widgets", "Output directory for the Go file")
	flags.StringVar(&c.pkg, "pkg", "", "Go package name (defaults to directory basename)")
	flags.StringVar(&c.uiDir, "ui-dir", "", "Output directory for the UI component (defaults to flint-ui/<client>/widgets)")
	flags.StringVar(&c.client, "client", "", "UI stack: react or vue (defaults to configured panel client)")
	flags.StringVar(&c.key, "key", "", "Widget key (defaults to kebab-case name)")
	flags.StringVar(&c.component, "component", "", "Client slot component ID (defaults to app.widget.<key>)")
	flags.BoolVar(&c.force, "force", false, "Overwrite existing files")
}

func (c *makeWidgetCommand) Run(_ context.Context, output *console.Console) error {
	entity, err := parseEntityName(output.Args[0])
	if err != nil {
		return err
	}
	pkg, err := resolvePackageName(c.dir, c.pkg)
	if err != nil {
		return err
	}
	client, err := resolveClient(c.client, c.defaultClient)
	if err != nil {
		return err
	}

	key := strings.TrimSpace(c.key)
	if key == "" {
		key = entity.Kebab
	}
	if !identifier.Resource.MatchString(key) {
		return fmt.Errorf("flint: invalid widget key %q", key)
	}

	component := strings.TrimSpace(c.component)
	if component == "" {
		component = "app.widget." + key
	}
	if !identifier.Module.MatchString(component) || strings.HasPrefix(component, "flint.") {
		return fmt.Errorf("flint: invalid or reserved widget component ID %q", component)
	}

	data := widgetTemplateData{
		Package:    pkg,
		DataStruct: entity.Pascal + "Data",
		FuncName:   entity.Pascal + "Widget",
		WidgetKey:  key,
		Title:      entity.Title,
		Component:  component,
	}

	var goBuf bytes.Buffer
	if err := widgetGoTemplate.Execute(&goBuf, data); err != nil {
		return fmt.Errorf("flint: render Go widget template: %w", err)
	}

	uiDir := strings.TrimSpace(c.uiDir)
	if uiDir == "" {
		uiDir = path.Join("flint-ui", client, "widgets")
	}
	ext := ".tsx"
	uiTmpl := widgetReactTemplate
	if client == ClientVue {
		ext = ".vue"
		uiTmpl = widgetVueTemplate
	}
	var uiBuf bytes.Buffer
	if err := uiTmpl.Execute(&uiBuf, data); err != nil {
		return fmt.Errorf("flint: render %s widget template: %w", client, err)
	}

	goFile, err := writeGeneratedFile(c.dir, entity.Snake+".go", goBuf.Bytes(), c.force)
	if err != nil {
		return err
	}
	uiFile, err := writeGeneratedFile(uiDir, data.FuncName+ext, uiBuf.Bytes(), c.force)
	if err != nil {
		return err
	}

	output.Line("Created " + goFile)
	output.Line("Created " + uiFile)
	output.Line(fmt.Sprintf(
		"Contribute %s.%s() via Module.Widgets and register slots[%q] = %q in vite.config.ts.",
		pkg, data.FuncName, component, "./widgets/"+data.FuncName+ext,
	))
	return nil
}
