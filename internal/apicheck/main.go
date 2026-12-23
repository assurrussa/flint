// Command apicheck reads a list of compiled packages and prints the exported
// surface of the public libraries of one Flint revision as JSON.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"go/importer"
	"go/token"
	"go/types"
	"io"
	"os"
	"strings"
)

const module = "github.com/assurrussa/flint"

func main() {
	if err := run(os.Stdin, os.Stdout, len(os.Args) == 2 && os.Args[1] == "--docs"); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(input io.Reader, out io.Writer, docs bool) error {
	files := make(map[string]string)
	var paths []string
	lines := bufio.NewScanner(input)
	for lines.Scan() {
		parts := strings.SplitN(lines.Text(), "|", 3)
		if len(parts) != 3 {
			return fmt.Errorf("invalid go list result %q", lines.Text())
		}
		path, name := parts[0], parts[1]
		files[path] = parts[2]
		if public(path) && name != "main" {
			paths = append(paths, path)
		}
	}
	if err := lines.Err(); err != nil {
		return fmt.Errorf("reading package list: %w", err)
	}
	if len(paths) == 0 {
		return errors.New("no Flint libraries found")
	}
	positions := token.NewFileSet()
	imp := importer.ForCompiler(positions, "gc", func(path string) (io.ReadCloser, error) {
		return os.Open(files[path])
	})
	result := make(map[string]any, len(paths))
	aliases := make(map[string]string)
	seen := make(map[*types.Package]bool)
	for _, path := range paths {
		pkg, err := imp.Import(path)
		if err != nil {
			return fmt.Errorf("loading %s: %w", path, err)
		}
		if docs {
			result[path] = reference(positions, pkg)
			collectAliases(pkg, aliases, seen)
		} else {
			result[path] = surface(pkg)
		}
	}
	if docs {
		result["aliases"] = aliases
	}
	return json.NewEncoder(out).Encode(result)
}

func public(path string) bool {
	return path == module || strings.HasPrefix(path, module+"/") &&
		!strings.Contains(path+"/", "/internal/") &&
		!strings.HasPrefix(path, module+"/examples/") &&
		!strings.HasPrefix(path, module+"/benchmarks") &&
		!strings.HasPrefix(path, module+"/e2etest")
}

type inventory struct {
	api  map[string]string
	seen map[types.Type]bool
}

func surface(pkg *types.Package) map[string]string {
	s := inventory{api: map[string]string{"package": pkg.Name()}, seen: make(map[types.Type]bool)}
	for _, name := range pkg.Scope().Names() {
		obj := pkg.Scope().Lookup(name)
		if !obj.Exported() {
			continue
		}
		s.api[name] = declaration(obj)
		s.visit(obj.Type())
	}
	return s.api
}

func declaration(obj types.Object) string {
	switch o := obj.(type) {
	case *types.Const:
		return "const " + o.Type().String() + " = " + o.Val().ExactString()
	case *types.TypeName:
		if alias, ok := o.Type().(*types.Alias); ok {
			return "alias " + constraints(alias.TypeParams()) + " " + spelling(types.Unalias(alias))
		}
		return "type " + o.Type().String()
	case *types.Var:
		return "var " + spelling(o.Type())
	default:
		return spelling(obj.Type())
	}
}

func constraints(params *types.TypeParamList) string {
	if params == nil {
		return ""
	}
	items := make([]string, params.Len())
	for i := range items {
		param := params.At(i)
		items[i] = param.Obj().Name() + " " + param.Constraint().String()
	}
	return "[" + strings.Join(items, ", ") + "]"
}

// Parameter names are implementation details. Retain type constraints and variadic arguments.
func spelling(t types.Type) string {
	t = types.Unalias(t)
	if iface, ok := t.(*types.Interface); ok && iface.IsMethodSet() {
		// Keep the whole method set: adding a method breaks existing implementations.
		methods := make([]string, 0, iface.NumMethods())
		for m := range iface.Methods() {
			methods = append(methods, m.Id()+" "+spelling(m.Type()))
		}
		return "interface{" + strings.Join(methods, "; ") + "}"
	}
	sig, ok := t.(*types.Signature)
	if !ok {
		return t.String()
	}
	unnamed := func(tuple *types.Tuple) *types.Tuple {
		args := make([]*types.Var, tuple.Len())
		for i := range args {
			args[i] = types.NewVar(token.NoPos, nil, "", tuple.At(i).Type())
		}
		return types.NewTuple(args...)
	}
	body := types.NewSignatureType(nil, nil, nil, unnamed(sig.Params()), unnamed(sig.Results()), sig.Variadic())
	return constraints(sig.TypeParams()) + body.String()
}

// Traverse the type graph visible from exports, including aliases to internal
// types. Do not treat every declaration of an internal package as public.
func (s inventory) visit(t types.Type) {
	t = types.Unalias(t)
	if s.seen[t] {
		return
	}
	s.seen[t] = true
	switch v := t.(type) {
	case *types.Named:
		s.named(v)
	case *types.Pointer:
		s.visit(v.Elem())
	case *types.Array:
		s.visit(v.Elem())
	case *types.Slice:
		s.visit(v.Elem())
	case *types.Chan:
		s.visit(v.Elem())
	case *types.Map:
		s.visit(v.Key())
		s.visit(v.Elem())
	case *types.Signature:
		s.tuple(v.Params())
		s.tuple(v.Results())
		for param := range v.TypeParams().TypeParams() {
			s.visit(param.Constraint())
		}
	case *types.Struct:
		for field := range v.Fields() {
			if field.Exported() {
				s.visit(field.Type())
			}
		}
	case *types.Interface:
		for method := range v.Methods() {
			s.visit(method.Type())
		}
	}
}

func (s inventory) tuple(t *types.Tuple) {
	for x := range t.Variables() {
		s.visit(x.Type())
	}
}

func (s inventory) named(t *types.Named) {
	for arg := range t.TypeArgs().Types() {
		s.visit(arg)
	}
	if t.Origin() != t {
		s.visit(t.Origin())
		return
	}
	pkg := t.Obj().Pkg()
	if pkg == nil || !strings.HasPrefix(pkg.Path()+"/", module+"/") {
		return
	}
	key := pkg.Path() + "." + t.Obj().Name()
	params := constraints(t.TypeParams())
	for param := range t.TypeParams().TypeParams() {
		s.visit(param.Constraint())
	}
	u := t.Underlying()
	if st, ok := u.(*types.Struct); ok {
		s.api[key] = fmt.Sprintf("struct%s comparable=%t", params, types.Comparable(t))
		s.fields(key, t, st, make(map[*types.Struct]bool))
	} else {
		s.api[key] = params + spelling(u)
	}
	s.visit(u)
	s.methods(key, t)
	s.methods("*"+key, types.NewPointer(t))
}

// An unexported embedded type may still expose exported fields. Resolve each
// selector on the outer type so shadowed and ambiguous fields stay private.
func (s inventory) fields(key string, outer *types.Named, st *types.Struct, seen map[*types.Struct]bool) {
	if seen[st] {
		return
	}
	seen[st] = true
	for i := range st.NumFields() {
		f := st.Field(i)
		if f.Embedded() {
			s.fieldsOfEmbedded(key, outer, f.Type(), seen)
		}
		if !f.Exported() {
			continue
		}
		prefix := ""
		if st != outer.Underlying() {
			selection, ok := types.LookupSelection(outer, true, nil, f.Name())
			if !ok || selection.Obj() != f {
				continue
			}
			prefix = "promoted "
			s.visit(f.Type())
		}
		s.api[key+"."+f.Name()] = fmt.Sprintf("%s%s embedded=%t %q", prefix, spelling(f.Type()), f.Embedded(), st.Tag(i))
	}
}

func (s inventory) fieldsOfEmbedded(key string, outer *types.Named, t types.Type, seen map[*types.Struct]bool) {
	if ptr, ok := types.Unalias(t).(*types.Pointer); ok {
		t = ptr.Elem()
	}
	if st, ok := t.Underlying().(*types.Struct); ok {
		s.fields(key, outer, st, seen)
	}
}

func (s inventory) methods(key string, t types.Type) {
	set := types.NewMethodSet(t)
	for method := range set.Methods() {
		if method.Obj().Exported() {
			s.api[key+"."+method.Obj().Name()] = spelling(method.Type())
			s.visit(method.Type())
		}
	}
}
