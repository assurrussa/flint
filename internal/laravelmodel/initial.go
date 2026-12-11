package laravelmodel

import (
	"context"
	"fmt"
	"reflect"
	"slices"

	"github.com/assurrussa/flint/resource"
)

func compileInitialValues[T any](fields []binding, filters []filterBinding[T]) (map[string]any, error) {
	var values map[string]any
	for _, field := range fields {
		declared := field.field
		initial := declared.Initial
		if initial == nil {
			continue
		}
		if !declared.Create || declared.Upload != nil || declared.Kind == resource.RichText {
			return nil, fmt.Errorf("field %q does not support an initial value on create", declared.Key)
		}
		// A custom decoder may expect a different representation from the
		// scalar sent by the form, even when the declared Go type matches.
		if declared.Kind != resource.MultiSelect && hasWireDecoder(reflect.PointerTo(field.scalarType())) {
			return nil, fmt.Errorf("field %q uses custom decoding and cannot declare an initial value", declared.Key)
		}
		if field.relation {
			if initial.Value != nil || !slices.ContainsFunc(filters, func(filter filterBinding[T]) bool {
				return filter.descriptor.Key == initial.Filter && filter.descriptor.Kind == declared.Kind
			}) {
				return nil, fmt.Errorf("field %q requires a matching list filter for its initial choice", declared.Key)
			}
			continue
		}
		if initial.Filter != "" || initial.Value == nil {
			return nil, fmt.Errorf("field %q requires a constant initial value", declared.Key)
		}
		value, problem := field.decodeValue(initial.Value, true, resource.Create)
		if problem.code != "" {
			return nil, fmt.Errorf("field %q: invalid initial value: %s", declared.Key, problem.message)
		}
		if values == nil {
			values = make(map[string]any)
		}
		values[declared.Key] = field.initialFormValue(value)
	}
	return values, nil
}

// Named scalars may have custom marshalers. The browser submits the displayed
// value unchanged, so keep the form's primitive input type on the wire.
func (b binding) initialFormValue(value any) any {
	v := reflect.Indirect(reflect.ValueOf(value))
	switch v.Kind() {
	case reflect.Bool:
		return v.Bool()
	case reflect.String:
		return v.String()
	default:
		return b.publicValue(v)
	}
}

// CreateForm uses filter values only as candidates for scoped relation choices.
func (s *store[T]) CreateForm(ctx context.Context, filters map[string]string) (resource.Record, error) {
	if err := s.Authorize(ctx, resource.Create); err != nil {
		return resource.Record{}, err
	}
	values := make(map[string]any, len(s.initialValues))
	for key, value := range s.initialValues {
		if keys, ok := value.([]string); ok {
			// An empty selection must round-trip as [] even for a nil Go slice.
			value = append([]string{}, keys...)
		}
		values[key] = value
	}
	return s.formChoices(ctx, s.scoped(ctx), resource.Create, reflect.Value{}, filters, resource.Record{Values: values})
}
