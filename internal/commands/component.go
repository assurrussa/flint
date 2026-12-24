package commands

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"text/template"

	"go.laravel.com/console"

	"github.com/assurrussa/flint/internal/rbac"
)

// A component has one server declaration and one file per supported client.
type componentFiles struct {
	goDir                string
	goName, uiName       string
	goSource, react, vue *template.Template
}

type clientTarget struct {
	client, dir, subdir string
}

func componentTargets(requested, fallback, uiDir, category string) ([]clientTarget, error) {
	if strings.TrimSpace(requested) != "both" {
		client, err := resolveClient(requested, fallback)
		if err != nil {
			return nil, err
		}
		return []clientTarget{{client: client, dir: componentDir(uiDir, client, category)}}, nil
	}
	if dir := strings.TrimSpace(uiDir); dir != "" {
		return []clientTarget{
			{client: ClientReact, dir: dir, subdir: ClientReact},
			{client: ClientVue, dir: dir, subdir: ClientVue},
		}, nil
	}
	return []clientTarget{
		{client: ClientReact, dir: componentDir("", ClientReact, category)},
		{client: ClientVue, dir: componentDir("", ClientVue, category)},
	}, nil
}

const (
	authHost = "host"
	authRBAC = "rbac"
)

type componentAccess struct {
	Host       bool
	Permission string
}

func resolveComponentAccess(mode, permission string, hasAccess bool) (componentAccess, error) {
	switch mode {
	case authHost:
		return componentAccess{Host: true}, nil
	case "panel":
		return componentAccess{}, nil
	case authRBAC:
		if !hasAccess {
			return componentAccess{}, errors.New("flint: --auth=rbac requires access.Module(...), or choose --auth=host or --auth=panel")
		}
		if !rbac.ValidPermission(permission) {
			return componentAccess{}, fmt.Errorf("flint: invalid generated permission %q", permission)
		}
		return componentAccess{Permission: permission}, nil
	default:
		return componentAccess{}, fmt.Errorf("flint: choose --auth=host, --auth=rbac or --auth=panel (got %q)", mode)
	}
}

func (access componentAccess) registration(pkg, name string) string {
	if access.Host {
		return pkg + "." + name + "(authorize)"
	}
	return pkg + "." + name + "()"
}

func (access componentAccess) guidance(output *console.Console) {
	switch {
	case access.Host:
		output.Line("Supply your host policy func(*web.Request) error. A nil policy denies access.")
	case access.Permission != "":
		output.Line(fmt.Sprintf("Grant %q to the intended roles in Flint Access.", access.Permission))
	default:
		output.Line("Every admitted panel member has access.")
	}
}

func (files componentFiles) writeClients(
	output *console.Console, data any, force bool, targets []clientTarget,
) (map[string]string, error) {
	var server bytes.Buffer
	if err := files.goSource.Execute(&server, data); err != nil {
		return nil, fmt.Errorf("flint: render %s template: %w", files.goSource.Name(), err)
	}
	generated := make([]generatedFile, 0, len(targets)+1)
	generated = append(generated, generatedFile{files.goDir, goSourceName(files.goName), server.Bytes()})
	paths := make(map[string]string, len(targets))
	for _, target := range targets {
		source, extension := files.react, ".tsx"
		if target.client == ClientVue {
			source, extension = files.vue, ".vue"
		}
		var ui bytes.Buffer
		if err := source.Execute(&ui, data); err != nil {
			return nil, fmt.Errorf("flint: render %s template: %w", source.Name(), err)
		}
		file := generatedFile{target.dir, filepath.Join(target.subdir, files.uiName+extension), ui.Bytes()}
		generated = append(generated, file)
		paths[target.client] = file.path()
	}
	if err := writeGeneratedFiles(force, generated...); err != nil {
		return nil, err
	}
	for _, file := range generated {
		output.Line("Created " + file.path())
	}
	return paths, nil
}

func componentDir(dir, client, category string) string {
	if custom := strings.TrimSpace(dir); custom != "" {
		return custom
	}
	return filepath.Join(scaffoldDirectory, client, category)
}

func componentImport(client, file string) string {
	rel, err := filepath.Rel(filepath.Join(scaffoldDirectory, client), file)
	if err != nil {
		return filepath.ToSlash(file)
	}
	if !strings.HasPrefix(rel, ".") {
		return "./" + filepath.ToSlash(rel)
	}
	return filepath.ToSlash(rel)
}
