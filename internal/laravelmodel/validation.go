package laravelmodel

import (
	"context"
	"reflect"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint/resource"
)

func (s *store[T]) validateModel(ctx context.Context, op resource.Operation, row T) error {
	if op == resource.Update {
		return s.validateModelUpdate(ctx, row, row, nil, false)
	}
	check := s.options.ValidateCreate
	if check == nil {
		return nil
	}
	fp := resolvedFieldPolicyFrom(ctx)
	if !fp.restricted && s.HasFieldPolicy() {
		var err error
		fp, err = s.effectiveFieldPolicy(ctx, nil)
		if err != nil {
			return err
		}
		ctx = withResolvedFieldPolicy(ctx, fp)
	}
	failed, err := check(ctx, row)
	if err != nil {
		return err
	}
	return s.modelProblems(op, failed, fp)
}

func (s *store[T]) validateModelUpdate(
	ctx context.Context, original, candidate T, changes db.Values, isPatch bool,
) error {
	if s.options.ValidateUpdate == nil && s.options.ValidateUpdateWith == nil {
		return nil
	}
	fp := resolvedFieldPolicyFrom(ctx)
	if !fp.restricted && s.HasFieldPolicy() {
		var err error
		fp, err = s.effectiveFieldPolicy(ctx, &candidate)
		if err != nil {
			return err
		}
		ctx = withResolvedFieldPolicy(ctx, fp)
	}
	var merged validation.Errors
	if s.options.ValidateUpdate != nil {
		failed, err := s.options.ValidateUpdate(ctx, candidate)
		if err != nil {
			return err
		}
		mergeValidationErrors(&merged, failed, false)
	}
	if s.options.ValidateUpdateWith != nil {
		check := UpdateCheck[T]{
			Original:  original,
			Candidate: candidate,
			Changed:   cloneChangedKeys(changedFieldKeys(s.fields, changes)),
			IsPatch:   isPatch,
		}
		failed, err := s.options.ValidateUpdateWith(ctx, check)
		if err != nil {
			return err
		}
		mergeValidationErrors(&merged, failed, true)
	}
	return s.modelProblems(resource.Update, merged, fp)
}

func mergeValidationErrors(dst *validation.Errors, src validation.Errors, skipExisting bool) {
	for path, msgs := range src.All() {
		if skipExisting && len(dst.Messages(path)) > 0 {
			continue
		}
		for _, msg := range msgs {
			dst.Add(path, msg)
		}
	}
}

func changedFieldKeys(fields []binding, changes db.Values) map[string]bool {
	changed := make(map[string]bool, len(changes))
	for col := range changes {
		for _, f := range fields {
			if f.field.Column == col {
				changed[f.field.Key] = true
			}
		}
	}
	return changed
}

func (s *store[T]) validateDelete(ctx context.Context, op resource.Operation, row T) error {
	if s.options.ValidateDelete == nil {
		return nil
	}
	return s.options.ValidateDelete(ctx, op, row)
}

func (s *store[T]) modelProblems(op resource.Operation, failed validation.Errors, fp resolvedFieldPolicy) error {
	if len(failed) == 0 {
		return nil
	}
	problems := make(map[string]string)
	for path, messages := range failed.All() {
		key := s.validationKey(op, path, fp)
		if key == "" || len(messages) == 0 {
			problems["_form"] = checkValuesMessage
			continue
		}
		if _, exists := problems[key]; !exists {
			problems[key] = messages[0]
		}
	}
	return &resource.ValidationError{Fields: problems}
}

// A rule may target a form DTO or the model directly. Only expose validation
// messages that map back to fields writable in this particular form.
func (s *store[T]) validationKey(op resource.Operation, path string, fp resolvedFieldPolicy) string {
	key := ""
	for _, field := range s.fields {
		if !fp.canWrite(field.field, op) {
			continue
		}
		if field.field.Key == path {
			return path
		}
		if field.field.Column == path || field.matchesValidationPath(reflect.TypeFor[T](), path) {
			key = field.field.Key
		}
	}
	for _, m := range s.many {
		field := m.validationBinding()
		if fp.canWrite(field.field, op) && (field.field.Key == path || field.matchesValidationPath(reflect.TypeFor[T](), path)) {
			return field.field.Key
		}
	}
	return key
}

func (b binding) matchesValidationPath(model reflect.Type, path string) bool {
	if len(b.index) == 0 || path == "" {
		return false
	}
	// Walk embedded / anonymous struct steps so db:",embed" value objects match
	// both flattened leaf names ("city") and nested dotted paths ("address.city").
	curr := model
	segments := make([]string, 0, len(b.index))
	for i, step := range b.index {
		if curr.Kind() == reflect.Pointer {
			curr = curr.Elem()
		}
		if curr.Kind() != reflect.Struct || step < 0 || step >= curr.NumField() {
			return false
		}
		sf := curr.Field(step)
		name, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		if name == "" {
			name = sf.Name
		}
		if name == "-" {
			return false
		}
		segments = append(segments, name)
		if i == len(b.index)-1 {
			if name == path {
				return true
			}
		}
		curr = sf.Type
	}
	return strings.Join(segments, ".") == path
}

type fieldProblem struct {
	code    string
	message string
}

func requiredFieldProblem() fieldProblem {
	return fieldProblem{code: "field_required", message: "This field is required."}
}

type codedValidationError struct {
	*resource.ValidationError
	codes map[string]string
}

func (e *codedValidationError) Unwrap() error { return e.ValidationError }

func (e *codedValidationError) FieldErrorCodes() map[string]string { return e.codes }

const (
	formErrorKey         = "_form"
	fieldReadOnlyMessage = "This field cannot be written."
	checkValuesMessage   = "Check the submitted values."
)

func formValidation(code, message string) error {
	return codedValidation(map[string]fieldProblem{formErrorKey: {code: code, message: message}})
}

func codedValidation(problems map[string]fieldProblem) error {
	fields := make(map[string]string, len(problems))
	codes := make(map[string]string, len(problems))
	for key, problem := range problems {
		fields[key] = problem.message
		codes[key] = problem.code
	}

	return &codedValidationError{ValidationError: &resource.ValidationError{Fields: fields}, codes: codes}
}
