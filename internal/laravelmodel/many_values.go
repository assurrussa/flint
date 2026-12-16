package laravelmodel

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

func (m *manyField[T, R]) ids(rows []R) []string {
	ids := make([]string, len(rows))
	for i, row := range rows {
		id, _ := relationID(reflect.ValueOf(row).FieldByIndex(m.target.key.index))
		ids[i] = fmt.Sprint(id)
	}
	slices.Sort(ids)
	return ids
}

// Read the full native membership before applying any permission predicates.
// A partial projection must never be interpreted as a replacement set.
func (m *manyField[T, R]) current(ctx context.Context, parent T, lock bool) ([]string, error) {
	q := model.Related[R](&parent, m.spec.name).Limit(m.spec.field.MaxItems + 1)
	if lock {
		q = q.LockForUpdate()
	}
	rows, err := q.Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(rows) > m.spec.field.MaxItems {
		return nil, resource.ErrForbidden
	}
	ids := m.ids(rows)
	if len(ids) > 0 {
		// Legacy rows may have links even though their driver was cleared.
		// Never call a host callback with missing dependencies or expose those IDs.
		if m.ready != nil && !m.ready(parent) {
			return nil, resource.ErrForbidden
		}
		scoped, err := m.choices(ctx, Draft[T]{Current: parent, Original: &parent, Saving: lock})
		if err != nil {
			return nil, err
		}
		_, ok, err := m.matching(ctx, scoped, ids, lock)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, resource.ErrForbidden
		}
	}
	return ids, nil
}

func (m *manyField[T, R]) matching(ctx context.Context, q *model.Builder[R], ids []string, lock bool) ([]R, bool, error) {
	if len(ids) == 0 {
		return []R{}, true, nil
	}
	key := m.target.key.field.Column
	q = q.WhereIn(key, ids).OrderBy(key)
	if lock {
		q = q.LockForUpdate()
	}
	var rows []R
	var err error
	// Writes already have their own transaction. A preview can run in a
	// caller's transaction, where a malformed UUID would abort later queries.
	if !lock && db.From(ctx).Dialect() == db.Postgres && db.InTransaction(ctx) {
		rows, err = db.TransactionValue(ctx, func(tx context.Context) ([]R, error) {
			return q.On(db.From(tx)).Get(tx)
		})
	} else {
		rows, err = q.Get(ctx)
	}
	if err != nil {
		return nil, false, err
	}
	// SQL equality may ignore case or trailing spaces. Require exact canonical IDs.
	return rows, slices.Equal(ids, m.ids(rows)), nil
}

func (m *manyField[T, R]) decode(raw json.RawMessage, existing []string, saving bool) ([]string, error) {
	f := m.spec.field
	ids := existing
	if raw != nil {
		ids = nil
		if json.Unmarshal(raw, &ids) != nil || ids == nil || len(ids) > f.MaxItems {
			return nil, codedValidation(map[string]fieldProblem{f.Key: invalidChoice()})
		}
		slices.Sort(ids)
		for i, id := range ids {
			if id == "" || i > 0 && id == ids[i-1] || !m.validID(id) {
				return nil, codedValidation(map[string]fieldProblem{f.Key: invalidChoice()})
			}
		}
	}
	if saving && len(ids) < f.MinItems {
		return nil, groupError(f.Key, fmt.Sprintf("Select at least %d item(s).", f.MinItems))
	}
	return ids, nil
}

func (m *manyField[T, R]) validID(id string) bool {
	t := m.target.key.typ
	if t.Kind() == reflect.String {
		return true
	}
	number, err := strconv.ParseInt(id, 10, t.Bits())
	return err == nil && number != 0 && strconv.FormatInt(number, 10) == id
}

func (m *manyField[T, R]) choices(ctx context.Context, draft Draft[T]) (*model.Builder[R], error) {
	q, err := m.target.choiceQuery(ctx, db.From(ctx))
	if err != nil || m.narrow == nil {
		return q, err
	}
	filter := m.target
	filter.scope = func(ctx context.Context, q *model.Builder[R]) *model.Builder[R] { return m.narrow(ctx, draft, q) }
	apply, err := filter.predicates(ctx)
	if err != nil {
		return nil, err
	}
	return apply(q), nil
}

func (m *manyField[T, R]) resolve(ctx context.Context, draft *Draft[T], raw json.RawMessage, term string,
	preview *resource.FormPreview,
) (groupWriter[T], error) {
	var existing []string
	var err error
	if draft.Original != nil {
		existing, err = m.current(ctx, *draft.Original, draft.Saving)
		if err != nil {
			return nil, err
		}
	}
	ids, err := m.decode(raw, existing, draft.Saving)
	if err != nil {
		return nil, err
	}
	if slices.Contains(preview.Disabled, m.spec.field.Key) {
		if len(ids) > 0 {
			return nil, codedValidation(map[string]fieldProblem{m.spec.field.Key: invalidChoice()})
		}
		// An eager-loaded slice still describes the original links. Validate
		// the candidate with the empty selection that will be persisted.
		reflect.ValueOf(&draft.Current).Elem().FieldByIndex(m.index).Set(reflect.ValueOf([]R{}))
		if len(existing) > 0 {
			return m.stage(ctx, draft, existing, ids, nil)
		}
		return nil, nil //nolint:nilnil // An inactive empty selection needs no writer.
	}
	query, err := m.choices(ctx, *draft)
	if err != nil {
		return nil, err
	}
	selected, ok, err := m.matching(ctx, query, ids, draft.Saving)
	if err != nil {
		if raw != nil && db.From(ctx).Dialect() == db.Postgres && db.FailureOf(err) == db.InvalidValue {
			return nil, codedValidation(map[string]fieldProblem{m.spec.field.Key: invalidChoice()})
		}
		return nil, err
	}
	f := m.spec.field
	if !draft.Saving {
		if !ok {
			preview.Invalid[f.Key] = invalidChoice().message
		}
		return nil, m.preview(ctx, query, term, selected, preview)
	}
	if !ok {
		return nil, codedValidation(map[string]fieldProblem{f.Key: invalidChoice()})
	}
	if m.tree != nil {
		if err := m.tree.checkManyLeavesTx(ctx, f.Key, selected); err != nil {
			return nil, err
		}
	}
	reflect.ValueOf(&draft.Current).Elem().FieldByIndex(m.index).Set(reflect.ValueOf(selected))
	if slices.Equal(existing, ids) {
		return nil, nil //nolint:nilnil // No pivot changes need a writer.
	}
	return m.stage(ctx, draft, existing, ids, selected)
}

func (m *manyField[T, R]) preview(ctx context.Context, query *model.Builder[R], term string, selected []R,
	result *resource.FormPreview,
) error {
	f := m.spec.field
	if m.tree != nil && term == "" {
		items := make([]resource.Choice, 0, len(selected))
		for _, row := range selected {
			items = append(items, m.target.choice(row))
		}
		result.Choices[f.Key] = items
		return nil
	}
	items, err := m.target.searchItems(ctx, query, f.ChoiceSearchColumn, term)
	if err != nil {
		return err
	}
	if term == "" {
		for _, row := range selected {
			option := m.target.choice(row)
			if !slices.ContainsFunc(items, func(item resource.Choice) bool { return item.Value == option.Value }) {
				items = append(items, option)
			}
		}
	}
	result.Choices[f.Key] = items
	return nil
}

func (m *manyField[T, R]) stage(ctx context.Context, draft *Draft[T], existing, ids []string, rows []R) (groupWriter[T], error) {
	removed := make([]string, 0, len(existing))
	for _, id := range existing {
		if _, keep := slices.BinarySearch(ids, id); !keep {
			removed = append(removed, id)
		}
	}
	detach, err := m.removals(ctx, draft, removed)
	if err != nil {
		return nil, err
	}
	attach := make([]R, 0, len(rows))
	for _, row := range rows {
		if _, found := slices.BinarySearch(existing, m.target.choice(row).Value); found {
			continue
		}
		if m.spec.attach == nil {
			return nil, resource.ErrForbidden
		}
		if err := m.spec.attach(writeAuthorityContext(ctx), draft.Current, row); err != nil {
			return nil, err
		}
		attach = append(attach, row)
	}
	return m.writer(ids, attach, detach), nil
}

func (m *manyField[T, R]) removals(ctx context.Context, draft *Draft[T], removed []string) ([]R, error) {
	if len(removed) == 0 {
		return []R{}, nil
	}
	if m.spec.detach == nil {
		return nil, resource.ErrForbidden
	}
	original := Draft[T]{Current: *draft.Original, Original: draft.Original, Saving: true}
	q, err := m.choices(ctx, original)
	if err != nil {
		return nil, err
	}
	detach, ok, err := m.matching(ctx, q, removed, true)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, resource.ErrForbidden
	}
	for _, row := range detach {
		if err := m.spec.detach(writeAuthorityContext(ctx), *draft.Original, row); err != nil {
			return nil, err
		}
	}
	return detach, nil
}

func (m *manyField[T, R]) writer(ids []string, attach, detach []R) groupWriter[T] {
	return func(ctx context.Context, parent T) error {
		if len(detach) > 0 {
			n, err := model.DetachFrom(ctx, &parent, m.spec.name, detach...)
			if err != nil {
				return err
			}
			if n != int64(len(detach)) {
				return resource.ErrForbidden
			}
		}
		if len(attach) > 0 {
			if err := model.AttachTo(ctx, &parent, m.spec.name, attach...); err != nil {
				return err
			}
		}
		current, err := m.current(ctx, parent, true)
		if err != nil {
			return err
		}
		if !slices.Equal(ids, current) {
			return resource.ErrForbidden
		}
		return nil
	}
}
