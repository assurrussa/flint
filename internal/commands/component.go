package commands

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"text/template"

	"go.laravel.com/console"
)

// A component has one server declaration and one file per supported client.
type componentFiles struct {
	goDir, uiDir         string
	goName, uiName       string
	goSource, react, vue *template.Template
}

type clientTarget struct {
	client, dir, subdir string
}

func (files componentFiles) write(output *console.Console, data any, client string, force bool) (string, error) {
	paths, err := files.writeClients(output, data, force, []clientTarget{{client: client, dir: files.uiDir}})
	if err != nil {
		return "", err
	}
	return paths[client], nil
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
