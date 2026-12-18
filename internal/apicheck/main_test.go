package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"strings"
	"testing"
)

func sample(t *testing.T, source string) map[string]string {
	t.Helper()
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "api.go", "package widget\n"+source, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := new(types.Config).Check(module+"/internal/widget", files, []*ast.File{file}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return surface(pkg)
}

func TestReachableSurface(t *testing.T) {
	const source = `
type Module = implementation
type Box[T ~uint] = []T
type implementation struct {
	Label string
	Callback func(int) error
	Child *nested
	private string
}
type nested struct { Visible bool; Box *internalBox[int64]; Key internalKey[uint64] }
type internalBox[T ~int64] struct { Value T }
type internalKey[T ~uint64] []T
func (*implementation) Serve() {}
type Store interface { Get() string; Put(label string) }
func Identity[T ~int](value T) T { return value }
const Limit = 2
var ErrDenied error
`
	base := sample(t, source)
	for from, to := range map[string]string{
		"Label string": "",
		"func(int)":    "func(byte)",
		"Visible bool": "Visible int",
		"Serve()":      "Serve(int)",
		"Get() string": "Get() string; Close()",
		"[T ~uint]":    "[T ~bool]",
		"[T ~int]":     "[T ~string]",
		"~int64":       "comparable",
		"~uint64":      "any",
		"Limit = 2":    "Limit = 3",
		"ErrDenied":    "ErrInvalid",
	} {
		next := sample(t, strings.Replace(source, from, to, 1))
		if maps.Equal(base, next) {
			t.Errorf("undetected change to %s", from)
		}
	}
	for from, to := range map[string]string{
		"func(int)":         "func(label int)",
		"private string":    "detail int",
		"Put(label string)": "Put(name string)",
		"return value":      "return value + 0",
	} {
		if !maps.Equal(base, sample(t, strings.Replace(source, from, to, 1))) {
			t.Errorf("private change to %s altered public surface", from)
		}
	}
	next := sample(t, strings.Replace(source, "private string", "Enabled bool", 1))
	if len(next) != len(base)+1 {
		t.Fatal("expected one additive change")
	}
	for k, v := range base {
		if next[k] != v {
			t.Fatalf("addition changed %s", k)
		}
	}
}

func TestPromotedFields(t *testing.T) {
	const source = `
type Module struct { *nested; other }
type nested struct { *Module; inner }
type inner struct { Child *child; Label string }
type child struct { Name string }
type other struct { sibling }
type sibling struct { hidden bool }
`
	const key = module + "/internal/widget.Module.Label"
	base := sample(t, source)
	if _, ok := base[key]; !ok {
		t.Fatal("missing promoted field")
	}
	for from, to := range map[string]string{
		"Label string": "",
		"Name string":  "Name bool",
		"hidden bool":  "Label string",
	} {
		next := sample(t, strings.Replace(source, from, to, 1))
		if maps.Equal(base, next) {
			t.Errorf("missed change to %s", from)
		}
		if from == "hidden bool" && next[key] != "" {
			t.Error("ambiguous selector is still public")
		}
	}
	if !maps.Equal(base, sample(t, strings.ReplaceAll(source, "inner", "renamed"))) {
		t.Error("private embedding name altered public surface")
	}
}
