package laravelmodel

import (
	"context"
	"maps"
	"reflect"
	"slices"

	"github.com/assurrussa/flint/resource"
)

// Copy primitives now, while the row is locked. Model.Update may overwrite a
// pointer in an embedded struct. Never marshal a model, a relation or a file.
func (h *HistoryOptions[T]) values(row T) map[string]any {
	if len(h.columns) == 0 {
		return nil
	}
	values := make(map[string]any, len(h.columns))
	v := reflect.ValueOf(row)
	for _, b := range h.columns {
		if slices.Contains(h.mask, b.field.Key) {
			values[b.field.Key] = "***"
		} else {
			values[b.field.Key] = b.historyValue(v)
		}
	}
	return values
}

func (b binding) historyValue(v reflect.Value) any {
	value, err := v.FieldByIndexErr(b.index)
	if err != nil {
		return nil
	}
	return b.initialFormValue(value.Interface())
}

func (s *store[T]) historySnapshot(ctx context.Context, row T) (map[string]any, error) {
	h := s.options.History
	values := h.values(row)
	for _, g := range s.groups {
		if !slices.Contains(h.groups, g.groupKey()) {
			continue
		}
		items, err := g.historyRows(ctx, row)
		if err != nil {
			return nil, err
		}
		if values == nil {
			values = make(map[string]any)
		}
		values[g.groupKey()] = items
	}
	for _, m := range s.many {
		if len(m.pivotSpecs()) == 0 {
			continue
		}
		ids, err := m.current(ctx, row, false)
		if err != nil {
			return nil, err
		}
		fp, err := s.effectiveFieldPolicy(ctx, &row)
		if err != nil {
			return nil, err
		}
		if !fp.canRead(m.metadata()) {
			continue
		}
		pivotVals, err := m.currentPivot(ctx, row, ids, fp)
		if err != nil {
			return nil, err
		}
		if values == nil {
			values = make(map[string]any)
		}
		values[m.metadata().Key] = map[string]any{"ids": ids, "pivot": pivotVals}
	}
	return values, nil
}

// Retain static choices for display, without publishing bindings or executable
// host callbacks. A previously visible belongs_to label may have lost its
// separate read grant, so historical groups expose only direct scalar fields.
func historyFieldInfo(fields []binding) []resource.Field {
	info := make([]resource.Field, 0, len(fields))
	for _, b := range fields {
		f := b.field
		if !b.historyField() {
			continue
		}
		info = append(info, resource.Field{
			Key: f.Key, Kind: f.Kind, Label: f.Label, Labels: maps.Clone(f.Labels),
			Currency: f.Currency, Read: true, Options: slices.Clone(f.Options), Badges: resource.CloneBadges(f.Badges),
		})
	}
	return info
}

func (g *groupBinding[T, R]) historyFields(ctx context.Context, parent T) ([]resource.Field, map[string]bool, error) {
	rows, err := g.load(ctx, parent, false, false)
	if err != nil {
		return nil, nil, err
	}
	ids := make(map[string]bool, len(rows))
	for _, row := range rows {
		id, err := g.child.id(reflect.ValueOf(row))
		if err != nil {
			return nil, nil, err
		}
		ids[id] = true
	}
	return historyFieldInfo(g.child.fields), ids, nil
}

func (g *groupBinding[T, R]) historyRows(ctx context.Context, parent T) ([]map[string]any, error) {
	rows, err := g.load(ctx, parent, true, false)
	if err != nil {
		return nil, err
	}
	result := make([]map[string]any, 0, len(rows))
	for i, row := range rows {
		id, err := g.child.id(reflect.ValueOf(row))
		if err != nil {
			return nil, err
		}
		values := make(map[string]any, len(g.child.fields))
		for _, b := range g.child.fields {
			if b.historyField() {
				values[b.field.Key] = b.historyValue(reflect.ValueOf(row))
			}
		}
		result = append(result, map[string]any{"id": id, "position": i + 1, "values": values})
	}
	return result, nil
}
