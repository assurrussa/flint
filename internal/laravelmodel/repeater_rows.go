package laravelmodel

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

var errGroupChanged = errors.New("collection changed since the form was opened")

type stagedRow[R any] struct {
	current  R
	original *R
	changes  db.Values
}

func (g *groupBinding[T, R]) load(ctx context.Context, parent T, lock, labels bool) ([]R, error) {
	query := model.Related[R](&parent, g.spec.key).Reorder().OrderBy(g.child.key.field.Column).Limit(g.spec.max + 1)
	if conn := g.parent.options.Connection; conn != nil {
		query = query.On(conn.Within(ctx))
	}
	if lock {
		query = query.LockForUpdate()
	}
	if labels {
		var err error
		query, err = g.child.withRelations(ctx, query)
		if err != nil {
			return nil, err
		}
	}
	rows, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}
	// A scoped has_many must never turn a partial set into a replacement.
	id := reflect.ValueOf(parent).FieldByIndex(g.parent.key.index).Interface()
	countQuery := model.Query[R]().WhereEq(g.foreign.field.Column, id)
	if conn := g.parent.options.Connection; conn != nil {
		countQuery = countQuery.On(conn.Within(ctx))
	}
	count, err := countQuery.Count(ctx)
	if err != nil {
		return nil, err
	}
	if len(rows) > g.spec.max || count != len(rows) {
		return nil, resource.ErrForbidden
	}
	for i := range rows {
		if err := g.spec.authorize(writeAuthorityContext(ctx), resource.List, parent, &rows[i]); err != nil {
			return nil, err
		}
	}
	if g.spec.position != "" {
		slices.SortStableFunc(rows, func(a, b R) int {
			x := reflect.ValueOf(a).FieldByIndex(g.position.index).Int()
			y := reflect.ValueOf(b).FieldByIndex(g.position.index).Int()
			return cmp.Compare(x, y)
		})
	}
	return rows, nil
}

func (g *groupBinding[T, R]) identity(row R) (resource.RevisionedID, error) {
	id, err := g.child.id(reflect.ValueOf(row))
	rev, _ := g.child.version(row)
	return resource.RevisionedID{ID: id, Revision: strconv.FormatInt(rev, 10)}, err
}

func (g *groupBinding[T, R]) detail(ctx context.Context, parent T) ([]resource.FormRow, error) {
	rows, err := g.load(ctx, parent, false, true)
	if err != nil {
		return nil, err
	}
	morphLabels, err := g.child.resolveMorphLabels(ctx, rows, resolvedFieldPolicy{})
	if err != nil {
		return nil, err
	}
	result := make([]resource.FormRow, 0, len(rows))
	for _, row := range rows {
		ref, err := g.identity(row)
		if err != nil {
			return nil, err
		}
		values := g.child.visibleValues(reflect.ValueOf(row))
		g.child.formatDisplayValuesFor(row, values, resolvedFieldPolicy{}, morphLabels, func(f *resource.Field) bool {
			return f.Read && !f.HideOnDetail
		})
		result = append(result, resource.FormRow{ID: ref.ID, Revision: ref.Revision, Values: values})
	}
	return result, nil
}

type rowSet[R any] struct {
	inputs    []resource.RowInput
	originals []*R
	deleted   []R
	reorder   bool
}

// Submitted rows and explicit removals must account for every stored row exactly once.
func (g *groupBinding[T, R]) match(rows []R, input resource.Mutation) (rowSet[R], error) {
	var result rowSet[R]
	items, present := input.Repeaters[g.spec.key]
	removed := input.Removed[g.spec.key]
	if len(items) > g.spec.max || len(removed) > g.spec.max || (!present && len(removed) > 0) {
		return result, groupError(g.spec.key, "Check the number of items.")
	}
	available := make(map[resource.RevisionedID]int, len(rows))
	for i := range rows {
		ref, err := g.identity(rows[i])
		if err != nil {
			return result, err
		}
		available[ref] = i
		if !present {
			items = append(items, resource.RowInput{ID: ref.ID, Revision: ref.Revision})
		}
	}
	result.inputs = items
	result.reorder = len(rows) != len(items)
	result.originals = make([]*R, len(items))
	last := -1
	for i, item := range items {
		if item.ID == "" && item.Revision == "" {
			result.reorder = true
			last = len(rows)
			continue
		}
		ref := resource.RevisionedID{ID: item.ID, Revision: item.Revision}
		index, ok := available[ref]
		if !ok {
			return result, errGroupChanged
		}
		// Without a position column the stored order must match the order
		// seen by parent calculations. New rows may only be appended.
		if g.spec.position == "" && index <= last {
			return result, resource.ErrInvalidQuery
		}
		last = index
		result.originals[i] = &rows[index]
		result.reorder = result.reorder || i != index
		delete(available, ref)
	}
	for _, ref := range removed {
		index, ok := available[ref]
		if !ok {
			return result, errGroupChanged
		}
		result.deleted = append(result.deleted, rows[index])
		delete(available, ref)
	}
	if len(available) > 0 {
		return result, errGroupChanged
	}
	return result, nil
}

func groupError(key, message string) error {
	return &resource.ValidationError{Fields: map[string]string{key: message}}
}

func rowError(group string, index int, err error) error {
	var invalid *resource.ValidationError
	if !errors.As(err, &invalid) {
		return err
	}
	var coded interface{ FieldErrorCodes() map[string]string }
	var codes map[string]string
	if errors.As(err, &coded) {
		codes = coded.FieldErrorCodes()
	}
	problems := map[string]fieldProblem{}
	for key, message := range invalid.Fields {
		path := fmt.Sprintf("%s.%d.%s", group, index, key)
		problems[path] = fieldProblem{code: codes[key], message: message}
	}
	return codedValidation(problems)
}

func (g *groupBinding[T, R]) setParent(parent T, row *R) {
	id := reflect.ValueOf(parent).FieldByIndex(g.parent.key.index)
	fk := reflect.ValueOf(row).Elem().FieldByIndex(g.foreign.index)
	if fk.Kind() == reflect.Pointer {
		fk.Set(reflect.New(fk.Type().Elem()))
		fk = fk.Elem()
	}
	fk.Set(id.Convert(fk.Type()))
}

func (g *groupBinding[T, R]) stage(
	ctx context.Context, draft *Draft[T], item resource.RowInput, old *R, position int, search *resource.FormSearch,
) (stagedRow[R], resource.FormRow, error) {
	var row stagedRow[R]
	var result resource.FormRow
	op := resource.Create
	if old != nil {
		op = resource.Update
		row.current = *old
		row.original = old
	}
	var err error
	if draft.Saving {
		row.changes, err = validateValues(g.child.fields, op, item.Values, binding.decode)
	} else {
		row.changes, err = g.child.previewInputFor(item.Values, op, nil, resolvedFieldPolicy{})
	}
	if err != nil {
		return row, result, err
	}
	g.child.assign(reflect.ValueOf(&row.current).Elem(), row.changes, op, true)
	g.setParent(draft.Current, &row.current)
	if position != 0 {
		pos := reflect.ValueOf(&row.current).Elem().FieldByIndex(g.position.index)
		if pos.Int() != int64(position) {
			pos.SetInt(int64(position))
			row.changes[g.spec.position] = pos.Interface()
		}
	}
	if old != nil && draft.Saving {
		g.child.dropUnchanged(*old, row.changes)
	}
	if err := g.child.checkDriverChoices(ctx, row.current, g.child.reactiveDeps(), draft.Saving); err != nil {
		return row, result, err
	}
	childDraft := Draft[R]{Current: row.current, Original: old, Parent: draft.Current, Saving: draft.Saving}
	lookup := g.plainSearch(search, op)
	if lookup != nil {
		search = nil
	}
	row.current, result.FormPreview, err = g.child.react(ctx, childDraft, row.changes, item.Expected, search)
	if err != nil {
		return row, result, err
	}
	if draft.Saving {
		return row, result, g.validateRow(ctx, draft.Current, op, &row)
	}
	result.ID = item.ID
	result.Revision = item.Revision
	err = g.rowChoices(ctx, &result, row.current)
	if err == nil && lookup != nil {
		err = lookup(ctx, result.Choices)
	}
	return row, result, err
}

// A row uses the parent preview route for both ordinary and dependent
// selectors. Only ordinary selectors retain the native search function.
func (g *groupBinding[T, R]) plainSearch(
	search *resource.FormSearch, op resource.Operation,
) func(context.Context, map[string][]resource.Choice) error {
	if search == nil {
		return nil
	}
	for _, rel := range g.child.relations {
		if rel.search != nil && rel.field.field.Key == search.Field && rel.field.writable(op) {
			return func(ctx context.Context, results map[string][]resource.Choice) error {
				items, err := rel.search(ctx, db.From(ctx), strings.TrimSpace(search.Term))
				results[search.Field] = items
				return err
			}
		}
	}
	return nil
}

func (g *groupBinding[T, R]) rowChoices(ctx context.Context, result *resource.FormRow, row R) error {
	value := reflect.ValueOf(row)
	record := resource.Record{Values: g.child.visibleValues(value)}
	record, err := g.child.formChoicesFor(ctx, g.child.scoped(ctx), resource.Update, value, nil, record, resolvedFieldPolicy{})
	if err != nil {
		return err
	}
	if result.Choices == nil {
		result.Choices = map[string][]resource.Choice{}
	}
	for key, choices := range record.Choices {
		if _, exists := result.Choices[key]; !exists {
			result.Choices[key] = choices
		}
	}
	result.Values = record.Values
	for key := range result.Computed {
		delete(result.Values, key)
	}
	return nil
}

func (g *groupBinding[T, R]) validateRow(ctx context.Context, parent T, op resource.Operation, row *stagedRow[R]) error {
	if err := g.child.checkFormRules(op, row.current, row.changes); err != nil {
		return err
	}
	if row.original != nil {
		g.child.dropUnchanged(*row.original, row.changes)
		if len(row.changes) == 0 {
			return nil
		}
		if err := g.spec.authorize(writeAuthorityContext(ctx), op, parent, row.original); err != nil {
			return err
		}
	}
	if err := g.spec.authorize(writeAuthorityContext(ctx), op, parent, &row.current); err != nil {
		return err
	}
	return g.child.validateRelations(ctx, row.changes)
}

// Free the occupied destinations before swaps. Temporary slots lie outside
// the final range and skip existing sparse positions. The rows are already
// locked and authorized. Only the final model writes advance revisions.
func (g *groupBinding[T, R]) freePositions(ctx context.Context, staged []stagedRow[R]) error {
	column := g.spec.position
	if column == "" {
		return nil
	}
	occupied := make(map[int64]bool, len(staged))
	for _, row := range staged {
		if row.original != nil {
			occupied[reflect.ValueOf(*row.original).FieldByIndex(g.position.index).Int()] = true
		}
	}
	last := int64(len(staged))
	next := last + 1
	for _, row := range staged {
		if _, moved := row.changes[column]; !moved || row.original == nil {
			continue
		}
		stored := reflect.ValueOf(*row.original)
		old := stored.FieldByIndex(g.position.index).Int()
		if old < 1 || old > last {
			continue
		}
		for occupied[next] {
			next++
		}
		n, err := model.Query[R]().
			WhereEq(g.foreign.field.Column, stored.FieldByIndex(g.foreign.index).Interface()).
			WhereEq(g.child.key.field.Column, stored.FieldByIndex(g.child.key.index).Interface()).
			WhereEq(g.child.revision.field.Column, stored.FieldByIndex(g.child.revision.index).Interface()).
			Update(ctx, db.Values{column: next})
		if err != nil {
			return err
		}
		if n != 1 {
			return errGroupChanged
		}
		next++
	}
	return nil
}

func (g *groupBinding[T, R]) persist(ctx context.Context, parent T, row *stagedRow[R]) error {
	g.setParent(parent, &row.current)
	if row.original == nil {
		if err := g.spec.authorize(writeAuthorityContext(ctx), resource.Create, parent, &row.current); err != nil {
			return err
		}
		reflect.ValueOf(&row.current).Elem().FieldByIndex(g.child.revision.index).SetInt(1)
		return model.Create(ctx, &row.current)
	}
	if len(row.changes) == 0 {
		return nil
	}
	rev, _ := g.child.version(*row.original)
	field := g.child.revision
	if rev == math.MaxInt64 || reflect.New(field.typ).Elem().OverflowInt(rev+1) {
		return errGroupChanged
	}
	row.changes[field.field.Column] = reflect.ValueOf(rev + 1).Convert(field.typ).Interface()
	return model.Update(ctx, row.original, row.changes)
}
