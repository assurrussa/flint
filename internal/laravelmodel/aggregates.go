package laravelmodel

import (
	"fmt"
	"reflect"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

const (
	aggCount  = "count"
	aggExists = "exists"
	aggSum    = "sum"
	aggAvg    = "avg"
	aggMin    = "min"
	aggMax    = "max"
)

type aggregateSpec struct {
	fn       string
	relation string
	column   string
	fieldKey string
	field    binding
}

func parseAggregateTag(structField reflect.StructField) (fn, relation, column string, ok bool, err error) {
	tag := strings.TrimSpace(structField.Tag.Get("model"))
	if tag == "" || tag == "-" {
		return "", "", "", false, nil
	}
	head, _, _ := strings.Cut(tag, ",")
	name, arg, hasArg := strings.Cut(strings.TrimSpace(head), "=")
	name = strings.TrimSpace(name)
	arg = strings.TrimSpace(arg)
	switch name {
	case aggCount:
		if !hasArg || arg == "" {
			rel, derived := strings.CutSuffix(structField.Name, "Count")
			if !derived || rel == "" {
				return "", "", "", true, fmt.Errorf(
					"aggregate tag model:%q on %s requires <Rel>Count name or count=<relation>", tag, structField.Name,
				)
			}
			return aggCount, db.ColumnName(rel), "", true, nil
		}
		return aggCount, arg, "", true, nil
	case aggExists:
		if !hasArg || arg == "" {
			return "", "", "", true, fmt.Errorf("aggregate tag model:%q on %s requires exists=<relation>", tag, structField.Name)
		}
		return aggExists, arg, "", true, nil
	case aggSum, aggAvg, aggMin, aggMax:
		rel, col, hasDot := strings.Cut(arg, ".")
		rel, col = strings.TrimSpace(rel), strings.TrimSpace(col)
		if !hasArg || !hasDot || rel == "" || col == "" {
			return "", "", "", true, fmt.Errorf(
				"aggregate tag model:%q on %s requires %s=<relation>.<column>", tag, structField.Name, name,
			)
		}
		return name, rel, col, true, nil
	default:
		return "", "", "", false, nil
	}
}

func aggregateFields(typ reflect.Type) (map[string]aggregateSpec, map[string]error) {
	var found map[string]aggregateSpec
	var errs map[string]error
	var walk func(t reflect.Type, prefix []int)
	walk = func(t reflect.Type, prefix []int) {
		for i := range t.NumField() {
			sf := t.Field(i)
			if !sf.IsExported() {
				continue
			}
			idx := append(append([]int(nil), prefix...), i)
			if sf.Anonymous {
				ft := sf.Type
				if ft.Kind() == reflect.Pointer {
					ft = ft.Elem()
				}
				if ft.Kind() == reflect.Struct {
					walk(ft, idx)
					continue
				}
			}
			fn, rel, col, ok, err := parseAggregateTag(sf)
			if !ok {
				continue
			}
			key := db.ColumnName(sf.Name)
			if err != nil {
				if errs == nil {
					errs = make(map[string]error)
				}
				errs[key] = err
				continue
			}
			if found == nil {
				found = make(map[string]aggregateSpec)
			}
			b := binding{field: resource.Field{Column: ""}, index: idx, typ: sf.Type}
			found[key] = aggregateSpec{fn: fn, relation: rel, column: col, field: b}
		}
	}
	walk(typ, nil)
	return found, errs
}

func compileAggregateField(declared resource.Field, spec aggregateSpec) (binding, aggregateSpec, error) {
	if declared.Create || declared.Update {
		return binding{}, aggregateSpec{}, fmt.Errorf("aggregate field %q is read-only", declared.Key)
	}
	if declared.Sortable || declared.Filter || declared.Searchable {
		return binding{}, aggregateSpec{}, fmt.Errorf("aggregate field %q cannot be sorted, filtered, or searched", declared.Key)
	}
	scalar := spec.field.typ
	if scalar.Kind() == reflect.Pointer {
		scalar = scalar.Elem()
	}
	validType := false
	switch declared.Kind {
	case resource.Integer:
		validType = signedInteger(scalar.Kind())
	case resource.Boolean:
		validType = scalar.Kind() == reflect.Bool
	case resource.Float, resource.Decimal:
		k := scalar.Kind()
		validType = k == reflect.Float32 || k == reflect.Float64 || signedInteger(k)
	case resource.Text:
		validType = scalar.Kind() == reflect.String
	}
	if !validType {
		return binding{}, aggregateSpec{}, fmt.Errorf(
			"aggregate field %q kind %q does not match model field type %s",
			declared.Key, declared.Kind, spec.field.typ,
		)
	}
	if declared.Label == "" {
		declared.Label = declared.Key
	}
	declared.Column = ""
	declared.Nullable = spec.field.typ.Kind() == reflect.Pointer
	if err := validateFieldDisplay(declared); err != nil {
		return binding{}, aggregateSpec{}, err
	}
	b := binding{
		field:     declared,
		index:     spec.field.index,
		typ:       spec.field.typ,
		aggregate: true,
	}
	spec.fieldKey = declared.Key
	spec.field = b
	return b, spec, nil
}

func (s *store[T]) withAggregatesFor(query *model.Builder[T], fp resolvedFieldPolicy) *model.Builder[T] {
	if len(s.aggregates) == 0 {
		return query
	}
	skipHidden := fp.restricted && s.options.AccessScopes == nil && !s.hasRecordFieldPolicy()
	for _, agg := range s.aggregates {
		if skipHidden && !fp.canRead(agg.field.field) {
			continue
		}
		switch agg.fn {
		case aggCount:
			query = query.WithCount(agg.relation)
		case aggExists:
			query = query.WithExists(agg.relation)
		case aggSum:
			query = query.WithSum(agg.relation, agg.column)
		case aggAvg:
			query = query.WithAvg(agg.relation, agg.column)
		case aggMin:
			query = query.WithMin(agg.relation, agg.column)
		case aggMax:
			query = query.WithMax(agg.relation, agg.column)
		}
	}
	return query
}

func (s *store[T]) aggregateBinding(key string) (aggregateSpec, bool) {
	for _, agg := range s.aggregates {
		if agg.fieldKey == key {
			return agg, true
		}
	}
	return aggregateSpec{}, false
}
