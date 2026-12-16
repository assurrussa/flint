package profile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"go.laravel.com/date"
)

// FieldKind selects the typed input control and wire decoder for a profile field.
type FieldKind string

const (
	// KindText is a single-line text input (the default when Kind is empty).
	KindText FieldKind = "text"
	// KindTextarea is a multi-line text input.
	KindTextarea FieldKind = "textarea"
	// KindSelect chooses one value from a declared list of Option entries.
	KindSelect FieldKind = "select"
	// KindBoolean is a boolean checkbox/toggle value.
	KindBoolean FieldKind = "boolean"
	// KindDate is a calendar date without a time of day (go.laravel.com/date.Date).
	KindDate FieldKind = "date"

	errFieldRequired = "This field is required."
	errInvalidOption = "Choose a valid option."
	errInvalidDate   = "Enter a valid date (YYYY-MM-DD)."
)

// Option declares one allowed choice for a KindSelect profile field.
type Option struct {
	Value  string            `json:"value"`
	Label  string            `json:"label"`
	Labels map[string]string `json:"labels,omitempty"`
}

// Section groups declared profile fields under a localized heading and optional description.
type Section struct {
	Key          string            `json:"key"`
	Title        string            `json:"title"`
	Titles       map[string]string `json:"titles,omitempty"`
	Description  string            `json:"description,omitempty"`
	Descriptions map[string]string `json:"descriptions,omitempty"`
	Fields       []Field           `json:"fields"`
}

// Values holds typed profile values keyed by public field name.
// Presence in the map distinguishes omitted fields (Has == false) from explicit clears
// (Has == true && IsNull == true) and zero values (false, "").
type Values map[string]any

// Has reports whether key is present in the values map (even when explicitly nil).
func (v Values) Has(key string) bool {
	if v == nil {
		return false
	}
	_, ok := v[key]
	return ok
}

// IsNull reports whether key is explicitly present with a nil value (explicit clear).
func (v Values) IsNull(key string) bool {
	if v == nil {
		return false
	}
	val, ok := v[key]
	return ok && val == nil
}

// String returns the string value for key and true when key holds a string (including "").
func (v Values) String(key string) (string, bool) {
	if v == nil {
		return "", false
	}
	val, ok := v[key]
	if !ok {
		return "", false
	}
	s, ok := val.(string)
	return s, ok
}

// Bool returns the boolean value for key and true when key holds a bool (including false).
func (v Values) Bool(key string) (value, ok bool) {
	if v == nil {
		return false, false
	}
	val, present := v[key]
	if !present {
		return false, false
	}
	b, isBool := val.(bool)
	return b, isBool
}

// Date returns the calendar date for key and true when key holds a non-zero date.Date
// (or a valid YYYY-MM-DD string).
func (v Values) Date(key string) (date.Date, bool) {
	if v == nil {
		return date.Date{}, false
	}
	val, ok := v[key]
	if !ok || val == nil {
		return date.Date{}, false
	}
	switch d := val.(type) {
	case date.Date:
		if d.IsZero() {
			return date.Date{}, false
		}
		return d, true
	case *date.Date:
		if d == nil || d.IsZero() {
			return date.Date{}, false
		}
		return *d, true
	case string:
		parsed, err := date.Parse(d)
		if err != nil {
			return date.Date{}, false
		}
		return parsed, true
	default:
		return date.Date{}, false
	}
}

// Clone returns a shallow copy of the Values map.
func (v Values) Clone() Values {
	if v == nil {
		return nil
	}
	return maps.Clone(v)
}

// EffectiveKind returns the normalized kind of f, defaulting empty to KindText.
func (f Field) EffectiveKind() FieldKind {
	if f.Kind == "" {
		return KindText
	}
	return f.Kind
}

func cloneField(f Field) Field {
	cp := f
	cp.Kind = f.EffectiveKind()
	cp.Labels = maps.Clone(f.Labels)
	cp.Placeholders = maps.Clone(f.Placeholders)
	cp.Helps = maps.Clone(f.Helps)
	if len(f.Options) > 0 {
		cp.Options = make([]Option, len(f.Options))
		for i, opt := range f.Options {
			cp.Options[i] = Option{
				Value:  opt.Value,
				Label:  opt.Label,
				Labels: maps.Clone(opt.Labels),
			}
		}
	}
	return cp
}

// ValidateFieldsAndSections clones and validates either flat Fields or grouped Sections.
// It enforces key syntax, reserved-key checks, unique keys across sections, valid kinds, and options.
func ValidateFieldsAndSections(
	declaredFields []Field,
	declaredSections []Section,
	reserved func(string) bool,
) ([]Field, []Section, error) {
	if len(declaredFields) > 0 && len(declaredSections) > 0 {
		return nil, nil, errors.New("profile configuration must declare either Fields or Sections, not both")
	}
	if len(declaredFields) == 0 && len(declaredSections) == 0 {
		return nil, nil, errors.New("profile configuration requires at least one declared field")
	}
	seenKeys := make(map[string]bool)
	if len(declaredSections) == 0 {
		flat, err := validateFieldSlice(declaredFields, seenKeys, reserved)
		return flat, nil, err
	}
	return validateSections(declaredSections, seenKeys, reserved)
}

func validateFieldSlice(fields []Field, seenKeys map[string]bool, reserved func(string) bool) ([]Field, error) {
	out := make([]Field, 0, len(fields))
	for _, f := range fields {
		clean, err := validateSingleField(f, seenKeys, reserved)
		if err != nil {
			return nil, err
		}
		out = append(out, clean)
	}
	return out, nil
}

func validateSingleField(f Field, seenKeys map[string]bool, reserved func(string) bool) (Field, error) {
	cloned := cloneField(f)
	if reserved != nil && reserved(cloned.Key) {
		return Field{}, fmt.Errorf("invalid or reserved profile field %q", cloned.Key)
	}
	if !fieldKey.MatchString(cloned.Key) || strings.TrimSpace(cloned.Label) == "" {
		return Field{}, fmt.Errorf("invalid or reserved profile field %q", cloned.Key)
	}
	if seenKeys[cloned.Key] {
		return Field{}, fmt.Errorf("duplicate profile field %q", cloned.Key)
	}
	if err := validateFieldKindAndOptions(cloned); err != nil {
		return Field{}, err
	}
	seenKeys[cloned.Key] = true
	return cloned, nil
}

func validateSections(
	declaredSections []Section, seenKeys map[string]bool, reserved func(string) bool,
) ([]Field, []Section, error) {
	seenSections := make(map[string]bool, len(declaredSections))
	sections := make([]Section, 0, len(declaredSections))
	flat := make([]Field, 0)
	for _, sec := range declaredSections {
		if !fieldKey.MatchString(sec.Key) || strings.TrimSpace(sec.Title) == "" {
			return nil, nil, fmt.Errorf("invalid profile section %q", sec.Key)
		}
		if seenSections[sec.Key] {
			return nil, nil, fmt.Errorf("duplicate profile section %q", sec.Key)
		}
		if len(sec.Fields) == 0 {
			return nil, nil, fmt.Errorf("profile section %q requires at least one field", sec.Key)
		}
		seenSections[sec.Key] = true
		cleanFields, err := validateFieldSlice(sec.Fields, seenKeys, reserved)
		if err != nil {
			return nil, nil, err
		}
		sections = append(sections, Section{
			Key:          sec.Key,
			Title:        sec.Title,
			Titles:       maps.Clone(sec.Titles),
			Description:  sec.Description,
			Descriptions: maps.Clone(sec.Descriptions),
			Fields:       cleanFields,
		})
		flat = append(flat, cleanFields...)
	}
	return flat, sections, nil
}

func validateFieldKindAndOptions(f Field) error {
	switch f.Kind {
	case KindText, KindTextarea, KindBoolean, KindDate:
		if len(f.Options) > 0 {
			return fmt.Errorf("profile field %q of kind %q cannot declare options", f.Key, f.Kind)
		}
		return nil
	case KindSelect:
		if len(f.Options) == 0 {
			return fmt.Errorf("profile select field %q requires at least one option", f.Key)
		}
		seen := make(map[string]bool, len(f.Options))
		for _, opt := range f.Options {
			if strings.TrimSpace(opt.Value) == "" || strings.TrimSpace(opt.Label) == "" || seen[opt.Value] {
				return fmt.Errorf("profile select field %q has invalid or duplicate option %q", f.Key, opt.Value)
			}
			seen[opt.Value] = true
		}
		return nil
	default:
		return fmt.Errorf("unsupported profile field kind %q on %q", f.Kind, f.Key)
	}
}

func hasSelectOption(f Field, value string) bool {
	return slices.ContainsFunc(f.Options, func(opt Option) bool { return opt.Value == value })
}

// DecodeJSONPatch decodes submitted JSON raw messages into typed Values according to each field's kind.
// Absent keys stay omitted, JSON null becomes explicit nil, false stays bool(false), and "" stays string("").
func DecodeJSONPatch(
	raw map[string]json.RawMessage,
	allowed map[string]Field,
) (Values, map[string]string, error) {
	values := make(Values, len(raw))
	problems := make(map[string]string)

	for key, msg := range raw {
		field, ok := allowed[key]
		if !ok {
			continue
		}
		trimmed := bytes.TrimSpace(msg)
		if len(trimmed) == 0 {
			return nil, nil, errors.New("empty json value")
		}
		if bytes.Equal(trimmed, []byte("null")) {
			if field.Required {
				problems[key] = errFieldRequired
				continue
			}
			values[key] = nil
			continue
		}
		val, fieldErr, badReq := decodeJSONFieldValue(field, trimmed)
		if badReq != nil {
			return nil, nil, badReq
		}
		if fieldErr != "" {
			problems[key] = fieldErr
			continue
		}
		values[key] = val
	}
	return values, problems, nil
}

func decodeJSONString(field Field, trimmed []byte) (string, error) {
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return "", fmt.Errorf("field %q expects a string", field.Key)
	}
	if !utf8.ValidString(s) {
		return "", fmt.Errorf("field %q expects valid UTF-8", field.Key)
	}
	return s, nil
}

func decodeJSONFieldValue(field Field, trimmed []byte) (any, string, error) {
	switch field.EffectiveKind() {
	case KindText, KindTextarea:
		s, err := decodeJSONString(field, trimmed)
		if err != nil {
			return nil, "", err
		}
		if field.Required && strings.TrimSpace(s) == "" {
			return nil, errFieldRequired, nil
		}
		return s, "", nil

	case KindSelect:
		s, err := decodeJSONString(field, trimmed)
		if err != nil {
			return nil, "", err
		}
		return validateSelectValue(field, s), selectValidationError(field, s), nil

	case KindBoolean:
		var b bool
		if err := json.Unmarshal(trimmed, &b); err != nil {
			return nil, "", fmt.Errorf("field %q expects a boolean", field.Key)
		}
		if field.Required && !b {
			return nil, errFieldRequired, nil
		}
		return b, "", nil

	case KindDate:
		s, err := decodeJSONString(field, trimmed)
		if err != nil {
			return nil, "", err
		}
		val, fieldErr := decodeDateString(field, s)
		return val, fieldErr, nil

	default:
		return nil, "", fmt.Errorf("unsupported profile field kind %q", field.Kind)
	}
}

func validateSelectValue(_ Field, s string) string { return s }

func selectValidationError(field Field, s string) string {
	if s == "" {
		if field.Required {
			return errFieldRequired
		}
		return ""
	}
	if !hasSelectOption(field, s) {
		return errInvalidOption
	}
	return ""
}

func decodeDateString(field Field, raw string) (any, string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		if field.Required {
			return nil, errFieldRequired
		}
		return nil, ""
	}
	parsed, err := date.Parse(s)
	if err != nil {
		return nil, errInvalidDate
	}
	return parsed, ""
}

// DecodeFormValues decodes native application/x-www-form-urlencoded values for all supported kinds.
func DecodeFormValues(postForm url.Values, allowed map[string]Field) (Values, map[string]string, bool) {
	values := make(Values, len(postForm))
	problems := make(map[string]string)

	for key, parts := range postForm {
		if key == "_token" {
			continue
		}
		field, ok := allowed[key]
		if !ok {
			return nil, nil, false
		}
		val, problem, valid := decodeSingleFormField(field, parts)
		if !valid {
			return nil, nil, false
		}
		values[key] = val
		if problem != "" {
			problems[key] = problem
		}
	}
	return values, problems, len(values) > 0
}

func decodeSingleFormField(field Field, parts []string) (any, string, bool) {
	kind := field.EffectiveKind()
	if kind == KindBoolean {
		return decodeFormBoolean(field, parts)
	}
	if len(parts) != 1 || !utf8.ValidString(parts[0]) {
		return nil, "", false
	}
	raw := parts[0]
	switch kind {
	case KindText, KindTextarea:
		if field.Required && strings.TrimSpace(raw) == "" {
			return raw, errFieldRequired, true
		}
		return raw, "", true
	case KindSelect:
		return raw, selectValidationError(field, raw), true
	case KindDate:
		return decodeFormDate(field, raw)
	case KindBoolean:
		return decodeFormBoolean(field, parts)
	default:
		return nil, "", false
	}
}

func decodeFormBoolean(field Field, parts []string) (any, string, bool) {
	// HTML checkbox + hidden "false" fallback can submit ["false", "true"]; last value wins.
	if len(parts) == 0 || len(parts) > 2 {
		return nil, "", false
	}
	switch parts[len(parts)-1] {
	case "true", "1", "on":
		return true, "", true
	case "false", "0", "":
		if field.Required {
			return false, errFieldRequired, true
		}
		return false, "", true
	default:
		return nil, "", false
	}
}

func decodeFormDate(field Field, raw string) (any, string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		if field.Required {
			return nil, errFieldRequired, true
		}
		return nil, "", true
	}
	parsed, err := date.Parse(trimmed)
	if err != nil {
		return raw, errInvalidDate, true
	}
	return parsed, "", true
}

// NormalizeWireValue converts a host-returned typed value into the clean JSON wire value
// expected by React and Vue controls.
func NormalizeWireValue(field Field, raw any) any {
	switch field.EffectiveKind() {
	case KindBoolean:
		if b, ok := raw.(bool); ok {
			return b
		}
		return false
	case KindDate:
		if raw == nil {
			return ""
		}
		switch d := raw.(type) {
		case date.Date:
			if d.IsZero() {
				return ""
			}
			return d.String()
		case *date.Date:
			if d == nil || d.IsZero() {
				return ""
			}
			return d.String()
		case string:
			return d
		default:
			return ""
		}
	default:
		if s, ok := raw.(string); ok {
			return s
		}
		return ""
	}
}
