package laravelmodel

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

func validateDefaultFilters[T any](filters []filterBinding[T], defaults map[string]string) error {
	for key, raw := range defaults {
		var valid bool
		for _, filter := range filters {
			if filter.descriptor.Key != key || raw == "" || len(raw) > maxFilterLength ||
				(filter.trimSearch && strings.TrimSpace(raw) != raw) {
				continue
			}
			_, err := filter.prepare(raw, nil, resolvedFieldPolicy{})
			valid = err == nil
			break
		}
		if !valid {
			return fmt.Errorf("invalid default filter %q", key)
		}
	}
	return nil
}

func (s *store[T]) effectiveFiltersFor(submitted map[string]string, fp resolvedFieldPolicy) (map[string]string, error) {
	values := make(map[string]string, len(submitted)+len(s.options.DefaultFilters))
	maps.Copy(values, submitted)
	for _, filter := range s.filters {
		key := filter.descriptor.Key
		raw, ok := values[key]
		if len(raw) > maxFilterLength {
			return nil, resource.ErrInvalidQuery
		}
		if filter.trimSearch {
			raw = strings.TrimSpace(raw)
		}
		if ok && (raw != "" || filter.legacy) {
			values[key] = raw
		} else if fallback, found := s.options.DefaultFilters[key]; found && (!fp.restricted || s.filterAllowed(filter, nil, fp)) {
			values[key] = fallback
		} else {
			delete(values, key)
		}
	}
	return values, nil
}

// listQuery is shared by resource lists, counts, navigation and exports.
// Record resolution and relation managers retain their own query context.
func (s *store[T]) listQuery(ctx context.Context, submitted map[string]string, trashed bool) (*model.Builder[T], error) {
	fp, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return nil, err
	}
	return s.listQueryFor(ctx, submitted, trashed, fp)
}

func (s *store[T]) listQueryFor(
	ctx context.Context, submitted map[string]string, trashed bool, fp resolvedFieldPolicy,
) (*model.Builder[T], error) {
	mode := resource.TrashedWithout
	if trashed {
		mode = resource.TrashedOnly
	}
	return s.listQueryForMode(ctx, submitted, mode, fp)
}

func (s *store[T]) listQueryForMode(
	ctx context.Context, submitted map[string]string, mode resource.TrashedMode, fp resolvedFieldPolicy,
) (*model.Builder[T], error) {
	if len(s.options.DefaultFilters) == 0 && s.options.ListScope == nil {
		return s.filterForMode(ctx, submitted, mode, fp)
	}
	values, err := s.effectiveFiltersFor(submitted, fp)
	if err != nil {
		return nil, err
	}
	query, err := s.filterForMode(ctx, values, mode, fp)
	if err != nil || s.options.ListScope == nil {
		return query, err
	}
	predicate, err := s.options.ListScope(ctx, values)
	if err != nil {
		return nil, err
	}
	if predicate != nil {
		query = query.WhereGroup(predicate)
	}
	return query, nil
}
