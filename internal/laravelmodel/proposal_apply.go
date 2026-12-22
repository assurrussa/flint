package laravelmodel

import (
	"context"
	"errors"
	"reflect"
	"slices"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/recordupdate"
	"github.com/assurrussa/flint/resource"
)

var errProposalWrite = errors.New("stored record differs from confirmed proposal")

func (p *proposalPlan[T]) Apply(
	ctx context.Context, c ProposalCandidate, proposalID string, beforeWrite func() error,
) (string, error) {
	if !accesscheck.AllowsMutation(ctx) || !db.InTransaction(ctx) || !p.store.historyEnabled(ctx) ||
		proposalID == "" || beforeWrite == nil {
		return "", resource.ErrForbidden
	}
	if c.Operation == resource.Create && c.ID != "" || len(c.Changes) == 0 {
		return "", resource.ErrInvalidQuery
	}
	original, err := p.source(ctx, c.Operation, c.ID, true)
	if err != nil {
		return "", err
	}
	fp, err := p.fieldPolicyFor(ctx, c.Operation, &original)
	if err != nil {
		return "", err
	}
	values, err := p.decodeFor(c.Operation, c.values(), fp)
	if err != nil {
		return "", err
	}
	fresh, row, err := p.preview(withResolvedFieldPolicy(ctx, fp), original, c.Operation, c.ID, values, true)
	if err != nil {
		return "", err
	}
	if c.Scope != fresh.Scope || !sameReferenceScopes(c.Relations, fresh.Relations) {
		return "", resource.ErrForbidden
	}
	if !reflect.DeepEqual(fresh, c) {
		return "", ErrProposalStale
	}
	plan := p.store.actionPlan(ctx, "mcp."+string(c.Operation), false)
	plan.metadata = map[string]any{"proposal_id": proposalID}
	var started bool
	plan.beforeWrite = func() error {
		if err := p.verifyBeforeWrite(ctx, c, original, values, beforeWrite); err != nil {
			return err
		}
		started = true
		return nil
	}
	plan.checkScope = p.checkStored(c, original)
	var id string
	writeCtx := withResolvedFieldPolicy(ctx, fp)
	if c.Operation == resource.Create {
		var created resource.Record
		created, err = p.store.createInTransaction(writeCtx, row, values, resource.Mutation{}, plan)
		id = created.ID
	} else {
		id, err = p.update(writeCtx, c, original, values, plan)
	}
	// Stale is a committable decision. A hook must never convert a partial
	// write into a stale result, even if it returns that same error.
	if started && errors.Is(err, ErrProposalStale) {
		return "", errProposalWrite
	}
	return id, err
}

func (p *proposalPlan[T]) verifyBeforeWrite(
	ctx context.Context, c ProposalCandidate, original T, values db.Values, beforeWrite func() error,
) error {
	// Validation may outlive the policy for the source, proposed
	// scope or a related record. Stop before invoking a host writer.
	if c.Operation == resource.Update {
		if err := p.store.authorize(ctx, resource.Update, &original); err != nil {
			return err
		}
	}
	currentFP, err := p.fieldPolicyFor(ctx, c.Operation, &original)
	if err != nil {
		return err
	}
	allowed := p.allowedFieldsFor(c.Operation, currentFP)
	for _, change := range c.Changes {
		if !slices.ContainsFunc(allowed, func(f proposalField) bool { return f.field.Key == change.Field }) {
			return resource.ErrForbidden
		}
	}
	if _, scope, err := p.candidate(ctx, original, c.Operation, values); err != nil {
		return err
	} else if scope != c.Scope {
		return resource.ErrForbidden
	}
	if err := p.verifyChoices(ctx, c); err != nil {
		return err
	}
	return beforeWrite()
}

func (p *proposalPlan[T]) update(
	ctx context.Context, c ProposalCandidate, original T, values db.Values, plan writePlan[T],
) (string, error) {
	ops := p.store.operationsFor(resource.Mutation{}, plan)
	// source already holds the lock and the exact row used for comparison.
	ops.Lock = func(context.Context, string) (T, error) { return original, nil }
	result, err := recordupdate.Run(ctx, ops, c.ID, c.Revision, func(T) (map[string]any, error) { return values, nil })
	if err != nil {
		return "", err
	}
	if !result.Changed || result.Record.ID != c.ID {
		return "", errProposalWrite
	}
	return result.Record.ID, nil
}

// The native writer and AfterWrite can each change a stored row. Check the
// immutable reviewed values on both reloads, before appending history.
func (p *proposalPlan[T]) checkStored(c ProposalCandidate, original T) func(context.Context, *T) error {
	expected := c.values()
	revision, _ := p.store.version(original)
	return func(ctx context.Context, row *T) error {
		s := p.store
		v := reflect.ValueOf(*row)
		id, err := s.id(v)
		if err != nil || id == "" || c.ID != "" && id != c.ID {
			return errProposalWrite
		}
		if current, _ := s.version(*row); current != revision+1 {
			return errProposalWrite
		}
		for _, f := range p.fields[c.Operation] {
			if value, ok := expected[f.field.Key]; ok && value != proposalScalar(v.FieldByIndex(f.index)) {
				return errProposalWrite
			}
		}
		if err = s.checkAccess(ctx, resource.List, row); err != nil {
			return err
		}
		scope, err := s.historyScope(ctx, *row)
		if err != nil {
			return err
		}
		if scope != c.Scope {
			return errProposalWrite
		}
		return p.verifyChoices(ctx, c)
	}
}

func (p *proposalPlan[T]) verifyChoices(ctx context.Context, c ProposalCandidate) error {
	if len(c.Relations) == 0 {
		return nil
	}
	fresh := ProposalCandidate{Operation: c.Operation, Changes: append([]ProposalChange(nil), c.Changes...)}
	if err := p.choices(ctx, &fresh, true); err != nil {
		return err
	}
	if !reflect.DeepEqual(c.Relations, fresh.Relations) || !reflect.DeepEqual(c.Changes, fresh.Changes) {
		return errProposalWrite
	}
	return nil
}
