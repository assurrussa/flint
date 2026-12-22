package laravelmodel

import (
	"bytes"
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/assurrussa/flint/resource"
)

func validateValues[V any](
	fields []binding, operation resource.Operation, supplied map[string]V,
	decode func(binding, V, bool, resource.Operation) (any, fieldProblem),
) (map[string]any, error) {
	return validateValuesFor(fields, operation, supplied, decode, resolvedFieldPolicy{})
}

func validateValuesFor[V any](
	fields []binding, operation resource.Operation, supplied map[string]V,
	decode func(binding, V, bool, resource.Operation) (any, fieldProblem),
	fp resolvedFieldPolicy,
) (map[string]any, error) {
	validated := make(map[string]any, len(supplied))
	problems := make(map[string]fieldProblem)
	matched := 0
	for _, field := range fields {
		raw, provided := supplied[field.field.Key]
		if !fp.canWrite(field.field, operation) {
			if provided {
				if !fp.restricted || fp.canRead(field.field) {
					matched++
					problems[field.field.Key] = fieldProblem{code: fieldReadOnlyCode, message: fieldReadOnlyMessage}
				}
			}

			continue
		}
		if provided {
			matched++
		}
		value, problem := decode(field, raw, provided, operation)
		if provided && problem.code == "" && field.field.Rating != nil {
			problem = field.ratingProblem(value)
		}
		if problem.code != "" {
			problems[field.field.Key] = problem
		} else if provided {
			validated[field.field.Column] = value
		}
	}
	if matched != len(supplied) {
		problems["_form"] = fieldProblem{code: "unknown_field", message: "The request contains an unknown field."}
	}
	if len(problems) != 0 {
		return nil, codedValidation(problems)
	}

	return validated, nil
}

func (b binding) writable(operation resource.Operation) bool {
	return operation == resource.Create && b.field.Create || operation == resource.Update && b.field.Update
}

func (b binding) decode(raw json.RawMessage, provided bool, operation resource.Operation) (any, fieldProblem) {
	if !provided {
		return nil, b.omitted(operation)
	}
	if val, problem, handled := b.decodeExtraJSON(raw, operation); handled {
		return val, problem
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) && (b.field.Required || !b.field.Nullable) {
		return nil, missingValueProblem()
	}
	value := reflect.New(b.typ)
	if err := b.unmarshal(raw, value); err != nil {
		return nil, b.invalidValue()
	}

	return b.decoded(value.Elem(), operation)
}

func (b binding) decodeValue(input any, provided bool, operation resource.Operation) (any, fieldProblem) {
	if !provided {
		return nil, b.omitted(operation)
	}
	if b.field.Upload != nil {
		return nil, uploadValueProblem()
	}
	if input == nil {
		if b.field.Required || !b.field.Nullable {
			return nil, missingValueProblem()
		}

		return reflect.Zero(b.typ).Interface(), fieldProblem{}
	}

	if b.field.Kind == resource.MultiSelect {
		return b.decodeMultiInput(input, operation)
	}
	if val, problem, handled := b.decodeExtraGoValue(input, operation); handled {
		return val, problem
	}
	decoded := reflect.New(b.typ).Elem()
	target := decoded
	if b.field.Nullable {
		decoded.Set(reflect.New(b.typ.Elem()))
		target = decoded.Elem()
	}
	source := reflect.ValueOf(input)
	if source.Type() != target.Type() && hasWireDecoder(target.Addr().Type()) {
		return nil, b.invalidValue()
	}
	if !assignScalar(target, source) {
		return nil, b.invalidValue()
	}

	return b.decoded(decoded, operation)
}

func hasWireDecoder(scalarPointer reflect.Type) bool {
	return scalarPointer.Implements(reflect.TypeFor[json.Unmarshaler]()) ||
		scalarPointer.Implements(reflect.TypeFor[encoding.TextUnmarshaler]())
}

func assignScalar(target, input reflect.Value) bool {
	if signedInteger(target.Kind()) {
		if !signedInteger(input.Kind()) || target.OverflowInt(input.Int()) {
			return false
		}
		target.SetInt(input.Int())

		return true
	}
	if target.Kind() != input.Kind() {
		return false
	}
	target.Set(input.Convert(target.Type()))

	return true
}

func (b binding) omitted(operation resource.Operation) fieldProblem {
	if operation == resource.Create && b.field.Required {
		return requiredFieldProblem()
	}

	return fieldProblem{}
}

func (b binding) decoded(value reflect.Value, operation resource.Operation) (any, fieldProblem) {
	if b.field.Kind == resource.RichText {
		problem := normalizeRichTextValue(value, b.field.Required, b.field.RichTextImages != nil && operation == resource.Update)
		return value.Interface(), problem
	}
	if b.field.Kind == resource.Color {
		if problem := normalizeColorValue(value, b.field.Required); problem.code != "" {
			return nil, problem
		}
	}
	if b.field.MaxLength > 0 {
		text := reflect.Indirect(value)
		if text.Kind() == reflect.String && utf8.RuneCountInString(text.String()) > b.field.MaxLength {
			return nil, fieldProblem{code: "field_too_long", message: "The character limit has been exceeded."}
		}
	}
	if b.field.Required && blankString(value) {
		return nil, requiredFieldProblem()
	}
	if b.field.Slug != nil && !value.IsZero() {
		raw := importScalar(value)
		if b.field.Nullable && raw == "" {
			return reflect.Zero(b.typ).Interface(), fieldProblem{}
		}
		if raw != b.field.Slug.Suggest(raw) {
			return nil, fieldProblem{code: "invalid_slug", message: "Use lowercase letters, numbers and single hyphens."}
		}
	}

	if problem := b.validateChoice(value); problem.code != "" {
		return nil, problem
	}
	return value.Interface(), fieldProblem{}
}

func (b binding) invalidValue() fieldProblem {
	return fieldProblem{code: "invalid_" + b.field.Kind, message: fmt.Sprintf("Provide a valid %s value.", b.field.Kind)}
}

func uploadValueProblem() fieldProblem {
	return fieldProblem{code: "file_upload_required", message: "Choose a file to upload."}
}

func missingValueProblem() fieldProblem {
	return fieldProblem{code: "field_value_required", message: "This field requires a value."}
}

func (b binding) unmarshal(raw json.RawMessage, value reflect.Value) error {
	trimmed := bytes.TrimSpace(raw)
	if b.field.Kind != resource.Integer || len(trimmed) == 0 || trimmed[0] != '"' {
		return json.Unmarshal(raw, value.Interface())
	}
	scalarType := b.scalarType()
	if hasWireDecoder(reflect.PointerTo(scalarType)) {
		return json.Unmarshal(raw, value.Interface())
	}
	var decimal string
	if err := json.Unmarshal(raw, &decimal); err != nil {
		return err
	}
	number, err := strconv.ParseInt(decimal, 10, scalarType.Bits())
	if err != nil {
		return err
	}
	scalar := value.Elem()
	if b.typ.Kind() == reflect.Pointer {
		scalar.Set(reflect.New(b.typ.Elem()))
		scalar = scalar.Elem()
	}
	scalar.SetInt(number)

	return nil
}

func blankString(value reflect.Value) bool {
	if value.Kind() == reflect.Pointer {
		value = value.Elem()
	}

	return value.Kind() == reflect.String && strings.TrimSpace(value.String()) == ""
}

func isValidHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		isDigit := c >= '0' && c <= '9'
		isLower := c >= 'a' && c <= 'f'
		isUpper := c >= 'A' && c <= 'F'
		if !isDigit && !isLower && !isUpper {
			return false
		}
	}
	return true
}

func normalizeColorValue(value reflect.Value, required bool) fieldProblem {
	target := value
	if target.Kind() == reflect.Pointer {
		if target.IsNil() {
			if required {
				return requiredFieldProblem()
			}
			return fieldProblem{}
		}
		target = target.Elem()
	}
	if target.Kind() != reflect.String {
		return fieldProblem{code: "invalid_color", message: "Provide a valid #RRGGBB hex color."}
	}
	trimmed := strings.TrimSpace(target.String())
	if trimmed == "" {
		if required {
			return requiredFieldProblem()
		}
		if target.CanSet() {
			target.SetString("")
		}
		return fieldProblem{}
	}
	if !isValidHexColor(trimmed) {
		return fieldProblem{code: "invalid_color", message: "Provide a valid #RRGGBB hex color."}
	}
	if target.CanSet() {
		target.SetString(strings.ToLower(trimmed))
	}
	return fieldProblem{}
}
