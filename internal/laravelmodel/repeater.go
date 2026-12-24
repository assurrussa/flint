package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

// Group binds a child type at registration and keeps its writer private to the parent.
type Group[T any] interface {
	groupKey() string
	bindGroup(parent *store[T], controls map[string]binding) (boundGroup[T], error)
}

type boundGroup[T any] interface {
	groupKey() string
	metadata() resource.Repeater
	developerGroup(all map[string]Compiled) DeveloperRepeater
	dependencies() []string
	sectionRows(ctx context.Context, parent *T) ([]resource.RevisionedID, error)
	prepare(
		ctx context.Context, draft *Draft[T], input resource.Mutation, search *resource.FormSearch,
	) ([]resource.FormRow, groupWriter[T], error)
	detail(ctx context.Context, parent T) ([]resource.FormRow, error)
	historyRows(ctx context.Context, parent T) ([]map[string]any, error)
	historyFields(ctx context.Context, parent T) ([]resource.Field, map[string]bool, error)
}

type groupWriter[T any] func(context.Context, T) error

// RepeaterSpec declares the writable subset of an owned has_many relation.
type RepeaterSpec[T, R any] struct {
	key, label, revision, position string
	labels                         map[string]string
	min, max                       int
	fields                         []resource.Field
	relations                      []Relation[R]
	reactions                      []Reaction[R]
	rules                          map[string]resource.FieldRules
	authorize                      func(context.Context, resource.Operation, T, *R) error
}

// Repeater starts a one-level group. The host must declare its row policy.
func Repeater[T, R any](key, label string) RepeaterSpec[T, R] {
	return RepeaterSpec[T, R]{key: key, label: label, revision: "revision", max: 100}
}

func (g RepeaterSpec[T, R]) groupKey() string { return g.key }

// Fields declares the ordinary and calculated controls in a row.
func (g RepeaterSpec[T, R]) Fields(fields ...resource.Field) RepeaterSpec[T, R] {
	g.fields = slices.Clone(fields)
	for i, f := range g.fields {
		g.fields[i].Options = slices.Clone(f.Options)
		g.fields[i].Labels = maps.Clone(f.Labels)
	}
	return g
}

// Relations declares native belongs_to selectors in each row.
func (g RepeaterSpec[T, R]) Relations(v ...Relation[R]) RepeaterSpec[T, R] {
	g.relations = slices.Clone(v)
	return g
}

// Reactive adds row computations and choice sources.
func (g RepeaterSpec[T, R]) Reactive(v ...Reaction[R]) RepeaterSpec[T, R] {
	g.reactions = slices.Clone(v)
	return g
}

// Rules adds local field conditions.
func (g RepeaterSpec[T, R]) Rules(v map[string]resource.FieldRules) RepeaterSpec[T, R] {
	g.rules = maps.Clone(v)
	return g
}

// Labels supplies translations of the group label.
func (g RepeaterSpec[T, R]) Labels(v map[string]string) RepeaterSpec[T, R] {
	g.labels = maps.Clone(v)
	return g
}

// MinItems requires at least n rows when saving.
func (g RepeaterSpec[T, R]) MinItems(n int) RepeaterSpec[T, R] { g.min = n; return g }

// MaxItems bounds the whole collection, including saved rows.
func (g RepeaterSpec[T, R]) MaxItems(n int) RepeaterSpec[T, R] { g.max = n; return g }

// Reorderable persists one-based positions in the supplied column.
func (g RepeaterSpec[T, R]) Reorderable(column string) RepeaterSpec[T, R] {
	g.position = column
	return g
}

// Revision names the version column of a child row.
func (g RepeaterSpec[T, R]) Revision(column string) RepeaterSpec[T, R] { g.revision = column; return g }

// Authorize checks each stored row for List and each requested operation.
// Create and Update also check the proposed values before writing.
func (g RepeaterSpec[T, R]) Authorize(fn func(context.Context, resource.Operation, T, *R) error) RepeaterSpec[T, R] {
	g.authorize = fn
	return g
}

type groupBinding[T, R any] struct {
	spec              RepeaterSpec[T, R]
	parent            *store[T]
	child             *store[R]
	association       []int
	foreign, position binding
}

func compileFormPresentation[T any](
	d *resource.Descriptor, p resource.Presentation, overflow []resource.RowAction, groups []Group[T],
) error {
	// A group may appear in a layout without publishing its contents on the index.
	fields := d.Fields
	for _, g := range groups {
		if v := reflect.ValueOf(g); !v.IsValid() || v.Kind() == reflect.Pointer && v.IsNil() {
			return errors.New("missing repeater")
		}
		d.Fields = append(d.Fields, resource.Field{Key: g.groupKey(), Kind: "repeater", Read: true, Create: true, Update: true})
	}
	err := compilePresentation(d, p, overflow)
	d.Fields = fields
	return err
}

func (s *store[T]) compileForm(parent map[string]binding) error {
	s.parentFields = parent
	controls := make(map[string]binding, len(s.fields))
	for _, f := range s.fields {
		controls[f.field.Key] = f
		if code := f.field.Currency; code != "" &&
			(f.field.Kind != resource.Integer || len(code) != 3 || strings.Trim(code, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "") {
			return fmt.Errorf("field %q requires an integer amount and three-letter currency", f.field.Key)
		}
	}
	seen := map[string]bool{}
	for _, spec := range s.options.Repeaters {
		key := spec.groupKey()
		if !s.descriptor.Versioned || !publicKey.MatchString(key) || s.manyByKey(key) != nil ||
			seen[key] || controls[key].field.Key != "" {
			return fmt.Errorf("repeater %q requires a unique key and versioned parent", key)
		}
		seen[key] = true
		g, err := spec.bindGroup(s, controls)
		if err != nil {
			return fmt.Errorf("repeater %q: %w", key, err)
		}
		s.groups = append(s.groups, g)
	}
	if err := s.compileReactive(); err != nil {
		return err
	}
	// Rows run before aggregates. A row can depend only on a plain parent
	// control, never a value still awaiting a parent reaction.
	for _, g := range s.groups {
		for _, field := range s.reactiveFields() {
			if slices.Contains(g.dependencies(), field.Key) {
				return fmt.Errorf("repeater %q cannot depend on reactive parent field %q", g.groupKey(), field.Key)
			}
		}
	}
	return nil
}

func (g RepeaterSpec[T, R]) bindGroup(parent *store[T], controls map[string]binding) (boundGroup[T], error) {
	if strings.TrimSpace(g.label) == "" || g.min < 0 || g.max < 1 || g.max < g.min ||
		g.max > 10000 || g.authorize == nil || g.revision == "" {
		return nil, errors.New("provide a label, row policy, revision and valid item bounds")
	}
	f, ok := reflect.TypeFor[T]().FieldByNameFunc(func(n string) bool { return db.ColumnName(n) == g.key })
	if !ok || !f.IsExported() || len(f.Index) != 1 || f.Type != reflect.TypeFor[[]R]() ||
		strings.Split(f.Tag.Get("model"), ",")[0] != "has_many" {
		return nil, errors.New("expected a directly mapped has_many collection")
	}
	for _, field := range g.fields {
		if field.Upload != nil || field.UploadProfile != nil || field.Kind == resource.RichText || field.Slug != nil ||
			field.Component != "" || field.Rating != nil || !field.Read || field.Create != field.Update {
			return nil, fmt.Errorf("unsupported repeater field %q", field.Key)
		}
	}
	if slices.ContainsFunc(g.relations, func(r Relation[R]) bool { return r.many != nil }) {
		return nil, errors.New("many-to-many selectors belong on the parent form")
	}
	if err := validateChoiceSearchFields(g.fields); err != nil {
		return nil, err
	}
	child, err := compileModel(resource.Definition[R]{
		Key: "row", Title: g.label, Fields: g.fields,
		Concurrency: resource.Concurrency{RevisionColumn: g.revision}, Presentation: resource.Presentation{Rules: g.rules},
	},
		Options[R]{
			Connection: parent.options.Connection,
			Relations:  g.relations, Reactive: g.reactions,
			Scope: func(_ context.Context, q *model.Builder[R]) *model.Builder[R] { return q },
		})
	if err != nil {
		return nil, err
	}
	if err = child.compileForm(controls); err != nil {
		return nil, err
	}
	m := manager[T, R]{parent: parent, target: child, spec: Related[T, R](g.key, "row").AllowCreate().AllowEdit()}
	if err = m.validate(); err != nil {
		return nil, err
	}
	if len(m.ParentFields()) > 0 {
		return nil, errors.New("the parent key is managed by the repeater")
	}
	result := &groupBinding[T, R]{spec: g, parent: parent, child: child, association: f.Index, foreign: m.foreign}
	if err = result.bindPosition(); err != nil {
		return nil, err
	}
	return result, nil
}

func (g *groupBinding[T, R]) bindPosition() error {
	name := g.spec.position
	if name == "" {
		return nil
	}
	columns, err := mappedColumns(reflect.TypeFor[R]())
	if err != nil {
		return err
	}
	b, ok := columns[name]
	if !ok || len(b.index) != 1 || !signedInteger(b.typ.Kind()) || reflect.New(b.typ).Elem().OverflowInt(int64(2*g.spec.max)) ||
		name == g.foreign.field.Column || name == g.child.revision.field.Column || name == g.child.key.field.Column ||
		slices.ContainsFunc(g.child.fields, func(f binding) bool { return f.field.Column == name }) {
		return fmt.Errorf("invalid position column %q", name)
	}
	g.position = b
	return nil
}

func (g *groupBinding[T, R]) groupKey() string       { return g.spec.key }
func (g *groupBinding[T, R]) dependencies() []string { return g.child.reactiveParentDeps() }

func (g *groupBinding[T, R]) metadata() resource.Repeater {
	spec := g.spec
	descriptor := g.child.Definition()
	var rules map[string]resource.FieldRules
	if descriptor.Presentation != nil {
		rules = descriptor.Presentation.Rules
	}
	fields := descriptor.Fields
	split := len(fields) - len(spec.relations)
	fields = slices.Concat(fields[split:], fields[:split])
	reactive := g.child.reactiveFields()
	for _, rel := range g.child.relations {
		if rel.search != nil {
			reactive = append(reactive, resource.ReactiveField{Key: rel.field.field.Key, Searchable: true})
		}
	}
	return resource.Repeater{
		Key: spec.key, Label: spec.label, Labels: maps.Clone(spec.labels),
		Min: spec.min, Max: spec.max, Reorderable: spec.position != "",
		Fields: fields, Rules: rules, InitialValues: g.child.createValuesFor(resolvedFieldPolicy{}), Reactive: reactive,
	}
}
