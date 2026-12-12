package laravelmodel

import (
	"context"
	"fmt"
	"reflect"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

func dependentChoices[T, R any](
	field binding, target relatedModel[R], fn func(context.Context, Draft[T], *model.Builder[R]) *model.Builder[R],
) func(context.Context, Draft[T], string) ([]resource.Choice, bool, error) {
	return func(ctx context.Context, draft Draft[T], term string) ([]resource.Choice, bool, error) {
		// Both callbacks are validated and grouped independently. An OR in
		// the dependent filter cannot widen the base relationship scope.
		query, err := target.choiceQuery(ctx, db.From(ctx))
		if err != nil {
			return nil, false, err
		}
		filter := target
		filter.scope = func(ctx context.Context, q *model.Builder[R]) *model.Builder[R] {
			return fn(ctx, draft, q)
		}
		apply, err := filter.predicates(ctx)
		if err != nil {
			return nil, false, err
		}
		query = apply(query)
		curr := reflect.ValueOf(draft.Current).FieldByIndex(field.index)
		id, held := relationID(curr)
		held = held && !reflect.Indirect(curr).IsZero()
		if draft.Saving {
			if !held {
				return nil, false, nil
			}
			_, ok, err := target.includeChoice(ctx, query.LockForUpdate(), id, nil, false)
			return nil, ok, err
		}
		items, err := target.searchItems(ctx, query, field.field.ChoiceSearchColumn, term)
		if err != nil || !held {
			return items, false, err
		}
		key := fmt.Sprint(id)
		if slices.ContainsFunc(items, func(v resource.Choice) bool { return v.Value == key }) {
			return items, true, nil
		}
		// A selected record outside the first page remains valid. Keep a
		// search response filtered even when the selection does not match.
		withCurrent, ok, err := target.includeChoice(ctx, query, id, items, true)
		if term != "" {
			return items, ok, err
		}
		return withCurrent, ok, err
	}
}
