package laravelmodel

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/resource"
)

// Only allow data dependencies internal to the patch. A section may not
// trigger a computation, change a collection or depend on an unsaved sibling.
func (s *store[T]) bindSectionRelations(group editSection) error {
	if len(group.relations) == 0 {
		return nil
	}
	outside := errors.New("searchable relations must be unconditional and keep all dependencies inside the section")
	if len(group.drivers) != 0 {
		return outside
	}
	for _, g := range s.groups {
		for _, key := range g.dependencies() {
			if _, ok := group.relations[key]; ok {
				return outside
			}
		}
	}
	if s.reactive == nil {
		return nil
	}
	for _, deps := range s.reactive.manyDeps {
		for _, dep := range deps {
			if _, ok := group.relations[dep]; ok {
				return outside
			}
		}
	}
	for _, step := range s.reactive.steps {
		_, target := group.relations[step.key]
		for _, dep := range step.deps {
			if _, driver := group.relations[dep]; target != driver {
				return outside
			}
		}
		if target {
			if step.choices == nil || !step.field.relation {
				return outside
			}
			group.relations[step.key] = slices.Clone(step.deps)
		}
	}
	return validatePickerDepth(group, outside)
}

func validatePickerDepth(group editSection, outside error) error {
	// A dependent picker can use one or more independently scoped parents.
	// Longer chains need their own recursive authorization of the intermediate values.
	for _, deps := range group.relations {
		for _, dep := range deps {
			if len(group.relations[dep]) > 0 {
				return outside
			}
		}
	}
	return nil
}

func (s *store[T]) relationStep(key string) *formStep[T] {
	if s.reactive != nil {
		for i := range s.reactive.steps {
			step := &s.reactive.steps[i]
			if step.key == key && step.field.relation {
				return step
			}
		}
	}
	return nil
}

// Check the complete candidate, even when a request only changes the parent.
func (s *store[T]) checkSectionRelations(ctx context.Context, row T, group editSection, changes map[string]any) error {
	if len(group.relations) == 0 {
		return nil
	}
	draft := Draft[T]{Current: s.applyCandidate(row, group.fields, resource.Update, changes), Original: &row, Saving: true}
	current := reflect.ValueOf(draft.Current)
	for _, rel := range s.relations {
		key := rel.field.field.Key
		if _, ok := group.relations[key]; !ok {
			continue
		}
		value := current.FieldByIndex(rel.field.index)
		if emptyInput(value, true) {
			if rel.field.field.Required {
				return codedValidation(map[string]fieldProblem{key: requiredFieldProblem()})
			}
			continue
		}
		if err := rel.check(ctx, "", value.Interface()); err != nil {
			return err
		}
	}
	for _, step := range s.sectionSteps(group) {
		if emptyInput(current.FieldByIndex(step.field.index), true) {
			continue
		}
		ok := false
		if (&reactionRun[T]{draft: draft}).ready(s.reactive, step) {
			var err error
			_, ok, err = step.choices(ctx, draft, "")
			if err != nil {
				return err
			}
		}
		if !ok {
			return codedValidation(map[string]fieldProblem{step.key: invalidChoice()})
		}
	}
	return nil
}

func (s *store[T]) sectionSteps(group editSection) []formStep[T] {
	var steps []formStep[T]
	if s.reactive != nil {
		for _, step := range s.reactive.steps {
			if _, ok := group.relations[step.key]; ok {
				steps = append(steps, step)
			}
		}
	}
	return steps
}

// Do not return a foreign key or its label if the relation scope has changed.
// Refresh the selected labels on successful saves and conflicts as well.
func (s *store[T]) presentSectionFor(
	ctx context.Context, row T, group editSection, d *resource.SectionDescriptor, fp resolvedFieldPolicy,
) error {
	d.LockedRatings = lockedRatingsFor(ctx, row, group.fields, fp)
	if len(group.relations) == 0 {
		return nil
	}
	allowed := make(map[string][]string, len(group.relations))
	for key, deps := range group.relations {
		if _, ok := d.Values[key]; ok {
			allowed[key] = slices.Clone(deps)
		}
	}
	if len(allowed) == 0 {
		return nil
	}
	d.RelationChoices = make(map[string][]resource.Choice)
	d.Relations = allowed
	for _, rel := range s.relations {
		key := rel.field.field.Key
		if _, ok := allowed[key]; !ok || rel.dependent {
			continue
		}
		current := reflect.ValueOf(row).FieldByIndex(rel.field.index)
		items, found, err := rel.list(ctx, db.From(ctx), current, false)
		if err != nil {
			return err
		}
		d.RelationChoices[key] = items
		if !found {
			d.Values[key] = nil
		}
	}
	draft := Draft[T]{Current: row, Original: &row}
	for _, step := range s.sectionSteps(group) {
		if _, ok := allowed[step.key]; !ok {
			continue
		}
		missing := slices.ContainsFunc(step.deps, func(dep string) bool { return d.Values[dep] == nil })
		if missing {
			d.Values[step.key] = nil
			continue
		}
		items, found, err := step.choices(ctx, draft, "")
		if err != nil {
			return err
		}
		d.RelationChoices[step.key] = items
		if !found {
			d.Values[step.key] = nil
		}
	}
	return nil
}

type SectionSearch struct {
	SectionInput
	Field string `json:"field"`
	Term  string `json:"term"`
}

// SectionChoices powers a standalone section without a full form preview.
// The only editable inputs to a lookup are the explicitly declared parent keys.
func (s *store[T]) SectionChoices(ctx context.Context, id, key string, input SectionSearch) ([]resource.Choice, error) {
	if !accesscheck.AllowsMutation(ctx) {
		return nil, resource.ErrForbidden
	}
	group := s.sections[key]
	deps, ok := group.relations[input.Field]
	if !ok || len(deps) != len(input.Values) || !utf8.ValidString(input.Term) ||
		utf8.RuneCountInString(input.Term) > maxChoiceSearchRunes || strings.ContainsRune(input.Term, 0) {
		return nil, resource.ErrInvalidQuery
	}
	var items []resource.Choice
	err := s.withSectionRow(ctx, id, func(tx context.Context, _ *model.Builder[T], row T) error {
		if err := s.authorize(tx, resource.Update, &row); err != nil {
			return err
		}
		fp, err := s.effectiveFieldPolicy(tx, &row)
		if err != nil {
			return err
		}
		if f, exists := s.fieldByKey(input.Field); !exists || !fp.canRead(f) || !fp.canUpdate(f) {
			return resource.ErrForbidden
		}
		if err := s.checkSectionFor(tx, row, key, group, input.Snapshot, fp); err != nil {
			return err
		}
		step := s.relationStep(input.Field)
		if step == nil {
			var err error
			items, err = s.SearchChoices(tx, id, resource.Update, input.Field, input.Term)
			return err
		}
		for _, dep := range deps {
			if _, ok := input.Values[dep]; !ok {
				return resource.ErrInvalidQuery
			}
		}
		changes, err := validateValuesFor(group.fields, resource.Update, input.Values, binding.decode, fp)
		if err != nil {
			return err
		}
		draft := Draft[T]{Original: &row, Current: s.applyCandidate(row, group.fields, resource.Update, changes)}
		if err := s.checkDriverChoices(tx, draft.Current, deps, false); err != nil {
			return err
		}
		if !(&reactionRun[T]{draft: draft}).ready(s.reactive, *step) {
			return nil
		}
		items, _, err = step.choices(tx, draft, strings.TrimSpace(input.Term))
		return err
	})
	return items, err
}
