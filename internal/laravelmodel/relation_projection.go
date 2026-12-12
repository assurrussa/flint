package laravelmodel

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

type relationProjection struct {
	managed bool
	name    string
	column  string
	index   []int
	value   []int
}

func compileResourceField[T any](field resource.Field, columns map[string]binding, key, revision binding) (binding, error) {
	if publicKey.MatchString(field.Key) {
		return compileField(field, columns, key, revision)
	}
	relation, column, dotted := strings.Cut(field.Key, ".")
	if !dotted || !publicKey.MatchString(relation) || !publicKey.MatchString(column) {
		return binding{}, errors.New("invalid public key")
	}
	if field.Upload != nil || !field.Read || field.Kind != resource.Text || field.Create || field.Update || field.Sortable ||
		field.Required || field.Column != "" || field.ToggleFilter.Key != "" || field.ToggleFilter.Kind != "" ||
		field.ToggleFilter.Label != "" || len(field.ToggleFilter.Labels) != 0 || len(field.Options) != 0 {
		return binding{}, errors.New("relationship projections require a read-only text field without sorting")
	}
	projection, err := bindRelationProjection[T](relation, column)
	if err != nil {
		return binding{}, err
	}
	if field.Label == "" {
		field.Label = field.Key
	}
	field.Labels = maps.Clone(field.Labels)
	if err := validateFieldDisplay(field); err != nil {
		return binding{}, err
	}
	return binding{field: field, projection: projection}, nil
}

func bindRelationProjection[T any](name, column string) (_ *relationProjection, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("invalid Laravel relation %q: %v", name, failure)
		}
	}()
	// Let Laravel validate the relationship name and resolve its definition.
	// Reflection below only prepares how to read the returned Go values.
	model.Query[T]().With(name)
	root := reflect.TypeFor[T]()
	related, ok := root.FieldByNameFunc(func(field string) bool { return db.ColumnName(field) == name })
	if !ok || !related.IsExported() || len(related.Index) != 1 ||
		(related.Type.Kind() != reflect.Pointer && related.Type.Kind() != reflect.Slice) {
		return nil, fmt.Errorf("relation %q must hold a typed model or slice", name)
	}
	target := related.Type.Elem()
	if target.Kind() == reflect.Pointer {
		target = target.Elem()
	}
	columns, err := mappedColumns(target)
	if err != nil {
		return nil, err
	}
	value, exists := columns[column]
	if !exists || value.scalarType().Kind() != reflect.String {
		return nil, fmt.Errorf("relation %q has no mapped text column %q", name, column)
	}
	return &relationProjection{name: name, column: column, index: related.Index, value: value.index}, nil
}

func projectedRelationNames(fields []binding) []string {
	var names []string
	seen := make(map[string]bool)
	for _, field := range fields {
		if p := field.projection; p != nil && !seen[p.name] {
			seen[p.name] = true
			names = append(names, p.name)
		}
	}
	return names
}

func (p relationProjection) text(row reflect.Value) string {
	models := row.FieldByIndex(p.index)
	if models.Kind() != reflect.Slice {
		return p.valueText(models)
	}
	var text strings.Builder
	for i := 0; i < models.Len(); i++ {
		if p.managed && i == managedSummaryLimit {
			_, _ = text.WriteString("…")
			break
		}
		if name := p.valueText(models.Index(i)); name != "" {
			if text.Len() > 0 {
				_, _ = text.WriteString(", ")
			}
			_, _ = text.WriteString(name)
		}
	}
	return text.String()
}

func (p relationProjection) valueText(value reflect.Value) string {
	value = reflect.Indirect(value)
	if !value.IsValid() {
		return ""
	}
	field, err := value.FieldByIndexErr(p.value)
	if err != nil {
		return ""
	}
	field = reflect.Indirect(field)
	if !field.IsValid() {
		return ""
	}
	return field.String()
}
