package laravelmodel

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/assurrussa/flint/resource"
)

func scalarControl(field binding) bool {
	return !field.relation && field.field.Component == "" && field.field.Upload == nil &&
		slices.Contains([]string{resource.Text, resource.Boolean, resource.Integer, resource.Select}, field.field.Kind)
}

func validateFormFeatures(d resource.Descriptor, fields []binding) error {
	p := d.Presentation
	if p == nil {
		return nil
	}
	byKey := make(map[string]*binding, len(fields))
	for i := range fields {
		byKey[fields[i].field.Key] = &fields[i]
	}
	for i, key := range p.Inline {
		f := byKey[key]
		if !d.Versioned || f == nil || !f.field.Read || !f.field.Update || f.field.HideOnIndex || f.field.Display != "" ||
			!scalarControl(*f) || slices.Contains(p.Inline[:i], key) {
			return fmt.Errorf("inline field %q requires a unique readable versioned scalar column", key)
		}
		if f.customInitialDecoder() {
			return fmt.Errorf("inline field %q uses custom decoding and cannot supply an edit value", key)
		}
	}
	for i, key := range p.Duplicate {
		f := byKey[key]
		if f == nil || !f.field.Read || !f.field.Create || f.field.Upload != nil ||
			f.field.Kind == resource.RichText || slices.Contains(p.Duplicate[:i], key) {
			return fmt.Errorf("duplicate field %q requires a unique readable create field without attachments", key)
		}
		if f.customInitialDecoder() {
			return fmt.Errorf("duplicate field %q uses custom decoding and cannot supply a create value", key)
		}
	}
	return validateRules(p, byKey)
}

func validateRules(p *resource.Presentation, byKey map[string]*binding) error {
	for key, rule := range p.Rules {
		if byKey[key] == nil {
			return fmt.Errorf("unknown conditional field %q", key)
		}
		target := byKey[key].field
		if !target.Read || !target.Create && !target.Update || target.Upload != nil ||
			target.Required && (rule.VisibleWhen != nil || rule.EditableWhen != nil) {
			return fmt.Errorf("field %q does not support these conditional rules", key)
		}
		for _, test := range []*resource.When{rule.VisibleWhen, rule.EditableWhen, rule.RequiredWhen} {
			if test == nil {
				continue
			}
			driver := byKey[test.Field]
			_, nested := p.Rules[test.Field]
			if nested || driver == nil || !driver.field.Read || !scalarControl(*driver) || target.Create && !driver.field.Create ||
				target.Update && !driver.field.Update {
				return fmt.Errorf("field %q requires an unconditional scalar control %q in the same form", key, test.Field)
			}
			if driver.customInitialDecoder() {
				return fmt.Errorf("conditional control %q uses custom decoding", test.Field)
			}
			driver.ruleDriver = true
		}
	}
	return nil
}

func matchesWhen(test *resource.When, values map[string]any) bool {
	if test == nil {
		return true
	}
	value := reflect.Indirect(reflect.ValueOf(values[test.Field]))
	return value.IsValid() && fmt.Sprint(value.Interface()) == test.Equals
}

func fieldEnabled(rule resource.FieldRules, values map[string]any) bool {
	return matchesWhen(rule.VisibleWhen, values) && matchesWhen(rule.EditableWhen, values)
}

func (s *store[T]) hasFormRules() bool {
	return s.descriptor.Presentation != nil && len(s.descriptor.Presentation.Rules) != 0
}

// Check the final row inside the ordinary model validation path. A hidden
// draft value is omitted, leaving any previously saved value untouched.
func (s *store[T]) checkFormRules(op resource.Operation, row T, changes map[string]any) error {
	if !s.hasFormRules() {
		return nil
	}
	model := reflect.ValueOf(row)
	values := s.visibleValues(model)
	problems := make(map[string]fieldProblem)
	for _, f := range s.fields {
		key := f.field.Key
		rule, ok := s.descriptor.Presentation.Rules[key]
		if !ok || !f.writable(op) {
			continue
		}
		_, supplied := changes[f.field.Column]
		if !fieldEnabled(rule, values) {
			if supplied {
				problems[key] = fieldProblem{code: "field_readonly", message: "This field cannot be written."}
			}
			continue
		}
		if rule.RequiredWhen != nil && matchesWhen(rule.RequiredWhen, values) {
			value, _ := model.FieldByIndexErr(f.index)
			if op == resource.Create && !supplied || !filledFormField(f, reflect.Indirect(value)) {
				problems[key] = requiredFieldProblem()
			}
		}
	}
	if len(problems) != 0 {
		return codedValidation(problems)
	}
	return nil
}

func filledFormField(field binding, value reflect.Value) bool {
	if !value.IsValid() {
		return false
	}
	switch field.field.Kind {
	case resource.RichText:
		_, nonblank, err := canonicalRichText(value.String())
		return err == nil && nonblank
	case resource.MultiSelect:
		keys, _ := field.publicChoiceValue(value).([]string)
		return len(keys) != 0
	default:
		return value.Kind() != reflect.String || strings.TrimSpace(value.String()) != ""
	}
}

// Only collect unformatted values after row authorization and before list
// formatters replace them with labels. Choices are fixed by the host.
func (s *store[T]) inlineValues(record *resource.Record) {
	p := s.descriptor.Presentation
	if !record.CanUpdate || p == nil || len(p.Inline) == 0 {
		return
	}
	record.InlineValues = make(map[string]any)
	for _, field := range s.fields {
		key := field.field.Key
		if slices.Contains(p.Inline, key) && fieldEnabled(p.Rules[key], record.Values) {
			record.InlineValues[key] = field.initialFormValue(record.Values[key])
			if field.choices != nil {
				if record.Choices == nil {
					record.Choices = make(map[string][]resource.Choice)
				}
				record.Choices[key] = slices.Clone(field.field.Options)
			}
		}
	}
}
