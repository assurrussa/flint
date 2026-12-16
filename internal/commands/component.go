package commands

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"text/template"

	"go.laravel.com/console"
)

// A component has one server declaration and one client file.
type componentFiles struct {
	goDir, uiDir         string
	goName, uiName       string
	goSource, react, vue *template.Template
}

func (files componentFiles) write(output *console.Console, data any, client string, force bool) (string, error) {
	uiSource, extension := files.react, ".tsx"
	if client == ClientVue {
		uiSource, extension = files.vue, ".vue"
	}
	var server, ui bytes.Buffer
	if err := files.goSource.Execute(&server, data); err != nil {
		return "", fmt.Errorf("flint: render %s template: %w", files.goSource.Name(), err)
	}
	if err := uiSource.Execute(&ui, data); err != nil {
		return "", fmt.Errorf("flint: render %s template: %w", uiSource.Name(), err)
	}
	goFile := generatedFile{files.goDir, goSourceName(files.goName), server.Bytes()}
	uiFile := generatedFile{files.uiDir, files.uiName + extension, ui.Bytes()}
	if err := writeGeneratedFiles(force, goFile, uiFile); err != nil {
		return "", err
	}
	output.Line("Created " + goFile.path())
	output.Line("Created " + uiFile.path())
	return uiFile.path(), nil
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
