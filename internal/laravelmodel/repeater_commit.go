package laravelmodel

import (
	"context"
	"fmt"
	"reflect"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

func (g *groupBinding[T, R]) prepare(
	ctx context.Context, draft *Draft[T], input resource.Mutation, search *resource.FormSearch,
) ([]resource.FormRow, groupWriter[T], error) {
	var rows []R
	if draft.Original != nil {
		var err error
		rows, err = g.load(ctx, *draft.Original, draft.Saving, false)
		if err != nil {
			return nil, nil, err
		}
	}
	set, err := g.match(rows, input)
	if err != nil {
		return nil, nil, err
	}
	if draft.Saving && len(set.inputs) < g.spec.min {
		return nil, nil, groupError(g.spec.key, fmt.Sprintf("Add at least %d item(s).", g.spec.min))
	}
	if search != nil && (search.Index < 0 || search.Index >= len(set.inputs)) {
		return nil, nil, resource.ErrInvalidQuery
	}
	if draft.Saving {
		for i := range set.deleted {
			if err := g.spec.authorize(writeAuthorityContext(ctx), resource.Delete, *draft.Original, &set.deleted[i]); err != nil {
				return nil, nil, err
			}
		}
	}
	staged := make([]stagedRow[R], len(set.inputs))
	values := make([]R, len(set.inputs))
	preview := make([]resource.FormRow, len(set.inputs))
	changed := len(set.deleted) > 0
	for i, item := range set.inputs {
		var lookup *resource.FormSearch
		if search != nil && i == search.Index {
			lookup = search
		}
		var position int
		if set.reorder && g.spec.position != "" {
			position = i + 1
		}
		staged[i], preview[i], err = g.stage(ctx, draft, item, set.originals[i], position, lookup)
		if err != nil {
			return nil, nil, rowError(g.spec.key, i, err)
		}
		values[i] = staged[i].current
		changed = changed || staged[i].original == nil || len(staged[i].changes) != 0
	}
	reflect.ValueOf(&draft.Current).Elem().FieldByIndex(g.association).Set(reflect.ValueOf(values))
	if !draft.Saving || !changed {
		return preview, nil, nil
	}
	return preview, g.writer(staged, set.deleted), nil
}

func (g *groupBinding[T, R]) writer(staged []stagedRow[R], removed []R) groupWriter[T] {
	return func(ctx context.Context, parent T) error {
		for i := range removed {
			if err := model.Delete(ctx, &removed[i]); err != nil {
				return err
			}
		}
		if err := g.freePositions(ctx, staged); err != nil {
			return err
		}
		for i := range staged {
			if err := g.persist(ctx, parent, &staged[i]); err != nil {
				return rowError(g.spec.key, i, err)
			}
		}
		// Check native scopes and row policies against the actual persisted result.
		rows, err := g.load(ctx, parent, false, false)
		if err != nil {
			return err
		}
		if len(rows) != len(staged) {
			return errGroupChanged
		}
		return nil
	}
}

func (s *store[T]) checkGroups(m resource.Mutation, search *resource.FormSearch) error {
	known := func(key string) bool {
		for _, g := range s.options.Repeaters {
			if g.groupKey() == key {
				return true
			}
		}
		return false
	}
	for key := range m.Repeaters {
		if !known(key) {
			return resource.ErrInvalidQuery
		}
	}
	for key := range m.Removed {
		if !known(key) {
			return resource.ErrInvalidQuery
		}
	}
	if search != nil && search.Group != "" && !known(search.Group) {
		return resource.ErrInvalidQuery
	}
	return nil
}

// Resolve all child rows before computing parent totals. Nothing has been
// written when validation or an expected-value comparison fails.
func (s *store[T]) resolveDraftFor(
	ctx context.Context, draft *Draft[T], input resource.Mutation, changes map[string]any, search *resource.FormSearch,
	fp resolvedFieldPolicy,
) (resource.FormPreview, []groupWriter[T], error) {
	var preview resource.FormPreview
	if err := s.checkGroups(input, search); err != nil {
		return preview, nil, err
	}
	var writes []groupWriter[T]
	rows := make(map[string][]resource.FormRow, len(s.groups))
	for _, g := range s.groups {
		key := g.groupKey()
		var lookup *resource.FormSearch
		if search != nil && search.Group == key {
			lookup = search
		}
		items, write, err := g.prepare(ctx, draft, input, lookup)
		if err != nil {
			return preview, nil, err
		}
		rows[key] = items
		if write != nil {
			writes = append(writes, write)
		}
	}
	if search != nil && search.Group != "" {
		search = nil
	}
	var err error
	scalarSearch := search
	if search != nil && s.manyByKey(search.Field) != nil {
		scalarSearch = nil
	}
	draft.Current, preview, err = s.reactFor(ctx, *draft, changes, input.Expected, scalarSearch, fp)
	if err == nil && len(s.many) != 0 {
		writes, err = s.resolveManyFor(ctx, draft, input, search, &preview, writes, fp)
	}
	preview.Rows = rows
	return preview, writes, err
}

func persistGroups[T any](ctx context.Context, parent T, writes []groupWriter[T]) error {
	for _, write := range writes {
		if err := write(ctx, parent); err != nil {
			return err
		}
	}
	return nil
}
