// Package modelscope applies and inspects Laravel model scopes without executing queries.
package modelscope

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Apply groups a resource restriction and matches no rows if the callback
// returns nil. Laravel's Scope reads the returned builder before returning.
func Apply[T any](
	ctx context.Context, query *model.Builder[T], scope func(context.Context, *model.Builder[T]) *model.Builder[T],
) *model.Builder[T] {
	return query.Scope(func(base *model.Builder[T]) *model.Builder[T] {
		if scoped := scope(ctx, base); scoped != nil {
			return scoped
		}
		return base.WhereRaw("1 = 0")
	})
}

// Connection resolves a builder's effective connection through a query
// fragment. The subquery is only rendered by ToSQL.
func Connection[T any](ctx context.Context, key string, builder *model.Builder[T]) (*db.DB, error) {
	var selected *db.DB
	probe := model.Query[T]().Select(key).WhereGroupOn(func(conn *db.DB, group *db.Query) *db.Query {
		selected = conn
		return group
	})
	if _, _, err := builder.WhereIn(key, probe).ToSQL(ctx); err != nil {
		return nil, err
	}
	if selected == nil {
		return nil, errors.New("unable to resolve model database connection")
	}
	return selected, nil
}

// CheckPredicates verifies that applying a scope and copying only its WHERE
// group produce the same nonempty restriction. LimitPer is dormant until paged.
// The caller chooses the allowed connection and the error for an invalid scope.
func CheckPredicates[T any](ctx context.Context, base, applied, filtered *model.Builder[T], invalid error) error {
	unfiltered, _, err := base.ToSQL(ctx)
	if err != nil {
		return err
	}
	for _, pair := range [][2]*model.Builder[T]{
		{applied, filtered},
		{applied.Limit(1).Offset(1), filtered.Limit(1).Offset(1)},
	} {
		want, _, err := pair[1].ToSQL(ctx)
		if err != nil {
			return err
		}
		got, _, err := pair[0].ToSQL(ctx)
		if err != nil {
			return err
		}
		if got != want || want == unfiltered {
			return invalid
		}
	}
	return nil
}
