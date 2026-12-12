package history

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/assurrussa/flint/resource"
)

func (v View) diff(ctx context.Context, before, after map[string]any) []Change {
	changes := make([]Change, 0)
	for _, field := range v.access.FieldsInfo {
		if !slices.Contains(v.access.Fields, field.Key) || slices.Contains(v.access.Masked, field.Key) ||
			!field.Read || field.HideOnDetail || field.Upload != nil {
			continue
		}
		changes = v.fieldChange(changes, field, "", "", before, after)
	}
	for _, key := range slices.Sorted(maps.Keys(v.access.GroupFields)) {
		if slices.Contains(v.access.Masked, key) {
			continue
		}
		a, b := items(before, key), items(after, key)
		if a != nil && b != nil {
			changes = v.groupChanges(ctx, changes, key, a, b)
		}
	}
	return changes
}

func localized(locale, fallback string, labels map[string]string) string {
	if label := labels[locale]; label != "" {
		return label
	}
	return fallback
}

func (v View) fieldChange(changes []Change, field resource.Field, prefix, title string, before, after map[string]any) []Change {
	first, a := before[field.Key]
	last, b := after[field.Key]
	// An absent key in a partial projection carries no information about
	// that value. Only an absent snapshot denotes creation or deletion.
	if before != nil && !a || after != nil && !b {
		return changes
	}
	old, oldOK := fieldValue(field, first)
	now, newOK := fieldValue(field, last)
	if !oldOK || !newOK || old == now && a == b && (first == nil) == (last == nil) {
		return changes
	}
	label := localized(v.locale, field.Label, field.Labels)
	return append(changes, Change{
		Key: prefix + field.Key, Label: title + label, Currency: field.Currency,
		Before: v.display(field, old, first == nil), After: v.display(field, now, last == nil),
	})
}

func (v View) display(f resource.Field, value string, missing bool) string {
	if missing {
		return "—"
	}
	if badge, ok := f.Badges[value]; ok {
		return localized(v.locale, badge.Label, badge.Labels)
	}
	for _, option := range f.Options {
		if option.Value == value {
			return option.Label
		}
	}
	return value
}

// External writers can have a different schema. Only accept the wire
// shape of the current field, including during a restoration preview.
func fieldValue(field resource.Field, value any) (string, bool) {
	if value == nil {
		return "", true
	}
	switch field.Kind {
	case resource.MultiSelect:
		return selection(value)
	case resource.Boolean:
		x, ok := value.(bool)
		return strconv.FormatBool(x), ok
	case resource.Integer:
		s := scalar(value)
		_, err := strconv.ParseInt(s, 10, 64)
		return s, err == nil
	default:
		s, ok := value.(string)
		return s, ok
	}
}

func selection(value any) (string, bool) {
	var keys []string
	switch x := value.(type) {
	case []string:
		keys = slices.Clone(x)
	case []any:
		for _, item := range x {
			key, ok := item.(string)
			if !ok {
				return "", false
			}
			keys = append(keys, key)
		}
	default:
		return "", false
	}
	for i, key := range keys {
		if strings.ContainsAny(key, ",\"") || key == "" {
			keys[i] = strconv.Quote(key)
		}
	}
	return strings.Join(keys, ", "), true
}

func scalar(value any) string {
	switch value.(type) {
	case string, json.Number, int, int64, uint64:
		return fmt.Sprint(value)
	}
	return ""
}

type groupRow struct {
	values   map[string]any
	position string
}

// Child IDs survive reordering. Position is a separate change, never an identity.
func items(snapshot map[string]any, key string) map[string]groupRow {
	rows, ok := snapshot[key].([]any)
	if !ok && snapshot != nil {
		return nil
	}
	result := make(map[string]groupRow, len(rows))
	for _, item := range rows {
		row, _ := item.(map[string]any)
		values, _ := row["values"].(map[string]any)
		id := scalar(row["id"])
		if _, duplicate := result[id]; duplicate || id == "" || values == nil {
			return nil
		}
		result[id] = groupRow{values: values, position: scalar(row["position"])}
	}
	return result
}

func (v View) groupChanges(ctx context.Context, out []Change, key string, before, after map[string]groupRow) []Change {
	keys := maps.Clone(before)
	maps.Copy(keys, after)
	for _, id := range slices.Sorted(maps.Keys(keys)) {
		if !v.access.CanReadRow(ctx, key, id) {
			continue
		}
		a, b := before[id], after[id]
		prefix := key + "." + id + "."
		group := v.access.GroupLabels[key]
		label := localized(v.locale, group.Label, group.Labels) + " #" + id + " · "
		if a.position != b.position {
			position := localized(v.locale, "Position", map[string]string{"ru": "Позиция"})
			out = append(out, Change{Key: prefix + "position", Label: label + position, Before: a.position, After: b.position})
		}
		for _, f := range v.access.GroupFields[key] {
			if f.Read && !f.HideOnDetail && f.Upload == nil {
				out = v.fieldChange(out, f, prefix, label, a.values, b.values)
			}
		}
	}
	return out
}
