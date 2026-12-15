package laravelmodel

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/numeric"

	"github.com/assurrussa/flint/resource"
)

const (
	defaultMaxJSONBytes = 64 << 10
	defaultMaxJSONDepth = 16
)

var (
	dateType    = reflect.TypeFor[date.Date]()
	timeType    = reflect.TypeFor[time.Time]()
	decimalType = reflect.TypeFor[numeric.Decimal]()
)

func isDBJSONType(typ reflect.Type) bool {
	return typ.Kind() == reflect.Struct &&
		typ.PkgPath() == "go.laravel.com/db" &&
		strings.HasPrefix(typ.Name(), "JSON[")
}

func isNativeTypedKind(kind string) bool {
	switch kind {
	case resource.Date, resource.DateTime, resource.Decimal, resource.Float, resource.JSON:
		return true
	default:
		return false
	}
}

func compatibleFieldType(field resource.Field, typ reflect.Type) error {
	switch field.Kind {
	case resource.Date:
		if typ == dateType {
			return nil
		}
	case resource.DateTime:
		if typ == timeType {
			return nil
		}
	case resource.Decimal:
		if typ == decimalType {
			return nil
		}
	case resource.Float:
		if typ.Kind() == reflect.Float64 {
			return nil
		}
	case resource.JSON:
		if field.Sortable || field.Filter || field.Searchable {
			return errors.New("JSON fields cannot be sorted, filtered or searched")
		}
		if field.MaxJSONBytes < 0 || field.MaxJSONDepth < 0 {
			return errors.New("JSON field limits must not be negative")
		}
		if isDBJSONType(typ) {
			return nil
		}
	default:
		return compatibleKind(field.Kind, typ.Kind())
	}
	return fmt.Errorf("kind %q does not support Go type %s", field.Kind, typ)
}

func (b binding) effectiveJSONLimits() (maxBytes, maxDepth int) {
	maxBytes = b.field.MaxJSONBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxJSONBytes
	}
	maxDepth = b.field.MaxJSONDepth
	if maxDepth <= 0 {
		maxDepth = defaultMaxJSONDepth
	}
	return maxBytes, maxDepth
}

func (b binding) decodeExtraJSON(raw json.RawMessage, operation resource.Operation) (any, fieldProblem, bool) {
	if !isNativeTypedKind(b.field.Kind) {
		return nil, fieldProblem{}, false
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, b.invalidValue(), true
	}
	if bytes.Equal(trimmed, []byte("null")) {
		if b.field.Required || !b.field.Nullable {
			return nil, missingValueProblem(), true
		}
		return reflect.Zero(b.typ).Interface(), fieldProblem{}, true
	}
	switch b.field.Kind {
	case resource.Date:
		val, problem := b.decodeDateRaw(trimmed)
		if problem.code != "" {
			return nil, problem, true
		}
		return b.wrapExtra(reflect.ValueOf(val), operation), fieldProblem{}, true
	case resource.DateTime:
		val, problem := b.decodeDateTimeRaw(trimmed)
		if problem.code != "" {
			return nil, problem, true
		}
		return b.wrapExtra(reflect.ValueOf(val), operation), fieldProblem{}, true
	case resource.Decimal:
		val, problem := b.decodeDecimalRaw(trimmed)
		if problem.code != "" {
			return nil, problem, true
		}
		return b.wrapExtra(reflect.ValueOf(val), operation), fieldProblem{}, true
	case resource.Float:
		val, problem := b.decodeFloatRaw(trimmed)
		if problem.code != "" {
			return nil, problem, true
		}
		return b.wrapExtra(reflect.ValueOf(val), operation), fieldProblem{}, true
	case resource.JSON:
		val, problem := b.decodeJSONRaw(trimmed)
		if problem.code != "" {
			return nil, problem, true
		}
		return val, fieldProblem{}, true
	default:
		return nil, fieldProblem{}, false
	}
}

func (b binding) wrapExtra(scalar reflect.Value, _ resource.Operation) any {
	if b.typ.Kind() == reflect.Pointer {
		ptr := reflect.New(b.typ.Elem())
		ptr.Elem().Set(scalar.Convert(b.typ.Elem()))
		return ptr.Interface()
	}
	return scalar.Convert(b.typ).Interface()
}

func (b binding) decodeDateRaw(trimmed []byte) (date.Date, fieldProblem) {
	var text string
	if err := json.Unmarshal(trimmed, &text); err != nil {
		return date.Date{}, b.invalidValue()
	}
	text = strings.TrimSpace(text)
	if text == "" {
		if b.field.Required {
			return date.Date{}, requiredFieldProblem()
		}
		return date.Date{}, b.invalidValue()
	}
	parsed, err := date.Parse(text)
	if err != nil {
		return date.Date{}, b.invalidValue()
	}
	return parsed, fieldProblem{}
}

func (b binding) decodeDateTimeRaw(trimmed []byte) (time.Time, fieldProblem) {
	var text string
	if err := json.Unmarshal(trimmed, &text); err != nil {
		return time.Time{}, b.invalidValue()
	}
	text = strings.TrimSpace(text)
	if text == "" {
		if b.field.Required {
			return time.Time{}, requiredFieldProblem()
		}
		return time.Time{}, b.invalidValue()
	}
	parsed, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return time.Time{}, b.invalidValue()
	}
	return parsed.UTC(), fieldProblem{}
}

func (b binding) decodeDecimalRaw(trimmed []byte) (numeric.Decimal, fieldProblem) {
	var text string
	if trimmed[0] == '"' {
		if err := json.Unmarshal(trimmed, &text); err != nil {
			return numeric.Decimal{}, b.invalidValue()
		}
	} else {
		var number json.Number
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.UseNumber()
		if err := dec.Decode(&number); err != nil {
			return numeric.Decimal{}, b.invalidValue()
		}
		text = number.String()
	}
	text = strings.TrimSpace(text)
	if text == "" {
		if b.field.Required {
			return numeric.Decimal{}, requiredFieldProblem()
		}
		return numeric.Decimal{}, b.invalidValue()
	}
	parsed, err := numeric.Parse(text)
	if err != nil {
		return numeric.Decimal{}, b.invalidValue()
	}
	return parsed, fieldProblem{}
}

func (b binding) decodeFloatRaw(trimmed []byte) (float64, fieldProblem) {
	if trimmed[0] == '"' {
		return b.decodeFloatStringRaw(trimmed)
	}
	var parsed float64
	if err := json.Unmarshal(trimmed, &parsed); err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return 0, b.invalidValue()
	}
	return parsed, fieldProblem{}
}

func (b binding) decodeFloatStringRaw(trimmed []byte) (float64, fieldProblem) {
	var text string
	if err := json.Unmarshal(trimmed, &text); err != nil {
		return 0, b.invalidValue()
	}
	text = strings.TrimSpace(text)
	if text == "" {
		if b.field.Required {
			return 0, requiredFieldProblem()
		}
		return 0, b.invalidValue()
	}
	parsed, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return 0, b.invalidValue()
	}
	return parsed, fieldProblem{}
}

func (b binding) decodeJSONRaw(trimmed []byte) (any, fieldProblem) {
	maxBytes, maxDepth := b.effectiveJSONLimits()
	if len(trimmed) > maxBytes {
		return nil, fieldProblem{code: "json_too_large", message: "JSON value exceeds the size limit."}
	}
	if err := checkJSONDepth(trimmed, maxDepth); err != nil {
		return nil, fieldProblem{code: "invalid_json", message: "Provide a valid JSON value within the nesting limit."}
	}
	target := reflect.New(b.typ)
	if err := json.Unmarshal(trimmed, target.Interface()); err != nil {
		return nil, b.invalidValue()
	}
	return target.Elem().Interface(), fieldProblem{}
}

func checkJSONDepth(raw []byte, maxDepth int) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	depth := 0
	tokens := 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		tokens++
		if delim, ok := tok.(json.Delim); ok {
			switch delim {
			case '{', '[':
				depth++
				if depth > maxDepth {
					return errors.New("json depth exceeded")
				}
			case '}', ']':
				depth--
			}
		}
	}
	if tokens == 0 || depth != 0 {
		return errors.New("invalid json")
	}
	return nil
}

func (b binding) decodeExtraGoValue(input any, operation resource.Operation) (any, fieldProblem, bool) {
	switch b.field.Kind {
	case resource.Date:
		val, problem := b.decodeDateGoValue(input, operation)
		return val, problem, true
	case resource.DateTime:
		val, problem := b.decodeDateTimeGoValue(input, operation)
		return val, problem, true
	case resource.Decimal:
		val, problem := b.decodeDecimalGoValue(input, operation)
		return val, problem, true
	case resource.Float:
		val, problem := b.decodeFloatGoValue(input, operation)
		return val, problem, true
	case resource.JSON:
		raw, err := json.Marshal(input)
		if err != nil {
			return nil, b.invalidValue(), true
		}
		val, problem := b.decodeJSONRaw(raw)
		return val, problem, true
	default:
		return nil, fieldProblem{}, false
	}
}

func (b binding) decodeDateGoValue(input any, operation resource.Operation) (any, fieldProblem) {
	var value date.Date
	switch v := input.(type) {
	case date.Date:
		value = v
	case *date.Date:
		if v == nil {
			return nil, b.invalidValue()
		}
		value = *v
	case string:
		parsed, err := date.Parse(strings.TrimSpace(v))
		if err != nil {
			return nil, b.invalidValue()
		}
		value = parsed
	default:
		return nil, b.invalidValue()
	}
	if b.field.Required && value.IsZero() {
		return nil, requiredFieldProblem()
	}
	return b.wrapExtra(reflect.ValueOf(value), operation), fieldProblem{}
}

func (b binding) decodeDateTimeGoValue(input any, operation resource.Operation) (any, fieldProblem) {
	var value time.Time
	switch v := input.(type) {
	case time.Time:
		value = v
	case *time.Time:
		if v == nil {
			return nil, b.invalidValue()
		}
		value = *v
	case string:
		parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(v))
		if err != nil {
			return nil, b.invalidValue()
		}
		value = parsed
	default:
		return nil, b.invalidValue()
	}
	if b.field.Required && value.IsZero() {
		return nil, requiredFieldProblem()
	}
	return b.wrapExtra(reflect.ValueOf(value.UTC()), operation), fieldProblem{}
}

func (b binding) decodeDecimalGoValue(input any, operation resource.Operation) (any, fieldProblem) {
	var value numeric.Decimal
	switch v := input.(type) {
	case numeric.Decimal:
		value = v
	case *numeric.Decimal:
		if v == nil {
			return nil, b.invalidValue()
		}
		value = *v
	case string:
		parsed, err := numeric.Parse(strings.TrimSpace(v))
		if err != nil {
			return nil, b.invalidValue()
		}
		value = parsed
	default:
		return nil, b.invalidValue()
	}
	return b.wrapExtra(reflect.ValueOf(value), operation), fieldProblem{}
}

func (b binding) decodeFloatGoValue(input any, operation resource.Operation) (any, fieldProblem) {
	var value float64
	switch v := input.(type) {
	case float64:
		value = v
	case *float64:
		if v == nil {
			return nil, b.invalidValue()
		}
		value = *v
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return nil, b.invalidValue()
		}
		value = parsed
	default:
		return nil, b.invalidValue()
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return nil, b.invalidValue()
	}
	return b.wrapExtra(reflect.ValueOf(value), operation), fieldProblem{}
}

func (b binding) publicExtraValue(value reflect.Value) (any, bool) {
	if !isNativeTypedKind(b.field.Kind) {
		return nil, false
	}
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil, true
		}
		value = value.Elem()
	}
	switch b.field.Kind {
	case resource.Date:
		d, ok := value.Interface().(date.Date)
		if !ok || d.IsZero() {
			return "", true
		}
		return d.String(), true
	case resource.DateTime:
		ts, ok := value.Interface().(time.Time)
		if !ok || ts.IsZero() {
			return "", true
		}
		return ts.UTC().Format(time.RFC3339), true
	case resource.Decimal:
		d, ok := value.Interface().(numeric.Decimal)
		if !ok {
			return "", true
		}
		return d.String(), true
	case resource.Float:
		f := value.Float()
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, true
		}
		return f, true
	case resource.JSON:
		return value.Interface(), true
	default:
		return nil, false
	}
}

func (b binding) parseExtraFilter(raw string) (any, bool, error) {
	switch b.field.Kind {
	case resource.Date:
		parsed, err := date.Parse(raw)
		if err != nil {
			return nil, true, resource.ErrInvalidQuery
		}
		return parsed, true, nil
	case resource.DateTime:
		parsed, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return nil, true, resource.ErrInvalidQuery
		}
		return parsed.UTC(), true, nil
	case resource.Decimal:
		parsed, err := numeric.Parse(raw)
		if err != nil {
			return nil, true, resource.ErrInvalidQuery
		}
		return parsed, true, nil
	case resource.Float:
		parsed, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
			return nil, true, resource.ErrInvalidQuery
		}
		return parsed, true, nil
	case resource.Select:
		if b.choices != nil {
			if _, ok := b.choices[raw]; !ok {
				return nil, true, resource.ErrInvalidQuery
			}
		}
		return raw, true, nil
	default:
		return nil, false, nil
	}
}
