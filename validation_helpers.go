package flint

import (
	"context"
	"reflect"
	"strings"

	"go.laravel.com/validation"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

// UpdateCheck describes a prospective update for [Resource].ValidateUpdateWith.
type UpdateCheck[T any] = laravelmodel.UpdateCheck[T]

type ctxRuleResolver func() context.Context

var (
	contextType    = reflect.TypeFor[context.Context]()
	rulesType      = reflect.TypeFor[validation.Rules]()
	errorType      = reflect.TypeFor[error]()
	ctxRulesMethod = "Rules"
)

func (r ctxRuleResolver) SupportsRules(t reflect.Type) bool {
	m, ok := t.MethodByName(ctxRulesMethod)
	if !ok {
		return false
	}
	mt := m.Type
	return mt.NumIn() == 2 && mt.In(1) == contextType &&
		mt.NumOut() == 2 && mt.Out(0) == rulesType && mt.Out(1) == errorType
}

func (r ctxRuleResolver) ResolveRules(target any) (validation.Rules, error) {
	m := reflect.ValueOf(target).MethodByName(ctxRulesMethod)
	out := m.Call([]reflect.Value{reflect.ValueOf(r())})
	rules, _ := out[0].Interface().(validation.Rules)
	if !out[1].IsNil() {
		err, _ := out[1].Interface().(error)
		return validation.Rules{}, err
	}
	return rules, nil
}

// ValidateForm adapts a Store*/Update* DTO implementing either Rules() validation.Rules
// or Rules(context.Context) (validation.Rules, error) to Resource.ValidateCreate / ValidateUpdate.
func ValidateForm[T, F any](toForm func(T) F) func(context.Context, T) (validation.Errors, error) {
	return func(ctx context.Context, row T) (validation.Errors, error) {
		if toForm == nil {
			return nil, nil
		}
		form := toForm(row)
		var v validation.Validator
		return v.Validate(ctx, validation.Input{
			Target:       &form,
			RuleResolver: ctxRuleResolver(func() context.Context { return ctx }),
		})
	}
}

// ValidateRules validates rule.Field declarations directly against the model value
// without defining an intermediate form DTO.
func ValidateRules[T any](build func(*T) []validation.FieldRules) func(context.Context, T) (validation.Errors, error) {
	return func(ctx context.Context, row T) (validation.Errors, error) {
		if build == nil {
			return nil, nil
		}
		fields := build(&row)
		if len(fields) == 0 {
			return nil, nil
		}
		var v validation.Validator
		return v.Validate(ctx, validation.Input{
			Target: &row,
			Fields: fields,
		})
	}
}

// ValidatePatchForm adapts a form DTO to [Resource].ValidateUpdateWith.
// When check.IsPatch is true (independent sections, batch edits, inline edits,
// or partial updates), Input.Filter runs field rules only on touched paths while
// keeping untouched fields on the DTO available for cross-field rules.
func ValidatePatchForm[T, F any](
	toForm func(UpdateCheck[T]) (F, error),
) func(context.Context, UpdateCheck[T]) (validation.Errors, error) {
	return func(ctx context.Context, check UpdateCheck[T]) (validation.Errors, error) {
		if toForm == nil {
			return nil, nil
		}
		form, err := toForm(check)
		if err != nil {
			return nil, err
		}
		input := validation.Input{
			Target:       &form,
			RuleResolver: ctxRuleResolver(func() context.Context { return ctx }),
		}
		if check.IsPatch {
			input.Filter = patchPathFilter(reflect.TypeFor[F](), check.Changed)
		}
		var v validation.Validator
		return v.Validate(ctx, input)
	}
}

// ValidatePatchRules adapts model-level rule.Field declarations to [Resource].ValidateUpdateWith.
// When check.IsPatch is true, Input.Filter limits checks to touched fields while
// preserving untouched Candidate and Original fields for cross-field rules.
func ValidatePatchRules[T any](
	build func(UpdateCheck[T], *T) ([]validation.FieldRules, error),
) func(context.Context, UpdateCheck[T]) (validation.Errors, error) {
	return func(ctx context.Context, check UpdateCheck[T]) (validation.Errors, error) {
		if build == nil {
			return nil, nil
		}
		candidate := check.Candidate
		fields, err := build(check, &candidate)
		if err != nil {
			return nil, err
		}
		if len(fields) == 0 {
			return nil, nil
		}
		input := validation.Input{
			Target: &candidate,
			Fields: fields,
		}
		if check.IsPatch {
			input.Filter = patchPathFilter(reflect.TypeFor[T](), check.Changed)
		}
		var v validation.Validator
		return v.Validate(ctx, input)
	}
}

func patchPathFilter(target reflect.Type, changed map[string]bool) func(string) bool {
	allowed := make(map[string]bool, len(changed)*3)
	for key, ok := range changed {
		if ok {
			allowed[key] = true
		}
	}
	collectAllowedPatchPaths(target, "", changed, allowed)
	return func(path string) bool {
		if path == "" || path == "_form" || allowed[path] {
			return true
		}
		head, _, _ := strings.Cut(path, ".")
		return allowed[head]
	}
}

func collectAllowedPatchPaths(t reflect.Type, prefix string, changed, allowed map[string]bool) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return
	}
	for i := range t.NumField() {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		jsonTag, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		if jsonTag == "-" {
			continue
		}
		jsonName := jsonTag
		if jsonName == "" {
			jsonName = sf.Name
		}
		colName, _, _ := strings.Cut(sf.Tag.Get("db"), ",")
		dotPath := jsonName
		if prefix != "" && (!sf.Anonymous || jsonTag != "") {
			dotPath = prefix + "." + jsonName
		}
		if changed[jsonName] || changed[sf.Name] || (colName != "" && changed[colName]) || changed[dotPath] {
			allowed[dotPath] = true
			allowed[jsonName] = true
			allowed[sf.Name] = true
		}
		ft := sf.Type
		for ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if ft.Kind() == reflect.Struct && (sf.Anonymous || strings.Contains(sf.Tag.Get("db"), "embed")) {
			nextPrefix := dotPath
			if sf.Anonymous && jsonTag == "" {
				nextPrefix = prefix
			}
			collectAllowedPatchPaths(ft, nextPrefix, changed, allowed)
		}
	}
}

// DeleteDenied returns a user-facing HTTP 422 validation error for
// [Resource].ValidateDelete or Eloquent Deleting(ctx) hooks.
func DeleteDenied(message string) error {
	text := strings.TrimSpace(message)
	if text == "" {
		text = "Delete denied."
	}
	return &resource.ValidationError{Fields: map[string]string{"_form": text}}
}
