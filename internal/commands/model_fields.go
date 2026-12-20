package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/identifier"
)

func (d *resourceTemplateData) prepareFields(ctx context.Context, columns []string) error {
	fields, err := d.modelFields(ctx)
	if err != nil {
		return err
	}
	if len(columns) > 0 {
		fields, err = selectModelFields(fields, columns)
		if err != nil {
			return err
		}
	}
	d.Fields = fields
	return nil
}

// Read only direct fields of the active Go declaration. No model initialization,
// database connection or inference of permissions from names or tags.
func (d *resourceTemplateData) modelFields(ctx context.Context) ([]modelField, error) {
	// A binary built with -trimpath has no embedded GOROOT. Ask the host Go
	// tool which files are active in its own module, workspace and build tags.
	// #nosec G204 -- useModel checks the import path, passed after -- as one argument without a shell.
	out, err := exec.CommandContext(ctx, "go", "list", "-find", "-json=Dir,GoFiles,CgoFiles", "--", d.ModelPath).Output()
	if err != nil {
		return nil, fmt.Errorf("flint: locate model package (run go list -find %s): %w", d.ModelPath, err)
	}
	//nolint:tagliatelle // Keep the exact keys emitted by go list.
	var pkg struct {
		Dir      string   `json:"Dir"`
		GoFiles  []string `json:"GoFiles"`
		CgoFiles []string `json:"CgoFiles"`
	}
	if err := json.Unmarshal(out, &pkg); err != nil {
		return nil, fmt.Errorf("flint: read model package: %w", err)
	}
	set := token.NewFileSet()
	for _, filename := range slices.Concat(pkg.GoFiles, pkg.CgoFiles) {
		file, err := parser.ParseFile(set, filepath.Join(pkg.Dir, filename), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("flint: parse model: %w", err)
		}
		spec := findModelType(file, d.StructName)
		if spec == nil {
			continue
		}
		model, ok := spec.Type.(*ast.StructType)
		if !ok || spec.TypeParams != nil || spec.Assign.IsValid() {
			return nil, fmt.Errorf("flint: %s must be a concrete struct to suggest fields", d.StructName)
		}
		return d.directFields(file, model)
	}
	return nil, fmt.Errorf("flint: cannot find struct %s in %s", d.StructName, d.ModelPath)
}

func findModelType(file *ast.File, name string) *ast.TypeSpec {
	for _, decl := range file.Decls {
		group, ok := decl.(*ast.GenDecl)
		if !ok || group.Tok != token.TYPE {
			continue
		}
		for _, item := range group.Specs {
			if spec, ok := item.(*ast.TypeSpec); ok && spec.Name.Name == name {
				return spec
			}
		}
	}
	return nil
}

type modelField struct {
	GoName string
	GoType string
	Column string
	Label  string
	Kind   string
}

func (f modelField) Declaration() string {
	option := "Sortable"
	if f.Kind == "Boolean" {
		option = "Filterable"
	}
	return fmt.Sprintf("fields.%s(%q, %q, fields.%s()),", f.Kind, f.Column, f.Label, option)
}

func (d *resourceTemplateData) directFields(file *ast.File, model *ast.StructType) ([]modelField, error) {
	var fields []modelField
	seen := make(map[string]bool)
	for _, field := range model.Fields.List {
		kind := fieldConstructor(file, field.Type)
		if kind == "" {
			continue
		}
		var typeName strings.Builder
		if err := format.Node(&typeName, token.NewFileSet(), field.Type); err != nil {
			return nil, fmt.Errorf("flint: format field type: %w", err)
		}
		for _, name := range field.Names {
			column := modelColumn(field, name)
			if column == "" || column == d.RevisionColumn {
				continue
			}
			if seen[column] {
				return nil, fmt.Errorf("flint: ambiguous column %q in %s", column, d.StructName)
			}
			seen[column] = true
			words, err := splitWords(column)
			if err != nil {
				continue
			}
			fields = append(fields, modelField{
				GoName: name.Name, GoType: typeName.String(),
				Column: column, Label: joinTitle(words), Kind: kind,
			})
		}
	}
	if len(fields) == 0 {
		return nil, errors.New("flint: no supported direct columns found, declare fields in Go")
	}
	return fields, nil
}

func modelColumn(field *ast.Field, name *ast.Ident) string {
	if !name.IsExported() || name.Name == "ID" {
		return ""
	}
	column := db.ColumnName(name.Name)
	if field.Tag != nil {
		raw, err := strconv.Unquote(field.Tag.Value)
		if err != nil {
			return ""
		}
		tag := reflect.StructTag(raw)
		key, options, _ := strings.Cut(tag.Get("db"), ",")
		if _, relation := tag.Lookup("model"); relation || key == "-" || slices.Contains(strings.Split(options, ","), "embed") {
			return ""
		}
		if key != "" {
			column = key
		}
	}
	if column == "id" || !identifier.Field.MatchString(column) || !sqlIdentifier.MatchString(column) {
		return ""
	}
	return column
}

func fieldConstructor(file *ast.File, expr ast.Expr) string {
	if ptr, ok := expr.(*ast.StarExpr); ok {
		expr = ptr.X
	}
	switch value := expr.(type) {
	case *ast.Ident:
		switch value.Name {
		case "string":
			return "Text"
		case "bool":
			return "Boolean"
		case "int", "int8", "int16", "int32", "int64":
			return "Integer"
		case "float64":
			return "Float"
		}
	case *ast.SelectorExpr:
		qualifier, ok := value.X.(*ast.Ident)
		if ok {
			return importedConstructor(file, qualifier.Name, value.Sel.Name)
		}
	}
	return ""
}

func importedConstructor(file *ast.File, qualifier, name string) string {
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		pkg := filepath.Base(path)
		if spec.Name != nil {
			pkg = spec.Name.Name
		}
		if pkg != qualifier {
			continue
		}
		switch path + "." + name {
		case "time.Time":
			return "DateTime"
		case "go.laravel.com/date.Date":
			return "Date"
		case "go.laravel.com/numeric.Decimal":
			return "Decimal"
		}
	}
	return ""
}

func selectModelFields(fields []modelField, columns []string) ([]modelField, error) {
	selected := make([]modelField, 0, len(columns))
	seen := make(map[string]bool)
	for _, key := range columns {
		column := strings.TrimSpace(key)
		if seen[column] {
			return nil, fmt.Errorf("flint: duplicate column %q in --fields", column)
		}
		i := slices.IndexFunc(fields, func(f modelField) bool { return f.Column == column })
		if i == -1 {
			return nil, fmt.Errorf("flint: unsupported column %q in --fields, run --suggest to see available columns", column)
		}
		seen[column] = true
		selected = append(selected, fields[i])
	}
	return selected, nil
}
