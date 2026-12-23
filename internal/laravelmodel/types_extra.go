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
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/numeric"

	"github.com/assurrussa/flint/resource"
)

const (
	defaultMaxJSONBytes = 64 << 10
	defaultMaxJSONDepth = 16
	tooManyItemsCode    = "too_many_items"
)

var (
	dateType       = reflect.TypeFor[date.Date]()
	timeType       = reflect.TypeFor[time.Time]()
	decimalType    = reflect.TypeFor[numeric.Decimal]()
	actionFileType = reflect.TypeFor[resource.ActionFileValue]()
)

func isDBJSONType(typ reflect.Type) bool {
	return typ.Kind() == reflect.Struct &&
		typ.PkgPath() == "go.laravel.com/db" &&
		strings.HasPrefix(typ.Name(), "JSON[")
}

func isNativeTypedKind(kind string) bool {
	switch kind {
	case resource.Date, resource.DateTime, resource.Decimal, resource.Float, resource.JSON,
		resource.KeyValue, resource.JSONRepeater, resource.Tags, resource.ActionFile:
		return true
	default:
		return false
	}
}

func compatibleFieldType(field resource.Field, typ reflect.Type) error {
	switch field.Kind {
	case resource.ActionFile:
		if typ == actionFileType {
			return nil
		}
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
	case resource.JSON, resource.KeyValue, resource.JSONRepeater, resource.Tags:
		if field.Sortable || field.Filter || field.Searchable {
			return errors.New("JSON fields cannot be sorted, filtered or searched")
		}
		if field.MaxJSONBytes < 0 || field.MaxJSONDepth < 0 || field.MinItems < 0 || field.MaxItems < 0 {
			return errors.New("JSON field limits must not be negative")
		}
		if !isDBJSONType(typ) {
			break
		}
		if err := validateExtraJSONFieldConfig(field, typ); err != nil {
			return err
		}
		return nil
	default:
		return compatibleKind(field.Kind, typ.Kind())
	}
	return fmt.Errorf("kind %q does not support Go type %s", field.Kind, typ)
}

func validateExtraJSONFieldConfig(field resource.Field, typ reflect.Type) error {
	valField, hasV := typ.FieldByName("V")
	if !hasV {
		return fmt.Errorf("kind %q requires go.laravel.com/db.JSON[T]", field.Kind)
	}
	switch field.Kind {
	case resource.KeyValue:
		if cfg := field.KeyValue; cfg != nil && (cfg.MaxPairs < 0 || cfg.MaxKeyLength < 0 || cfg.MaxValueLength < 0) {
			return errors.New("key-value limits must not be negative")
		}
		if valField.Type != reflect.TypeFor[map[string]string]() {
			return fmt.Errorf("key-value field %q requires db.JSON[map[string]string], got %s", field.Key, typ)
		}
	case resource.Tags:
		if cfg := field.Tags; cfg != nil && (cfg.MaxItems < 0 || cfg.MaxTagLength < 0) {
			return errors.New("tags limits must not be negative")
		}
		if valField.Type != reflect.TypeFor[[]string]() {
			return fmt.Errorf("tags field %q requires db.JSON[[]string], got %s", field.Key, typ)
		}
	case resource.JSONRepeater:
		if cfg := field.JSONRepeater; cfg != nil && (cfg.MinItems < 0 || cfg.MaxItems < 0) {
			return errors.New("JSON repeater limits must not be negative")
		}
		if valField.Type.Kind() != reflect.Slice {
			return fmt.Errorf("JSON repeater field %q requires db.JSON[[]Item], got %s", field.Key, typ)
		}
	}
	return nil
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
	case resource.KeyValue:
		val, problem := b.decodeKeyValueRaw(trimmed)
		if problem.code != "" {
			return nil, problem, true
		}
		return val, fieldProblem{}, true
	case resource.JSONRepeater:
		val, problem := b.decodeJSONRepeaterRaw(trimmed)
		if problem.code != "" {
			return nil, problem, true
		}
		return val, fieldProblem{}, true
	case resource.Tags:
		val, problem := b.decodeTagsRaw(trimmed)
		if problem.code != "" {
			return nil, problem, true
		}
		return val, fieldProblem{}, true
	case resource.ActionFile:
		val, problem := b.decodeActionFileRaw(trimmed, operation)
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

func (b binding) checkJSONLimits(trimmed []byte) fieldProblem {
	maxBytes, maxDepth := b.effectiveJSONLimits()
	if len(trimmed) > maxBytes {
		return fieldProblem{code: "json_too_large", message: "JSON value exceeds the size limit."}
	}
	if err := checkJSONDepth(trimmed, maxDepth); err != nil {
		return fieldProblem{code: "invalid_json", message: "Provide a valid JSON value within the nesting limit."}
	}
	return fieldProblem{}
}

func (b binding) decodeJSONRaw(trimmed []byte) (any, fieldProblem) {
	if problem := b.checkJSONLimits(trimmed); problem.code != "" {
		return nil, problem
	}
	target := reflect.New(b.typ)
	if err := json.Unmarshal(trimmed, target.Interface()); err != nil {
		return nil, b.invalidValue()
	}
	return target.Elem().Interface(), fieldProblem{}
}

func (b binding) decodeKeyValueRaw(trimmed []byte) (any, fieldProblem) {
	if problem := b.checkJSONLimits(trimmed); problem.code != "" {
		return nil, problem
	}
	var pairs map[string]string
	if err := json.Unmarshal(trimmed, &pairs); err != nil || pairs == nil {
		return nil, b.invalidValue()
	}
	if b.field.Required && len(pairs) == 0 {
		return nil, requiredFieldProblem()
	}
	cfg := b.field.KeyValue
	if cfg != nil && cfg.MaxPairs > 0 && len(pairs) > cfg.MaxPairs {
		return nil, fieldProblem{code: tooManyItemsCode, message: "Too many key-value pairs."}
	}
	cleaned := make(map[string]string, len(pairs))
	for k, v := range pairs {
		key := strings.TrimSpace(k)
		if key == "" {
			return nil, fieldProblem{code: "invalid_key", message: "Keys must not be empty."}
		}
		if _, dup := cleaned[key]; dup {
			return nil, fieldProblem{code: "duplicate_key", message: "Keys must be unique."}
		}
		if cfg != nil && cfg.MaxKeyLength > 0 && utf8.RuneCountInString(key) > cfg.MaxKeyLength {
			return nil, fieldProblem{code: "key_too_long", message: "Key exceeds the maximum length."}
		}
		if cfg != nil && cfg.MaxValueLength > 0 && utf8.RuneCountInString(v) > cfg.MaxValueLength {
			return nil, fieldProblem{code: "value_too_long", message: "Value exceeds the maximum length."}
		}
		cleaned[key] = v
	}
	normalized, err := json.Marshal(cleaned)
	if err != nil {
		return nil, b.invalidValue()
	}
	return b.decodeJSONRaw(normalized)
}

func (b binding) decodeJSONRepeaterRaw(trimmed []byte) (any, fieldProblem) {
	if problem := b.checkJSONLimits(trimmed); problem.code != "" {
		return nil, problem
	}
	var rows []map[string]any
	if err := json.Unmarshal(trimmed, &rows); err != nil || rows == nil {
		return nil, b.invalidValue()
	}
	cfg := b.field.JSONRepeater
	minItems := b.field.MinItems
	maxItems := b.field.MaxItems
	if cfg != nil {
		if cfg.MinItems > minItems {
			minItems = cfg.MinItems
		}
		if cfg.MaxItems > 0 {
			maxItems = cfg.MaxItems
		}
	}
	if b.field.Required && len(rows) == 0 {
		return nil, requiredFieldProblem()
	}
	if minItems > 0 && len(rows) < minItems {
		return nil, fieldProblem{code: "too_few_items", message: "Add more items to meet the minimum."}
	}
	if maxItems > 0 && len(rows) > maxItems {
		return nil, fieldProblem{code: tooManyItemsCode, message: "Remove items to stay within the limit."}
	}
	if cfg != nil && len(cfg.Fields) > 0 {
		sanitized := make([]map[string]any, len(rows))
		for i, row := range rows {
			if row == nil {
				return nil, b.invalidValue()
			}
			cleanRow, problem := sanitizeJSONRepeaterRow(row, cfg.Fields)
			if problem.code != "" {
				return nil, problem
			}
			sanitized[i] = cleanRow
		}
		encoded, err := json.Marshal(sanitized)
		if err != nil {
			return nil, b.invalidValue()
		}
		return b.decodeJSONRaw(encoded)
	}
	return b.decodeJSONRaw(trimmed)
}

func sanitizeJSONRepeaterRow(row map[string]any, subfields []resource.Field) (map[string]any, fieldProblem) {
	clean := make(map[string]any, len(subfields))
	for _, sf := range subfields {
		raw, exists := row[sf.Key]
		val, problem := sanitizeJSONRepeaterValue(sf, raw, exists)
		if problem.code != "" {
			return nil, problem
		}
		if exists && raw != nil {
			clean[sf.Key] = val
		}
	}
	return clean, fieldProblem{}
}

func sanitizeJSONRepeaterValue(sf resource.Field, raw any, exists bool) (any, fieldProblem) {
	if !exists || raw == nil {
		if sf.Required {
			return nil, requiredFieldProblem()
		}
		return nil, fieldProblem{}
	}
	switch sf.Kind {
	case resource.Boolean:
		bVal, ok := raw.(bool)
		if !ok {
			return nil, fieldProblem{code: "invalid_boolean", message: "Choose yes or no."}
		}
		return bVal, fieldProblem{}
	case resource.Integer:
		return sanitizeRepeaterInt(sf, raw)
	case resource.Float:
		return sanitizeRepeaterFloat(sf, raw)
	case resource.Color:
		return sanitizeRepeaterColor(sf, raw)
	case resource.Select:
		return sanitizeRepeaterSelect(sf, raw)
	case resource.Date:
		return sanitizeRepeaterDate(sf, raw)
	default:
		strVal, ok := raw.(string)
		if !ok {
			return nil, fieldProblem{code: "invalid_text", message: "Enter text."}
		}
		if sf.Required && strings.TrimSpace(strVal) == "" {
			return nil, requiredFieldProblem()
		}
		if sf.MaxLength > 0 && utf8.RuneCountInString(strVal) > sf.MaxLength {
			return nil, fieldProblem{code: "too_long", message: "Item field exceeds the maximum length."}
		}
		return strVal, fieldProblem{}
	}
}

func sanitizeRepeaterInt(sf resource.Field, raw any) (any, fieldProblem) {
	switch v := raw.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Trunc(v) != v {
			return nil, fieldProblem{code: invalidIntegerCode, message: invalidIntegerMessage}
		}
		return int64(v), fieldProblem{}
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			if sf.Required {
				return nil, requiredFieldProblem()
			}
			return nil, fieldProblem{}
		}
		n, err := strconv.ParseInt(trimmed, 10, 64)
		if err != nil {
			return nil, fieldProblem{code: invalidIntegerCode, message: invalidIntegerMessage}
		}
		return n, fieldProblem{}
	default:
		return nil, fieldProblem{code: invalidIntegerCode, message: invalidIntegerMessage}
	}
}

const (
	invalidColorCode     = "invalid_color"
	invalidDateCode      = "invalid_date"
	invalidDateMessage   = "Enter a valid date (YYYY-MM-DD)."
	invalidNumberCode    = "invalid_number"
	invalidNumberMessage = "Enter a valid number."
)

func sanitizeRepeaterFloat(sf resource.Field, raw any) (any, fieldProblem) {
	switch v := raw.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fieldProblem{code: invalidNumberCode, message: invalidNumberMessage}
		}
		return v, fieldProblem{}
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			if sf.Required {
				return nil, requiredFieldProblem()
			}
			return nil, fieldProblem{}
		}
		f, err := strconv.ParseFloat(trimmed, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, fieldProblem{code: invalidNumberCode, message: invalidNumberMessage}
		}
		return f, fieldProblem{}
	default:
		return nil, fieldProblem{code: invalidNumberCode, message: invalidNumberMessage}
	}
}

func sanitizeRepeaterColor(sf resource.Field, raw any) (any, fieldProblem) {
	strVal, ok := raw.(string)
	if !ok {
		return nil, fieldProblem{code: invalidColorCode, message: "Enter a valid HEX color."}
	}
	trimmed := strings.TrimSpace(strVal)
	if trimmed == "" {
		if sf.Required {
			return nil, requiredFieldProblem()
		}
		return "", fieldProblem{}
	}
	if !isValidHexColor(trimmed) {
		return nil, fieldProblem{code: invalidColorCode, message: "Enter a valid HEX color."}
	}
	return strings.ToLower(trimmed), fieldProblem{}
}

func sanitizeRepeaterSelect(sf resource.Field, raw any) (any, fieldProblem) {
	strVal, ok := raw.(string)
	if !ok {
		return nil, invalidChoice()
	}
	if strVal == "" {
		if sf.Required {
			return nil, requiredFieldProblem()
		}
		return "", fieldProblem{}
	}
	if len(sf.Options) > 0 {
		found := false
		for _, opt := range sf.Options {
			if opt.Value == strVal {
				found = true
				break
			}
		}
		if !found {
			return nil, invalidChoice()
		}
	}
	return strVal, fieldProblem{}
}

func sanitizeRepeaterDate(sf resource.Field, raw any) (any, fieldProblem) {
	strVal, ok := raw.(string)
	if !ok {
		return nil, fieldProblem{code: invalidDateCode, message: invalidDateMessage}
	}
	trimmed := strings.TrimSpace(strVal)
	if trimmed == "" {
		if sf.Required {
			return nil, requiredFieldProblem()
		}
		return "", fieldProblem{}
	}
	parsed, err := date.Parse(trimmed)
	if err != nil {
		return nil, fieldProblem{code: invalidDateCode, message: invalidDateMessage}
	}
	return parsed.String(), fieldProblem{}
}

func (b binding) decodeTagsRaw(trimmed []byte) (any, fieldProblem) {
	if problem := b.checkJSONLimits(trimmed); problem.code != "" {
		return nil, problem
	}
	var rawTags []string
	if err := json.Unmarshal(trimmed, &rawTags); err != nil {
		return nil, b.invalidValue()
	}
	cfg := b.field.Tags
	maxItems := b.field.MaxItems
	if cfg != nil && cfg.MaxItems > 0 {
		maxItems = cfg.MaxItems
	}
	seen := make(map[string]struct{}, len(rawTags))
	cleaned := make([]string, 0, len(rawTags))
	for _, item := range rawTags {
		tag := strings.TrimSpace(item)
		if tag == "" {
			continue
		}
		if cfg != nil && cfg.MaxTagLength > 0 && utf8.RuneCountInString(tag) > cfg.MaxTagLength {
			return nil, fieldProblem{code: "tag_too_long", message: "Tag exceeds the maximum length."}
		}
		if _, dup := seen[tag]; dup {
			continue
		}
		seen[tag] = struct{}{}
		cleaned = append(cleaned, tag)
	}
	if b.field.Required && len(cleaned) == 0 {
		return nil, requiredFieldProblem()
	}
	if b.field.MinItems > 0 && len(cleaned) < b.field.MinItems {
		return nil, fieldProblem{code: "too_few_items", message: "Add more tags to meet the minimum."}
	}
	if maxItems > 0 && len(cleaned) > maxItems {
		return nil, fieldProblem{code: tooManyItemsCode, message: "Too many tags."}
	}
	normalized, err := json.Marshal(cleaned)
	if err != nil {
		return nil, b.invalidValue()
	}
	return b.decodeJSONRaw(normalized)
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
	case resource.KeyValue:
		raw, err := json.Marshal(input)
		if err != nil {
			return nil, b.invalidValue(), true
		}
		val, problem := b.decodeKeyValueRaw(raw)
		return val, problem, true
	case resource.JSONRepeater:
		raw, err := json.Marshal(input)
		if err != nil {
			return nil, b.invalidValue(), true
		}
		val, problem := b.decodeJSONRepeaterRaw(raw)
		return val, problem, true
	case resource.Tags:
		raw, err := json.Marshal(input)
		if err != nil {
			return nil, b.invalidValue(), true
		}
		val, problem := b.decodeTagsRaw(raw)
		return val, problem, true
	case resource.ActionFile:
		val, problem := b.decodeActionFileGoValue(input, operation)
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
	case resource.JSON, resource.KeyValue, resource.JSONRepeater, resource.Tags:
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
