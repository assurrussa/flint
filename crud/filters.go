// Package crud declares typed filters for Flint's Laravel-backed resources.
package crud

import (
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"github.com/assurrussa/flint/resource"
)

// Value is a supported filter value. Integers are passed as signed decimal values.
type Value interface {
	string | bool | int64 | float64 | date.Date | time.Time | numeric.Decimal
}

// Predicate adds conditions to a query supplied by Flint.
// Inside a filter it receives an isolated condition group, not an authorized query.
type Predicate[T any] func(*model.Builder[T]) *model.Builder[T]

// Filter describes an exact field binding or an application-defined predicate.
type Filter[T any] struct {
	descriptor  resource.Filter
	prepare     func(string) (Predicate[T], error)
	exact       bool
	scopeToggle bool
}

// Exact filters a readable resource field by its public key.
func Exact[T any](key string) Filter[T] {
	return Filter[T]{descriptor: resource.Filter{Key: key}, exact: true}
}

// Scope filters a resource by a named, typed predicate. The callback must add
// conditions to the supplied builder and return it. The callback is trusted host code.
func Scope[T any, V Value](key, label string, where func(*model.Builder[T], V) *model.Builder[T]) Filter[T] {
	var zero V
	kind := filterKind(zero)
	filter := Filter[T]{descriptor: resource.Filter{Key: key, Label: label, Kind: kind}}
	if where == nil {
		return filter
	}
	filter.prepare = func(raw string) (Predicate[T], error) {
		value, err := parseValue(kind, raw)
		if err != nil {
			return nil, err
		}
		typed, ok := value.(V)
		if !ok {
			return nil, resource.ErrInvalidQuery
		}

		return func(query *model.Builder[T]) *model.Builder[T] { return where(query, typed) }, nil
	}

	return filter
}

// Search declares a custom list search using the application’s typed scope.
// Use it instead of field-based Searchable when authorization or matching needs
// extra relationship predicates.
func Search[T any](where func(*model.Builder[T], string) *model.Builder[T]) Filter[T] {
	filter := Scope(resource.Search, "Search", where).WithLabels(map[string]string{"ru": "Поиск"})
	filter.descriptor.Kind = resource.Search
	return filter
}

// Toggle declares a boolean scope rendered as a checkbox. A checked box sends
// true and clearing it omits the parameter. Explicit false still reaches where.
func Toggle[T any](key, label string, where func(*model.Builder[T], bool) *model.Builder[T]) Filter[T] {
	filter := Scope(key, label, where)
	filter.descriptor.Kind = resource.Toggle

	return filter
}

// In declares a multi-value filter backed by fixed choices and rendered as a
// multi-select ChoicePicker. Selected values are transmitted as a comma-separated
// list, validated against choices, deduplicated, and passed to where.
func In[T any](
	key, label string,
	choices []resource.Choice,
	where func(*model.Builder[T], []string) *model.Builder[T],
) Filter[T] {
	allowed := make(map[string]struct{}, len(choices))
	for _, choice := range choices {
		allowed[choice.Value] = struct{}{}
	}
	filter := Filter[T]{
		descriptor: resource.Filter{
			Key:     key,
			Label:   label,
			Kind:    resource.MultiSelect,
			Choices: slices.Clone(choices),
		},
	}
	if where == nil || len(choices) == 0 {
		return filter
	}
	filter.prepare = func(raw string) (Predicate[T], error) {
		values, err := ParseMultiValues(raw, allowed)
		if err != nil {
			return nil, err
		}
		return func(query *model.Builder[T]) *model.Builder[T] {
			return where(query, values)
		}, nil
	}
	return filter
}

// ParseMultiValues splits a comma-separated multi-select filter parameter,
// validates against allowed (when non-nil), and returns unique values.
func ParseMultiValues(raw string, allowed map[string]struct{}) ([]string, error) {
	parts := strings.Split(raw, ",")
	values := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		if allowed != nil {
			if _, ok := allowed[item]; !ok {
				return nil, resource.ErrInvalidQuery
			}
		}
		if _, dup := seen[item]; dup {
			continue
		}
		seen[item] = struct{}{}
		values = append(values, item)
	}
	if len(values) == 0 {
		return nil, resource.ErrInvalidQuery
	}
	return values, nil
}

func filterKind[V Value](value V) string {
	switch any(value).(type) {
	case bool:
		return resource.Boolean
	case int64:
		return resource.Integer
	case float64:
		return resource.Float
	case date.Date:
		return resource.Date
	case time.Time:
		return resource.DateTime
	case numeric.Decimal:
		return resource.Decimal
	default:
		return resource.Text
	}
}

func parseValue(kind, raw string) (any, error) {
	switch kind {
	case resource.Boolean:
		return strconv.ParseBool(raw)
	case resource.Integer:
		return strconv.ParseInt(raw, 10, 64)
	case resource.Float:
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, resource.ErrInvalidQuery
		}
		return value, nil
	case resource.Date:
		parsed, err := date.Parse(raw)
		if err != nil {
			return nil, resource.ErrInvalidQuery
		}
		return parsed, nil
	case resource.DateTime:
		parsed, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return nil, resource.ErrInvalidQuery
		}
		return parsed.UTC(), nil
	case resource.Decimal:
		parsed, err := numeric.Parse(raw)
		if err != nil {
			return nil, resource.ErrInvalidQuery
		}
		return parsed, nil
	default:
		return raw, nil
	}
}

// WithTooltip supplies plain text help for this filter.
func (f Filter[T]) WithTooltip(text string) Filter[T] {
	f.descriptor.Tooltip = text
	return f
}

// WithLabels adds localized labels for a named filter.
func (f Filter[T]) WithLabels(labels map[string]string) Filter[T] {
	f.descriptor.Labels = maps.Clone(labels)

	return f
}

// Descriptor returns metadata for the list controls.
func (f Filter[T]) Descriptor() resource.Filter {
	metadata := f.descriptor
	metadata.Labels = maps.Clone(metadata.Labels)

	return metadata
}

// IsExact reports whether this filter is bound to a readable resource field.
func (f Filter[T]) IsExact() bool { return f.exact }

// IsScope reports whether this filter declares a predicate.
func (f Filter[T]) IsScope() bool { return f.prepare != nil }

// Prepare validates input and binds it to a named predicate without running it.
func (f Filter[T]) Prepare(raw string) (Predicate[T], error) {
	if f.prepare == nil {
		return nil, resource.ErrInvalidQuery
	}

	return f.prepare(raw)
}

// Option changes the inherited filters for one resource registration.
type Option[T any] struct {
	with    []Filter[T]
	exclude []string
}

// WithFilters adds filters to this resource, after applying exclusions.
func WithFilters[T any](filters ...Filter[T]) Option[T] {
	return Option[T]{with: slices.Clone(filters)}
}

// ExcludeFilters removes inherited exact or named filters by public key.
func ExcludeFilters[T any](keys ...string) Option[T] {
	return Option[T]{exclude: slices.Clone(keys)}
}

// FilterOptions collects all resource additions and exclusions. Exclusions apply
// only to inherited filters, regardless of option order.
func FilterOptions[T any](options []Option[T]) ([]Filter[T], []string) {
	var with []Filter[T]
	var exclude []string
	for _, option := range options {
		with = append(with, option.with...)
		exclude = append(exclude, option.exclude...)
	}

	return with, exclude
}
