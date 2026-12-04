package laravelmodel

import "github.com/assurrussa/flint/resource"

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

func codedValidation(problems map[string]fieldProblem) error {
	fields := make(map[string]string, len(problems))
	codes := make(map[string]string, len(problems))
	for key, problem := range problems {
		fields[key] = problem.message
		codes[key] = problem.code
	}

	return &codedValidationError{ValidationError: &resource.ValidationError{Fields: fields}, codes: codes}
}
