package laravelmodel

import (
	"context"
	"reflect"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/resource"
)

func importValue(row reflect.Value, b binding) string {
	if b.projection != nil {
		return b.projection.text(row)
	}
	v, err := row.FieldByIndexErr(b.index)
	if err != nil {
		return ""
	}
	return importScalar(v)
}

// A named scalar's String method may redact or format its value for display.
// Match using the primitive value on both sides of the lookup.
func importScalar(v reflect.Value) string {
	v = reflect.Indirect(v)
	switch v.Kind() {
	case reflect.String:
		return v.String()
	case reflect.Bool:
		return strconv.FormatBool(v.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(v.Int(), 10)
	default:
		return ""
	}
}

// Match in the same scoped collection as the resource list, including the
// trash so a reserved key is never interpreted as a create or restore.
func (s *store[T]) importQuery(ctx context.Context) (*model.Builder[T], error) {
	q, err := s.mutationScope(ctx)
	if err != nil {
		return nil, err
	}
	return s.visible(ctx, q)
}

func (s *store[T]) importMatches(ctx context.Context, batch []*importLine) ([][]T, error) {
	o := s.options.Import
	matches := make([][]T, len(batch))
	wanted := make(map[string][]int, len(batch))
	for i, l := range batch {
		if l.Status == "" {
			key := importKey(o.match, l.keys)
			wanted[key] = append(wanted[key], i)
		}
	}
	if len(wanted) == 0 {
		return matches, nil
	}
	q, err := s.importQuery(ctx)
	if err != nil {
		return nil, err
	}
	for _, alias := range o.aliases {
		q = q.With(o.columns[alias.key].projection.name)
	}
	q = q.WhereGroup(func(group *model.Builder[T]) *model.Builder[T] {
		for _, l := range batch {
			if l.Status != "" {
				continue
			}
			group = group.OrWhereGroup(func(pair *model.Builder[T]) *model.Builder[T] {
				for _, key := range o.match {
					c := o.columns[key]
					if p := c.projection; p != nil {
						pair = matchProjection(pair, p, l.Values[key], l.keys[key])
					} else {
						pair = pair.WhereEq(c.field.Column, l.values[c.field.Column])
					}
				}
				return pair
			})
		}
		return group
	})
	rows, err := q.Limit(importQueryLimit + 1).Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(rows) > importQueryLimit {
		return nil, importing.ErrLimit
	}
	for _, row := range rows {
		o.collectMatch(row, wanted, batch, matches)
	}
	return matches, nil
}

// Check the original spelling too. A legacy SKU may include spaces, and
// matching both spellings must produce a conflict rather than pick a row.
func matchProjection[T any](q *model.Builder[T], p *relationProjection, raw, trimmed string) *model.Builder[T] {
	if raw == trimmed {
		return q.WhereRelationEq(p.name, p.column, trimmed)
	}
	return q.WhereGroup(func(group *model.Builder[T]) *model.Builder[T] {
		return group.WhereRelationEq(p.name, p.column, trimmed).OrWhereRelationEq(p.name, p.column, raw)
	})
}

func (o *ImportOptions[T]) collectMatch(row T, wanted map[string][]int, batch []*importLine, matches [][]T) {
	// Verify equality after SQL, including for case-insensitive collations.
	values := make(map[string]string, len(o.match))
	var padded map[string]string
	for _, key := range o.match {
		c := o.columns[key]
		v := importValue(reflect.ValueOf(row), c.binding)
		if c.projection != nil && strings.TrimSpace(v) != v {
			if padded == nil {
				padded = make(map[string]string)
			}
			padded[key] = v
			v = strings.TrimSpace(v)
		}
		values[key] = v
	}
	for _, i := range wanted[importKey(o.match, values)] {
		if len(matches[i]) < 2 && sameSpelling(batch[i].Values, padded) {
			matches[i] = append(matches[i], row)
		}
	}
}

func sameSpelling(input, padded map[string]string) bool {
	for key, value := range padded {
		if input[key] != value {
			return false
		}
	}
	return true
}

// Let the database compare each unique value using the column's actual
// collation. Project the input position only, so the caller never learns
// another record's ID or values. Use one statement per field and batch.
func (s *store[T]) checkImportUnique(ctx context.Context, batch []*importLine, matches [][]T) error {
	o := s.options.Import
	// A conflict on one field must not hide violations on later fields.
	var candidates []int
	for i, line := range batch {
		if line.Status == string(resource.Create) || line.Status == string(resource.Update) {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	for _, key := range o.unique {
		base, err := s.importQuery(ctx)
		if err != nil {
			return err
		}
		var conflicts *db.Query
		column := o.columns[key].field.Column
		for _, i := range candidates {
			line := batch[i]
			if _, ok := line.values[column]; !ok {
				continue // A derived slug is only assigned on creation.
			}
			q := base.WhereEq(column, line.values[column])
			if existing := matches[i]; len(existing) == 1 {
				id := reflect.ValueOf(existing[0]).FieldByIndex(s.key.index)
				q = q.WhereNe(s.key.field.Column, id.Interface())
			}
			// The arithmetic context lets PostgreSQL infer an integer bind
			// parameter even when every arm of the UNION is parameterized.
			check := q.Select().SelectRaw("? + 0 AS input_index", i).Distinct()
			if conflicts == nil {
				conflicts = check
			} else {
				conflicts = conflicts.UnionAll(check)
			}
		}
		if conflicts == nil {
			continue
		}
		if err := markImportConflicts(ctx, conflicts, batch, key); err != nil {
			return err
		}
	}
	return nil
}

func markImportConflicts(ctx context.Context, conflicts *db.Query, batch []*importLine, key string) error {
	rows, err := conflicts.Limit(importQueryLimit + 1).Get[struct{ InputIndex int }](ctx)
	if err != nil {
		return err
	}
	if len(rows) > importQueryLimit {
		return importing.ErrLimit
	}
	for _, row := range rows {
		batch[row.InputIndex].conflict(key, "unique_conflict", "This value is already in use.")
	}
	return nil
}
