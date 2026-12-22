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
		if field.customInitialDecoder() {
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

func (b binding) customInitialDecoder() bool {
	return b.field.Kind != resource.MultiSelect &&
		!isNativeTypedKind(b.field.Kind) &&
		hasWireDecoder(reflect.PointerTo(b.scalarType()))
}

// Named scalars may have custom marshalers. The browser submits the displayed
// value unchanged, so keep the form's primitive input type on the wire.
func (b binding) initialFormValue(value any) any {
	v := reflect.Indirect(reflect.ValueOf(value))
	switch v.Kind() {
	case reflect.Invalid:
		return nil
	case reflect.Bool:
		return v.Bool()
	case reflect.String:
		return v.String()
	default:
		result := b.publicValue(v)
		if keys, ok := result.([]string); ok {
			// A non-null multiselect always submits an array, even for a nil Go slice.
			return append([]string{}, keys...)
		}
		return result
	}
}

// CreateForm uses filter values only as candidates for scoped relation choices.
func (s *store[T]) CreateForm(ctx context.Context, filters map[string]string) (resource.Record, error) {
	if err := s.Authorize(ctx, resource.Create); err != nil {
		return resource.Record{}, err
	}
	fp, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return resource.Record{}, err
	}
	builder, err := s.readScope(ctx)
	if err != nil {
		return resource.Record{}, err
	}
	return s.formChoicesFor(
		ctx, builder, resource.Create, reflect.Value{}, filters, resource.Record{Values: s.createValuesFor(fp)}, fp,
	)
}

func (s *store[T]) createValuesFor(fp resolvedFieldPolicy) map[string]any {
	values := make(map[string]any, len(s.initialValues))
	for _, m := range s.many {
		if f := m.metadata(); fp.canCreate(f) {
			values[f.Key] = []string{}
		}
	}
	for _, field := range s.fields {
		if !fp.canCreate(field.field) {
			continue
		}
		value, ok := s.initialValues[field.field.Key]
		if !ok {
			continue
		}
		if keys, ok := value.([]string); ok {
			value = slices.Clone(keys)
		}
		values[field.field.Key] = value
	}
	return values
}

// An edit can display retired options, but a new record may only submit
// current choices. Keep the create default if no saved choice survives.
// An explicit null or empty selection still overrides the default.
func (b binding) duplicateFormValue(raw any) (any, bool) {
	value := b.initialFormValue(raw)
	if b.choices == nil || value == nil {
		return value, true
	}
	switch selected := value.(type) {
	case string:
		_, available := b.choices[selected]
		return selected, available
	case []string:
		seen := make(map[string]bool)
		available := slices.DeleteFunc(selected, func(key string) bool {
			if _, ok := b.choices[key]; !ok || seen[key] {
				return true
			}
			seen[key] = true
			return false
		})
		return available, len(selected) == 0 || len(available) != 0
	default:
		return nil, false
	}
}

// DuplicateForm reads only a visible, live record. It neither requires update
// permission nor writes the source. Creation still follows ordinary POST.
func (s *store[T]) DuplicateForm(ctx context.Context, id string, filters map[string]string) (resource.Record, error) {
	p := s.descriptor.Presentation
	if p == nil || len(p.Duplicate) == 0 {
		return resource.Record{}, resource.ErrForbidden
	}
	for _, op := range []resource.Operation{resource.List, resource.Create} {
		if err := s.Authorize(ctx, op); err != nil {
			return resource.Record{}, err
		}
	}
	row, err := s.find(ctx, id, false)
	if err != nil {
		return resource.Record{}, err
	}
	createFP, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return resource.Record{}, err
	}
	sourceFP, err := s.recordFieldPolicy(ctx, createFP, row)
	if err != nil {
		return resource.Record{}, err
	}
	values := s.createValuesFor(createFP)
	raw := reflect.ValueOf(row)
	for _, field := range s.fields {
		if field.relation || !slices.Contains(p.Duplicate, field.field.Key) ||
			!sourceFP.canRead(field.field) || !createFP.canCreate(field.field) {
			continue
		}
		value, err := raw.FieldByIndexErr(field.index)
		if err != nil {
			// Match the null shown for a nil embedded parent, overriding any create default.
			values[field.field.Key] = nil
		} else if selected, ok := field.duplicateFormValue(value.Interface()); ok {
			values[field.field.Key] = selected
		}
	}
	builder, err := s.readScope(ctx)
	if err != nil {
		return resource.Record{}, err
	}
	return s.formChoicesFor(ctx, builder, resource.Create, raw, filters, resource.Record{Values: values}, createFP)
}
