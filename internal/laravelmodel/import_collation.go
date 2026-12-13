package laravelmodel

import (
	"context"
	"encoding/json/v2"
	"maps"
	"reflect"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

const duplicateValueMessage = "The file repeats this unique value."

// Values that differ byte-for-byte may compare equal on the target column.
// Compare each distinct spelling once across the entire file. Keep spellings
// already reported as duplicates so they can still collide with a third row.
func (o *ImportOptions[T]) checkFileCollations(ctx context.Context, seen map[string]importValues) error {
	for _, key := range o.unique {
		c := o.columns[key]
		if len(seen[key]) < 2 || c.scalarType().Kind() != reflect.String {
			continue
		}
		values := slices.Collect(maps.Keys(seen[key]))
		duplicates, err := duplicateTextIndexes[T](ctx, c.field.Column, values)
		if err != nil {
			return err
		}
		for _, index := range duplicates {
			if line := seen[key][values[index]]; line != nil {
				line.conflict(key, "duplicate_value", duplicateValueMessage)
			}
		}
	}
	return nil
}

func duplicateTextIndexes[T any](ctx context.Context, column string, values []string) ([]int, error) {
	dialect := db.From(ctx).Dialect()
	var input string
	switch dialect {
	case db.SQLite:
		input = "SELECT value, key FROM json_each(?)"
	case db.Postgres:
		input = "SELECT value, pos - 1 FROM json_array_elements_text(?::json) WITH ORDINALITY AS src(value, pos)"
	case db.MySQL:
		// JSON_UNQUOTE lets the column's collation take precedence over
		// the connection default, including for case-sensitive columns.
		input = `SELECT JSON_UNQUOTE(item), pos - 1
			FROM JSON_TABLE(?, '$[*]' COLUMNS(item JSON PATH '$', pos FOR ORDINALITY)) AS src`
	default:
		return nil, nil // Exact duplicates have already been checked.
	}
	payload, err := json.Marshal(values)
	if err != nil {
		return nil, err
	}
	// The empty arm supplies only the column's comparison rules. No stored
	// record can enter this query. The file is supplied as one bound value.
	empty, args, err := model.Query[T]().WhereRaw("1 = 0").Select().
		SelectRaw(dialect.Quote(column) + " AS file_value, 0 AS input_index").ToSQL(ctx)
	if err != nil {
		return nil, err
	}
	query := `SELECT input_index FROM (
		SELECT input_index, COUNT(*) OVER (PARTITION BY file_value) AS occurrences
		FROM (` + empty + " UNION ALL " + input + `) AS file_values
	) AS counted WHERE occurrences > 1`
	return db.Select[int](ctx, query, append(args, string(payload))...)
}
