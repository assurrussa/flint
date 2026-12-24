package flint_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func collectRolePreviewBoundaryFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") && name != "role_preview.go" {
			files = append(files, name)
		}
	}
	for _, root := range []string{"internal/modules", "internal/panelregistry"} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if path == filepath.Join("internal", "modules", "rolepreview") {
				return filepath.SkipDir
			}
			if !entry.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

func TestRolePreviewDependencyBoundary(t *testing.T) {
	// Ordinary code may declare which contributors are safe, but only the
	// preview module may interpret an opt-in or bind the restricted view.
	files := collectRolePreviewBoundaryFiles(t)
	fset := token.NewFileSet()
	for _, path := range files {
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch x := node.(type) {
			case *ast.SelectorExpr:
				switch x.Sel.Name {
				case "ReadOnly", "WithReadOnly", "ReadView", "ModuleReadView", "ReadOnlyView", "ShowReadOnly", "ShareReadOnly":
					t.Errorf("%s inspects preview state or declarations outside its module", fset.Position(x.Pos()))
				}
			case *ast.Ident:
				switch x.Name {
				case "rolePreviewPath", "roleViewPath", "previewRoutePath", "readViewRoutePrefix", "authorizeReadView", "shareReadOnlyLayout":
					t.Errorf("%s depends on the preview implementation", fset.Position(x.Pos()))
				}
			}
			return true
		})
	}
}
