package laravelmodel

import (
	"context"
	"slices"

	"github.com/assurrussa/flint/resource"
)

// NavigationRecords uses the list's policy, host scope, search bindings and
// projected display values. An explicit ID request must never become a search.
func NavigationRecords(ctx context.Context, source Compiled, term string, ids []string) ([]resource.Record, error) {
	reader, ok := source.(interface {
		navigationRecords(ctx context.Context, term string, ids []string) ([]resource.Record, error)
	})
	if !ok {
		return nil, resource.ErrInvalidQuery
	}
	return reader.navigationRecords(ctx, term, ids)
}

func (s *store[T]) navigationRecords(ctx context.Context, term string, ids []string) ([]resource.Record, error) {
	if err := s.Authorize(ctx, resource.List); err != nil {
		return nil, err
	}
	filters := map[string]string{}
	limit := len(ids)
	if ids == nil {
		if term == "" || !slices.ContainsFunc(s.descriptor.Filters, func(f resource.Filter) bool {
			return f.Kind == resource.Search && f.Key == resource.Search
		}) {
			return nil, nil
		}
		filters[resource.Search] = term
		limit = 5
	} else {
		if limit < 1 || limit > 15 {
			return nil, resource.ErrInvalidQuery
		}
		for _, id := range ids {
			if !s.validBatchID(id) {
				return nil, resource.ErrInvalidQuery
			}
		}
	}
	q, err := s.filter(ctx, filters, false)
	if err != nil {
		return nil, err
	}
	if ids != nil {
		q = q.WhereIn(s.key.field.Column, ids)
	}
	q, err = s.withRelations(ctx, q)
	if err != nil {
		return nil, err
	}
	rows, err := q.OrderBy(s.key.field.Column).Limit(limit).Get(ctx)
	if err != nil {
		return nil, err
	}
	return s.records(ctx, rows)
}
