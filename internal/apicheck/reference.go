package main

import (
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
)

// The reference keeps parameter names and a source location. Compatibility
// checks deliberately ignore both. Use the same compiler and package filter.
type entry struct {
	Name      string  `json:"name"`
	Kind      string  `json:"kind"`
	Signature string  `json:"signature"`
	Package   string  `json:"package"`
	File      string  `json:"file"`
	Line      int     `json:"line"`
	Target    string  `json:"target,omitempty"`
	Fields    []entry `json:"fields,omitempty"`
	Methods   []entry `json:"methods,omitempty"`
}

type printer struct {
	files *token.FileSet
	names types.Qualifier
}

func reference(files *token.FileSet, pkg *types.Package) []entry {
	p := printer{files: files, names: types.RelativeTo(pkg)}
	names := pkg.Scope().Names()
	entries := make([]entry, 0, len(names))
	for _, name := range names {
		obj := pkg.Scope().Lookup(name)
		if obj.Exported() {
			entries = append(entries, p.declaration(obj))
		}
	}
	return entries
}

func (p printer) item(obj types.Object, kind, signature string) entry {
	pos := p.files.Position(obj.Pos())
	return entry{
		Name: obj.Name(), Kind: kind, Signature: signature, Package: obj.Pkg().Path(),
		File: filepath.Base(pos.Filename), Line: pos.Line,
	}
}

func (p printer) declaration(obj types.Object) entry {
	switch v := obj.(type) {
	case *types.TypeName:
		result := p.describeType(v)
		if v.IsAlias() {
			result.Target = namedTarget(v.Type())
		}
		return result
	case *types.Const:
		return p.item(obj, "const", types.ObjectString(obj, p.names)+" = "+v.Val().ExactString())
	case *types.Var:
		return p.item(obj, "var", types.ObjectString(obj, p.names))
	default:
		return p.item(obj, "func", types.ObjectString(obj, p.names))
	}
}

func (p printer) describeType(obj *types.TypeName) entry {
	t := obj.Type()
	shape := t.Underlying()
	signature := "type " + obj.Name() + p.typeParams(t)
	switch container := shape.(type) {
	case *types.Struct:
		result := p.item(obj, "type", signature+" struct")
		for field := range container.Fields() {
			if field.Exported() {
				text := field.Name() + " " + types.TypeString(field.Type(), p.names)
				result.Fields = append(result.Fields, p.item(field, "field", text))
			}
		}
		result.Methods = p.methods(types.NewPointer(t))
		return result
	case *types.Interface:
		result := p.item(obj, "type", signature+" interface")
		result.Methods = p.methods(t)
		return result
	default:
		result := p.item(obj, "type", signature+" "+types.TypeString(shape, p.names))
		result.Methods = p.methods(types.NewPointer(t))
		return result
	}
}

func (p printer) typeParams(t types.Type) string {
	var params *types.TypeParamList
	switch generic := t.(type) {
	case *types.Alias:
		params = generic.TypeParams()
	case *types.Named:
		params = generic.TypeParams()
	default:
		return ""
	}
	names := make([]string, 0, params.Len())
	for param := range params.TypeParams() {
		names = append(names, param.Obj().Name()+" "+types.TypeString(param.Constraint(), p.names))
	}
	if len(names) == 0 {
		return ""
	}
	return "[" + strings.Join(names, ", ") + "]"
}

func (p printer) methods(t types.Type) []entry {
	set := types.NewMethodSet(t)
	methods := make([]entry, 0, set.Len())
	for method := range set.Methods() {
		obj := method.Obj()
		if obj.Exported() && obj.Pkg() != nil {
			sig := p.methodSignature(t, method.Type())
			methods = append(methods, p.item(obj, "method", obj.Name()+strings.TrimPrefix(sig, "func")))
		}
	}
	return methods
}

// Internal packages can alias the same public type under several names.
// Follow their type identities so the examples never recommend an internal import.
func collectAliases(pkg *types.Package, aliases map[string]string, seen map[*types.Package]bool) {
	if seen[pkg] || (pkg.Path() != module && !strings.HasPrefix(pkg.Path(), module+"/")) {
		return
	}
	seen[pkg] = true
	for _, name := range pkg.Scope().Names() {
		obj, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if ok && obj.IsAlias() {
			aliases[pkg.Path()+"."+name] = namedTarget(obj.Type())
		}
	}
	for _, dep := range pkg.Imports() {
		collectAliases(dep, aliases, seen)
	}
}

func namedTarget(t types.Type) string {
	target, ok := types.Unalias(t).(*types.Named)
	if !ok || target.Obj().Pkg() == nil {
		return ""
	}
	return target.Obj().Pkg().Path() + "." + target.Obj().Name()
}

// A public generic alias may bind extra private type parameters of a builder.
// A fluent method returning that builder still returns the public receiver type.
func (p printer) methodSignature(receiver, method types.Type) string {
	text := types.TypeString(method, p.names)
	if ptr, ok := receiver.(*types.Pointer); ok {
		receiver = ptr.Elem()
	}
	if alias, ok := receiver.(*types.Alias); ok {
		name := alias.Obj().Name()
		params := alias.TypeParams()
		args := make([]string, 0, params.Len())
		for param := range params.TypeParams() {
			args = append(args, param.Obj().Name())
		}
		if target, named := types.Unalias(alias).(*types.Named); named && len(args) != 0 && target.TypeArgs().Len() != 0 {
			name += "[" + strings.Join(args, ", ") + "]"
			text = strings.ReplaceAll(text, types.TypeString(target, p.names), name)
		}
	}
	if sig, ok := method.(*types.Signature); ok {
		for arg := range sig.Params().Variables() {
			if alias, ok := arg.Type().(*types.Alias); ok && !alias.Obj().Exported() {
				text = strings.ReplaceAll(text, types.TypeString(alias, p.names), types.TypeString(types.Unalias(alias), p.names))
			}
		}
	}
	return text
}
