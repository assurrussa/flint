package laravelmodel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

func (s *store[T]) Create(ctx context.Context, mutation resource.Mutation) (resource.Record, error) {
	if err := s.Authorize(ctx, resource.Create); err != nil {
		return resource.Record{}, err
	}
	values, err := s.validate(resource.Create, mutation.Values)
	if err != nil {
		return resource.Record{}, err
	}

	var row T
	modelValue := reflect.ValueOf(&row).Elem()
	s.assign(modelValue, values)
	if s.descriptor.Versioned {
		modelValue.FieldByIndex(s.revision.index).SetInt(1)
	}

	create := s.options.Create
	if create == nil {
		create = model.Create[T]
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (resource.Record, error) {
		if err := create(ctx, &row); err != nil {
			return resource.Record{}, err
		}

		return s.after(ctx, resource.Create, row)
	})
}

// UpdateOutcome reports the current record and whether the update wrote it.
type UpdateOutcome struct {
	Record  resource.Record
	Changed bool
}

func (s *store[T]) Update(ctx context.Context, id string, mutation resource.Mutation) (resource.Record, error) {
	outcome, err := s.UpdateWithOutcome(ctx, id, mutation)
	return outcome.Record, err
}

func (s *store[T]) UpdateWithOutcome(ctx context.Context, id string, mutation resource.Mutation) (UpdateOutcome, error) {
	update := s.options.Update
	if update == nil {
		update = model.Update[T]
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (UpdateOutcome, error) {
		row, err := s.prepare(ctx, id, resource.Update, mutation.Revision)
		if err != nil {
			return UpdateOutcome{}, err
		}
		values, err := s.validate(resource.Update, mutation.Values)
		if err != nil {
			return UpdateOutcome{}, err
		}
		s.dropUnchanged(row, values)
		if len(values) == 0 {
			record, err := s.project(ctx, row)
			return UpdateOutcome{Record: record}, err
		}
		if err := s.bumpRevision(row, values); err != nil {
			return UpdateOutcome{}, err
		}
		if err := update(ctx, &row, values); err != nil {
			return UpdateOutcome{}, err
		}

		record, err := s.after(ctx, resource.Update, row)
		return UpdateOutcome{Record: record, Changed: err == nil}, err
	})
}

func (s *store[T]) dropUnchanged(row T, values db.Values) {
	current := reflect.ValueOf(row)
	for _, field := range s.fields {
		value, supplied := values[field.field.Column]
		if !supplied {
			continue
		}
		stored, err := current.FieldByIndexErr(field.index)
		if err == nil && reflect.DeepEqual(stored.Interface(), value) {
			delete(values, field.field.Column)
		}
	}
}

func (s *store[T]) Delete(ctx context.Context, id, revision string) error {
	if !s.deleteEnabled() {
		return resource.ErrForbidden
	}
	remove := s.options.Delete
	if remove == nil {
		remove = model.Delete[T]
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		row, err := s.prepare(ctx, id, resource.Delete, revision)
		if err != nil {
			return err
		}
		if err := remove(ctx, &row); err != nil {
			return err
		}

		return s.notify(ctx, resource.Delete, row)
	})
}

func (s *store[T]) after(ctx context.Context, operation resource.Operation, row T) (resource.Record, error) {
	id, err := s.id(reflect.ValueOf(row))
	if err != nil {
		return resource.Record{}, err
	}
	scoped, err := s.find(ctx, id, false)
	if err != nil {
		return resource.Record{}, err
	}
	if err := s.notify(ctx, operation, scoped); err != nil {
		return resource.Record{}, err
	}

	return s.project(ctx, scoped)
}

func (s *store[T]) notify(ctx context.Context, operation resource.Operation, row T) error {
	if s.options.AfterWrite == nil {
		return nil
	}

	return s.options.AfterWrite(ctx, operation, row)
}

func (s *store[T]) prepare(ctx context.Context, id string, operation resource.Operation, revision string) (T, error) {
	row, err := s.find(ctx, id, true)
	if err != nil {
		return row, err
	}
	if err := s.options.Authorize(ctx, operation, &row); err != nil {
		return row, err
	}
	if err := s.checkRevision(ctx, row, revision); err != nil {
		return row, err
	}

	return row, nil
}

func (s *store[T]) checkRevision(ctx context.Context, row T, revision string) error {
	if !s.descriptor.Versioned {
		return nil
	}
	submitted, err := strconv.ParseInt(revision, 10, 64)
	if err != nil || submitted < 0 {
		return codedValidation(map[string]fieldProblem{
			"_form": {code: "invalid_revision", message: "Provide a valid record revision."},
		})
	}
	if submitted == reflect.ValueOf(row).FieldByIndex(s.revision.index).Int() {
		return nil
	}
	current, err := s.project(ctx, row)
	if err != nil {
		return err
	}

	return &resource.ConflictError{Current: current}
}

func (s *store[T]) bumpRevision(row T, values db.Values) error {
	if !s.descriptor.Versioned {
		return nil
	}
	revision := reflect.ValueOf(row).FieldByIndex(s.revision.index).Int()
	if revision == math.MaxInt64 {
		return fmt.Errorf("resource %s exhausted its record revision", s.descriptor.Key)
	}
	values[s.revision.field.Column] = reflect.ValueOf(revision + 1).Convert(s.revision.typ).Interface()

	return nil
}

func (s *store[T]) assign(row reflect.Value, values db.Values) {
	for _, field := range s.fields {
		value, exists := values[field.field.Column]
		if !exists || !field.field.Create {
			continue
		}
		parent := row
		for _, index := range field.index[:len(field.index)-1] {
			embedded := parent.Field(index)
			if embedded.Kind() == reflect.Pointer {
				if embedded.IsNil() {
					embedded.Set(reflect.New(embedded.Type().Elem()))
				}
				embedded = embedded.Elem()
			}
			parent = embedded
		}

		parent.Field(field.index[len(field.index)-1]).Set(reflect.ValueOf(value))
	}
}

func (s *store[T]) validate(operation resource.Operation, supplied map[string]json.RawMessage) (db.Values, error) {
	validated := make(db.Values, len(supplied))
	problems := make(map[string]fieldProblem)
	matched := 0
	for _, field := range s.fields {
		raw, provided := supplied[field.field.Key]
		if provided {
			matched++
		}
		if !field.writable(operation) {
			if provided {
				problems[field.field.Key] = fieldProblem{code: "field_readonly", message: "This field cannot be written."}
			}

			continue
		}
		value, problem := field.decode(raw, provided, operation)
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
		if operation == resource.Create && b.field.Required {
			return nil, requiredFieldProblem()
		}

		return nil, fieldProblem{}
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) && (b.field.Required || !b.field.Nullable) {
		return nil, fieldProblem{code: "field_value_required", message: "This field requires a value."}
	}
	value := reflect.New(b.typ)
	if err := b.unmarshal(raw, value); err != nil {
		return nil, fieldProblem{code: "invalid_" + b.field.Kind, message: fmt.Sprintf("Provide a valid %s value.", b.field.Kind)}
	}
	decoded := value.Elem()
	if b.field.Required && blankString(decoded) {
		return nil, requiredFieldProblem()
	}

	return decoded.Interface(), fieldProblem{}
}

func (b binding) unmarshal(raw json.RawMessage, value reflect.Value) error {
	trimmed := bytes.TrimSpace(raw)
	if b.field.Kind != resource.Integer || len(trimmed) == 0 || trimmed[0] != '"' {
		return json.Unmarshal(raw, value.Interface())
	}
	var decimal string
	if err := json.Unmarshal(raw, &decimal); err != nil {
		return err
	}
	number, err := strconv.ParseInt(decimal, 10, b.scalarType().Bits())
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
