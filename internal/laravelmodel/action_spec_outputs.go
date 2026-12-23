package laravelmodel

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/resource"
)

func (s *store[T]) actionOutputs(keys []string) ([]binding, error) {
	if len(keys) == 0 {
		return nil, errors.New("action requires an explicit set of output fields")
	}
	reserved := s.reservedActionColumns()
	blocked := s.reservedActionFields()
	result := make([]binding, 0, len(keys))
	for _, key := range keys {
		i := slices.IndexFunc(s.fields, func(f binding) bool { return f.field.Key == key })
		if i < 0 {
			return nil, fmt.Errorf("unknown action output %q", key)
		}
		f := s.fields[i]
		if blocked[key] || reserved[f.field.Column] || f.relation || f.projection != nil || f.ruleDriver ||
			len(f.index) != 1 || !actionControl(f.field) || f.field.Kind == resource.MultiSelect ||
			f.field.Kind == resource.ActionFile || f.customInitialDecoder() {
			return nil, fmt.Errorf("invalid or duplicate action output %q", key)
		}
		// Never grant normal edits or mutate another action's binding.
		reserved[f.field.Column] = true
		f.field.Update = true
		result = append(result, f)
	}
	return result, nil
}

// Action handlers may change a record's workflow state without resubmitting
// a form. Keep all conditional and reactive controls in the form writer.
func (s *store[T]) reservedActionFields() map[string]bool {
	blocked := map[string]bool{}
	if s.hasFormRules() {
		for key := range s.descriptor.Presentation.Rules {
			blocked[key] = true
		}
	}
	if s.reactive != nil {
		for _, deps := range s.reactive.manyDeps {
			for _, key := range deps {
				blocked[key] = true
			}
		}
		for _, step := range s.reactive.steps {
			blocked[step.key] = true
			for _, key := range step.deps {
				blocked[key] = true
			}
		}
	}
	for _, group := range s.groups {
		for _, key := range group.dependencies() {
			blocked[key] = true
		}
	}
	return blocked
}

func (s *store[T]) reservedActionColumns() map[string]bool {
	reserved := s.reservedModelColumns()
	reserved[s.key.field.Column] = true
	return reserved
}

func (s *store[T]) reservedModelColumns() map[string]bool {
	reserved := map[string]bool{
		s.revision.field.Column: true,
		deletedAtColumn:         true, "created_at": true, "updated_at": true,
	}
	// A host may declare a local relation key as a plain field without a Flint selector.
	for f := range reflect.TypeFor[T]().Fields() {
		reserveActionRelationKeys(reserved, f)
	}
	// A primary key may also identify the parent in a relationship. It is
	// still safe for reads unless declared under multiple field aliases.
	delete(reserved, s.key.field.Column)
	seen := make(map[string]bool, len(s.fields))
	for _, f := range s.fields {
		column := f.field.Column
		if seen[column] {
			reserved[column] = true
		}
		seen[column] = true
	}
	return reserved
}

func reserveActionRelationKeys(reserved map[string]bool, f reflect.StructField) {
	kind, options, _ := strings.Cut(f.Tag.Get("model"), ",")
	if kind == "morph_to" {
		reserved[db.ColumnName(f.Name)+"_type"] = true
		reserved[db.ColumnName(f.Name)+"_id"] = true
		return
	}
	belongsTo := kind == "belongs_to"
	for option := range strings.SplitSeq(options, ",") {
		key, column, _ := strings.Cut(option, "=")
		if key == localKeyOption || belongsTo && key == "foreign_key" {
			reserved[column] = true
			return
		}
	}
	if belongsTo {
		reserved[db.ColumnName(f.Name)+"_id"] = true
	}
}

func (s *store[T]) actionWritesColumn(column string) bool {
	for _, a := range s.recordActions {
		if slices.ContainsFunc(a.outputs, func(f binding) bool { return f.field.Column == column }) {
			return true
		}
	}
	return false
}
