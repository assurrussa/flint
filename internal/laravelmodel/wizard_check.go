package laravelmodel

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/resource"
)

// A transition decodes the server's entire prefix. Later answers cannot
// satisfy a dependency or make an incomplete model pass a write policy.
func (s *store[T]) CheckStep(ctx context.Context, in WizardInput) (map[string][]resource.Choice, error) {
	if s.wizard == nil {
		return nil, resource.ErrNotFound
	}
	if err := s.Authorize(ctx, resource.Create); err != nil {
		return nil, err
	}
	fp, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return nil, err
	}
	n := slices.Index(s.wizard.steps, in.Step)
	if n < 0 {
		return nil, resource.ErrInvalidQuery
	}
	fields, supplied := s.wizard.prefix(n, in.Values)
	changes, err := validateValuesFor(fields, resource.Create, supplied, binding.decode, fp)
	if err != nil {
		return nil, err
	}
	var row T
	s.assign(reflect.ValueOf(&row).Elem(), changes, resource.Create, false)
	if err = s.checkFieldRules(resource.Create, row, changes, fields); err != nil {
		return nil, err
	}
	ctx, err = s.writeContext(ctx)
	if err != nil {
		return nil, err
	}
	if _, err = s.mutationScope(ctx); err != nil {
		return nil, err
	}
	if err = s.validateRelations(ctx, changes); err != nil {
		return nil, err
	}
	if err = s.checkStepsFor(withResolvedFieldPolicy(ctx, fp), row, n, fp); err != nil {
		return nil, err
	}
	return s.wizardChoices(ctx, in.Step, supplied, changes)
}

// Reuse the scoped form list, which includes the selected row even if a
// search found it outside the first page. Only resolve active, checked keys.
func (s *store[T]) wizardChoices(
	ctx context.Context, step string, values map[string]json.RawMessage, changes db.Values,
) (map[string][]resource.Choice, error) {
	var choices map[string][]resource.Choice
	for _, rel := range s.relations {
		field := rel.field.field
		if rel.list == nil || values[field.Key] == nil {
			continue
		}
		// Next only needs remote picks on this step. On restore the catalog
		// may also have moved an ordinary selection past its first page.
		if step != "" && (rel.search == nil && rel.tree == nil || s.wizard.steps[s.wizard.order[field.Key]] != step) {
			continue
		}
		current := reflect.ValueOf(changes[field.Column])
		if _, held := relationID(current); !held {
			continue
		}
		items, found, err := rel.list(ctx, db.From(ctx), current, false)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, unavailableDraftFields([]string{field.Key})
		}
		if choices == nil {
			choices = make(map[string][]resource.Choice)
		}
		choices[field.Key] = items
	}
	return choices, nil
}

func (p *wizardPlan) prefix(n int, raw map[string]json.RawMessage) ([]binding, map[string]json.RawMessage) {
	var fields []binding
	values := make(map[string]json.RawMessage)
	for _, b := range p.fields {
		key := b.field.Key
		if p.order[key] > n {
			continue
		}
		fields = append(fields, b)
		if v, ok := raw[key]; ok {
			values[key] = v
		}
	}
	return fields, values
}

func (p *wizardPlan) visibleFor(n int, values map[string]any, fp resolvedFieldPolicy) bool {
	for _, b := range p.fields {
		key := b.field.Key
		if p.order[key] == n && fp.canCreate(b.field) && matchesWhen(p.rules[key].VisibleWhen, values) {
			return true
		}
	}
	return false
}

// A direct create checks every active step in the normal transaction.
// A step handler never replaces the final, complete model validator.
func (s *store[T]) checkSteps(ctx context.Context, row T, through int) error {
	return s.checkStepsFor(ctx, row, through, resolvedFieldPolicyFrom(ctx))
}

func (s *store[T]) checkStepsFor(ctx context.Context, row T, through int, fp resolvedFieldPolicy) error {
	if s.wizard == nil {
		return nil
	}
	values := s.ruleValues(row)
	for i, key := range s.wizard.steps {
		if through >= 0 && i > through {
			break
		}
		if !s.wizard.visibleFor(i, values, fp) {
			if i == through {
				return resource.ErrInvalidQuery
			}
			continue
		}
		if validate := s.options.Wizard.ValidateStep; validate != nil {
			problems, err := validate(ctx, key, row)
			if err != nil {
				return err
			}
			if err := s.modelProblems(resource.Create, problems, fp); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *store[T]) createWizard(
	ctx context.Context, row T, values db.Values, mutation resource.Mutation,
) (resource.Record, error) {
	if s.wizard == nil || s.wizard.drafts == nil {
		return s.createInTransaction(ctx, row, values, mutation, writePlan[T]{})
	}
	session, err := s.wizard.open(ctx, s.descriptor.Key)
	if err != nil {
		return resource.Record{}, err
	}
	if !session.matches(mutation.WizardRevision) {
		return resource.Record{}, ErrDraftChanged
	}
	record, err := s.createInTransaction(ctx, row, values, mutation, writePlan[T]{})
	if err != nil {
		return resource.Record{}, err
	}
	// CAS and the record commit together. Even a competing first save
	// cannot resurrect the old revision after a successful creation.
	if _, err = session.write(ctx, WizardDraft{}); err != nil {
		return resource.Record{}, err
	}
	return record, nil
}
