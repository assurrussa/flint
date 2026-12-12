package laravelmodel

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/resource"
)

func compileChoiceOptions(field resource.Field, typ reflect.Type) (map[string]string, error) {
	if field.Kind != resource.Select && field.Kind != resource.MultiSelect {
		if len(field.Options) != 0 {
			return nil, errors.New("options require a select field")
		}
		return nil, compatibleKind(field.Kind, typ.Kind())
	}
	if len(field.Options) > 250 || field.Component != "" || field.Filter ||
		(field.Kind == resource.MultiSelect && len(field.Options) == 0) ||
		(field.Kind == resource.MultiSelect && field.Sortable) {
		return nil, errors.New("select fields require 1–250 choices and do not support custom renderers or filters")
	}
	if field.Kind == resource.Select {
		// An empty declaration must have a DynamicChoices rule. The complete
		// set of declarations is available when compiling the reactive graph.
		if err := compatibleKind(field.Kind, typ.Kind()); err != nil || len(field.Options) == 0 {
			return nil, err
		}
	} else if typ != reflect.TypeFor[db.JSON[[]string]]() {
		return nil, errors.New("multiselect requires db.JSON[[]string]")
	}
	choices := make(map[string]string, len(field.Options))
	for _, option := range field.Options {
		if strings.TrimSpace(option.Value) == "" || strings.TrimSpace(option.Label) == "" || strings.ContainsRune(option.Value, 0) {
			return nil, errors.New("choices require a nonempty key and label")
		}
		if _, exists := choices[option.Value]; exists {
			return nil, fmt.Errorf("duplicate choice key %q", option.Value)
		}
		choices[option.Value] = option.Label
	}
	return choices, nil
}

func (b binding) decodeMultiInput(input any, operation resource.Operation) (any, fieldProblem) {
	keys, ok := input.([]string)
	if !ok {
		return nil, b.invalidValue()
	}
	wrapped := db.NewJSON(slices.Clone(keys))
	if b.field.Nullable {
		return b.decoded(reflect.ValueOf(&wrapped), operation)
	}
	return b.decoded(reflect.ValueOf(wrapped), operation)
}

func (b binding) validateChoice(value reflect.Value) fieldProblem {
	if b.choices == nil {
		return fieldProblem{}
	}
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return fieldProblem{}
		}
		value = value.Elem()
	}
	if b.field.Kind == resource.Select {
		if _, exists := b.choices[value.String()]; !exists {
			return invalidChoice()
		}
		return fieldProblem{}
	}
	wrapped, ok := value.Interface().(db.JSON[[]string])
	if !ok {
		return b.invalidValue()
	}
	if b.field.Required && len(wrapped.V) == 0 {
		return requiredFieldProblem()
	}
	if len(wrapped.V) > len(b.choices) {
		return invalidChoice()
	}
	seen := make(map[string]bool, len(wrapped.V))
	for _, key := range wrapped.V {
		if _, exists := b.choices[key]; !exists || seen[key] {
			return invalidChoice()
		}
		seen[key] = true
	}
	return fieldProblem{}
}

func invalidChoice() fieldProblem {
	return fieldProblem{code: "invalid_choice", message: "Select an available option."}
}

func (b binding) publicChoiceValue(value reflect.Value) any {
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if b.field.Kind == resource.Select {
		return value.String()
	}
	if wrapped, ok := value.Interface().(db.JSON[[]string]); ok {
		return wrapped.V
	}
	return nil
}

func (b binding) choiceDisplay(value any) any {
	switch key := value.(type) {
	case string:
		return b.choiceLabel(key)
	case []string:
		labels := make([]string, 0, len(key))
		for _, item := range key {
			labels = append(labels, b.choiceLabel(item))
		}
		return strings.Join(labels, ", ")
	default:
		return value
	}
}

func (b binding) choiceLabel(key string) string {
	if label, ok := b.choices[key]; ok {
		return label
	}
	return key
}

func (s *store[T]) staticFormChoices(op resource.Operation, record resource.Record) resource.Record {
	for _, field := range s.fields {
		if field.choices == nil || !field.writable(op) {
			continue
		}
		if record.Choices == nil {
			record.Choices = make(map[string][]resource.Choice)
		}
		choices := slices.Clone(field.field.Options)
		var keys []string
		switch raw := record.Values[field.field.Key].(type) {
		case []string:
			keys = raw
		case string:
			keys = []string{raw}
		}
		retired := make(map[string]bool)
		for _, key := range keys {
			if _, known := field.choices[key]; known || key == "" || retired[key] {
				continue
			}
			retired[key] = true
			choices = append(choices, resource.Choice{Value: key, Label: key})
		}
		record.Choices[field.field.Key] = choices
	}
	return record
}
