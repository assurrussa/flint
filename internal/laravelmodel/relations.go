package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const (
	choiceLimit          = 50
	choiceScanTimeout    = 2 * time.Second
	maxChoiceScanBatches = 20
)

// Relation describes a single native belongs_to field for a resource.
type Relation[T any] struct {
	field resource.Field
	name  string
	bind  func(binding) (relationBinding[T], error)
	err   error
}

type relationBinding[T any] struct {
	field  binding
	load   func(context.Context, *model.Builder[T]) (*model.Builder[T], error)
	label  func(T) any
	list   func(context.Context, *db.DB, reflect.Value) ([]resource.Choice, bool, error)
	check  func(context.Context, any) error
	search func(context.Context, *db.DB, string) ([]resource.Choice, error)
}

// BelongsTo declares a readable resource field for the foreign key of
// a Laravel belongs_to association with an int64 or string owner key.
// Scope must only add WHERE predicates to the supplied builder. The same
// grouped predicates constrain labels, form choices and assignments.
func BelongsTo[T, R any](
	key, title, name string,
	scope func(context.Context, *model.Builder[R]) *model.Builder[R],
	label func(R) string,
	options ...fields.Option,
) Relation[T] {
	field := fields.Integer(key, title, options...)
	relatedKey, column, err := nativeAssociationColumns[T, R](name)
	if err == nil && relatedKey.scalarType().Kind() == reflect.String {
		field.Kind = resource.Text
	}
	if field.Column == "" {
		field.Column = column
	}
	if err == nil && field.Column != column {
		err = fmt.Errorf("relation %q does not link field %q to the related ID", name, field.Key)
	}
	return Relation[T]{field: field, name: name, err: err, bind: func(f binding) (relationBinding[T], error) {
		return bindBelongsTo[T](name, f, relatedKey, scope, label)
	}}
}

type relatedScope[R any] func(*model.Builder[R]) *model.Builder[R]

type relatedModel[R any] struct {
	key            binding
	scope          func(context.Context, *model.Builder[R]) *model.Builder[R]
	label          func(R) string
	eligible       func(context.Context, []R, relatedScope[R]) ([]R, error)
	validateNative func(context.Context, R, relatedScope[R]) (bool, error)
}

func bindBelongsTo[T, R any](
	name string, field, key binding,
	scope func(context.Context, *model.Builder[R]) *model.Builder[R],
	label func(R) string,
) (_ relationBinding[T], err error) {
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("invalid Laravel relation %q: %v", name, failure)
		}
	}()
	if scope == nil && (field.field.Create || field.field.Update) || label == nil || !relationField(field) {
		return relationBinding[T]{}, fmt.Errorf(
			"relation %q requires a readable key field without a custom renderer, filter or sort", name,
		)
	}
	fk, scoped, err := associationField[T, R](name)
	if err != nil {
		return relationBinding[T]{}, err
	}
	target := relatedModel[R]{key: key, scope: scope, label: label}
	if scoped && (field.field.Create || field.field.Update) {
		pk, err := model.KeyField(reflect.TypeFor[R]())
		if err != nil {
			return relationBinding[T]{}, err
		}
		target.eligible = nativeRelatedChoices[T, R](name, fk.Index, pk.Index)
		target.validateNative = func(ctx context.Context, candidate R, restrict relatedScope[R]) (bool, error) {
			var parent T
			model.Associate(&parent, name, &candidate)
			resolved, err := restrict(model.Related[R](&parent, name)).LockForUpdate().First(ctx)
			if db.IsNotFound(err) {
				return false, nil
			}
			if err != nil {
				return false, err
			}
			return sameRelatedRow(candidate, resolved, pk.Index), nil
		}
	}
	var search func(context.Context, *db.DB, string) ([]resource.Choice, error)
	if field.field.RelationSearchColumn != "" {
		search, err = target.searchHandler(field.field)
		if err != nil {
			return relationBinding[T]{}, err
		}
	}
	return relationBinding[T]{
		field: field,
		load: func(ctx context.Context, query *model.Builder[T]) (*model.Builder[T], error) {
			if scope == nil {
				return query.With(name), nil
			}
			predicates, err := target.predicates(ctx)
			if err != nil {
				return nil, err
			}
			return query.WithQuery(name, predicates), nil
		},
		label: func(row T) any {
			value, _ := reflect.ValueOf(row).FieldByIndex(fk.Index).Interface().(*R)
			if value == nil {
				return nil
			}
			return label(*value)
		},
		list:   target.choices,
		search: search,
		check: func(ctx context.Context, raw any) error {
			return target.validate(ctx, field.field.Key, raw)
		},
	}, nil
}

func relationField(f binding) bool {
	field := f.field
	kind := f.scalarType().Kind()
	supported := field.Kind == resource.Integer && kind == reflect.Int64 || field.Kind == resource.Text && kind == reflect.String
	return supported && field.Read && !field.Filter && !field.Sortable && field.ToggleFilter.Kind == "" && field.Component == "" &&
		len(f.index) == 1
}

func associationField[T, R any](name string) (reflect.StructField, bool, error) {
	parent := reflect.TypeFor[T]()
	fk, ok := parent.FieldByNameFunc(func(goName string) bool { return db.ColumnName(goName) == name })
	if !ok || !fk.IsExported() || len(fk.Index) != 1 || fk.Type != reflect.TypeFor[*R]() {
		return reflect.StructField{}, false, fmt.Errorf("relation %q requires a direct *%s belongs_to", name, reflect.TypeFor[R]())
	}
	tag, options, _ := strings.Cut(fk.Tag.Get("model"), ",")
	if tag != "belongs_to" {
		return reflect.StructField{}, false, fmt.Errorf("relation %q must be belongs_to", name)
	}
	for option := range strings.SplitSeq(options, ",") {
		if strings.HasPrefix(option, "scope=") {
			return fk, true, nil
		}
	}
	return fk, false, nil
}

// nativeAssociationColumns lets Laravel resolve the FK. The existing probe
// observes the single mapped column assigned by Associate, rather than
// guessing it from the relation name or parsing the ORM's key options.
func nativeAssociationColumns[T, R any](name string) (_ binding, _ string, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("invalid Laravel relation %q: %v", name, failure)
		}
	}()
	columns, err := mappedColumns(reflect.TypeFor[R]())
	if err != nil {
		return binding{}, "", err
	}
	association, _, err := associationField[T, R](name)
	if err != nil {
		return binding{}, "", err
	}
	key, err := nativeOwnerKey[R](association, columns)
	if err != nil {
		return binding{}, "", err
	}
	const numericProbe = 941
	const textProbe = "flint-relation-probe"
	var child T
	var related R
	probe := reflect.ValueOf(&related).Elem().FieldByIndex(key.index)
	if probe.Kind() == reflect.Pointer {
		probe.Set(reflect.New(probe.Type().Elem()))
		probe = probe.Elem()
	}
	if probe.Kind() == reflect.String {
		probe.SetString(textProbe)
	} else {
		probe.SetInt(numericProbe)
	}
	value, _ := relationKey(probe)
	model.Associate(&child, name, &related)
	parentColumns, err := mappedColumns(reflect.TypeFor[T]())
	if err != nil {
		return binding{}, "", err
	}
	var matched string
	row := reflect.ValueOf(child)
	for column, bound := range parentColumns {
		if len(bound.index) != 1 || bound.scalarType().Kind() != probe.Kind() {
			continue
		}
		if id, held := relationKey(row.FieldByIndex(bound.index)); held && id == value {
			if matched != "" {
				return binding{}, "", fmt.Errorf("relation %q did not identify one foreign key", name)
			}
			matched = column
		}
	}
	if matched == "" {
		return binding{}, "", fmt.Errorf("relation %q does not link a native foreign key to the related ID", name)
	}
	return key, matched, nil
}

func nativeOwnerKey[R any](association reflect.StructField, columns map[string]binding) (binding, error) {
	_, options, _ := strings.Cut(association.Tag.Get("model"), ",")
	for option := range strings.SplitSeq(options, ",") {
		if name, ok := strings.CutPrefix(option, "owner_key="); ok {
			key, present := columns[name]
			if present {
				kind := key.typ.Kind()
				if kind == reflect.String || kind == reflect.Int64 {
					return key, nil
				}
			}
			return binding{}, fmt.Errorf("unsupported related owner key %q", name)
		}
	}
	key, err := primaryKey(reflect.TypeFor[R](), columns)
	if err != nil {
		return binding{}, err
	}
	if kind := key.scalarType().Kind(); kind != reflect.String && kind != reflect.Int64 {
		return binding{}, errors.New("a belongs_to field requires an int64 or string owner key")
	}
	return key, nil
}

func choiceKey(value any) string {
	switch v := value.(type) {
	case int64:
		return strconv.FormatInt(v, 10)
	case string:
		return v
	default:
		return ""
	}
}

func (r relatedModel[R]) choice(model R) resource.Choice {
	id, _ := relationKey(reflect.ValueOf(model).FieldByIndex(r.key.index))
	return resource.Choice{Value: choiceKey(id), Label: r.label(model)}
}

func (r relatedModel[R]) choices(ctx context.Context, conn *db.DB, current reflect.Value) ([]resource.Choice, bool, error) {
	predicates, err := r.predicates(conn.Context(ctx))
	if err != nil {
		return nil, false, err
	}
	query := predicates(model.Query[R]().On(conn))
	rows, err := r.visibleChoices(conn.Context(ctx), query, predicates)
	if err != nil {
		return nil, false, err
	}
	id, held := relationKey(current)
	value := choiceKey(id)
	items := make([]resource.Choice, 0, len(rows)+1)
	found := false
	for _, row := range rows {
		item := r.choice(row)
		found = found || held && item.Value == value
		items = append(items, item)
	}
	if !held || found {
		return items, found, nil
	}
	// Keep an authorized current choice outside the bounded list. Do not
	// expose the ID of an unavailable row.
	row, err := query.WhereEq(r.key.field.Column, id).First(ctx)
	if db.IsNotFound(err) {
		return items, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if candidate, _ := relationKey(reflect.ValueOf(row).FieldByIndex(r.key.index)); candidate != id {
		return items, false, nil
	}
	if r.eligible != nil {
		allowed, err := r.eligible(conn.Context(ctx), []R{row}, predicates)
		if err != nil || len(allowed) == 0 {
			return items, false, err
		}
	}
	return append(items, r.choice(row)), true, nil
}

// Use the normal single-query choice path unless the model has a native
// scope to apply. Validate candidates in ORM batches before counting them
// toward the screen's choice limit.
func (r relatedModel[R]) visibleChoices(ctx context.Context, query *model.Builder[R], restrict relatedScope[R]) ([]R, error) {
	if r.eligible == nil {
		return query.OrderBy(r.key.field.Column).Limit(choiceLimit).Get(ctx)
	}
	ctx, cancel := context.WithTimeout(ctx, choiceScanTimeout)
	defer cancel()
	rows := make([]R, 0, choiceLimit)
	batches := 0
	for candidates, err := range query.ChunkByID(ctx, choiceLimit) {
		if err != nil {
			return nil, err
		}
		allowed, err := r.eligible(ctx, candidates, restrict)
		if err != nil {
			return nil, err
		}
		if missing := choiceLimit - len(rows); len(allowed) >= missing {
			return append(rows, allowed[:missing]...), nil
		}
		rows = append(rows, allowed...)
		batches++
		if batches == maxChoiceScanBatches {
			break
		}
	}
	return rows, nil
}

func nativeRelatedChoices[T, R any](name string, index, pk []int) func(context.Context, []R, relatedScope[R]) ([]R, error) {
	return func(ctx context.Context, candidates []R, restrict relatedScope[R]) ([]R, error) {
		parents := make([]T, len(candidates))
		for i := range candidates {
			model.Associate(&parents[i], name, &candidates[i])
		}
		if err := model.LoadManyQuery(ctx, parents, name, restrict); err != nil {
			return nil, err
		}
		allowed := make([]R, 0, len(candidates))
		for i, parent := range parents {
			loaded, _ := reflect.ValueOf(parent).FieldByIndex(index).Interface().(*R)
			if loaded != nil && sameRelatedRow(candidates[i], *loaded, pk) {
				allowed = append(allowed, candidates[i])
			}
		}
		return allowed, nil
	}
}

func sameRelatedRow[R any](expected, actual R, primary []int) bool {
	left := reflect.ValueOf(expected).FieldByIndex(primary).Interface()
	right := reflect.ValueOf(actual).FieldByIndex(primary).Interface()
	return reflect.DeepEqual(left, right)
}

func (r relatedModel[R]) validate(ctx context.Context, field string, raw any) error {
	value, held := relationKey(reflect.ValueOf(raw))
	if !held {
		return nil
	}
	predicates, err := r.predicates(ctx)
	if err != nil {
		return err
	}
	candidate, err := predicates(model.Query[R]()).WhereEq(r.key.field.Column, value).LockForUpdate().First(ctx)
	found := err == nil
	if found {
		actual, ok := relationKey(reflect.ValueOf(candidate).FieldByIndex(r.key.index))
		found = ok && actual == value
	}
	if found && r.validateNative != nil {
		found, err = r.validateNative(ctx, candidate, predicates)
	}
	if db.IsNotFound(err) || err == nil && !found {
		return codedValidation(map[string]fieldProblem{field: {
			code: "invalid_choice", message: "Select an available option.",
		}})
	}
	return err
}

// predicates prepares only the host's predicate group. Do not silently
// drop a connection switch or a non-predicate clause from the authorization
// callback. ToSQL checks the shape without issuing any database queries.
func (r relatedModel[R]) predicates(ctx context.Context) (func(*model.Builder[R]) *model.Builder[R], error) {
	base := model.Query[R]()
	var candidate *model.Builder[R]
	applied := base.Scope(func(q *model.Builder[R]) *model.Builder[R] {
		candidate = r.scope(ctx, q)
		if candidate == nil {
			return q
		}
		return candidate
	})
	invalid := errors.New("relationship scope must add WHERE predicates without changing the connection")
	if candidate == nil {
		return nil, invalid
	}
	conn, err := builderConnection(ctx, r.key.field.Column, applied)
	if err != nil {
		return nil, err
	}
	if conn != db.From(ctx) {
		return nil, invalid
	}
	group := func(q *model.Builder[R]) *model.Builder[R] {
		return q.WhereGroup(func(*model.Builder[R]) *model.Builder[R] { return candidate })
	}
	filtered := group(base)
	unfilteredSQL, _, err := base.ToSQL(ctx)
	if err != nil {
		return nil, err
	}
	filteredSQL, _, err := filtered.ToSQL(ctx)
	if err != nil {
		return nil, err
	}
	if filteredSQL == unfilteredSQL {
		return nil, invalid
	}
	// Compare a paged shape too: a per-parent limit is otherwise dormant.
	for _, pair := range [][2]*model.Builder[R]{
		{applied, filtered},
		{applied.Limit(1).Offset(1), filtered.Limit(1).Offset(1)},
	} {
		got, _, err := pair[0].ToSQL(ctx)
		if err != nil {
			return nil, err
		}
		want, _, err := pair[1].ToSQL(ctx)
		if err != nil {
			return nil, err
		}
		if got != want {
			return nil, invalid
		}
	}
	return group, nil
}

func relationKey(value reflect.Value) (any, bool) {
	if !value.IsValid() {
		return nil, false
	}
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil, false
		}
		value = value.Elem()
	}
	switch value.Kind() {
	case reflect.Int64:
		return value.Int(), true
	case reflect.String:
		return value.String(), true
	default:
		return nil, false
	}
}

func withRelationFields[T any](fields []resource.Field, relations []Relation[T]) ([]resource.Field, error) {
	if len(relations) == 0 {
		return fields, nil
	}
	result := make([]resource.Field, 0, len(fields)+len(relations))
	result = append(result, fields...)
	for _, relation := range relations {
		if relation.err != nil {
			return nil, relation.err
		}
		result = append(result, relation.field)
	}
	return result, nil
}

func compileRelations[T any](declared []Relation[T], fields []binding, bulk []resource.BulkUpdate) ([]relationBinding[T], error) {
	var relations []relationBinding[T]
	seen := map[string]bool{}
	for _, spec := range declared {
		key := spec.field.Key
		if spec.bind == nil || seen[spec.name] {
			return nil, fmt.Errorf("invalid or duplicate belongs_to field %q", key)
		}
		found := false
		for i, field := range fields {
			if field.field.Key != key {
				continue
			}
			relation, err := spec.bind(field)
			if err != nil {
				return nil, err
			}
			for j, other := range fields {
				if j != i && other.field.Column == field.field.Column {
					return nil, fmt.Errorf("belongs_to field %q cannot expose its foreign key through %q", key, other.field.Key)
				}
			}
			for _, action := range bulk {
				if _, exists := action.Values[key]; exists {
					return nil, fmt.Errorf("bulk update %q cannot assign a relationship", action.Key)
				}
			}
			relations, found = append(relations, relation), true
			fields[i].relation = true
			break
		}
		if !found {
			return nil, fmt.Errorf("unknown belongs_to field %q", key)
		}
		seen[spec.name] = true
	}
	return relations, validateSearchableRelationFields(fields)
}

func validateSearchableRelationFields(fields []binding) error {
	for _, field := range fields {
		if field.field.RelationSearchColumn != "" && !field.relation {
			return fmt.Errorf("field %q: SearchChoicesBy requires a belongs-to field", field.field.Key)
		}
	}
	return nil
}

func (s *store[T]) withRelations(ctx context.Context, query *model.Builder[T]) (*model.Builder[T], error) {
	if len(s.relations) == 0 {
		return query, nil
	}
	conn, err := s.scopeConnection(ctx, query)
	if err != nil {
		return nil, err
	}
	for _, related := range s.relations {
		query, err = related.load(conn.Context(ctx), query)
		if err != nil {
			return nil, err
		}
	}
	return query, nil
}

func (s *store[T]) formChoices(
	ctx context.Context, query *model.Builder[T], op resource.Operation, row reflect.Value, record resource.Record,
) (resource.Record, error) {
	record = s.staticFormChoices(op, record)
	if len(s.relations) == 0 {
		return record, nil
	}
	conn, err := s.scopeConnection(ctx, query)
	if err != nil {
		return resource.Record{}, err
	}
	for _, relation := range s.relations {
		if !relation.field.writable(op) {
			continue
		}
		var current reflect.Value
		if row.IsValid() {
			current = row.FieldByIndex(relation.field.index)
		}
		items, hasCurrent, err := relation.list(ctx, conn, current)
		if err != nil {
			return resource.Record{}, err
		}
		if record.Choices == nil {
			record.Choices = make(map[string][]resource.Choice)
		}
		key := relation.field.field.Key
		record.Choices[key] = items
		if relation.search != nil {
			record.SearchableChoices = append(record.SearchableChoices, key)
		}
		if hasCurrent {
			value, _ := relationKey(current)
			record.Values[key] = choiceKey(value)
		}
	}
	return record, nil
}

func (s *store[T]) validateRelations(ctx context.Context, changes map[string]any) error {
	for _, relation := range s.relations {
		if raw, supplied := changes[relation.field.field.Column]; supplied {
			if err := relation.check(ctx, raw); err != nil {
				return err
			}
		}
	}
	return nil
}
