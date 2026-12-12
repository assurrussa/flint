package laravelmodel

import (
	"context"
	"errors"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

// A parent may already have fields such as "stores.name". Keep those labels,
// searches and exact filters within the same scope as the corresponding tab.
const managedSummaryLimit = 50

type managerProjection[T any] struct {
	load  func(q *model.Builder[T]) *model.Builder[T]
	match func(q *model.Builder[T], column, operator string, value any, or bool) *model.Builder[T]
}

func (s *store[T]) projectionScopes(
	ctx context.Context, query *model.Builder[T],
) (map[string]managerProjection[T], error) {
	if len(s.managers) == 0 || len(s.projectedRelations) == 0 {
		return map[string]managerProjection[T]{}, nil
	}
	conn, err := s.scopeConnection(ctx, query)
	if err != nil {
		return nil, err
	}
	scopes := make(map[string]managerProjection[T])
	for _, m := range s.managers {
		if !slices.Contains(s.projectedRelations, m.Key()) {
			continue
		}
		projection, err := m.projection(ctx, conn)
		if err != nil {
			return nil, err
		}
		scopes[m.Key()] = projection
	}
	return scopes, nil
}

func (m *manager[T, R]) projection(ctx context.Context, conn *db.DB) (managerProjection[T], error) {
	var visible *db.Query
	err := m.target.Authorize(ctx, resource.List)
	if err == nil {
		rows, err := m.target.filter(ctx, nil, false)
		if err != nil {
			return managerProjection[T]{}, err
		}
		other, err := m.target.scopeConnection(ctx, rows)
		if err != nil {
			return managerProjection[T]{}, err
		}
		if other != conn {
			return managerProjection[T]{}, errors.New("relation scope uses a different connection")
		}
		visible = rows.Reorder().Select(m.target.key.field.Column)
	} else if !errors.Is(err, resource.ErrForbidden) {
		return managerProjection[T]{}, err
	}
	restrict := func(q *model.Builder[R]) *model.Builder[R] {
		if visible == nil {
			return q.WhereRaw("1 = 0")
		}
		return q.WhereIn(m.target.key.field.Column, visible)
	}
	return managerProjection[T]{
		load: func(q *model.Builder[T]) *model.Builder[T] {
			return q.WithQuery(m.Key(), func(q *model.Builder[R]) *model.Builder[R] {
				return restrict(q).OrderBy(m.target.key.field.Column).Limit(managedSummaryLimit + 1)
			})
		},
		match: func(q *model.Builder[T], column, operator string, value any, or bool) *model.Builder[T] {
			match := func(q *model.Builder[R]) *model.Builder[R] { return restrict(q).Where(column, operator, value) }
			if or {
				return q.OrWhereHas(m.Key(), match)
			}
			return q.WhereHas(m.Key(), match)
		},
	}, nil
}
