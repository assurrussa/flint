package laravelmodel

import (
	"fmt"
	"reflect"
	"strings"
	"unicode/utf8"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/resource"
)

func compileListSearch[T any](fields []binding) (filterBinding[T], error) {
	var searchable []binding
	for _, bound := range fields {
		field := bound.field
		if !field.Searchable {
			continue
		}
		isText := field.Kind == resource.Text || field.Kind == resource.Textarea || field.Kind == resource.HTML
		if !field.Read || bound.relation || !isText ||
			(bound.projection == nil && bound.scalarType().Kind() != reflect.String) {
			return filterBinding[T]{}, fmt.Errorf("field %q: Searchable requires a readable mapped text field", field.Key)
		}
		searchable = append(searchable, bound)
	}
	if len(searchable) == 0 {
		return filterBinding[T]{}, nil
	}
	return filterBinding[T]{
		trimSearch:   true,
		searchFields: searchable,
		descriptor: resource.Filter{
			Key: resource.Search, Label: "Search", Kind: resource.Search, Labels: map[string]string{"ru": "Поиск"},
		},
		prepare: func(raw string, projections map[string]managerProjection[T], fp resolvedFieldPolicy) (crud.Predicate[T], error) {
			term := strings.TrimSpace(raw)
			if !utf8.ValidString(term) || strings.ContainsRune(term, 0) {
				return nil, resource.ErrInvalidQuery
			}
			active := searchable
			if fp.restricted {
				active = make([]binding, 0, len(searchable))
				for _, field := range searchable {
					if fp.canRead(field.field) {
						active = append(active, field)
					}
				}
				if len(active) == 0 {
					return nil, resource.ErrInvalidQuery
				}
			}
			return func(query *model.Builder[T]) *model.Builder[T] {
				if term == "" {
					return query
				}
				for i, field := range active {
					query = searchField(query, field, "%"+term+"%", i != 0, projections)
				}
				return query
			}, nil
		},
	}, nil
}

func searchField[T any](
	query *model.Builder[T], field binding, pattern string, or bool, projections map[string]managerProjection[T],
) *model.Builder[T] {
	if related := field.projection; related != nil {
		if managed, ok := projections[related.name]; ok {
			return managed.match(query, related.column, "like", pattern, or)
		}
		if or {
			return query.OrWhereRelation(related.name, related.column, "like", pattern)
		}
		return query.WhereRelation(related.name, related.column, "like", pattern)
	}
	if or {
		return query.OrWhereLike(field.field.Column, pattern, false)
	}
	return query.WhereLike(field.field.Column, pattern, false)
}
