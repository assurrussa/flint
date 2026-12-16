package commands

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"go.laravel.com/console"
)

// A component has one server declaration and one client file. Check the
// client for collisions before creating the Go file, even on custom paths.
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
	name := files.uiName + extension
	target := filepath.Join(files.uiDir, name)
	if !force {
		if _, err := os.Lstat(target); err == nil {
			return "", fmt.Errorf("flint: %s already exists (pass --force to overwrite)", target)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("flint: check %s: %w", target, err)
		}
	}
	goFile, err := writeGeneratedFile(files.goDir, files.goName+".go", server.Bytes(), force)
	if err != nil {
		return "", err
	}
	uiFile, err := writeGeneratedFile(files.uiDir, name, ui.Bytes(), force)
	if err != nil {
		return "", err
	}
	output.Line("Created " + goFile)
	output.Line("Created " + uiFile)
	return uiFile, nil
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
