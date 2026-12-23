package laravelmodel

import (
	"cmp"
	"context"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// FieldMap is private to the operator command and the authorized diagnostics
// page. DeveloperResource, used by MCP, deliberately has a separate contract.
type FieldMap struct {
	OK         bool           `json:"ok"`
	Resource   string         `json:"resource"`
	Model      string         `json:"model"`
	Connection string         `json:"connection"`
	Fields     []FieldMapping `json:"fields"`
}

// FieldMapping contains only compiled names, never values, callbacks, query
// arguments, initial data, schema defaults or connection strings.
type FieldMapping struct {
	Key      string `json:"key"`
	Kind     string `json:"kind"`
	Model    string `json:"model"`
	GoField  string `json:"goField"`
	GoType   string `json:"goType"`
	Table    string `json:"table,omitempty"`
	Column   string `json:"column,omitempty"`
	Relation string `json:"relation,omitempty"`
	Target   string `json:"target,omitempty"`
	Source   string `json:"source"`
	Status   string `json:"status"`
}

const (
	statusUnchecked = "unchecked"
	statusFound     = "found"
	statusMissing   = "missing"
	statusUnknown   = "unverifiable"
	statusVirtual   = "virtual"
	sourceComputed  = "computed"
	sourceRelated   = "related"
)

type fieldGroup interface {
	fieldMappings() []FieldMapping
}

type fieldSource interface {
	fieldGroup
	fieldWriter(ctx context.Context) (*db.DB, string)
}

// InspectFields builds a fresh report from the registered bindings. Only a
// strict inspection resolves the current writer and requests table metadata.
func InspectFields(ctx context.Context, c Compiled, strict bool) FieldMap {
	out := FieldMap{Resource: c.Definition().Key, Model: c.ModelType().String()}
	source, ok := c.(fieldSource)
	if !ok {
		return out
	}
	out.Fields = source.fieldMappings()
	out.OK = true
	if !strict {
		return out
	}
	conn, name := source.fieldWriter(ctx)
	out.Connection = name
	tables := make(map[string]columnSet)
	for i := range out.Fields {
		f := &out.Fields[i]
		if f.Status == statusVirtual {
			continue
		}
		columns, seen := tables[f.Table]
		if !seen {
			columns = inspectTable(ctx, conn, f.Table)
			tables[f.Table] = columns
		}
		f.Status = columns.status(f.Column)
		if f.Status != statusFound {
			out.OK = false
		}
	}
	return out
}

// A host may select a tenant via Scope. Render the existing scoped builder
// to resolve that choice, without executing a model query. A missing tenant
// or Laravel application is never grounds for silently checking another DB.
func (s *store[T]) fieldWriter(ctx context.Context) (conn *db.DB, name string) {
	defer func() {
		if recover() != nil {
			conn, name = nil, "unavailable"
		}
	}()
	if s.options.Connection != nil {
		return s.options.Connection.Writer(), "resource"
	}
	selected, err := s.scopeConnection(ctx, s.scoped(ctx))
	if err != nil || selected == nil {
		return nil, "unavailable"
	}
	return selected.Writer(), "scope"
}

type columnSet struct {
	columns []db.ColumnInfo
	exact   bool
	known   bool
}

func inspectTable(ctx context.Context, conn *db.DB, table string) columnSet {
	if conn == nil || conn.Pool() == nil || table == "" {
		return columnSet{}
	}
	ctx = conn.Context(ctx)
	// A read-only projection may be a view (for example Starter's product SKU).
	// Do not require a base table for a registered field binding.
	cols, err := schema.Columns(ctx, table)
	if err != nil {
		return columnSet{}
	}
	if len(cols) == 0 {
		exists, lookupErr := schema.HasTable(ctx, table)
		return columnSet{known: lookupErr == nil && !exists}
	}
	return columnSet{columns: cols, exact: conn.Dialect() == db.Postgres, known: true}
}

func (set columnSet) status(column string) string {
	if !set.known || column == "" {
		return statusUnknown
	}
	for _, c := range set.columns {
		if c.Name == column || !set.exact && strings.EqualFold(c.Name, column) {
			return statusFound
		}
	}
	return statusMissing
}

// Mirror the public Laravel model convention, including pointer receivers.
// Unsupported custom names must not turn into guesses about a different table.
func modelTable(t reflect.Type) (name string) {
	defer func() {
		if recover() != nil {
			name = ""
		}
	}()
	if named, ok := reflect.New(t).Interface().(interface{ TableName() string }); ok {
		return named.TableName()
	}
	return db.TableName(t.Name())
}

func mappedField(t reflect.Type, index []int, key, kind, column, source string) FieldMapping {
	out := FieldMapping{Key: key, Kind: kind, Model: t.String(), Column: column, Source: source, Status: statusUnchecked}
	if column != "" {
		out.Table = modelTable(t)
	} else {
		out.Status = statusVirtual
	}
	names := make([]string, 0, len(index))
	for _, n := range index {
		if t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		field := t.Field(n)
		names = append(names, field.Name)
		t = field.Type
	}
	out.GoField = strings.Join(names, ".")
	out.GoType = t.String()
	return out
}

func (s *store[T]) fieldMappings() []FieldMapping {
	t := s.ModelType()
	var fields []FieldMapping
	for _, b := range s.fields {
		fields = append(fields, s.describeBinding(b))
	}
	fields = append(fields, s.relationMappings()...)
	for _, extra := range []struct {
		value binding
		role  string
	}{
		{s.key, "identity"}, {s.revision, "revision"}, {s.deletedAt, "soft-delete"},
	} {
		column := extra.value.field.Column
		if column != "" && !slices.ContainsFunc(fields, func(f FieldMapping) bool {
			return f.Model == t.String() && f.Column == column && f.Source != sourceRelated
		}) {
			fields = append(fields, mappedField(t, extra.value.index, "", "", column, extra.role))
		}
	}
	fields = s.appendRelationKeys(fields)
	for _, g := range s.groups {
		if group, ok := g.(fieldGroup); ok {
			fields = append(fields, group.fieldMappings()...)
		}
	}
	return fields
}

// Native eager loading also reads the join keys, even when the resource
// only exposes a text projection. Include each physical column once.
func (s *store[T]) appendRelationKeys(fields []FieldMapping) []FieldMapping {
	parent := s.ModelType()
	names := projectedRelationNames(s.fields)
	for _, rel := range s.options.Relations {
		if !slices.Contains(names, rel.name) {
			names = append(names, rel.name)
		}
	}
	for _, name := range names {
		field, ok := parent.FieldByNameFunc(func(key string) bool { return db.ColumnName(key) == name })
		if !ok {
			continue
		}
		for _, key := range relationKeys(parent, field) {
			if !slices.ContainsFunc(fields, func(f FieldMapping) bool {
				return f.Model == key.Model && f.Column == key.Column && f.Status != statusVirtual
			}) {
				fields = append(fields, key)
			}
		}
	}
	return fields
}

func relationKeys(parent reflect.Type, field reflect.StructField) []FieldMapping {
	kind, options, _ := strings.Cut(field.Tag.Get("model"), ",")
	target := field.Type
	for target.Kind() == reflect.Pointer || target.Kind() == reflect.Slice {
		target = target.Elem()
	}
	keys := make(map[string]string)
	for option := range strings.SplitSeq(options, ",") {
		name, column, _ := strings.Cut(option, "=")
		keys[name] = column
	}
	var local, remote string
	switch kind {
	case belongsToKind:
		local = cmp.Or(keys["foreign_key"], db.ColumnName(field.Name)+"_id")
		remote = keys["owner_key"]
	case hasManyKind, hasOneKind:
		local = keys["local_key"]
		remote = cmp.Or(keys["foreign_key"], db.ColumnName(parent.Name())+"_id")
	default:
		return nil
	}
	return []FieldMapping{
		relationKey(parent, local, kind, target), relationKey(target, remote, kind, parent),
	}
}

func relationKey(t reflect.Type, column, kind string, other reflect.Type) FieldMapping {
	// The default key is the mapped ID field, which may carry a custom db tag.
	id, _ := t.FieldByName("ID")
	key := FieldMapping{Model: t.String(), Table: modelTable(t), Column: column, Source: sourceRelated, Status: statusUnchecked}
	for _, f := range db.Fields(t) {
		if f.Column == column || column == "" && slices.Equal(f.Index, id.Index) {
			key = mappedField(t, f.Index, "", "", f.Column, sourceRelated)
			break
		}
	}
	key.Relation, key.Target = kind, other.String()
	return key
}

func (s *store[T]) describeBinding(b binding) FieldMapping {
	t, f := s.ModelType(), b.field
	if p := b.projection; p != nil {
		association := t.FieldByIndex(p.index)
		target := association.Type.Elem()
		if target.Kind() == reflect.Pointer {
			target = target.Elem()
		}
		item := mappedField(target, p.value, f.Key, f.Kind, p.column, sourceRelated)
		item.Relation, _, _ = strings.Cut(association.Tag.Get("model"), ",")
		item.Target = target.String()
		return item
	}
	if agg, ok := s.aggregateBinding(f.Key); ok {
		item := mappedField(t, b.index, f.Key, f.Kind, "", sourceRelated)
		item.Relation = agg.fn + ":" + agg.relation
		if agg.column != "" {
			item.Relation += "." + agg.column
		}
		item.Status = statusVirtual
		return item
	}
	column, source := f.Column, "field"
	if s.reactive != nil {
		for _, step := range s.reactive.steps {
			if step.key == f.Key && step.compute != nil {
				if step.persist {
					source = "stored"
				} else {
					column, source = "", sourceComputed
				}
				break
			}
		}
	}
	item := mappedField(t, b.index, f.Key, f.Kind, column, source)
	if b.relation {
		for _, rel := range s.relations {
			if rel.field.field.Key == f.Key && rel.target != nil {
				item.Relation, item.Target = belongsToKind, rel.target.String()
			}
		}
	}
	return item
}

func (s *store[T]) relationMappings() []FieldMapping {
	var fields []FieldMapping
	t := s.ModelType()
	for _, rel := range s.options.Relations {
		if rel.virtual == nil && rel.many == nil {
			continue
		}
		association, ok := t.FieldByNameFunc(func(name string) bool { return db.ColumnName(name) == rel.name })
		if !ok {
			continue
		}
		item := mappedField(t, association.Index, rel.field.Key, rel.field.Kind, "", sourceRelated)
		item.Relation, _, _ = strings.Cut(association.Tag.Get("model"), ",")
		target := association.Type
		for target.Kind() == reflect.Pointer || target.Kind() == reflect.Slice {
			target = target.Elem()
		}
		item.Target = target.String()
		fields = append(fields, item)
	}
	return fields
}

func (g *groupBinding[T, R]) fieldMappings() []FieldMapping {
	fields := g.child.fieldMappings()
	child := g.child.ModelType()
	fields = append(fields, mappedField(child, g.foreign.index, "", "", g.foreign.field.Column, "parent"))
	if g.position.typ != nil {
		fields = append(fields, mappedField(child, g.position.index, "", "", g.position.field.Column, "position"))
	}
	for i := range fields {
		f := &fields[i]
		if f.Key != "" {
			f.Key = g.groupKey() + "." + f.Key
		}
		if f.Relation == "" {
			f.Relation = hasManyKind
			f.Target = child.String()
		}
	}
	return fields
}
