package laravelmodel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/assurrussa/flint/resource"
)

type reactionRun[T any] struct {
	draft    Draft[T]
	changes  map[string]any
	expected map[string]json.RawMessage
	search   *resource.FormSearch
	result   resource.FormPreview
	problems map[string]fieldProblem
}

func (s *store[T]) react(
	ctx context.Context, draft Draft[T], changes map[string]any, expected map[string]json.RawMessage, search *resource.FormSearch,
) (T, resource.FormPreview, error) {
	if search != nil && (s.reactive == nil || !s.reactive.searchable(search.Field)) {
		return draft.Current, resource.FormPreview{}, resource.ErrInvalidQuery
	}
	if s.reactive == nil {
		return draft.Current, resource.FormPreview{}, nil
	}
	run := reactionRun[T]{
		draft: draft, changes: changes, expected: expected, search: search,
		problems: make(map[string]fieldProblem), result: resource.FormPreview{
			Choices: make(map[string][]resource.Choice), Computed: make(map[string]any), Invalid: make(map[string]string),
		},
	}
	if len(s.reactive.parentDeps) > 0 && draft.Parent == nil {
		return draft.Current, resource.FormPreview{}, errors.New("repeater parent is missing")
	}
	var controls map[string]any
	if s.hasFormRules() {
		controls = s.ruleValues(draft.Current)
	}
	for _, step := range s.reactive.steps {
		if controls != nil && !fieldEnabled(s.descriptor.Presentation.Rules[step.key], controls) {
			run.result.Disabled = append(run.result.Disabled, step.key)
			continue
		}
		err := run.evaluate(ctx, s.reactive, step)
		if err == nil {
			continue
		}
		var validation *resource.ValidationError
		if draft.Saving || !errors.As(err, &validation) {
			return draft.Current, resource.FormPreview{}, err
		}
		// Never let a stored amount survive a rejected calculation. A row's
		// typed model also feeds the enclosing form's aggregate calculations.
		if step.compute != nil {
			reflect.ValueOf(&run.draft.Current).Elem().FieldByIndex(step.field.index).SetZero()
		}
		run.result.Disabled = append(run.result.Disabled, step.key)
		if len(validation.Fields) == 0 {
			run.result.Invalid[step.key] = "Check the submitted values."
		}
		for k, msg := range validation.Fields {
			run.result.Invalid[k] = msg
		}
	}
	if draft.Saving && len(run.problems) > 0 {
		return draft.Current, resource.FormPreview{}, codedValidation(run.problems)
	}
	// Virtual outputs can feed later calculations, but they must never
	// leak into the model passed to model.Create or a custom writer.
	for _, step := range s.reactive.steps {
		if step.compute != nil && !step.persist {
			reflect.ValueOf(&run.draft.Current).Elem().FieldByIndex(step.field.index).Set(
				reflect.ValueOf(draft.Current).FieldByIndex(step.field.index))
		}
	}
	return run.draft.Current, run.result, nil
}

func (p *reactivePlan[T]) searchable(key string) bool {
	return slices.ContainsFunc(p.steps, func(step formStep[T]) bool {
		return step.key == key && step.choices != nil && step.field.field.ChoiceSearchColumn != ""
	})
}

func (run *reactionRun[T]) ready(plan *reactivePlan[T], step formStep[T]) bool {
	for _, dep := range step.deps {
		if _, invalid := run.result.Invalid[dep]; invalid || slices.Contains(run.result.Disabled, dep) {
			return false
		}
		if key, parent := strings.CutPrefix(dep, parentPrefix); parent {
			b := plan.parent[key]
			if emptyInput(reflect.ValueOf(run.draft.Parent).FieldByIndex(b.index), b.relation) {
				return false
			}
			continue
		}
		if b, ok := plan.bindings[dep]; ok {
			v := reflect.ValueOf(run.draft.Current).FieldByIndex(b.index)
			if emptyInput(v, b.relation) {
				return false
			}
		}
	}
	return true
}

func emptyInput(value reflect.Value, relation bool) bool {
	v := reflect.Indirect(value)
	if !v.IsValid() {
		return true
	}
	return v.Kind() == reflect.String && v.String() == "" || relation && signedInteger(v.Kind()) && v.Int() == 0
}

func (run *reactionRun[T]) invalid(key string, p fieldProblem) {
	run.result.Invalid[key] = p.message
	run.problems[key] = p
}

func (run *reactionRun[T]) evaluate(ctx context.Context, plan *reactivePlan[T], step formStep[T]) error {
	current := reflect.ValueOf(&run.draft.Current).Elem().FieldByIndex(step.field.index)
	if step.compute != nil {
		if !run.ready(plan, step) {
			run.result.Disabled = append(run.result.Disabled, step.key)
			// A disabled calculation produced no value to persist or confirm.
			// Suppress stale amounts in previews with invalid inputs only.
			if !run.draft.Saving && len(run.result.Invalid) != 0 {
				current.SetZero()
			}
			return nil
		}
		return run.compute(ctx, plan, step, current)
	}
	empty := emptyInput(current, step.field.relation)
	if !run.ready(plan, step) {
		run.result.Disabled = append(run.result.Disabled, step.key)
		if !empty {
			run.invalid(step.key, invalidChoice())
		}
		return nil
	}
	var term string
	if run.search != nil && run.search.Field == step.key {
		term = strings.TrimSpace(run.search.Term)
	}
	items, ok, err := step.choices(ctx, run.draft, term)
	if err != nil {
		return err
	}
	if !run.draft.Saving {
		if items == nil {
			items = []resource.Choice{}
		}
		run.result.Choices[step.key] = items
	}
	if !empty && !ok {
		run.invalid(step.key, invalidChoice())
	}
	return nil
}

func (run *reactionRun[T]) compute(ctx context.Context, plan *reactivePlan[T], step formStep[T], current reflect.Value) error {
	value, err := step.compute(ctx, run.draft)
	if err != nil {
		return err
	}
	if !value.IsValid() || value.Type() != current.Type() {
		return fmt.Errorf("invalid computed value for field %q", step.key)
	}
	current.Set(value)
	run.result.Computed[step.key] = step.field.initialFormValue(value.Interface())
	if !run.draft.Saving {
		return nil
	}
	if step.confirm && !run.acknowledged(plan, step, value) {
		run.invalid(step.key, fieldProblem{code: "price_changed", message: "The price changed. Review the new amount and save again."})
	}
	if step.persist {
		run.persist(step, value)
	}
	return nil
}

func (run *reactionRun[T]) sameAsStored(step formStep[T], value reflect.Value) bool {
	if run.draft.Original == nil {
		return false
	}
	old := reflect.ValueOf(*run.draft.Original).FieldByIndex(step.field.index)
	return reflect.DeepEqual(old.Interface(), value.Interface())
}

func (run *reactionRun[T]) persist(step formStep[T], value reflect.Value) {
	if !run.sameAsStored(step, value) {
		run.changes[step.field.field.Column] = value.Interface()
	}
}

func (run *reactionRun[T]) acknowledged(plan *reactivePlan[T], step formStep[T], value reflect.Value) bool {
	if run.sameAsStored(step, value) && run.sameDependencies(plan, step) {
		return true
	}
	supplied, ok := run.expected[step.key]
	if !ok {
		return false
	}
	expected, problem := step.field.decode(supplied, true, resource.Update)
	return problem.code == "" && reflect.DeepEqual(expected, value.Interface())
}

func (run *reactionRun[T]) sameDependencies(plan *reactivePlan[T], step formStep[T]) bool {
	old, current := reflect.ValueOf(*run.draft.Original), reflect.ValueOf(run.draft.Current)
	for _, key := range step.deps {
		b, ok := plan.bindings[key]
		if !ok || !reflect.DeepEqual(old.FieldByIndex(b.index).Interface(), current.FieldByIndex(b.index).Interface()) {
			return false
		}
	}
	return true
}
