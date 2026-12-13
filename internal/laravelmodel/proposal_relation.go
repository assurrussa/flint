package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/assurrussa/flint/resource"
)

type proposalLookup func(ctx context.Context, id string, lock bool) (ref ProposalReference, title string, err error)

type proposalTarget interface {
	Compiled
	proposalLookup(spec ReadSpec, source any) (proposalLookup, error)
}

func (s *store[T]) proposalRelation(b binding, resources map[string]Compiled, specs []ReadSpec) (proposalField, error) {
	var target proposalTarget
	var spec ReadSpec
	i := slices.IndexFunc(s.relations, func(r relationBinding[T]) bool { return r.field.field.Key == b.field.Key })
	if i < 0 {
		return proposalField{}, fmt.Errorf("missing proposal relation %q", b.field.Key)
	}
	relation := s.relations[i]
	for _, candidate := range specs {
		model, ok := resources[candidate.Key].(proposalTarget)
		if !ok || model.ModelType() != relation.target {
			continue
		}
		if target != nil {
			return proposalField{}, fmt.Errorf("ambiguous proposal relation %q", b.field.Key)
		}
		target, spec = model, candidate
	}
	if target == nil {
		return proposalField{}, fmt.Errorf("proposal relation %q requires a registered target", b.field.Key)
	}
	lookup, err := target.proposalLookup(spec, relation.source)
	if err != nil {
		return proposalField{}, err
	}
	return proposalField{binding: b, target: target, lookup: lookup}, nil
}

func (s *store[T]) proposalLookup(spec ReadSpec, source any) (proposalLookup, error) {
	related, ok := source.(relatedModel[T])
	title := s.proposalTitle(spec)
	if !ok || title == nil || !slices.Contains(spec.List, title.field.Key) || !s.proposalIDVisible(spec) {
		return nil, errors.New("proposal relation requires ID and a readable title on the target list and detail")
	}
	return func(ctx context.Context, id string, lock bool) (ProposalReference, string, error) {
		return s.proposalChoice(ctx, related, *title, id, lock)
	}, nil
}

func (s *store[T]) proposalIDVisible(spec ReadSpec) bool {
	return slices.ContainsFunc(s.fields, func(b binding) bool {
		return b.field.Column == s.key.field.Column &&
			slices.Contains(spec.List, b.field.Key) && slices.Contains(spec.Detail, b.field.Key)
	})
}

// Check both the form's allowed choices and the target resource's own scope.
// Use its published title, never a potentially private form label callback.
func (s *store[T]) proposalChoice(
	ctx context.Context, related relatedModel[T], title binding, id string, lock bool,
) (ProposalReference, string, error) {
	if !s.validBatchID(id) {
		return ProposalReference{}, "", resource.ErrNotFound
	}
	predicates, err := related.predicates(ctx)
	if err != nil {
		return ProposalReference{}, "", err
	}
	query := predicates(s.trashScope(s.scoped(ctx), false))
	if err = s.checkMutationConnection(ctx, query); err != nil {
		return ProposalReference{}, "", err
	}
	row, err := s.findOn(ctx, query, id, lock, true)
	if err != nil {
		return ProposalReference{}, "", err
	}
	v := reflect.ValueOf(row)
	actual, err := s.id(v)
	if err != nil || actual != id {
		return ProposalReference{}, "", resource.ErrNotFound
	}
	ref := ProposalReference{Resource: s.descriptor.Key, Revision: s.historyRevision(row)}
	if s.options.AccessScopes != nil || s.HasHistory() {
		ref.Scope, err = s.historyScope(ctx, row)
	}
	return ref, importValue(v, title), err
}

func (p *proposalPlan[T]) choices(ctx context.Context, c *ProposalCandidate, lock bool) error {
	for _, f := range p.fields[c.Operation] {
		if f.lookup == nil {
			continue
		}
		i := slices.IndexFunc(c.Changes, func(change ProposalChange) bool { return change.Field == f.field.Key })
		if i < 0 {
			return resource.ErrInvalidQuery
		}
		change := &c.Changes[i]
		id, ok := change.After.(string)
		if !ok {
			return resource.ErrInvalidQuery
		}
		ref, title, err := f.lookup(ctx, id, lock)
		if err != nil {
			return err
		}
		if c.Relations == nil {
			c.Relations = make(map[string]ProposalReference)
		}
		c.Relations[f.field.Key] = ref
		change.DisplayAfter = title
	}
	return nil
}
