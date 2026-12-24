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

const listMode = "list"

const invalidChoiceCode = "invalid_choice"

func compileChoiceOptions(field resource.Field, typ reflect.Type) (map[string]string, error) {
	if field.ChoiceMode != "" &&
		(field.Kind != resource.MultiSelect || field.ChoiceMode != "local" && field.ChoiceMode != listMode) {
		return nil, errors.New("choice mode requires a local or list multiselect")
	}
	if field.Kind != resource.Select && field.Kind != resource.MultiSelect {
		if len(field.Options) != 0 {
			return nil, errors.New("options require a select field")
		}
		return nil, compatibleFieldType(field, typ)
	}
	if len(field.Options) > 250 ||
		(field.Kind == resource.MultiSelect && (len(field.Options) == 0 || field.Sortable || field.Filter)) {
		return nil, errors.New("select fields require 1–250 choices; multiselect cannot be sorted or exact-filtered")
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
	return fieldProblem{code: invalidChoiceCode, message: "Select an available option."}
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

func (s *store[T]) staticFormChoicesFor(op resource.Operation, record resource.Record, fp resolvedFieldPolicy) resource.Record {
	for _, field := range s.fields {
		if field.choices == nil || !fp.canWrite(field.field, op) {
			continue
		}
		if record.Choices == nil {
			record.Choices = make(map[string][]resource.Choice)
		}
		record.Choices[field.field.Key] = field.staticChoices(record.Values[field.field.Key])
	}
	for _, m := range s.many {
		f := m.metadata()
		if len(m.pivotSpecs()) == 0 || !fp.canWrite(f, op) {
			continue
		}
		for _, spec := range m.pivotSpecs() {
			if len(spec.field.Options) == 0 || !pivotFieldAllowed(fp, f.Key, spec.field, op) {
				continue
			}
			if record.Choices == nil {
				record.Choices = make(map[string][]resource.Choice)
			}
			record.Choices[f.Key+"."+spec.field.Key] = slices.Clone(spec.field.Options)
		}
	}
	return record
}

func (b binding) staticChoices(value any) []resource.Choice {
	choices := slices.Clone(b.field.Options)
	var keys []string
	switch raw := value.(type) {
	case []string:
		keys = raw
	case string:
		keys = []string{raw}
	}
	retired := make(map[string]bool)
	for _, key := range keys {
		if _, known := b.choices[key]; known || key == "" || retired[key] {
			continue
		}
		retired[key] = true
		choices = append(choices, resource.Choice{Value: key, Label: key})
	}
	return choices
}
