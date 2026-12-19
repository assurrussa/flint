// Package form describes controlled form fields and initial values.
// It has no router, ORM, access policy or validation rules for submitted data.
package form

import (
	"fmt"
	"maps"
	"regexp"
	"strings"
)

const selectKind = "select"

// Form holds only public display data. Values may also include submission
// metadata such as a decimal revision. Treat everything returned as untrusted.
type Form struct {
	Title   string         `json:"title"`
	Fields  []Field        `json:"fields"`
	Values  map[string]any `json:"values"`
	Submit  string         `json:"submit"`
	Success string         `json:"success,omitempty"`
}

// Field describes one control in the order it should appear.
type Field struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Kind    string   `json:"kind"`
	Choices []Choice `json:"choices,omitempty"`
}

// Choice is a single select option.
type Choice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Text displays a single line of text.
func Text(key, label string) Field { return Field{Key: key, Label: label, Kind: "text"} }

// Textarea displays a multiline text control.
func Textarea(key, label string) Field { return Field{Key: key, Label: label, Kind: "textarea"} }

// Checkbox displays a boolean control.
func Checkbox(key, label string) Field { return Field{Key: key, Label: label, Kind: "checkbox"} }

// Select displays one of the supplied string options.
func Select(key, label string, choices ...Choice) Field {
	return Field{Key: key, Label: label, Kind: selectKind, Choices: choices}
}

var fieldName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

// Prepare checks the presentation contract and fills missing control values
// on a private copy. A handler still owns all validation of submitted input.
func (f Form) Prepare() (Form, error) {
	values := make(map[string]any, len(f.Values)+len(f.Fields))
	maps.Copy(values, f.Values)
	for key, value := range values {
		if !fieldName.MatchString(key) {
			return Form{}, fmt.Errorf("form: invalid value key %q", key)
		}
		switch value.(type) {
		case string, bool:
		default:
			return Form{}, fmt.Errorf("form: %q requires a string or boolean", key)
		}
	}
	seen := make(map[string]bool, len(f.Fields))
	for _, field := range f.Fields {
		if !fieldName.MatchString(field.Key) || seen[field.Key] || strings.TrimSpace(field.Label) == "" {
			return Form{}, fmt.Errorf("form: invalid or duplicate field %q", field.Key)
		}
		seen[field.Key] = true
		if err := field.prepare(values); err != nil {
			return Form{}, err
		}
	}
	f.Values = values
	return f, nil
}

func (f Field) prepare(values map[string]any) error {
	value, supplied := values[f.Key]
	switch f.Kind {
	case "text", "textarea", selectKind:
		if f.Kind == selectKind {
			if err := f.checkChoices(); err != nil {
				return err
			}
		}
		if _, ok := value.(string); supplied && !ok {
			return fmt.Errorf("form: %q requires text", f.Key)
		}
		if !supplied {
			values[f.Key] = ""
		}
	case "checkbox":
		if _, ok := value.(bool); supplied && !ok {
			return fmt.Errorf("form: %q requires a boolean", f.Key)
		}
		if !supplied {
			values[f.Key] = false
		}
	default:
		return fmt.Errorf("form: unknown control %q", f.Kind)
	}
	return nil
}

func (f Field) checkChoices() error {
	if len(f.Choices) == 0 {
		return fmt.Errorf("form: %q needs choices", f.Key)
	}
	seen := make(map[string]bool, len(f.Choices))
	for _, choice := range f.Choices {
		if strings.TrimSpace(choice.Label) == "" || seen[choice.Value] {
			return fmt.Errorf("form: invalid or duplicate choice for %q", f.Key)
		}
		seen[choice.Value] = true
	}
	return nil
}
