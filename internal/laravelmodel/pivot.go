package laravelmodel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/resource"
)

const (
	unknownFieldCode      = "unknown_field"
	unknownFieldMessage   = "The request contains an unknown field."
	invalidIntegerCode    = "invalid_integer"
	invalidIntegerMessage = "Enter a whole number."
)

type joinTableSpec struct {
	table         string
	parentColumn  string
	relatedColumn string
}

type compiledPivotField struct {
	field   resource.Field
	column  string
	choices map[string]string
}

func resolveJoinTableSpec[T, R any](options string) joinTableSpec {
	parentName := db.ColumnName(reflect.TypeFor[T]().Name())
	relatedName := db.ColumnName(reflect.TypeFor[R]().Name())
	names := []string{parentName, relatedName}
	slices.Sort(names)
	spec := joinTableSpec{
		table:         names[0] + "_" + names[1],
		parentColumn:  parentName + "_id",
		relatedColumn: relatedName + "_id",
	}
	for option := range strings.SplitSeq(options, ",") {
		key, val, ok := strings.Cut(strings.TrimSpace(option), "=")
		if !ok || strings.TrimSpace(val) == "" {
			continue
		}
		val = strings.TrimSpace(val)
		switch strings.TrimSpace(key) {
		case "table":
			spec.table = val
		case "parent_column":
			spec.parentColumn = val
		case "related_column":
			spec.relatedColumn = val
		}
	}
	return spec
}

func clonePivotFields(in []resource.Field) []resource.Field {
	if len(in) == 0 {
		return nil
	}
	out := slices.Clone(in)
	for i := range out {
		out[i].Labels = maps.Clone(out[i].Labels)
		out[i].Options = slices.Clone(out[i].Options)
		out[i].Badges = resource.CloneBadges(out[i].Badges)
	}
	return out
}

func compilePivotFields(in []resource.Field) ([]compiledPivotField, []resource.Field, error) {
	if len(in) == 0 {
		return nil, nil, nil
	}
	seenKeys := make(map[string]bool, len(in))
	seenCols := make(map[string]bool, len(in))
	compiled := make([]compiledPivotField, 0, len(in))
	public := make([]resource.Field, 0, len(in))

	for _, raw := range in {
		spec, meta, err := compileSinglePivotField(raw)
		if err != nil {
			return nil, nil, err
		}
		if seenKeys[spec.field.Key] {
			return nil, nil, fmt.Errorf("duplicate pivot field %q", spec.field.Key)
		}
		if seenCols[spec.column] {
			return nil, nil, fmt.Errorf("duplicate pivot column %q", spec.column)
		}
		seenKeys[spec.field.Key] = true
		seenCols[spec.column] = true
		compiled = append(compiled, spec)
		public = append(public, meta)
	}
	return compiled, public, nil
}

func compileSinglePivotField(raw resource.Field) (compiledPivotField, resource.Field, error) {
	f := raw
	f.Labels = maps.Clone(raw.Labels)
	f.Options = slices.Clone(raw.Options)
	f.Badges = resource.CloneBadges(raw.Badges)
	if !publicKey.MatchString(f.Key) || strings.TrimSpace(f.Label) == "" {
		return compiledPivotField{}, resource.Field{}, fmt.Errorf("pivot field %q requires a valid key and label", f.Key)
	}
	col := f.Column
	if col == "" {
		col = f.Key
	}
	if !publicKey.MatchString(col) {
		return compiledPivotField{}, resource.Field{}, fmt.Errorf("pivot field %q has invalid column %q", f.Key, col)
	}
	if f.Upload != nil || f.Tree != nil || f.Gallery != nil || f.RelationMany ||
		f.Filter || f.Sortable || f.ToggleFilter.Kind != "" || f.QuickCreate != nil {
		return compiledPivotField{}, resource.Field{}, fmt.Errorf("pivot field %q only supports scalar form controls", f.Key)
	}
	choiceMap, err := compilePivotChoices(f)
	if err != nil {
		return compiledPivotField{}, resource.Field{}, err
	}
	f.Column = col
	meta := f
	meta.Options = nil
	return compiledPivotField{field: f, column: col, choices: choiceMap}, meta, nil
}

func compilePivotChoices(f resource.Field) (map[string]string, error) {
	switch f.Kind {
	case resource.Text, resource.Textarea, resource.Integer, resource.Boolean, resource.Date:
		if len(f.Options) != 0 {
			return nil, fmt.Errorf("pivot field %q does not accept options", f.Key)
		}
		return map[string]string{}, nil
	case resource.Select:
		if len(f.Options) == 0 || len(f.Options) > 250 {
			return nil, fmt.Errorf("pivot select field %q requires 1–250 choices", f.Key)
		}
		choiceMap := make(map[string]string, len(f.Options))
		for _, opt := range f.Options {
			if strings.TrimSpace(opt.Value) == "" || strings.TrimSpace(opt.Label) == "" || strings.ContainsRune(opt.Value, 0) {
				return nil, fmt.Errorf("pivot select field %q choices require non-empty value and label", f.Key)
			}
			if _, dup := choiceMap[opt.Value]; dup {
				return nil, fmt.Errorf("pivot select field %q has duplicate choice %q", f.Key, opt.Value)
			}
			choiceMap[opt.Value] = opt.Label
		}
		return choiceMap, nil
	default:
		return nil, fmt.Errorf("pivot field %q has unsupported kind %q", f.Key, f.Kind)
	}
}

func pivotChoicesMap(specs []compiledPivotField, prefix string) map[string][]resource.Choice {
	var out map[string][]resource.Choice
	for _, spec := range specs {
		if len(spec.field.Options) == 0 {
			continue
		}
		if out == nil {
			out = make(map[string][]resource.Choice)
		}
		key := spec.field.Key
		if prefix != "" {
			key = prefix + "." + key
		}
		out[key] = slices.Clone(spec.field.Options)
	}
	return out
}

func pivotFieldAllowed(fp resolvedFieldPolicy, parentKey string, pf resource.Field, op resource.Operation) bool {
	if !fp.restricted {
		return (resolvedFieldPolicy{}).canAccess(pf, op)
	}
	scoped := pf
	if parentKey != "" {
		scoped.Key = parentKey + "." + pf.Key
	}
	return fp.canAccess(scoped, op)
}

func decodePivotInput(
	specs []compiledPivotField,
	raw map[string]json.RawMessage,
	op resource.Operation,
	requireAll bool,
	allowWrite func(resource.Field) bool,
	errorPrefix string,
) (db.Values, map[string]any, error) {
	byKey := make(map[string]compiledPivotField, len(specs))
	for _, spec := range specs {
		byKey[spec.field.Key] = spec
	}
	problems := make(map[string]fieldProblem)
	for key := range raw {
		spec, ok := byKey[key]
		if !ok {
			problems[formErrorKey] = fieldProblem{code: unknownFieldCode, message: unknownFieldMessage}
			continue
		}
		if allowWrite != nil && !allowWrite(spec.field) {
			return nil, nil, resource.ErrForbidden
		}
	}
	if len(problems) > 0 {
		return nil, nil, codedValidation(problems)
	}

	dbVals := make(db.Values)
	pubVals := make(map[string]any)
	for _, spec := range specs {
		if allowWrite != nil && !allowWrite(spec.field) {
			continue
		}
		data, provided := raw[spec.field.Key]
		if !provided {
			if requireAll && spec.field.Required {
				problems[pivotErrKey(errorPrefix, spec.field.Key)] = requiredFieldProblem()
			}
			continue
		}
		dbVal, pubVal, problem := decodePivotScalar(spec, data, op)
		if problem.code != "" {
			problems[pivotErrKey(errorPrefix, spec.field.Key)] = problem
			continue
		}
		dbVals[spec.column] = dbVal
		pubVals[spec.field.Key] = pubVal
	}
	if len(problems) > 0 {
		return nil, nil, codedValidation(problems)
	}
	return dbVals, pubVals, nil
}

func pivotErrKey(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

func decodePivotScalar(
	spec compiledPivotField, raw json.RawMessage, _ resource.Operation,
) (dbVal, pubVal any, problem fieldProblem) {
	f := spec.field
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return decodePivotEmpty(f)
	}
	switch f.Kind {
	case resource.Text, resource.Textarea:
		return decodePivotText(f, trimmed)
	case resource.Select:
		return decodePivotSelect(spec, trimmed)
	case resource.Integer:
		return decodePivotInt(f, trimmed)
	case resource.Boolean:
		return decodePivotBool(trimmed)
	case resource.Date:
		return decodePivotDate(f, trimmed)
	default:
		return nil, nil, fieldProblem{code: "invalid_value", message: "Enter a valid value."}
	}
}

func decodePivotEmpty(f resource.Field) (dbVal, pubVal any, problem fieldProblem) {
	if f.Required {
		return nil, nil, requiredFieldProblem()
	}
	if f.Nullable {
		return nil, nil, fieldProblem{}
	}
	switch f.Kind {
	case resource.Boolean:
		return false, false, fieldProblem{}
	case resource.Integer:
		return int64(0), "0", fieldProblem{}
	case resource.Date:
		return nil, nil, fieldProblem{code: invalidDateCode, message: invalidDateMessage}
	default:
		return "", "", fieldProblem{}
	}
}

func decodePivotText(f resource.Field, trimmed []byte) (dbVal, pubVal any, problem fieldProblem) {
	var text string
	if err := json.Unmarshal(trimmed, &text); err != nil {
		return nil, nil, fieldProblem{code: "invalid_text", message: "Enter text."}
	}
	if f.Required && strings.TrimSpace(text) == "" {
		return nil, nil, requiredFieldProblem()
	}
	if f.MaxLength > 0 && utf8.RuneCountInString(text) > f.MaxLength {
		return nil, nil, fieldProblem{
			code:    "too_long",
			message: fmt.Sprintf("Enter at most %d characters.", f.MaxLength),
		}
	}
	if text == "" && f.Nullable {
		return nil, nil, fieldProblem{}
	}
	return text, text, fieldProblem{}
}

func decodePivotSelect(spec compiledPivotField, trimmed []byte) (dbVal, pubVal any, problem fieldProblem) {
	f := spec.field
	var text string
	if err := json.Unmarshal(trimmed, &text); err != nil {
		return nil, nil, invalidChoice()
	}
	if text == "" {
		return decodePivotEmpty(f)
	}
	if _, ok := spec.choices[text]; !ok {
		return nil, nil, invalidChoice()
	}
	return text, text, fieldProblem{}
}

func decodePivotInt(f resource.Field, trimmed []byte) (dbVal, pubVal any, problem fieldProblem) {
	if trimmed[0] != '"' {
		var n int64
		if err := json.Unmarshal(trimmed, &n); err != nil {
			return nil, nil, fieldProblem{code: invalidIntegerCode, message: invalidIntegerMessage}
		}
		return n, strconv.FormatInt(n, 10), fieldProblem{}
	}
	var text string
	if err := json.Unmarshal(trimmed, &text); err != nil {
		return nil, nil, fieldProblem{code: invalidIntegerCode, message: invalidIntegerMessage}
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return decodePivotEmpty(f)
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return nil, nil, fieldProblem{code: invalidIntegerCode, message: invalidIntegerMessage}
	}
	return n, strconv.FormatInt(n, 10), fieldProblem{}
}

func decodePivotBool(trimmed []byte) (dbVal, pubVal any, problem fieldProblem) {
	var b bool
	if err := json.Unmarshal(trimmed, &b); err != nil {
		return nil, nil, fieldProblem{code: "invalid_boolean", message: "Choose yes or no."}
	}
	return b, b, fieldProblem{}
}

func decodePivotDate(f resource.Field, trimmed []byte) (dbVal, pubVal any, problem fieldProblem) {
	var text string
	if err := json.Unmarshal(trimmed, &text); err != nil {
		return nil, nil, fieldProblem{code: invalidDateCode, message: invalidDateMessage}
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return decodePivotEmpty(f)
	}
	parsed, err := date.Parse(text)
	if err != nil {
		return nil, nil, fieldProblem{code: invalidDateCode, message: invalidDateMessage}
	}
	canonical := parsed.String()
	return canonical, canonical, fieldProblem{}
}

func readPivotRows(
	ctx context.Context,
	spec joinTableSpec,
	parentID any,
	relatedIDs []string,
	specs []compiledPivotField,
	allowRead func(resource.Field) bool,
) (map[string]map[string]any, error) {
	if len(specs) == 0 {
		return map[string]map[string]any{}, nil
	}
	readable := make([]compiledPivotField, 0, len(specs))
	cols := []string{spec.relatedColumn}
	for _, pf := range specs {
		if allowRead != nil && !allowRead(pf.field) {
			continue
		}
		readable = append(readable, pf)
		cols = append(cols, pf.column)
	}
	if len(readable) == 0 {
		return map[string]map[string]any{}, nil
	}
	q := db.Table(spec.table).Select(cols...).Where(spec.parentColumn, "=", parentID)
	if len(relatedIDs) > 0 {
		q = q.WhereIn(spec.relatedColumn, relatedIDs)
	}
	querySQL, args, err := q.ToSQL(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := db.From(ctx).QueryContext(ctx, querySQL, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make(map[string]map[string]any)
	rawVals := make([]any, len(cols))
	scanPtrs := make([]any, len(cols))
	for i := range rawVals {
		scanPtrs[i] = &rawVals[i]
	}
	for rows.Next() {
		clear(rawVals)
		if err := rows.Scan(scanPtrs...); err != nil {
			return nil, err
		}
		if rawVals[0] == nil {
			continue
		}
		idStr := formatPivotID(rawVals[0])
		if idStr == "" {
			continue
		}
		vals := make(map[string]any, len(readable))
		for i, pf := range readable {
			vals[pf.field.Key] = normalizePivotDriverValue(pf.field, rawVals[i+1])
		}
		out[idStr] = vals
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func formatPivotID(v any) string {
	switch val := v.(type) {
	case int64:
		return strconv.FormatInt(val, 10)
	case int32:
		return strconv.FormatInt(int64(val), 10)
	case int:
		return strconv.Itoa(val)
	case uint64:
		return strconv.FormatUint(val, 10)
	case []byte:
		return string(val)
	case string:
		return val
	default:
		return fmt.Sprint(val)
	}
}

func normalizePivotDriverValue(f resource.Field, v any) any {
	if v == nil {
		return nil
	}
	switch f.Kind {
	case resource.Boolean:
		switch b := v.(type) {
		case bool:
			return b
		case int64:
			return b != 0
		case int:
			return b != 0
		case []byte:
			s := string(b)
			return s == "1" || strings.EqualFold(s, "true") || s == "t"
		case string:
			return b == "1" || strings.EqualFold(b, "true") || b == "t"
		default:
			return false
		}
	case resource.Integer:
		switch n := v.(type) {
		case int64:
			return strconv.FormatInt(n, 10)
		case int32:
			return strconv.FormatInt(int64(n), 10)
		case int:
			return strconv.Itoa(n)
		case uint64:
			return strconv.FormatUint(n, 10)
		case []byte:
			return string(n)
		case string:
			return n
		default:
			return fmt.Sprint(n)
		}
	case resource.Date:
		switch d := v.(type) {
		case time.Time:
			return d.Format("2006-01-02")
		case date.Date:
			return d.String()
		case []byte:
			return trimDateText(string(d))
		case string:
			return trimDateText(d)
		default:
			return trimDateText(fmt.Sprint(d))
		}
	default:
		switch s := v.(type) {
		case []byte:
			return string(s)
		case string:
			return s
		default:
			return fmt.Sprint(s)
		}
	}
}

func trimDateText(s string) string {
	if len(s) >= 10 && s[4] == '-' && s[7] == '-' {
		return s[:10]
	}
	return s
}

func validatePivotFieldsSupported(hasPivot bool, kind string) error {
	if hasPivot && kind != belongsToManyKind {
		return errors.New("pivot fields are only supported on belongs_to_many relations")
	}
	return nil
}
