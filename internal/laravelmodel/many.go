package laravelmodel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
	"github.com/assurrussa/flint/tags"
)

const belongsToManyKind = "belongs_to_many"

// ManyRelation builds a selector backed by an existing Laravel belongs_to_many field.
type ManyRelation[T, R any] struct {
	creation       tags.Policy
	field          resource.Field
	name           string
	scope          func(context.Context, *model.Builder[R]) *model.Builder[R]
	label          func(R) string
	attach, detach func(context.Context, T, R) error
	pivotFields    []resource.Field
}

// BelongsToMany starts a form-only selector. The relation owns the join table and keys.
func BelongsToMany[T, R any](key, title, name string,
	scope func(context.Context, *model.Builder[R]) *model.Builder[R], label func(R) string, options ...fields.Option,
) ManyRelation[T, R] {
	f := fields.MultiSelect(key, title, nil, options...)
	f.RelationMany, f.HideOnIndex, f.HideOnDetail = true, true, true
	f.MaxItems = 100
	return ManyRelation[T, R]{field: f, name: name, scope: scope, label: label}
}

// MinItems sets the lower bound, including on create.
func (m ManyRelation[T, R]) MinItems(n int) ManyRelation[T, R] { m.field.MinItems = n; return m }

// MaxItems bounds the selection independently of the search result page.
func (m ManyRelation[T, R]) MaxItems(n int) ManyRelation[T, R] { m.field.MaxItems = n; return m }

// AllowAttach grants a change for a particular candidate parent and selected record.
func (m ManyRelation[T, R]) AllowAttach(fn func(context.Context, T, R) error) ManyRelation[T, R] {
	m.attach = fn
	return m
}

// AllowDetach grants removal of a particular existing link.
func (m ManyRelation[T, R]) AllowDetach(fn func(context.Context, T, R) error) ManyRelation[T, R] {
	m.detach = fn
	return m
}

// PivotFields declares editable scalar attributes persisted on the belongs_to_many join table.
func (m ManyRelation[T, R]) PivotFields(pivotFields ...resource.Field) ManyRelation[T, R] {
	m.pivotFields = clonePivotFields(pivotFields)
	return m
}

// Build finalizes a relation for ModelOptions.Relations. Missing grants deny that change.
func (m ManyRelation[T, R]) Build() Relation[T] {
	if m.field.Required && m.field.MinItems == 0 {
		m.field.MinItems = 1
	}
	m.field.Required = m.field.MinItems > 0
	m.field.Labels = maps.Clone(m.field.Labels)
	return Relation[T]{field: m.field, name: m.name, many: m.bind}
}

type manyBinding[T any] interface {
	tagPolicy() tags.Policy
	createdChoice(ctx context.Context, draft Draft[T], id string) (resource.Choice, error)
	metadata() resource.Field
	pivotSpecs() []compiledPivotField
	validationBinding() binding
	treeLookup() treeLookup
	current(ctx context.Context, parent T, lock bool) ([]string, error)
	currentPivot(ctx context.Context, parent T, ids []string, fp resolvedFieldPolicy) (map[string]map[string]any, error)
	resolve(ctx context.Context, draft *Draft[T], raw json.RawMessage,
		pivotRaw map[string]map[string]json.RawMessage, fp resolvedFieldPolicy, term string,
		preview *resource.FormPreview) (groupWriter[T], error)
}

type manyField[T, R any] struct {
	spec      ManyRelation[T, R]
	index     []int
	parentKey binding
	join      joinTableSpec
	pivot     []compiledPivotField
	target    relatedModel[R]
	tree      *treeBinding[R]
	ready     func(T) bool
	narrow    func(context.Context, Draft[T], *model.Builder[R]) *model.Builder[R]
}

func (m *manyField[T, R]) metadata() resource.Field         { return m.spec.field }
func (m *manyField[T, R]) pivotSpecs() []compiledPivotField { return m.pivot }

func (m *manyField[T, R]) validationBinding() binding {
	return binding{field: m.spec.field, index: m.index}
}

func (m *manyField[T, R]) treeLookup() treeLookup {
	if m.tree == nil {
		return nil
	}
	return m.tree.lookup
}

func (m ManyRelation[T, R]) validateField() error {
	f := m.field
	if f.ChoiceMode != "" && (f.ChoiceSearchColumn != "" || f.Tree != nil || f.ChoiceMode != listMode && f.ChoiceMode != "local") {
		return fmt.Errorf("relation %q requires exactly one choice mode", f.Key)
	}
	if m.creation.Mode != "" && (m.creation.Validate() != nil || f.Tree != nil || f.ChoiceMode == listMode || m.attach == nil) {
		return fmt.Errorf("relation %q needs a searchable selector, tag policy and attachment policy", f.Key)
	}
	if f.Component != "" || f.Column != "" || f.Initial != nil || f.Sortable || f.Searchable || f.Filter ||
		f.Upload != nil || f.Display != "" || f.Nullable || f.ListText != nil || f.ListLink != nil || f.ToggleFilter.Kind != "" {
		return fmt.Errorf("relation %q is a form selector, not a mapped column", f.Key)
	}
	return nil
}

func (m ManyRelation[T, R]) bind(parentKeyColumn string) (_ manyBinding[T], err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("invalid Laravel relationship %q: %v", m.name, v)
		}
	}()
	f := m.field
	if !publicKey.MatchString(f.Key) || strings.TrimSpace(f.Label) == "" || !f.Read || !f.Create && !f.Update ||
		f.MinItems < 0 || f.MaxItems < 1 || f.MaxItems > 1000 || f.MinItems > f.MaxItems || m.scope == nil || m.label == nil {
		return nil, fmt.Errorf("relation %q needs a readable editable field, valid bounds, scope and label", f.Key)
	}
	if err = m.validateField(); err != nil {
		return nil, err
	}
	field, ok := reflect.TypeFor[T]().FieldByNameFunc(func(n string) bool { return db.ColumnName(n) == m.name })
	tag, opts, _ := strings.Cut(field.Tag.Get("model"), ",")
	if !publicKey.MatchString(m.name) || !ok || !field.IsExported() || len(field.Index) != 1 ||
		field.Type != reflect.TypeFor[[]R]() || tag != belongsToManyKind || strings.Contains(opts, "scope=") {
		return nil, fmt.Errorf("relation %q requires a direct belongs_to_many slice with scope supplied by the selector", m.name)
	}
	model.Related[R](new(T), m.name)
	columns, err := mappedColumns(reflect.TypeFor[R]())
	if err != nil {
		return nil, err
	}
	key, err := primaryKey(reflect.TypeFor[R](), columns, "")
	if err != nil {
		return nil, err
	}
	target := relatedModel[R]{key: key, scope: m.scope, label: m.label}
	if f.ChoiceSearchColumn != "" {
		if _, err = target.choiceSearch(f); err != nil {
			return nil, err
		}
	}
	var tree *treeBinding[R]
	if f.Tree != nil {
		tree, err = compileTree(target, f, false)
		if err != nil {
			return nil, err
		}
	}
	pivotSpecs, pivotPublic, err := compilePivotFields(m.pivotFields)
	if err != nil {
		return nil, fmt.Errorf("relation %q: %w", f.Key, err)
	}
	m.field.PivotFields = pivotPublic
	parentCols, err := mappedColumns(reflect.TypeFor[T]())
	if err != nil {
		return nil, err
	}
	parentKey, err := primaryKey(reflect.TypeFor[T](), parentCols, parentKeyColumn)
	if err != nil {
		return nil, err
	}
	joinSpec := resolveJoinTableSpec[T, R](opts)
	return &manyField[T, R]{
		spec: m, index: field.Index, parentKey: parentKey, join: joinSpec, pivot: pivotSpecs, target: target, tree: tree,
	}, nil
}

type selectorBuckets[T any] struct {
	single  []Relation[T]
	virtual []relationBinding[T]
	many    []manyBinding[T]
	morphs  []morphBinding[T]
}

func compileSelectors[T any](
	d *resource.Descriptor,
	parentKeyColumn string,
	declared []Relation[T],
	fields []binding,
	columns map[string]binding,
	bulk []resource.BulkUpdate,
) ([]relationBinding[T], []manyBinding[T], []morphBinding[T], error) {
	var buckets selectorBuckets[T]
	names := map[string]bool{}
	for _, rel := range declared {
		if err := classifySelector(d, parentKeyColumn, rel, columns, names, &buckets); err != nil {
			return nil, nil, nil, err
		}
	}
	relations, err := compileRelations(buckets.single, fields, bulk)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, m := range buckets.morphs {
		for _, col := range []string{m.typeCol.field.Column, m.idCol.field.Column} {
			if col == parentKeyColumn {
				return nil, nil, nil, fmt.Errorf("morph_to %q column %q cannot collide with the primary key", m.field.Key, col)
			}
			for _, f := range fields {
				if (f.field.Create || f.field.Update) && f.field.Column == col {
					return nil, nil, nil, fmt.Errorf("morph_to %q column %q collides with writable field %q", m.field.Key, col, f.field.Key)
				}
			}
		}
	}
	relations = append(relations, buckets.virtual...)
	return relations, buckets.many, buckets.morphs, nil
}

func classifySelector[T any](
	d *resource.Descriptor,
	parentKeyColumn string,
	rel Relation[T],
	columns map[string]binding,
	names map[string]bool,
	buckets *selectorBuckets[T],
) error {
	if rel.many == nil && rel.virtual == nil && rel.morph == nil {
		if names[rel.name] {
			return fmt.Errorf("duplicate relationship %q", rel.name)
		}
		names[rel.name] = true
		buckets.single = append(buckets.single, rel)
		return nil
	}
	if names[rel.name] || slices.ContainsFunc(d.Fields, func(f resource.Field) bool { return f.Key == rel.field.Key }) {
		return fmt.Errorf("duplicate relationship or field %q", rel.field.Key)
	}
	names[rel.name] = true
	switch {
	case rel.morph != nil:
		bound, err := rel.morph(columns)
		if err != nil {
			return err
		}
		buckets.morphs = append(buckets.morphs, bound)
		d.Fields = append(d.Fields, bound.field)
	case rel.virtual != nil:
		bound, err := rel.virtual()
		if err != nil {
			return err
		}
		buckets.virtual = append(buckets.virtual, bound)
		d.Fields = append(d.Fields, bound.field.field)
	default:
		if !d.Versioned && !d.Snapshot {
			return errors.New("many-to-many forms require a revision or snapshot")
		}
		bound, err := rel.many(parentKeyColumn)
		if err != nil {
			return err
		}
		buckets.many = append(buckets.many, bound)
		d.Fields = append(d.Fields, bound.metadata())
	}
	return nil
}

func (s *store[T]) manyByKey(key string) manyBinding[T] {
	for _, m := range s.many {
		if m.metadata().Key == key {
			return m
		}
	}
	return nil
}

func (s *store[T]) bindManyDependency(plan *reactivePlan[T], step formStep[T], m manyBinding[T]) error {
	if m.tagPolicy().Mode != "" {
		return fmt.Errorf("dependent relation %q cannot create tags without a stable scope", step.key)
	}
	if step.bindMany == nil {
		return fmt.Errorf("relation %q requires DependentRelation", step.key)
	}
	ready := func(row T) bool {
		run := reactionRun[T]{draft: Draft[T]{Current: row}}
		return run.ready(plan, step)
	}
	if err := step.bindMany(m, ready); err != nil {
		return err
	}
	for _, key := range step.deps {
		if !reactiveScalar(plan.bindings[key]) {
			return fmt.Errorf("relation %q requires a scalar form dependency, got %q", step.key, key)
		}
		if err := plan.addDependency(s, key); err != nil {
			return err
		}
	}
	plan.manyDeps[step.key] = step.deps
	return nil
}

func manySearchTerm(f resource.Field, search *resource.FormSearch) (string, error) {
	if search == nil || search.Field != f.Key {
		return "", nil
	}
	if f.ChoiceSearchColumn == "" {
		return "", resource.ErrInvalidQuery
	}
	return strings.TrimSpace(search.Term), nil
}

func (s *store[T]) validatePivotRelationKeys(pivotValues map[string]map[string]map[string]json.RawMessage) error {
	for pivotRelKey := range pivotValues {
		if s.manyByKey(pivotRelKey) == nil {
			return codedValidation(map[string]fieldProblem{
				formErrorKey: {code: unknownFieldCode, message: unknownFieldMessage},
			})
		}
	}
	return nil
}

func (s *store[T]) resolveManyFor(ctx context.Context, draft *Draft[T], input resource.Mutation,
	search *resource.FormSearch, preview *resource.FormPreview, writes []groupWriter[T], fp resolvedFieldPolicy,
) ([]groupWriter[T], error) {
	if err := s.validatePivotRelationKeys(input.PivotValues); err != nil {
		return nil, err
	}
	op := resource.Create
	if draft.Original != nil {
		op = resource.Update
	}
	for _, m := range s.many {
		f := m.metadata()
		raw, supplied := input.Values[f.Key]
		pivotRaw := input.PivotValues[f.Key]
		if supplied && raw == nil {
			return nil, codedValidation(map[string]fieldProblem{f.Key: invalidChoice()})
		}
		if !fp.canWrite(f, op) {
			if raw != nil || len(pivotRaw) > 0 || search != nil && search.Field == f.Key {
				return nil, resource.ErrForbidden
			}
			if !draft.Saving || op != resource.Update {
				continue
			}
		}
		term, err := manySearchTerm(f, search)
		if err != nil {
			return nil, err
		}
		run := reactionRun[T]{draft: *draft, result: *preview}
		if !run.ready(s.reactive, formStep[T]{deps: s.reactive.manyDeps[f.Key]}) {
			preview.Disabled = append(preview.Disabled, f.Key)
			if !draft.Saving {
				continue
			}
		}
		raw, err = s.resolveTags(ctx, draft, m, raw)
		if err != nil {
			return nil, err
		}
		write, err := m.resolve(ctx, draft, raw, pivotRaw, fp, term, preview)
		if err != nil {
			return nil, err
		}
		if write != nil {
			writes = append(writes, write)
		}
	}
	return writes, nil
}
