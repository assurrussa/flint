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

var choiceSearchLiteral = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

func validateChoiceSearchFields(fields []resource.Field) error {
	for _, field := range fields {
		if field.ChoiceSearchColumn != "" {
			return fmt.Errorf("field %q: SearchChoicesBy belongs to an editable BelongsTo field", field.Key)
		}
		if field.Tree != nil {
			return fmt.Errorf("field %q: Tree belongs to an editable BelongsTo or BelongsToMany field", field.Key)
		}
	}
	return nil
}

type choiceLookup func(context.Context, *db.DB, string) ([]resource.Choice, error)

func (r relatedModel[R]) choiceSearch(field resource.Field) (choiceLookup, error) {
	column := field.ChoiceSearchColumn
	columns, err := mappedColumns(reflect.TypeFor[R]())
	if err != nil {
		return nil, err
	}
	bound, exists := columns[column]
	if (!field.Update && !field.Create) || !exists || bound.scalarType().Kind() != reflect.String {
		return nil, fmt.Errorf("field %q: SearchChoicesBy requires an editable relation and a mapped text column", field.Key)
	}

	return func(ctx context.Context, conn *db.DB, term string) ([]resource.Choice, error) {
		query, err := r.choiceQuery(ctx, conn)
		if err != nil {
			return nil, err
		}
		return r.searchItems(conn.Context(ctx), query, column, term)
	}, nil
}

func (r relatedModel[R]) searchItems(
	ctx context.Context, query *model.Builder[R], column, term string,
) ([]resource.Choice, error) {
	if term != "" {
		if column == "" || !utf8.ValidString(term) ||
			utf8.RuneCountInString(term) > maxChoiceSearchRunes || strings.ContainsRune(term, 0) {
			return nil, resource.ErrInvalidQuery
		}
		// Search user-entered text literally; the mapped column is host
		// configuration and the pattern is bound by Laravel.
		pattern := "%" + choiceSearchLiteral.Replace(term) + "%"
		query = query.WhereRaw("LOWER("+db.From(ctx).Dialect().Quote(column)+") LIKE LOWER(?) ESCAPE '!'", pattern)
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
}

func (s *store[T]) SearchChoices(
	ctx context.Context, id string, op resource.Operation, key, term string,
) ([]resource.Choice, error) {
	builder, err := s.readScope(ctx)
	if err != nil {
		return nil, err
	}
	row, err := s.authorizeChoiceForm(ctx, builder, id, op)
	if err != nil {
		return nil, err
	}
	if !publicKey.MatchString(key) || !utf8.ValidString(term) || utf8.RuneCountInString(term) > maxChoiceSearchRunes ||
		strings.ContainsRune(term, 0) {
		return nil, resource.ErrInvalidQuery
	}
	fp, err := s.effectiveFieldPolicy(ctx, row)
	if err != nil {
		return nil, err
	}
	for _, relation := range s.relations {
		if relation.field.field.Key == key && relation.search != nil && relation.field.writable(op) {
			if !fp.canWrite(relation.field.field, op) {
				return nil, resource.ErrForbidden
			}
			conn, err := s.scopeConnection(ctx, builder)
			if err != nil {
				return nil, err
			}
			return relation.search(ctx, conn, strings.TrimSpace(term))
		}
	}
	return nil, resource.ErrNotFound
}

func (s *store[T]) authorizeChoiceForm(
	ctx context.Context, builder *model.Builder[T], id string, op resource.Operation,
) (*T, error) {
	switch op {
	case resource.Create:
		return nil, s.Authorize(ctx, op)
	case resource.Update:
		row, err := s.findOn(ctx, s.trashScope(builder, false), id, false, true)
		if err != nil {
			return nil, err
		}
		if err := s.authorize(ctx, op, &row); err != nil {
			return nil, err
		}
		return &row, nil
	default:
		return nil, resource.ErrForbidden
	}
}
