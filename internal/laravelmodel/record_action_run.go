package laravelmodel

import (
	"context"
	"encoding/json"
	"slices"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/featuregate"
	"github.com/assurrussa/flint/internal/recordupdate"
	"github.com/assurrussa/flint/resource"
)

// ActionRequest keeps HTTP input distinct from values already decoded by Go.
// Bulk is explicit even for a selection of one.
type ActionRequest struct {
	Key             string
	Bulk, Confirmed bool
	Records         []resource.RevisionedID
	Values          map[string]any
	Raw             map[string]json.RawMessage
}

func (s *store[T]) ExecuteAction(ctx context.Context, request ActionRequest) (resource.ActionOutcome, error) {
	var empty resource.ActionOutcome
	if !accesscheck.AllowsMutation(ctx) {
		return empty, resource.ErrForbidden
	}
	if !request.Bulk && len(request.Records) != 1 {
		return empty, resource.ErrInvalidQuery
	}
	a := s.recordAction(request.Key)
	if a == nil {
		return empty, resource.ErrNotFound
	}
	if !featuregate.Active(ctx, a.feature) {
		return empty, resource.ErrNotFound
	}
	if err := s.Authorize(ctx, resource.List); err != nil {
		return empty, err
	}
	if request.Bulk && !a.info.Bulk {
		return empty, resource.ErrForbidden
	}
	targets, err := s.actionTargets(request)
	if err != nil {
		return empty, err
	}
	ops := s.actionOperations(ctx, a, request.Bulk)
	if a.prepareEffect != nil {
		return s.executeEffectAction(ctx, a, ops, request, targets)
	}
	txCtx, err := s.writeContext(ctx)
	if err != nil {
		return empty, err
	}
	result, err := db.TransactionValue(txCtx, func(tx context.Context) (resource.ActionOutcome, error) {
		return s.applyAction(tx, a, ops, request, targets)
	})
	if err != nil {
		return empty, err
	}
	return result, nil
}

func (s *store[T]) executeEffectAction(
	ctx context.Context, a *boundAction[T], ops recordupdate.Store[T], request ActionRequest, targets []resource.RevisionedID,
) (resource.ActionOutcome, error) {
	var empty resource.ActionOutcome
	txCtx, err := s.writeContext(ctx)
	if err != nil {
		return empty, err
	}
	// Authorize, lock and check revision/availability before revealing confirmation
	// or form validation errors, matching applyAction.
	rows, err := db.TransactionValue(txCtx, func(tx context.Context) ([]T, error) {
		loaded := make([]T, 0, len(targets))
		for _, ref := range targets {
			row, err := ops.Lock(tx, ref.ID)
			if err != nil {
				return nil, err
			}
			if err := ops.Authorize(tx, &row); err != nil {
				return nil, err
			}
			if err := s.checkRevision(tx, row, ref.Revision); err != nil {
				return nil, err
			}
			if a.available != nil && a.available(tx, row) != "" {
				return nil, resource.ErrActionUnavailable
			}
			loaded = append(loaded, row)
		}
		return loaded, nil
	})
	if err != nil {
		return empty, err
	}
	if !request.Confirmed && (request.Bulk || a.info.Confirm != "" || a.info.Danger) {
		return empty, &resource.ValidationError{Fields: map[string]string{formErrorKey: "Confirm this action."}}
	}
	handle, err := a.prepareEffect(request.Values, request.Raw)
	if err != nil {
		return empty, err
	}
	if err := s.validateActionChoices(ctx, a, request.Values, request.Raw); err != nil {
		return empty, err
	}
	var lastEffect resource.ActionEffect
	hasEffect := false
	records := make([]resource.RevisionedID, 0, len(targets))
	for i, row := range rows {
		eff, err := handle(ctx, row)
		if err != nil {
			return empty, err
		}
		if err := validateActionEffect(eff, len(rows) > 1); err != nil {
			return empty, err
		}
		lastEffect = eff
		hasEffect = true
		records = append(records, targets[i])
	}
	outcome := resource.ActionOutcome{Changed: len(records), Records: records}
	if hasEffect {
		outcome.Effect = &lastEffect
	}
	return outcome, nil
}

func validateActionEffect(eff resource.ActionEffect, bulk bool) error {
	if eff.RedirectURL != "" && listLinkPath(eff.RedirectURL) == "" {
		return resource.ErrInvalidQuery
	}
	if eff.Tone != "" && !slices.Contains([]string{"success", "info", "warning", "error"}, eff.Tone) {
		return resource.ErrInvalidQuery
	}
	if eff.Download != nil {
		if !validActionFilename(eff.Download.Filename) {
			return resource.ErrInvalidQuery
		}
		hasURL := eff.Download.URL != ""
		hasInline := len(eff.Download.Data) > 0 || eff.Download.DataBase64 != ""
		if hasURL == hasInline {
			return resource.ErrInvalidQuery
		}
		if hasURL && listLinkPath(eff.Download.URL) == "" {
			return resource.ErrInvalidQuery
		}
	}
	if bulk && (eff.Download != nil || eff.RedirectURL != "") {
		return resource.ErrInvalidQuery
	}
	return nil
}

func (s *store[T]) validateActionChoices(
	ctx context.Context, a *boundAction[T], values map[string]any, raw map[string]json.RawMessage,
) error {
	if len(a.choiceLoaders) == 0 {
		return nil
	}
	var problems map[string]fieldProblem
	for key, loader := range a.choiceLoaders {
		submitted := extractActionChoiceValue(key, values, raw)
		if submitted == "" {
			continue
		}
		choices, err := loader(ctx, submitted)
		if err != nil {
			return err
		}
		found := slices.ContainsFunc(choices, func(c resource.Choice) bool { return c.Value == submitted })
		if !found {
			// Fallback for loaders that search by label rather than value.
			all, err := loader(ctx, "")
			if err != nil {
				return err
			}
			found = slices.ContainsFunc(all, func(c resource.Choice) bool { return c.Value == submitted })
		}
		if !found {
			if problems == nil {
				problems = make(map[string]fieldProblem)
			}
			problems[key] = invalidChoice()
		}
	}
	if len(problems) > 0 {
		return codedValidation(problems)
	}
	return nil
}

func extractActionChoiceValue(key string, values map[string]any, raw map[string]json.RawMessage) string {
	if raw != nil {
		if data, ok := raw[key]; ok {
			var s string
			if err := json.Unmarshal(data, &s); err == nil {
				return s
			}
		}
		return ""
	}
	if values != nil {
		switch v := values[key].(type) {
		case string:
			return v
		case *string:
			if v != nil {
				return *v
			}
		}
	}
	return ""
}

func (s *store[T]) actionTargets(request ActionRequest) ([]resource.RevisionedID, error) {
	if request.Bulk {
		return s.validBatch(request.Records)
	}
	if !s.validBatchID(request.Records[0].ID) {
		return nil, resource.ErrInvalidQuery
	}
	return request.Records, nil
}

func (s *store[T]) actionOperations(ctx context.Context, a *boundAction[T], bulk bool) recordupdate.Store[T] {
	plan := s.actionPlan(ctx, a.info.Key, bulk)
	plan.recordAction = a.info.Key
	if a.permission != "" && s.options.AccessScopes != nil {
		plan.checkScope = func(ctx context.Context, written *T) error { return s.actionGrant(ctx, a, written) }
	}
	ops := s.operationsFor(resource.Mutation{}, plan)
	ops.Lock = s.lockBulkUpdate
	// No-op and conflict responses need only the parent revision and fields.
	// Loading the edit form would require unrelated repeater permissions.
	ops.Project = s.project
	ops.Authorize = func(ctx context.Context, row *T) error {
		if err := s.authorizeResource(ctx, resource.Update, row); err != nil {
			return err
		}
		return s.actionPolicy(ctx, a, row)
	}
	// The registered outputs are ordinary scalar fields independent of reactive
	// inputs. Do not reprice or resave an unrelated collection on a transition.
	ops.Prepare = func(ctx context.Context, row T, changes map[string]any) (func(context.Context, T) error, error) {
		return nil, s.validateActionCandidate(ctx, a, row, changes)
	}
	return ops
}

func (s *store[T]) validateActionCandidate(ctx context.Context, a *boundAction[T], row T, changes map[string]any) error {
	opts := candidateOptions[T]{
		Fields:        a.outputs,
		SkipUnchanged: true,
	}
	if s.options.AccessScopes != nil {
		opts.Prepare = func(ctx context.Context, prospective *T) error {
			return s.actionGrant(ctx, a, prospective)
		}
	}
	opts.IsPatch = true
	_, err := s.evaluateUpdateCandidate(ctx, row, changes, opts)
	return err
}

// Authorize the locked selection before decoding its form or calling handlers.
// Recheck immediately before each write, since a preceding hook may change a
// later record. Never shrink a submitted selection during execution.
func (s *store[T]) applyAction(
	ctx context.Context, a *boundAction[T], ops recordupdate.Store[T], request ActionRequest, targets []resource.RevisionedID,
) (resource.ActionOutcome, error) {
	var result resource.ActionOutcome
	for _, ref := range targets {
		if err := s.preflightAction(ctx, ops, a, ref); err != nil {
			return result, err
		}
	}
	if !request.Confirmed && (request.Bulk || a.info.Confirm != "" || a.info.Danger) {
		return result, &resource.ValidationError{Fields: map[string]string{formErrorKey: "Confirm this action."}}
	}
	handle, err := a.prepare(request.Values, request.Raw)
	if err != nil {
		return result, err
	}
	if err := s.validateActionChoices(ctx, a, request.Values, request.Raw); err != nil {
		return result, err
	}
	validate := func(row T) (map[string]any, error) {
		if a.available != nil && a.available(ctx, row) != "" {
			return nil, resource.ErrActionUnavailable
		}
		patch, err := handle(ctx, row)
		if err != nil {
			return nil, err
		}
		return validateValues(a.outputs, resource.Update, patch, binding.decodeValue)
	}
	for _, ref := range targets {
		outcome, err := recordupdate.Run(ctx, ops, ref.ID, ref.Revision, validate)
		if err != nil {
			return resource.ActionOutcome{}, err
		}
		if outcome.Changed {
			result.Changed++
		}
		result.Records = append(result.Records, resource.RevisionedID{ID: ref.ID, Revision: outcome.Record.Revision})
	}
	return result, nil
}

func (s *store[T]) preflightAction(
	ctx context.Context, ops recordupdate.Store[T], a *boundAction[T], ref resource.RevisionedID,
) error {
	row, err := ops.Lock(ctx, ref.ID)
	if err != nil {
		return err
	}
	if err = ops.Authorize(ctx, &row); err != nil {
		return err
	}
	if err = s.checkRevision(ctx, row, ref.Revision); err != nil {
		return err
	}
	if a.available != nil && a.available(ctx, row) != "" {
		return resource.ErrActionUnavailable
	}
	return nil
}
