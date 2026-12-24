package laravelmodel

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/resource"
)

const maxFilterLength = 1024

type filterBinding[T any] struct {
	descriptor   resource.Filter
	fieldKey     string // Public field targeted by an exact or toggle filter.
	searchFields []binding
	prepare      func(string, map[string]managerProjection[T], resolvedFieldPolicy) (crud.Predicate[T], error)
	legacy       bool
	trimSearch   bool
}

type filterModel[T any] interface {
	FlintFilters() []crud.Filter[T]
}

// compileFilters uses one public namespace for inherited fields, model filters,
// and resource additions. Exclusions apply before validating the effective set.
func compileFilters[T any](fields []binding, options []crud.Option[T], defaults map[string]string) ([]filterBinding[T], error) {
	added, excluded := crud.FilterOptions(options)
	exclusions := make(map[string]bool, len(excluded))
	for _, key := range excluded {
		exclusions[key] = false
	}
	readable, legacy, toggles := compileFieldFilters[T](fields, exclusions)
	declarations := modelFilters(exclusions, added)
	filters := make([]filterBinding[T], 0, len(legacy)+len(declarations)+len(toggles))
	filters = append(filters, legacy...)
	for _, declared := range declarations {
		filter, err := bindFilter(declared, readable)
		if err != nil {
			return nil, err
		}
		if declared.IsScopeToggle() {
			// validateDefaultFilters rejects invalid defaults after resolving exclusions.
			checked, parseErr := strconv.ParseBool(defaults[filter.descriptor.Key])
			filter.descriptor.DefaultChecked = parseErr == nil && checked
		}
		filters = append(filters, filter)
	}
	filters = append(filters, toggles...)
	search, err := compileListSearch[T](fields)
	if err != nil {
		return nil, err
	}
	if search.prepare != nil {
		filters = append(filters, search)
	}
	for _, key := range excluded {
		if !exclusions[key] {
			return nil, fmt.Errorf("excluded filter %q is not inherited", key)
		}
	}

	return filters, uniqueFilters(filters)
}

func compileFieldFilters[T any](fields []binding, exclusions map[string]bool) (
	readable map[string]binding, legacy, toggles []filterBinding[T],
) {
	readable = make(map[string]binding, len(fields))
	legacy = make([]filterBinding[T], 0, len(fields))
	for i, field := range fields {
		if field.field.Read {
			readable[field.field.Key] = field
		}
		if toggle := field.field.ToggleFilter; toggle.Kind == resource.Toggle && !excludedFilter(exclusions, toggle.Key) {
			filter := exactFilter[T](field, false)
			filter.descriptor = toggle
			toggles = append(toggles, filter)
		}
		if !field.field.Filter {
			continue
		}
		if excludedFilter(exclusions, field.field.Key) {
			fields[i].field.Filter = false
		} else {
			legacy = append(legacy, exactFilter[T](field, field.projection == nil))
		}
	}

	return readable, legacy, toggles
}

func modelFilters[T any](exclusions map[string]bool, added []crud.Filter[T]) []crud.Filter[T] {
	provided, ok := any(new(T)).(filterModel[T])
	if !ok {
		return added
	}
	defaults := provided.FlintFilters()
	result := make([]crud.Filter[T], 0, len(defaults)+len(added))
	for _, filter := range defaults {
		if !excludedFilter(exclusions, filter.Descriptor().Key) {
			result = append(result, filter)
		}
	}

	return append(result, added...)
}

func excludedFilter(exclusions map[string]bool, key string) bool {
	if _, excluded := exclusions[key]; excluded {
		exclusions[key] = true
		return true
	}

	return false
}

func bindFilter[T any](filter crud.Filter[T], fields map[string]binding) (filterBinding[T], error) {
	metadata := filter.Descriptor()
	known, local := fields[metadata.Key]
	if !publicKey.MatchString(metadata.Key) && (!local || known.projection == nil) {
		return filterBinding[T]{}, fmt.Errorf("filter %q requires a valid public key", metadata.Key)
	}
	if filter.IsExact() {
		field, exists := fields[metadata.Key]
		if !exists {
			return filterBinding[T]{}, fmt.Errorf("exact filter %q requires a readable field with the same key", metadata.Key)
		}

		return exactFilter[T](field, false), nil
	}
	if !filter.IsScope() || strings.TrimSpace(metadata.Label) == "" {
		return filterBinding[T]{}, fmt.Errorf("filter %q requires a label and condition", metadata.Key)
	}

	return filterBinding[T]{
		descriptor: metadata,
		prepare: func(value string, _ map[string]managerProjection[T], _ resolvedFieldPolicy) (crud.Predicate[T], error) {
			return filter.Prepare(value)
		},
	}, nil
}

func exactFilter[T any](field binding, legacy bool) filterBinding[T] {
	kind := field.field.Kind
	if kind == resource.Textarea || kind == resource.HTML || kind == resource.Markdown ||
		kind == resource.Code || kind == resource.Color {
		kind = resource.Text
	}
	var choices []resource.Choice
	if field.field.Kind == resource.Select && len(field.field.Options) > 0 {
		choices = slices.Clone(field.field.Options)
	}
	if field.field.FilterMulti {
		return multiExactFilter[T](field, choices, legacy)
	}

	return filterBinding[T]{
		descriptor: resource.Filter{
			Key: field.field.Key, Kind: kind, Label: field.field.Label, Labels: field.field.Labels, Choices: choices,
			Tooltip: field.field.Tooltip,
		},
		fieldKey: field.field.Key,
		legacy:   legacy,
		prepare: func(raw string, projections map[string]managerProjection[T], _ resolvedFieldPolicy) (crud.Predicate[T], error) {
			parsed, err := field.parseFilter(raw)
			if err != nil {
				return nil, err
			}

			return func(query *model.Builder[T]) *model.Builder[T] {
				if related := field.projection; related != nil {
					if managed, ok := projections[related.name]; ok {
						return managed.match(query, related.column, "=", parsed, false)
					}
					return query.WhereRelationEq(related.name, related.column, parsed)
				}
				return query.WhereEq(field.field.Column, parsed)
			}, nil
		},
	}
}

func multiExactFilter[T any](field binding, choices []resource.Choice, legacy bool) filterBinding[T] {
	return filterBinding[T]{
		descriptor: resource.Filter{
			Key: field.field.Key, Kind: resource.MultiSelect, Label: field.field.Label,
			Labels: field.field.Labels, Choices: choices, Tooltip: field.field.Tooltip,
		},
		fieldKey: field.field.Key,
		legacy:   legacy,
		prepare: func(raw string, projections map[string]managerProjection[T], _ resolvedFieldPolicy) (crud.Predicate[T], error) {
			items, err := crud.ParseMultiValues(raw, nil)
			if err != nil {
				return nil, err
			}
			parsed := make([]any, 0, len(items))
			for _, item := range items {
				val, parseErr := field.parseFilter(item)
				if parseErr != nil {
					return nil, parseErr
				}
				parsed = append(parsed, val)
			}
			return func(query *model.Builder[T]) *model.Builder[T] {
				if related := field.projection; related != nil {
					return applyMultiExactProjection(query, related, projections, parsed)
				}
				return query.WhereIn(field.field.Column, parsed)
			}, nil
		},
	}
}

func applyMultiExactProjection[T any](
	query *model.Builder[T], related *relationProjection, projections map[string]managerProjection[T], parsed []any,
) *model.Builder[T] {
	if managed, ok := projections[related.name]; ok {
		return query.WhereGroup(func(group *model.Builder[T]) *model.Builder[T] {
			for i, val := range parsed {
				group = managed.match(group, related.column, "=", val, i > 0)
			}
			return group
		})
	}
	return query.WhereGroup(func(group *model.Builder[T]) *model.Builder[T] {
		for i, val := range parsed {
			if i == 0 {
				group = group.WhereRelationEq(related.name, related.column, val)
			} else {
				group = group.OrWhereRelationEq(related.name, related.column, val)
			}
		}
		return group
	})
}

func uniqueFilters[T any](filters []filterBinding[T]) error {
	seen := make(map[string]bool, len(filters))
	for _, filter := range filters {
		key := filter.descriptor.Key
		if seen[key] {
			return fmt.Errorf("duplicate filter key %q; exclude the inherited key to replace it", key)
		}
		seen[key] = true
	}

	return nil
}

func (s *store[T]) prepareFiltersFor(
	values map[string]string, projections map[string]managerProjection[T], fp resolvedFieldPolicy,
) ([]crud.Predicate[T], error) {
	predicates := make([]crud.Predicate[T], 0, len(values))
	unmatched := len(values)
	for _, filter := range s.filters {
		value, provided := values[filter.descriptor.Key]
		if !provided {
			continue
		}
		if fp.restricted && !s.filterAllowed(filter, nil, fp) {
			return nil, resource.ErrInvalidQuery
		}
		unmatched--
		if value == "" && !filter.legacy {
			continue
		}
		if len(value) > maxFilterLength {
			return nil, resource.ErrInvalidQuery
		}
		predicate, err := filter.prepare(value, projections, fp)
		if err != nil {
			return nil, resource.ErrInvalidQuery
		}
		predicates = append(predicates, predicate)
	}
	if unmatched != 0 {
		return nil, resource.ErrInvalidQuery
	}

	return predicates, nil
}
