package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/modelscope"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const choiceLimit = 50

// Relation describes a native relationship selector or read-only projection for a resource.
type Relation[T any] struct {
	many    func(string) (manyBinding[T], error)
	virtual func() (relationBinding[T], error)
	morph   func(map[string]binding) (morphBinding[T], error)
	field   resource.Field
	name    string
	bind    func(binding) (relationBinding[T], error)
}

type relationBinding[T any] struct {
	source        any
	dependent     bool
	initialFilter string
	field         binding
	target        reflect.Type
	load          func(context.Context, *model.Builder[T]) (*model.Builder[T], error)
	label         func(T) any
	list          func(context.Context, *db.DB, reflect.Value, bool) ([]resource.Choice, bool, error)
	lookup        func(context.Context, *db.DB, reflect.Value, bool) ([]resource.Choice, bool, error)
	check         func(context.Context, string, any) error
	search        choiceLookup
	tree          treeLookup
}

// BelongsTo declares a readable resource field for the foreign key of
// a Laravel belongs_to association targeting the related model's int64 or string ID.
// Scope must only add WHERE predicates to the supplied builder. The same
// grouped predicates constrain labels, form choices and assignments.
func BelongsTo[T, R any](
	key, title, name string,
	scope func(context.Context, *model.Builder[R]) *model.Builder[R],
	label func(R) string,
	options ...fields.Option,
) Relation[T] {
	field := fields.Integer(key, title, options...)
	if field.Column == "" {
		field.Column = name + "_id"
	}
	return Relation[T]{field: field, name: name, bind: func(f binding) (relationBinding[T], error) {
		return bindBelongsTo[T](name, f, scope, label)
	}}
}

// WithQuickCreate enables an inline "+ Create" modal on this BelongsTo selector
// targeting another registered resource. Optional fieldKeys restrict the modal
// form to those creatable fields in order.
func (r Relation[T]) WithQuickCreate(targetResource string, fieldKeys ...string) Relation[T] {
	r.field.QuickCreate = &resource.QuickCreateConfig{
		Resource: targetResource,
		Fields:   slices.Clone(fieldKeys),
	}
	return r
}

type relatedModel[R any] struct {
	key   binding
	scope func(context.Context, *model.Builder[R]) *model.Builder[R]
	label func(R) string
}

func bindBelongsTo[T, R any](
	name string, field binding,
	scope func(context.Context, *model.Builder[R]) *model.Builder[R],
	label func(R) string,
) (_ relationBinding[T], err error) {
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("invalid Laravel relation %q: %v", name, failure)
		}
	}()
	if scope == nil || label == nil || !relationField(field) {
		return relationBinding[T]{}, fmt.Errorf(
			"relation %q requires a readable integer or string key without a custom renderer, filter or sort", name,
		)
	}
	fk, err := associationField[T, R](name)
	if err != nil {
		return relationBinding[T]{}, err
	}
	key, err := associationKey[T, R](name, field)
	if err != nil {
		return relationBinding[T]{}, err
	}
	target := relatedModel[R]{key: key, scope: scope, label: label}
	var initialFilter string
	if field.field.Initial != nil {
		initialFilter = field.field.Initial.Filter
	}
	var search choiceLookup
	if field.field.ChoiceSearchColumn != "" {
		search, err = target.choiceSearch(field.field)
		if err != nil {
			return relationBinding[T]{}, err
		}
	}
	var tree *treeBinding[R]
	if field.field.Tree != nil {
		tree, err = compileTree(target, field.field, reflect.TypeFor[T]() == reflect.TypeFor[R]())
		if err != nil {
			return relationBinding[T]{}, err
		}
	}
	listFn := target.choices
	var treeFn treeLookup
	checkFn := func(ctx context.Context, _ string, raw any) error {
		return target.validate(ctx, field.field.Key, raw)
	}
	if tree != nil {
		listFn = target.currentChoice
		treeFn = tree.lookup
		checkFn = func(ctx context.Context, currentID string, raw any) error {
			return tree.validateWrite(ctx, field.field.Key, currentID, raw)
		}
	}
	return relationBinding[T]{
		field: field, target: reflect.TypeFor[R](), initialFilter: initialFilter, source: target,
		load: func(ctx context.Context, query *model.Builder[T]) (*model.Builder[T], error) {
			predicates, err := target.predicates(ctx)
			if err != nil {
				return nil, err
			}
			return query.WithWhere(name, predicates), nil
		},
		label: func(row T) any {
			value, _ := reflect.ValueOf(row).FieldByIndex(fk.Index).Interface().(*R)
			if value == nil {
				return nil
			}
			return label(*value)
		},
		list:   listFn,
		lookup: target.currentChoice,
		search: search,
		tree:   treeFn,
		check:  checkFn,
	}, nil
}

func relationField(f binding) bool {
	field := f.field
	key := f.scalarType().Kind()
	supported := field.Kind == resource.Integer && key == reflect.Int64 || field.Kind == resource.Text && key == reflect.String
	return supported && field.Read && !field.Filter && !field.Sortable && field.ToggleFilter.Kind == "" && field.Component == "" &&
		len(f.index) == 1
}

func associationField[T, R any](name string) (reflect.StructField, error) {
	parent := reflect.TypeFor[T]()
	fk, ok := parent.FieldByNameFunc(func(goName string) bool { return db.ColumnName(goName) == name })
	if !ok || !fk.IsExported() || len(fk.Index) != 1 || fk.Type != reflect.TypeFor[*R]() {
		return reflect.StructField{}, fmt.Errorf("relation %q requires a direct *%s belongs_to field", name, reflect.TypeFor[R]())
	}
	tag, options, _ := strings.Cut(fk.Tag.Get("model"), ",")
	if tag != "belongs_to" {
		return reflect.StructField{}, fmt.Errorf("relation %q must be belongs_to", name)
	}
	for option := range strings.SplitSeq(options, ",") {
		if strings.HasPrefix(option, "scope=") {
			return reflect.StructField{}, fmt.Errorf("relation %q: pass the model scope to Flint instead of using the scope tag", name)
		}
	}
	return fk, nil
}

func associationKey[T, R any](name string, f binding) (binding, error) {
	columns, err := mappedColumns(reflect.TypeFor[R]())
	if err != nil {
		return binding{}, err
	}
	key, err := primaryKey(reflect.TypeFor[R](), columns, "")
	if err != nil {
		return binding{}, err
	}
	if key.typ.Kind() != f.scalarType().Kind() {
		return binding{}, fmt.Errorf("relation %q requires a foreign key matching the related ID type", name)
	}
	// Laravel resolves the native association keys. A nonzero probe confirms
	// that it writes the declared resource column from the related primary key.
	var child T
	var related R
	probe := reflect.ValueOf(&related).Elem().FieldByIndex(key.index)
	if probe.Kind() == reflect.String {
		probe.SetString("flint-relation-probe")
	} else {
		probe.SetInt(941)
	}
	expected, _ := relationID(probe)
	model.Associate(&child, &related, name)
	if id, held := relationID(reflect.ValueOf(child).FieldByIndex(f.index)); !held || id != expected {
		return binding{}, fmt.Errorf("relation %q does not link field %q to the related ID", name, f.field.Key)
	}
	return key, nil
}

func (r relatedModel[R]) choice(model R) resource.Choice {
	id, _ := relationID(reflect.ValueOf(model).FieldByIndex(r.key.index))
	return resource.Choice{Value: fmt.Sprint(id), Label: r.label(model)}
}

func (r relatedModel[R]) choiceQuery(ctx context.Context, conn *db.DB) (*model.Builder[R], error) {
	predicates, err := r.predicates(conn.Context(ctx))
	if err != nil {
		return nil, err
	}
	return predicates(model.Query[R]().On(conn)), nil
}

func (r relatedModel[R]) choices(
	ctx context.Context, conn *db.DB, current reflect.Value, initial bool,
) ([]resource.Choice, bool, error) {
	query, err := r.choiceQuery(ctx, conn)
	if err != nil {
		return nil, false, err
	}
	rows, err := query.OrderBy(r.key.field.Column).Limit(choiceLimit).Get(ctx)
	if err != nil {
		return nil, false, err
	}
	id, held := relationID(current)
	value := fmt.Sprint(id)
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
	return r.includeChoice(conn.Context(ctx), query, id, items, initial)
}

func (r relatedModel[R]) currentChoice(
	ctx context.Context, conn *db.DB, current reflect.Value, initial bool,
) ([]resource.Choice, bool, error) {
	id, held := relationID(current)
	if !held {
		return nil, false, nil
	}
	query, err := r.choiceQuery(ctx, conn)
	if err != nil {
		return nil, false, err
	}
	return r.includeChoice(conn.Context(ctx), query, id, nil, initial)
}

func (r relatedModel[R]) includeChoice(
	ctx context.Context, query *model.Builder[R], id any, items []resource.Choice, initial bool,
) ([]resource.Choice, bool, error) {
	// Keep an authorized current choice outside the bounded list. Do not
	// expose the ID of an unavailable row.
	conn := db.From(ctx)
	var err error
	var row R
	if initial && conn.Dialect() == db.Postgres && conn.InTransaction() {
		// An invalid filter (e.g. a string for a UUID column) aborts a
		// PostgreSQL transaction. Isolate this optional lookup in a savepoint.
		row, err = db.TransactionValue(conn.Context(ctx), func(tx context.Context) (R, error) {
			return query.On(db.From(tx)).Find(tx, id)
		})
	} else {
		row, err = query.Find(ctx, id)
	}
	if db.IsNotFound(err) || initial && db.FailureOf(err) == db.InvalidValue {
		return items, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	item := r.choice(row)
	if item.Value != fmt.Sprint(id) {
		// A case-insensitive database match may not be the requested form
		// key. Never select a value the browser cannot match to an option.
		return items, false, nil
	}
	return append(items, item), true, nil
}

func (r relatedModel[R]) validate(ctx context.Context, field string, raw any) error {
	value, held := relationID(reflect.ValueOf(raw))
	if !held {
		return nil
	}
	predicates, err := r.predicates(ctx)
	if err != nil {
		return err
	}
	_, err = predicates(model.Query[R]()).LockForUpdate().Find(ctx, value)
	if db.IsNotFound(err) {
		return codedValidation(map[string]fieldProblem{field: {
			code: invalidChoiceCode, message: "Select an available option.",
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
	conn, err := modelscope.Connection(ctx, r.key.field.Column, applied)
	if err != nil {
		return nil, err
	}
	if conn != db.From(ctx) {
		return nil, invalid
	}
	group := func(q *model.Builder[R]) *model.Builder[R] {
		return q.WhereGroup(func(*model.Builder[R]) *model.Builder[R] { return candidate })
	}
	if err := modelscope.CheckPredicates(ctx, base, applied, group(base), invalid); err != nil {
		return nil, err
	}
	return group, nil
}

func relationID(value reflect.Value) (any, bool) {
	value = reflect.Indirect(value)
	if !value.IsValid() {
		return nil, false
	}
	if value.Kind() == reflect.String {
		return value.String(), true
	}
	return value.Int(), true
}

func withRelationFields[T any](fields []resource.Field, relations []Relation[T], columns map[string]binding) []resource.Field {
	if len(relations) == 0 {
		return fields
	}
	result := make([]resource.Field, 0, len(fields)+len(relations))
	result = append(result, fields...)
	for _, relation := range relations {
		if relation.many != nil || relation.virtual != nil || relation.morph != nil {
			continue
		}
		field := relation.field
		if column, ok := columns[field.Column]; ok && column.scalarType().Kind() == reflect.String {
			field.Kind = resource.Text
		}
		result = append(result, field)
	}
	return result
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
	return relations, nil
}

func (s *store[T]) withRelations(ctx context.Context, query *model.Builder[T]) (*model.Builder[T], error) {
	return s.withRelationsFor(ctx, query, resolvedFieldPolicy{})
}

func (s *store[T]) withRelationsFor(
	ctx context.Context, query *model.Builder[T], fp resolvedFieldPolicy,
) (*model.Builder[T], error) {
	skipHidden := fp.restricted && s.options.AccessScopes == nil && !s.hasRecordFieldPolicy()
	if len(s.projectedRelations) > 0 {
		managed, err := s.projectionScopes(ctx, query)
		if err != nil {
			return nil, err
		}
		for _, name := range s.projectedRelations {
			if skipHidden && !s.projectedRelationReadable(name, fp) {
				continue
			}
			if scope, ok := managed[name]; ok {
				query = scope.load(query)
			} else {
				query = query.With(name)
			}
		}
	}
	query = s.withAggregatesFor(query, fp)
	if len(s.relations) == 0 {
		return query, nil
	}
	conn, err := s.scopeConnection(ctx, query)
	if err != nil {
		return nil, err
	}
	for _, related := range s.relations {
		if skipHidden && !fp.canRead(related.field.field) {
			continue
		}
		query, err = related.load(conn.Context(ctx), query)
		if err != nil {
			return nil, err
		}
	}
	return query, nil
}

func (s *store[T]) projectedRelationReadable(name string, fp resolvedFieldPolicy) bool {
	for _, field := range s.fields {
		if field.projection != nil && field.projection.name == name && fp.canRead(field.field) {
			return true
		}
	}
	return false
}

func (s *store[T]) formChoicesFor(
	ctx context.Context, query *model.Builder[T], op resource.Operation, row reflect.Value, filters map[string]string,
	record resource.Record, fp resolvedFieldPolicy,
) (resource.Record, error) {
	record = s.staticFormChoicesFor(op, record, fp)
	for _, m := range s.many {
		if m.treeLookup() != nil && fp.canWrite(m.metadata(), op) {
			record.TreeFields = append(record.TreeFields, m.metadata().Key)
		}
	}
	if len(s.relations) == 0 && len(s.morphs) == 0 {
		return record, nil
	}
	conn, err := s.scopeConnection(ctx, query)
	if err != nil {
		return resource.Record{}, err
	}
	for _, relation := range s.relations {
		if !fp.canWrite(relation.field.field, op) {
			continue
		}
		if err := s.applyRelationFormChoice(ctx, conn, relation, op, row, filters, &record); err != nil {
			return resource.Record{}, err
		}
	}
	for _, morph := range s.morphs {
		if !fp.canWrite(morph.field, op) {
			continue
		}
		if err := applyMorphFormChoices(ctx, conn, morph, op, row, &record); err != nil {
			return resource.Record{}, err
		}
	}
	return record, nil
}

func applyMorphFormChoices[T any](
	ctx context.Context, conn *db.DB, morph morphBinding[T], op resource.Operation, row reflect.Value, record *resource.Record,
) error {
	var currentType, currentID string
	if row.IsValid() && op == resource.Update {
		if composite, ok := morph.currentComposite(row).(string); ok {
			currentType, currentID, _ = strings.Cut(composite, ":")
		}
	}
	var allChoices []resource.Choice
	foundCurrent := false
	for _, target := range morph.targets {
		idForTarget := ""
		if target.morphType == currentType {
			idForTarget = currentID
		}
		items, hasCurrent, choiceErr := target.choices(ctx, conn, idForTarget)
		if choiceErr != nil {
			return choiceErr
		}
		if hasCurrent {
			foundCurrent = true
		}
		allChoices = append(allChoices, items...)
	}
	if row.IsValid() && op == resource.Update {
		if foundCurrent {
			record.Values[morph.field.Key] = currentType + ":" + currentID
		} else {
			// Never leak an out-of-scope or unlisted polymorphic target ID in edit form values.
			delete(record.Values, morph.field.Key)
		}
	}
	putRecordChoices(record, morph.field.Key, allChoices)
	return nil
}

func (s *store[T]) applyRelationFormChoice(
	ctx context.Context, conn *db.DB, relation relationBinding[T], op resource.Operation,
	row reflect.Value, filters map[string]string, record *resource.Record,
) error {
	var current reflect.Value
	if row.IsValid() && (op == resource.Update || slices.Contains(s.descriptor.Presentation.Duplicate, relation.field.field.Key)) {
		current = row.FieldByIndex(relation.field.index)
	} else if raw := filters[relation.initialFilter]; relation.initialFilter != "" && raw != "" {
		if candidate, err := relation.field.parseFilter(raw); err == nil {
			current = reflect.ValueOf(candidate)
		}
	}
	// Dependent choices are loaded by react only after the draft and its
	// parent are known. Preserve authorized keys, never publish base results.
	if relation.dependent && emptyInput(current, true) {
		return nil
	}
	items, hasCurrent, err := relation.list(ctx, conn, current, op == resource.Create)
	if err != nil {
		return err
	}
	if hasCurrent {
		record.Values[relation.field.field.Key] = relation.field.publicValue(current)
	}
	if relation.dependent {
		return nil
	}
	key := relation.field.field.Key
	if relation.tree != nil {
		record.TreeFields = append(record.TreeFields, key)
		if len(items) > 0 {
			putRecordChoices(record, key, items)
		}
		return nil
	}
	putRecordChoices(record, key, items)
	if relation.search != nil {
		record.SearchableChoices = append(record.SearchableChoices, key)
	}
	return nil
}

func putRecordChoices(record *resource.Record, key string, items []resource.Choice) {
	if record.Choices == nil {
		record.Choices = make(map[string][]resource.Choice)
	}
	record.Choices[key] = items
}

func (s *store[T]) validateRelations(ctx context.Context, changes map[string]any) error {
	return s.validateRelationsFor(ctx, "", changes)
}

func (s *store[T]) validateRelationsFor(ctx context.Context, currentID string, changes map[string]any) error {
	for _, relation := range s.relations {
		if relation.check == nil || relation.field.field.Column == "" {
			continue
		}
		if raw, supplied := changes[relation.field.field.Column]; supplied {
			if err := relation.check(ctx, currentID, raw); err != nil {
				return err
			}
		}
	}
	for _, morph := range s.morphs {
		rawType, hasType := changes[morph.typeCol.field.Column]
		rawID, hasID := changes[morph.idCol.field.Column]
		if !hasType && !hasID {
			continue
		}
		tv := reflect.Indirect(reflect.ValueOf(rawType))
		if !tv.IsValid() || tv.Kind() != reflect.String || tv.String() == "" {
			continue
		}
		target, ok := morph.byType[tv.String()]
		if !ok {
			return codedValidation(map[string]fieldProblem{morph.field.Key: invalidChoice()})
		}
		if err := target.validate(ctx, morph.field.Key, rawID); err != nil {
			return err
		}
	}
	return nil
}

func (s *store[T]) ModelType() reflect.Type { return reflect.TypeFor[T]() }

func (s *store[T]) HasCreateRelation(key string, target reflect.Type) bool {
	for _, relation := range s.relations {
		if relation.field.field.Key == key && relation.target == target && relation.field.writable(resource.Create) {
			return true
		}
	}
	return false
}

// QuickCreateTarget returns the Go model type of an editable BelongsTo relation
// matching fieldKey, allowing startup validation of WithQuickCreate configs.
func (s *store[T]) QuickCreateTarget(fieldKey string) (reflect.Type, bool) {
	for _, relation := range s.relations {
		if relation.field.field.Key == fieldKey && relation.target != nil &&
			(relation.field.writable(resource.Create) || relation.field.writable(resource.Update)) {
			return relation.target, true
		}
	}
	return nil, false
}

// QuickCreateLabel resolves the display label for a newly created related record
// through the BelongsTo relation's own authorization scope and label callback on the writer.
func (s *store[T]) QuickCreateLabel(ctx context.Context, fieldKey, id string) (string, error) {
	ctx = db.Writer(ctx)
	for _, relation := range s.relations {
		lookup := relation.lookup
		if lookup == nil {
			lookup = relation.list
		}
		if relation.field.field.Key != fieldKey || lookup == nil {
			continue
		}
		candidate, err := relation.field.parseFilter(id)
		if err != nil {
			return "", resource.ErrNotFound
		}
		conn, err := s.scopeConnection(ctx, s.scoped(ctx))
		if err != nil {
			return "", err
		}
		items, found, err := lookup(ctx, conn, reflect.ValueOf(candidate), true)
		if err != nil {
			return "", err
		}
		if !found {
			return "", resource.ErrNotFound
		}
		for _, item := range items {
			if item.Value == id {
				return item.Label, nil
			}
		}
		return "", resource.ErrNotFound
	}
	return "", resource.ErrNotFound
}
