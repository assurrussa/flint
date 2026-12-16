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
)

type makePageCommand struct {
	defaultClient string
	dir           string
	pkg           string
	uiDir         string
	client        string
	routePath     string
	component     string
	force         bool
}

type pageTemplateData struct {
	Package    string
	DataStruct string
	FuncName   string
	ModuleID   string
	RoutePath  string
	Title      string
	Component  string
}

var (
	pageGoTemplate = template.Must(template.New("page-go").Parse(`package {{.Package}}

import (
	"time"

	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

// {{.DataStruct}} is the typed Inertia payload returned to {{.Component}}.
type {{.DataStruct}} struct {
	Summary   string ` + "`json:\"summary\"`" + `
	UpdatedAt string ` + "`json:\"updatedAt\"`" + `
}

// {{.FuncName}} registers the {{.Title}} custom panel page.
func {{.FuncName}}() flint.Module {
	return flint.PageWith(flint.PageOptions{
		ID:        {{printf "%q" .ModuleID}},
		Path:      {{printf "%q" .RoutePath}},
		Title:     {{printf "%q" .Title}},
		Component: {{printf "%q" .Component}},
	}, func(_ *web.Request) ({{.DataStruct}}, error) {
		return {{.DataStruct}}{
			Summary:   "Replace this loader with your application data.",
			UpdatedAt: time.Now().UTC().Format(time.RFC3339),
		}, nil
	})
}
`))

	pageReactTemplate = template.Must(template.New("page-react").Parse(`import { router } from '@inertiajs/react'
import { Alert, Button, PageHeader, Panel, useLocale, type PageProps } from '@assurrussa/flint-react'

interface {{.DataStruct}} {
  summary: string
  updatedAt: string
}

export default function {{.FuncName}}({ page, data }: PageProps<{{.DataStruct}}>) {
  const { t } = useLocale()

  return (
    <div className="flint-edit">
      <PageHeader
        title={page.title}
        subtitle={data.summary}
        actions={
          <Button variant="secondary" onClick={() => router.reload({ only: ['data'] })}>
            {t('Refresh')}
          </Button>
        }
      />
      <Panel title={page.title}>
        <Alert tone="info">{data.summary}</Alert>
        <p className="flint-field-hint">{data.updatedAt}</p>
      </Panel>
    </div>
  )
}
`))

	pageVueTemplate = template.Must(template.New("page-vue").Parse(`<script setup lang="ts">
import { router } from '@inertiajs/vue3'
import { Alert, Button, PageHeader, Panel, useLocale, type PageProps } from '@assurrussa/flint-vue'

interface {{.DataStruct}} {
  summary: string
  updatedAt: string
}

defineProps<PageProps<{{.DataStruct}}>>()
const { t } = useLocale()
</script>

<template>
  <div class="flint-edit">
    <PageHeader :title="page.title" :subtitle="data.summary">
      <template #actions>
        <Button variant="secondary" @click="router.reload({ only: ['data'] })">
          {{ "{{ t('Refresh') }}" }}
        </Button>
      </template>
    </PageHeader>
    <Panel :title="page.title">
      <Alert tone="info">{{ "{{ data.summary }}" }}</Alert>
      <p class="flint-field-hint">{{ "{{ data.updatedAt }}" }}</p>
    </Panel>
  </div>
</template>
`))
)

// MakePageCommand returns the flint:make:page Artisan command.
func MakePageCommand(defaultClient string) laravel.Command {
	return &makePageCommand{defaultClient: defaultClient}
}

func (*makePageCommand) Name() string { return "flint:make:page" }

func (*makePageCommand) Description() string {
	return "Generate a custom Flint page (Go module + React or Vue SDK v2 screen)."
}

func (*makePageCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{
		Name:        argName,
		Description: "Page name or path (for example SalesReport or Reports/Overview).",
		Required:    true,
	}}
}

func (c *makePageCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.dir, "dir", "internal/panel/pages", "Output directory for the Go file")
	flags.StringVar(&c.pkg, "pkg", "", "Go package name (defaults to directory basename)")
	flags.StringVar(&c.uiDir, "ui-dir", "", "Output directory for the UI page (defaults to flint-ui/<client>/pages)")
	flags.StringVar(&c.client, "client", "", "UI stack: react or vue (defaults to configured panel client)")
	flags.StringVar(&c.routePath, "path", "", "Panel-relative route path (defaults to /<name>)")
	flags.StringVar(&c.component, "component", "", "Inertia component name (defaults to Pascal/Path)")
	flags.BoolVar(&c.force, "force", false, "Overwrite existing files")
}

func (c *makePageCommand) Run(_ context.Context, output *console.Console) error {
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

	routePath := strings.TrimSpace(c.routePath)
	if routePath == "" {
		routePath = entity.RoutePath
	}
	if !strings.HasPrefix(routePath, "/") {
		return fmt.Errorf("flint: page path %q must start with '/'", routePath)
	}

	component := strings.TrimSpace(c.component)
	if component == "" {
		component = entity.ComponentPath
	}
	if component == "" || strings.HasPrefix(component, "Flint/") {
		return fmt.Errorf("flint: invalid or reserved page component %q", component)
	}

	data := pageTemplateData{
		Package:    pkg,
		DataStruct: entity.Pascal + "Data",
		FuncName:   entity.Pascal + "Page",
		ModuleID:   entity.ModuleID,
		RoutePath:  routePath,
		Title:      entity.Title,
		Component:  component,
	}

	var goBuf bytes.Buffer
	if err := pageGoTemplate.Execute(&goBuf, data); err != nil {
		return fmt.Errorf("flint: render Go page template: %w", err)
	}

	uiDir := strings.TrimSpace(c.uiDir)
	if uiDir == "" {
		uiDir = path.Join("flint-ui", client, "pages")
	}
	ext := ".tsx"
	uiTmpl := pageReactTemplate
	if client == ClientVue {
		ext = ".vue"
		uiTmpl = pageVueTemplate
	}
	var uiBuf bytes.Buffer
	if err := uiTmpl.Execute(&uiBuf, data); err != nil {
		return fmt.Errorf("flint: render %s page template: %w", client, err)
	}

	goFile, err := writeGeneratedFile(c.dir, entity.Snake+".go", goBuf.Bytes(), c.force)
	if err != nil {
		return err
	}
	uiFile, err := writeGeneratedFile(uiDir, entity.ComponentPath+ext, uiBuf.Bytes(), c.force)
	if err != nil {
		return err
	}

	output.Line("Created " + goFile)
	output.Line("Created " + uiFile)
	output.Line(fmt.Sprintf(
		"Register %s.%s() in flint.New(...) and ensure pagesDir is enabled in vite.config.ts.",
		pkg, data.FuncName,
	))
	return nil
}
