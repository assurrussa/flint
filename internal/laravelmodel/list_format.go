package laravelmodel

import (
	"fmt"

	"github.com/assurrussa/flint/resource"
)

type listFormatter[T any] struct {
	key    string
	format func(T) string
}

func compileListFormatters[T any](fields []binding) ([]listFormatter[T], error) {
	var formatters []listFormatter[T]
	for _, bound := range fields {
		field := bound.field
		if field.ListText == nil {
			continue
		}
		if !field.Read || (field.Kind != resource.Text && field.Kind != resource.Textarea) ||
			field.Display != "" || field.Component != "" {
			return nil, fmt.Errorf("field %q: DisplayUsing requires a readable plain text field", field.Key)
		}
		format, ok := field.ListText.(func(T) string)
		if !ok || format == nil {
			return nil, fmt.Errorf("field %q: DisplayUsing requires a value function for this resource model", field.Key)
		}
		formatters = append(formatters, listFormatter[T]{key: field.Key, format: format})
	}
	return formatters, nil
}
