package laravelmodel

import (
	"context"
	"reflect"
	"strings"

	"go.laravel.com/validation"

	"github.com/assurrussa/flint/resource"
)

func (s *store[T]) validateModel(ctx context.Context, op resource.Operation, row T) error {
	check := s.options.ValidateCreate
	if op == resource.Update {
		check = s.options.ValidateUpdate
	}
	if check == nil {
		return nil
	}
	failed, err := check(ctx, row)
	if err != nil {
		return err
	}
	return s.modelProblems(op, failed)
}

func (s *store[T]) modelProblems(op resource.Operation, failed validation.Errors) error {
	if len(failed) == 0 {
		return nil
	}
	problems := make(map[string]string)
	for path, messages := range failed.All() {
		key := s.validationKey(op, path)
		if key == "" || len(messages) == 0 {
			problems["_form"] = "Check the submitted values."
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
func (s *store[T]) validationKey(op resource.Operation, path string) string {
	key := ""
	for _, field := range s.fields {
		if !field.writable(op) {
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
		if field.writable(op) && (field.field.Key == path || field.matchesValidationPath(reflect.TypeFor[T](), path)) {
			return field.field.Key
		}
	}
	return key
}

func (b binding) matchesValidationPath(model reflect.Type, path string) bool {
	if len(b.index) != 1 {
		return false
	}
	field := model.Field(b.index[0])
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	if name == "" {
		name = field.Name
	}
	return name != "-" && name == path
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

const formErrorKey = "_form"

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
