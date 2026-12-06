package laravelmodel

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

const maxChoiceSearchRunes = 100

func (r relatedModel[R]) searchHandler(
	field resource.Field,
) (func(context.Context, *db.DB, string) ([]resource.Choice, error), error) {
	column := field.RelationSearchColumn
	if column == "" {
		return nil, nil
	}
	columns, err := mappedColumns(reflect.TypeFor[R]())
	if err != nil {
		return nil, err
	}
	bound, exists := columns[column]
	if (!field.Update && !field.Create) || !exists || bound.scalarType().Kind() != reflect.String {
		return nil, fmt.Errorf("field %q: SearchChoicesBy requires an editable relation and a mapped text column", field.Key)
	}
	return func(ctx context.Context, conn *db.DB, term string) ([]resource.Choice, error) {
		predicates, err := r.predicates(conn.Context(ctx))
		if err != nil {
			return nil, err
		}
		query := predicates(model.Query[R]().On(conn))
		if term != "" {
			quoted := conn.Dialect().Quote(column)
			literal := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(term)
			query = query.WhereRaw("LOWER("+quoted+") LIKE LOWER(?) ESCAPE '!'", "%"+literal+"%")
		}
		rows, err := query.OrderBy(r.key.field.Column).Limit(choiceLimit).Get(ctx)
		if err != nil {
			return nil, err
		}
		choices := make([]resource.Choice, 0, len(rows))
		for _, row := range rows {
			choices = append(choices, r.choice(row))
		}
		return choices, nil
	}, nil
}

func (s *store[T]) SearchChoices(
	ctx context.Context, id string, operation resource.Operation, key, term string,
) ([]resource.Choice, error) {
	if !publicKey.MatchString(key) || !utf8.ValidString(term) || utf8.RuneCountInString(term) > maxChoiceSearchRunes ||
		strings.ContainsRune(term, 0) {
		return nil, resource.ErrInvalidQuery
	}
	builder, err := s.choiceSearchScope(ctx, id, operation)
	if err != nil {
		return nil, err
	}
	for _, relation := range s.relations {
		if relation.field.field.Key != key || relation.search == nil || !relation.field.writable(operation) {
			continue
		}
		conn, err := s.scopeConnection(ctx, builder)
		if err != nil {
			return nil, err
		}
		return relation.search(ctx, conn, strings.TrimSpace(term))
	}
	return nil, resource.ErrNotFound
}

func (s *store[T]) choiceSearchScope(
	ctx context.Context, id string, op resource.Operation,
) (*model.Builder[T], error) {
	builder := s.trashScope(s.scoped(ctx), false)
	switch op {
	case resource.Create:
		return builder, s.Authorize(ctx, op)
	case resource.Update:
		row, err := s.findOn(ctx, builder, id, false, true)
		if err != nil {
			return nil, err
		}
		return builder, s.authorize(ctx, op, &row)
	default:
		return nil, resource.ErrForbidden
	}
}
