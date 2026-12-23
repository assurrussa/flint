package laravelmodel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/resource"
)

func copyActionRules(rules map[string]resource.FieldRules) map[string]resource.FieldRules {
	if len(rules) == 0 {
		return nil
	}
	return clonePresentation(&resource.Presentation{Rules: rules}).Rules
}

// The form has no table, ID or write policy. Use the resource field compiler,
// decoder and conditional rules against the input struct alone.
func compileActionInput[I any](
	withForm bool,
	fields []resource.Field,
	rules map[string]resource.FieldRules,
	choiceLoaders map[string]func(context.Context, string) ([]resource.Choice, error),
) (*store[I], []string, error) {
	if !withForm {
		if len(fields) != 0 || len(rules) != 0 || len(choiceLoaders) != 0 {
			return nil, nil, errors.New("action inputs require FormAction")
		}
		return &store[I]{}, nil, nil
	}
	if len(fields) == 0 {
		return nil, nil, errors.New("form action requires fields")
	}
	columns, err := mappedColumns(reflect.TypeFor[I]())
	if err != nil {
		return nil, nil, err
	}
	controls := slices.Clone(fields)
	var dynamicKeys []string
	for i, f := range controls {
		loader := choiceLoaders[f.Key]
		if !actionControlFor(f, loader != nil) || f.ChoiceSearchColumn != "" || f.Filter || f.Searchable || f.Sortable ||
			f.ToggleFilter.Key != "" || len(f.Badges) != 0 || f.ListText != nil || f.Currency != "" {
			return nil, nil, fmt.Errorf("unsupported action input %q", f.Key)
		}
		if loader != nil {
			dynamicKeys = append(dynamicKeys, f.Key)
		}
		controls[i].Create = true
		controls[i].Update = false
	}
	for key, loader := range choiceLoaders {
		if loader == nil || !slices.Contains(dynamicKeys, key) {
			return nil, nil, fmt.Errorf("invalid choice loader for %q", key)
		}
	}
	bindings, err := compileFields[I](controls, columns, binding{}, binding{})
	if err != nil {
		return nil, nil, err
	}
	for _, f := range bindings {
		if len(f.index) != 1 || f.customInitialDecoder() {
			return nil, nil, fmt.Errorf("action input %q requires a directly mapped form value", f.field.Key)
		}
	}
	initial, err := compileInitialValues[I](bindings, nil)
	if err != nil {
		return nil, nil, err
	}
	d := resource.Descriptor{Presentation: clonePresentation(&resource.Presentation{Rules: rules})}
	if err := validateFormFeatures(d, bindings); err != nil {
		return nil, nil, err
	}
	return &store[I]{fields: bindings, descriptor: d, initialValues: initial}, dynamicKeys, nil
}

func actionControl(f resource.Field) bool {
	return actionControlFor(f, false)
}

func actionControlFor(f resource.Field, hasChoiceLoader bool) bool {
	if !f.Read || f.Component != "" || f.Upload != nil || f.UploadProfile != nil || f.ConfigureUpload != nil || f.Display != "" {
		return false
	}
	switch f.Kind {
	case resource.Text, resource.Textarea, resource.Boolean, resource.Integer,
		resource.Date, resource.DateTime, resource.Decimal, resource.Float,
		resource.Color, resource.Tags, resource.KeyValue, resource.JSONRepeater,
		resource.ActionFile:
		return true
	case resource.Select:
		return len(f.Options) > 0 || hasChoiceLoader
	case resource.MultiSelect:
		return len(f.Options) > 0
	default:
		return false
	}
}

func (s *store[T]) checkActionLabels(labels map[string]map[string]map[string]string) error {
	for field, options := range labels {
		i := slices.IndexFunc(s.fields, func(b binding) bool { return b.field.Key == field })
		if i < 0 || len(s.fields[i].choices) == 0 {
			return fmt.Errorf("unknown action select field %q", field)
		}
		for key := range options {
			if _, ok := s.fields[i].choices[key]; !ok {
				return fmt.Errorf("unknown action choice %q on %q", key, field)
			}
		}
	}
	return nil
}

func (s *store[T]) actionForm(labels map[string]map[string]map[string]string, dynamicKeys []string) *resource.ActionForm {
	form := &resource.ActionForm{
		InitialValues: s.createValuesFor(resolvedFieldPolicy{}),
		Fields:        make([]resource.Field, len(s.fields)),
		ChoiceSearch:  slices.Clone(dynamicKeys),
	}
	if s.hasFormRules() {
		form.Rules = copyActionRules(s.descriptor.Presentation.Rules)
	}
	for i, b := range s.fields {
		f := b.field
		if len(f.Options) > 0 {
			if form.Choices == nil {
				form.Choices = make(map[string][]resource.ActionChoice)
			}
			for _, opt := range f.Options {
				form.Choices[f.Key] = append(form.Choices[f.Key], resource.ActionChoice{
					Value: opt.Value, Label: opt.Label, Labels: maps.Clone(labels[f.Key][opt.Value]),
				})
			}
		}
		f.Options = nil
		f.Initial = nil
		f.Column = ""
		f.Labels = maps.Clone(f.Labels)
		form.Fields[i] = f
	}
	return form
}

func actionPreparer[T, I any](
	input *store[I], handler actionHandler[T, I],
) func(map[string]any, map[string]json.RawMessage) (preparedAction[T], error) {
	return func(values map[string]any, raw map[string]json.RawMessage) (preparedAction[T], error) {
		var fields map[string]any
		var err error
		switch {
		case raw != nil && values != nil:
			return nil, resource.ErrInvalidQuery
		case raw != nil:
			fields, err = validateValues(input.fields, resource.Create, raw, binding.decode)
		default:
			fields, err = validateValues(input.fields, resource.Create, values, binding.decodeValue)
		}
		if err != nil {
			return nil, err
		}
		var params I
		input.assign(reflect.ValueOf(&params).Elem(), fields, resource.Create, false)
		if err := input.checkFormRules(resource.Create, params, fields); err != nil {
			return nil, err
		}
		return func(ctx context.Context, row T) (map[string]any, error) {
			return handler(ctx, row, input.copyActionInput(params))
		}, nil
	}
}

func actionEffectPreparer[T, I any](
	input *store[I], handler actionEffectHandler[T, I],
) func(map[string]any, map[string]json.RawMessage) (preparedEffectAction[T], error) {
	return func(values map[string]any, raw map[string]json.RawMessage) (preparedEffectAction[T], error) {
		var fields map[string]any
		var err error
		switch {
		case raw != nil && values != nil:
			return nil, resource.ErrInvalidQuery
		case raw != nil:
			fields, err = validateValues(input.fields, resource.Create, raw, binding.decode)
		default:
			fields, err = validateValues(input.fields, resource.Create, values, binding.decodeValue)
		}
		if err != nil {
			return nil, err
		}
		var params I
		input.assign(reflect.ValueOf(&params).Elem(), fields, resource.Create, false)
		if err := input.checkFormRules(resource.Create, params, fields); err != nil {
			return nil, err
		}
		return func(ctx context.Context, row T) (resource.ActionEffect, error) {
			return handler(ctx, row, input.copyActionInput(params))
		}, nil
	}
}

// Give each record its own nullable fields and slices. A callback cannot
// change the shared, validated form for the next record in a bulk action.
func (s *store[T]) copyActionInput(input T) T {
	dst := reflect.ValueOf(&input).Elem()
	for _, f := range s.fields {
		v := dst.FieldByIndex(f.index)
		if f.field.Nullable {
			if v.IsNil() {
				continue
			}
			value := reflect.New(v.Type().Elem())
			value.Elem().Set(v.Elem())
			v.Set(value)
			v = v.Elem()
		}
		if keys, ok := v.Interface().(db.JSON[[]string]); ok {
			v.Set(reflect.ValueOf(db.NewJSON(slices.Clone(keys.V))))
		}
	}
	return input
}

func (a boundAction[T]) publicInfo() resource.RecordActionInfo {
	info := a.info
	info.Labels = maps.Clone(info.Labels)
	info.ConfirmLabels = maps.Clone(info.ConfirmLabels)
	if info.Form == nil {
		return info
	}
	form := *info.Form
	form.Fields = slices.Clone(form.Fields)
	for i := range form.Fields {
		form.Fields[i].Labels = maps.Clone(form.Fields[i].Labels)
	}
	form.Choices = maps.Clone(form.Choices)
	for key, choices := range form.Choices {
		form.Choices[key] = slices.Clone(choices)
		for i := range form.Choices[key] {
			form.Choices[key][i].Labels = maps.Clone(choices[i].Labels)
		}
	}
	form.Rules = copyActionRules(form.Rules)
	form.ChoiceSearch = slices.Clone(form.ChoiceSearch)
	form.InitialValues = maps.Clone(form.InitialValues)
	for key, value := range form.InitialValues {
		if keys, ok := value.([]string); ok {
			form.InitialValues[key] = slices.Clone(keys)
		}
	}
	info.Form = &form
	return info
}
