// Package form describes controlled form fields and initial values.
// It has no router, ORM, access policy or validation rules for submitted data.
package form

import (
	"fmt"
	"maps"
	"regexp"
	"strings"
)

const (
	emailInput   = "email"
	textareaKind = "textarea"
	textKind     = "text"
	selectKind   = "select"
	keyValueKind = "keyvalue"
	tagsKind     = "tags"
)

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
	ChoiceMode      string       `json:"choiceMode,omitempty"`
	SearchURL       string       `json:"searchUrl,omitempty"`
	MaxItems        int          `json:"maxItems,omitempty,omitzero"`
	TagCreate       *TagCreation `json:"tagCreate,omitempty"`
	PlaceholderText string       `json:"placeholder,omitempty"`
	TooltipText     string       `json:"tooltip,omitempty"`
	Limit           int          `json:"maxLength,omitempty,omitzero"`
	Strict          bool         `json:"strictLimit,omitempty,omitzero"`
	ShowCounter     bool         `json:"counter,omitempty,omitzero"`
	Key             string       `json:"key"`
	Label           string       `json:"label"`
	Kind            string       `json:"kind"`
	// InputType refines text fields. Older clients still receive a string input.
	InputType  string   `json:"inputType,omitempty"`
	Choices    []Choice `json:"choices,omitempty"`
	HintText   string   `json:"hint,omitempty"`
	IsReadOnly bool     `json:"readOnly,omitempty"`
	initial    any
}

// Choice is a single select option.
type Choice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Text displays a single line of text.
func Text(key, label string) Field { return Field{Key: key, Label: label, Kind: textKind} }

// Email displays a native email input. The host validates the address.
func Email(key, label string) Field {
	return Field{Key: key, Label: label, Kind: textKind, InputType: emailInput}
}

// Number displays a native number control. Its JSON value stays a string.
func Number(key, label string) Field {
	return Field{Key: key, Label: label, Kind: textKind, InputType: "number"}
}

// Date displays a calendar date (YYYY-MM-DD), without a time zone.
func Date(key, label string) Field {
	return Field{Key: key, Label: label, Kind: textKind, InputType: "date"}
}

// DateTime displays a local date and time picker (datetime-local).
func DateTime(key, label string) Field {
	return Field{Key: key, Label: label, Kind: textKind, InputType: "datetime-local"}
}

// Color displays a native color swatch input (#RRGGBB).
func Color(key, label string) Field {
	return Field{Key: key, Label: label, Kind: textKind, InputType: "color"}
}

// KeyValue displays a key/value string pair editor.
func KeyValue(key, label string) Field {
	return Field{Key: key, Label: label, Kind: keyValueKind}
}

// Tags displays a free-form string tag list editor.
func Tags(key, label string) Field {
	return Field{Key: key, Label: label, Kind: tagsKind}
}

// Time displays a wall-clock time (HH:MM or HH:MM:SS), without a date.
func Time(key, label string) Field {
	return Field{Key: key, Label: label, Kind: textKind, InputType: "time"}
}

// Textarea displays a multiline text control.
func Textarea(key, label string) Field { return Field{Key: key, Label: label, Kind: textareaKind} }

// Checkbox displays a boolean control.
func Checkbox(key, label string) Field { return Field{Key: key, Label: label, Kind: "checkbox"} }

// Select displays one of the supplied string options.
func Select(key, label string, choices ...Choice) Field {
	return Field{Key: key, Label: label, Kind: selectKind, Choices: choices}
}

// Default supplies an initial string or checkbox boolean when Form.Values
// omits this key. Prepare copies it into Values, including false or "".
func (f Field) Default(value any) Field {
	f.initial = value
	return f
}

// Hint adds help text associated with the control and its errors.
func (f Field) Hint(text string) Field {
	f.HintText = text
	return f
}

// ReadOnly keeps the initial value in the flat payload. The receiving
// handler must still ignore or verify it, just like other client data.
func (f Field) ReadOnly() Field {
	f.IsReadOnly = true
	return f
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
		case []string:
			if !f.multiKey(key) && !f.kindKey(key, tagsKind) {
				return Form{}, fmt.Errorf("form: %q needs a multiselect or tags field", key)
			}
		case map[string]string:
			if !f.kindKey(key, keyValueKind) {
				return Form{}, fmt.Errorf("form: %q needs a keyvalue field", key)
			}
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
	// An action-only SDK form has an empty control list.
	if f.Fields == nil {
		f.Fields = []Field{}
	}
	f.Values = values
	return f, nil
}

func (f Field) prepare(values map[string]any) error {
	if f.Kind != multiKind && (f.ChoiceMode != "" || f.SearchURL != "" || f.MaxItems != 0 || f.TagCreate != nil) {
		return fmt.Errorf("form: %q needs a multiselect", f.Key)
	}
	if f.Limit < 0 || (f.Limit == 0 && (f.Strict || f.ShowCounter)) ||
		(f.Limit > 0 && (f.Kind != textKind && f.Kind != textareaKind || f.InputType != "" && f.InputType != emailInput)) {
		return fmt.Errorf("form: invalid text limit for %q", f.Key)
	}
	if f.InputType != "" {
		if f.Kind != textKind {
			return fmt.Errorf("form: input type requires a text field for %q", f.Key)
		}
		switch f.InputType {
		case emailInput, "number", "date", "time", "datetime-local", "color":
		default:
			return fmt.Errorf("form: unknown input type %q", f.InputType)
		}
	}
	switch f.Kind {
	case multiKind:
		return f.prepareMulti(values)
	case tagsKind:
		return f.prepareTags(values)
	case keyValueKind:
		return f.prepareKeyValue(values)
	case selectKind:
		if err := f.checkChoices(); err != nil {
			return err
		}
		fallthrough
	case textKind, textareaKind:
		return setValue[string](values, f)
	case "checkbox":
		return setValue[bool](values, f)
	default:
		return fmt.Errorf("form: unknown control %q", f.Kind)
	}
}

func setValue[T string | bool](values map[string]any, field Field) error {
	var initial T
	var ok bool
	if field.initial != nil {
		if initial, ok = field.initial.(T); !ok {
			return fmt.Errorf("form: %q requires a %T default", field.Key, initial)
		}
	}
	if value, supplied := values[field.Key]; supplied {
		if _, ok = value.(T); !ok {
			return fmt.Errorf("form: %q requires a %T", field.Key, initial)
		}
	} else {
		values[field.Key] = initial
	}
	return nil
}

func (f Form) kindKey(key, kind string) bool {
	for _, field := range f.Fields {
		if field.Key == key {
			return field.Kind == kind
		}
	}
	return false
}

func (f Field) prepareTags(values map[string]any) error {
	var initial []string
	if f.initial != nil {
		typed, ok := f.initial.([]string)
		if !ok {
			return fmt.Errorf("form: %q requires a []string default", f.Key)
		}
		initial = append([]string{}, typed...)
	} else {
		initial = []string{}
	}
	if value, supplied := values[f.Key]; supplied {
		typed, ok := value.([]string)
		if !ok {
			return fmt.Errorf("form: %q requires a []string", f.Key)
		}
		values[f.Key] = append([]string{}, typed...)
	} else {
		values[f.Key] = initial
	}
	return nil
}

func (f Field) prepareKeyValue(values map[string]any) error {
	var initial map[string]string
	if f.initial != nil {
		typed, ok := f.initial.(map[string]string)
		if !ok {
			return fmt.Errorf("form: %q requires a map[string]string default", f.Key)
		}
		initial = maps.Clone(typed)
	} else {
		initial = map[string]string{}
	}
	if value, supplied := values[f.Key]; supplied {
		typed, ok := value.(map[string]string)
		if !ok {
			return fmt.Errorf("form: %q requires a map[string]string", f.Key)
		}
		values[f.Key] = maps.Clone(typed)
	} else {
		values[f.Key] = initial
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
