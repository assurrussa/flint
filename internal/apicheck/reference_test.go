package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"
)

func TestReferenceDescribesGenericAliases(t *testing.T) {
	const src = `package sample
type original[T any] struct { Public T; hidden string }
func (v *original[T]) Set(value T) *original[T] { return v }
func (original[T]) hiddenMethod() {}
type Box[T any] = original[T]
func Open(name string) *Box[int] { return nil }`
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "sample.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := new(types.Config).Check("sample", files, []*ast.File{file}, nil)
	if err != nil {
		t.Fatal(err)
	}
	result := reference(files, pkg)
	if len(result) != 2 || result[0].Signature != "type Box[T any] struct" ||
		len(result[0].Fields) != 1 || result[0].Fields[0].Signature != "Public T" ||
		len(result[0].Methods) != 1 || result[0].Methods[0].Signature != "Set(value T) *Box[T]" ||
		result[0].Methods[0].Line != 3 || !strings.Contains(result[1].Signature, "Open(name string)") {
		t.Fatalf("unexpected public reference: %+v", result)
	}
}
