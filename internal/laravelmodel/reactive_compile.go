package laravelmodel

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/assurrussa/flint/resource"
)

type reactivePlan[T any] struct {
	manyDeps         map[string][]string
	steps            []formStep[T]
	deps, parentDeps []string
	bindings, parent map[string]binding
}

const parentPrefix = "parent."

func (s *store[T]) compileReactive() error {
	plan := &reactivePlan[T]{bindings: make(map[string]binding), parent: s.parentFields}
	for _, field := range s.fields {
		plan.bindings[field.field.Key] = field
	}
	plan.manyDeps = make(map[string][]string)
	steps := make(map[string]formStep[T])
	for _, rule := range s.options.Reactive {
		if value := reflect.ValueOf(rule); !value.IsValid() || value.Kind() == reflect.Pointer && value.IsNil() {
			return errors.New("missing reactive form rule")
		}
		step := rule.reaction()
		if s.options.Connection != nil && step.bindMany == nil {
			return errors.New("resource connection only supports dependent relation rules")
		}
		_, multi := plan.manyDeps[step.key]
		if _, exists := steps[step.key]; exists || multi {
			return fmt.Errorf("multiple reactive definitions for %q", step.key)
		}
		if m := s.manyByKey(step.key); m != nil {
			if err := s.bindManyDependency(plan, step, m); err != nil {
				return err
			}
			continue
		}
		field := plan.bindings[step.key]
		if !reactiveScalar(field) || step.resolve == nil {
			return fmt.Errorf("unsupported reactive field %q", step.key)
		}
		step.field = field
		if err := step.resolve(s, &step); err != nil {
			return fmt.Errorf("reactive field %q: %w", step.key, err)
		}
		steps[step.key] = step
	}
	for _, f := range s.fields {
		if f.field.Kind == resource.Select && f.choices == nil && steps[f.field.Key].choices == nil {
			return fmt.Errorf("select field %q requires 1–250 choices or DynamicChoices", f.field.Key)
		}
	}
	if len(steps) == 0 && len(s.many) == 0 {
		return nil
	}
	if err := plan.order(s, steps); err != nil {
		return err
	}
	if err := plan.addVisibilityInputs(s); err != nil {
		return err
	}
	s.reactive = plan
	return nil
}

func (p *reactivePlan[T]) addVisibilityInputs(s *store[T]) error {
	// A choice source must see the same active controls as the client.
	// Visibility drivers need a preview even when the source doesn't read them.
	if !s.hasFormRules() {
		return nil
	}
	for _, step := range p.steps {
		rule := s.descriptor.Presentation.Rules[step.key]
		for _, condition := range []*resource.When{rule.VisibleWhen, rule.EditableWhen} {
			if condition != nil {
				if err := p.addRuleInputs(condition); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (p *reactivePlan[T]) addRuleInputs(test *resource.When) error {
	return walkCondition(test, make(map[*resource.When]bool), func(name string) error {
		p.deps = addKey(p.deps, name)
		return nil
	})
}

func reactiveScalar(f binding) bool {
	return f.field.Read && len(f.index) == 1 && f.projection == nil && (f.relation || scalarControl(f)) && !f.customInitialDecoder()
}

// Resolve dependencies in declaration order so callbacks with no common
// dependencies also run deterministically.
func (p *reactivePlan[T]) order(s *store[T], steps map[string]formStep[T]) error {
	done := map[string]bool{}
	active := map[string]bool{}
	var visit func(string) error
	visit = func(key string) error {
		if done[key] {
			return nil
		}
		if active[key] {
			return fmt.Errorf("cyclic reactive dependency at %q", key)
		}
		active[key] = true
		step := steps[key]
		for _, dep := range step.deps {
			if _, found := steps[dep]; found {
				if err := visit(dep); err != nil {
					return err
				}
			}
			if err := p.addDependency(s, dep); err != nil {
				return fmt.Errorf("reactive field %q: %w", key, err)
			}
		}
		if step.choices != nil {
			p.deps = addKey(p.deps, key)
		}
		p.steps = append(p.steps, step)
		active[key], done[key] = false, true
		return nil
	}
	for _, f := range s.fields {
		if _, ok := steps[f.field.Key]; ok {
			if err := visit(f.field.Key); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *reactivePlan[T]) addDependency(s *store[T], dep string) error {
	if key, parent := strings.CutPrefix(dep, parentPrefix); parent {
		f, found := p.parent[key]
		if !found || !reactiveScalar(f) {
			return fmt.Errorf("unsupported parent dependency %q", dep)
		}
		p.parentDeps = addKey(p.parentDeps, key)
		return nil
	}
	field, ok := p.bindings[dep]
	if !ok {
		for _, group := range s.options.Repeaters {
			if group != nil && group.groupKey() == dep {
				return nil
			}
		}
	}
	if !ok || !reactiveScalar(field) {
		return fmt.Errorf("unknown or unsupported dependency %q", dep)
	}
	if field.field.Create || field.field.Update {
		p.deps = addKey(p.deps, dep)
	}
	return nil
}

func addKey(keys []string, key string) []string {
	if !slices.Contains(keys, key) {
		return append(keys, key)
	}
	return keys
}

func (s *store[T]) reactiveFields() []resource.ReactiveField {
	if s.reactive == nil {
		return nil
	}
	fields := make([]resource.ReactiveField, 0, len(s.reactive.steps))
	for _, step := range s.reactive.steps {
		fields = append(fields, resource.ReactiveField{
			Key: step.key, Computed: step.compute != nil, Searchable: step.field.field.ChoiceSearchColumn != "",
		})
	}
	for _, m := range s.many {
		f := m.metadata()
		fields = append(fields, resource.ReactiveField{Key: f.Key, Searchable: f.ChoiceSearchColumn != ""})
	}
	return fields
}

func (s *store[T]) reactiveDeps() []string {
	if s.reactive == nil {
		return nil
	}
	return slices.Clone(s.reactive.deps)
}

func (s *store[T]) reactiveParentDeps() []string {
	if s.reactive == nil {
		return nil
	}
	return slices.Clone(s.reactive.parentDeps)
}
