package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/recordupdate"
	"github.com/assurrussa/flint/resource"
)

func compileActions[T any](actions []resource.Action[T], versioned, customWriter bool) ([]resource.Action[T], error) {
	if len(actions) != 0 && (!versioned || customWriter) {
		return nil, errors.New("row actions require a versioned resource using the native model writer")
	}
	result := slices.Clone(actions)
	keys := make(map[string]bool, len(result))
	for i, action := range result {
		if !resourceKey.MatchString(action.Key) || keys[action.Key] || strings.TrimSpace(action.Label) == "" ||
			action.Authorize == nil || action.Changes == nil {
			return nil, fmt.Errorf("invalid row action %q", action.Key)
		}
		keys[action.Key] = true
		result[i].Labels = maps.Clone(action.Labels)
	}
	return result, nil
}

func (s *store[T]) HasActions() bool { return len(s.actions) != 0 || len(s.recordActions) != 0 }

func (s *store[T]) availableActions(ctx context.Context, row T) ([]resource.AvailableAction, error) {
	var allowed []resource.AvailableAction
	for _, action := range s.actions {
		if err := action.Authorize(ctx, row); err != nil {
			if failure := displayPolicyError(err); failure != nil {
				return nil, failure
			}
			continue
		}
		allowed = append(allowed, resource.AvailableAction{
			Key: action.Key, Label: action.Label, Labels: maps.Clone(action.Labels), Tooltip: action.Tooltip,
		})
	}
	return allowed, nil
}

func (s *store[T]) RunAction(ctx context.Context, id, key, revision string) (bool, error) {
	if s.recordAction(key) != nil {
		outcome, err := s.ExecuteAction(ctx, ActionRequest{
			Key: key, Records: []resource.RevisionedID{{ID: id, Revision: revision}},
		})
		return outcome.Changed > 0, err
	}
	out, err := s.runLegacyAction(ctx, id, key, revision)
	return out.Changed, err
}

func (s *store[T]) runLegacyAction(ctx context.Context, id, key, revision string) (resource.UpdateOutcome, error) {
	if err := s.Authorize(ctx, resource.List); err != nil {
		return resource.UpdateOutcome{}, err
	}
	index := slices.IndexFunc(s.actions, func(a resource.Action[T]) bool { return a.Key == key })
	if index < 0 {
		return resource.UpdateOutcome{}, resource.ErrNotFound
	}
	action := s.actions[index]
	plan := s.actionPlan(ctx, key, false)
	plan.recordAction = key
	ops := s.operationsFor(resource.Mutation{}, plan)
	ops.Lock = s.lockBulkUpdate
	ops.Authorize = func(ctx context.Context, row *T) error {
		if err := s.authorize(ctx, resource.Update, row); err != nil {
			return err
		}
		return action.Authorize(writeAuthorityContext(ctx), *row)
	}
	txCtx, err := s.writeContext(ctx)
	if err != nil {
		return resource.UpdateOutcome{}, err
	}
	return db.TransactionValue(txCtx, func(tx context.Context) (resource.UpdateOutcome, error) {
		return recordupdate.Run(tx, ops, id, revision, func(row T) (map[string]any, error) {
			values, err := action.Changes(tx, row)
			if err != nil {
				return nil, err
			}
			changes, err := validateValues(s.fields, resource.Update, values, binding.decodeValue)
			if err != nil {
				return nil, err
			}
			return changes, s.validateRelations(tx, changes)
		})
	})
}
