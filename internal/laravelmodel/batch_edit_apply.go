package laravelmodel

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/batchconfirm"
	"github.com/assurrussa/flint/internal/recordupdate"
	"github.com/assurrussa/flint/resource"
)

// ApplyBatchEdit verifies confirmation, locks all targeted rows in deterministic ID order inside
// one database transaction, re-checks authorization, revisions, and validation per row, and
// commits all updates atomically. Any error rolls back the entire batch.
func (s *store[T]) ApplyBatchEdit(
	ctx context.Context, records []resource.BatchEditRecordInput, confirmation string,
) (resource.BatchEditApplyResult, error) {
	if !accesscheck.AllowsMutation(ctx) {
		return resource.BatchEditApplyResult{}, resource.ErrForbidden
	}
	if err := s.Authorize(ctx, resource.List); err != nil {
		return resource.BatchEditApplyResult{}, err
	}
	schemaFP, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return resource.BatchEditApplyResult{}, err
	}
	if _, err := s.validateBatchEditInputFor(records, schemaFP); err != nil {
		return resource.BatchEditApplyResult{}, err
	}
	verified, err := batchconfirm.Verify(ctx, s.descriptor.Key, confirmation)
	if err != nil {
		return resource.BatchEditApplyResult{}, resource.ErrInvalidConfirmation
	}

	ordered := slices.Clone(records)
	slices.SortFunc(ordered, func(a, b resource.BatchEditRecordInput) int {
		return strings.Compare(a.ID, b.ID)
	})

	txCtx, err := s.writeContext(ctx)
	if err != nil {
		return resource.BatchEditApplyResult{}, err
	}
	return db.TransactionValue(txCtx, func(tx context.Context) (resource.BatchEditApplyResult, error) {
		return s.applyBatchEditTx(tx, ordered, verified)
	})
}

func (s *store[T]) applyBatchEditTx(
	tx context.Context, ordered []resource.BatchEditRecordInput, verified batchconfirm.Verified,
) (resource.BatchEditApplyResult, error) {
	// Step 1: Lock every row in sorted ID order to prevent cross-batch deadlocks.
	loaded := make(map[string]T, len(ordered))
	for _, rec := range ordered {
		row, err := s.lockBulkUpdate(tx, rec.ID)
		if err != nil {
			return resource.BatchEditApplyResult{}, err
		}
		loaded[rec.ID] = row
	}

	// Step 2: Preflight authorization, revisions, decoding, and model validation across all locked rows.
	schemaFP, err := s.schemaFieldPolicy(tx)
	if err != nil {
		return resource.BatchEditApplyResult{}, err
	}
	if _, err := s.validateBatchEditInputFor(ordered, schemaFP); err != nil {
		return resource.BatchEditApplyResult{}, err
	}
	evaluated, _, err := s.evaluateBatchRows(tx, ordered, loaded, schemaFP)
	if err != nil {
		return resource.BatchEditApplyResult{}, err
	}
	plans := make([]batchconfirm.RowPlan, 0, len(evaluated))
	for _, item := range evaluated {
		plans = append(plans, item.plan)
	}
	if !verified.MatchesPlan(plans) {
		return resource.BatchEditApplyResult{}, resource.ErrInvalidConfirmation
	}

	// Step 3: Apply each changed row via recordupdate.Run, re-verifying under lock because
	// a preceding row's AfterWrite hook may mutate a subsequent row in the same transaction.
	var writtenRow T
	plan := s.batchPlan(tx, "batch_edit")
	plan.onWritten = func(row T) { writtenRow = row }
	ops := s.batchEditOperations(plan)

	revisions := make(map[string]string, len(evaluated))
	updatedIDs := make([]string, 0, len(evaluated))
	updatedRecords := make([]T, 0, len(evaluated))

	for _, item := range evaluated {
		validate := func(T) (map[string]any, error) {
			return maps.Clone(item.changes), nil
		}
		outcome, err := recordupdate.Run(tx, ops, item.input.ID, item.input.Revision, validate)
		if err != nil {
			return resource.BatchEditApplyResult{}, s.wrapBatchRowError(tx, item.input.ID, err)
		}
		if outcome.Changed {
			updatedIDs = append(updatedIDs, item.input.ID)
			updatedRecords = append(updatedRecords, writtenRow)
			if outcome.Record.Revision != "" {
				revisions[item.input.ID] = outcome.Record.Revision
			}
		}
	}

	if err := s.flushHistory(tx, plan.history); err != nil {
		return resource.BatchEditApplyResult{}, err
	}
	if len(updatedIDs) > 0 {
		dispatchAfterCommit(tx, resource.BatchEdited[T]{
			Resource:  s.descriptor.Key,
			IDs:       slices.Clone(updatedIDs),
			Revisions: maps.Clone(revisions),
			Records:   slices.Clone(updatedRecords),
		})
	}
	return resource.BatchEditApplyResult{
		Updated:   len(updatedIDs),
		Revisions: revisions,
	}, nil
}

func (s *store[T]) batchEditOperations(plan writePlan[T]) recordupdate.Store[T] {
	ops := s.operationsFor(resource.Mutation{}, plan)
	ops.Lock = s.lockBulkUpdate
	ops.Project = s.project
	ops.Prepare = func(ctx context.Context, row T, changes map[string]any) (func(context.Context, T) error, error) {
		_, err := s.evaluateUpdateCandidate(ctx, row, changes, candidateOptions[T]{
			Fields:        s.batchEdit,
			SkipUnchanged: true,
			IsPatch:       true,
		})
		return nil, err
	}
	return ops
}

func (s *store[T]) wrapBatchRowError(tx context.Context, id string, err error) error {
	var conflict *resource.ConflictError
	if errors.As(err, &conflict) {
		fresh, lockErr := s.lockBulkUpdate(tx, id)
		if lockErr == nil {
			rev, _ := s.version(fresh)
			fp, fpErr := s.effectiveFieldPolicy(tx, &fresh)
			if fpErr != nil {
				return fpErr
			}
			return &resource.BatchEditConflictError{
				Conflicts: []resource.BatchEditConflict{{
					ID:       id,
					Revision: strconv.FormatInt(rev, 10),
					Values:   s.batchEditValuesFor(fresh, fp),
				}},
			}
		}
		return &resource.BatchEditConflictError{
			Conflicts: []resource.BatchEditConflict{{
				ID:       id,
				Revision: conflict.Current.Revision,
				Values:   conflict.Current.Values,
			}},
		}
	}
	var ve *resource.ValidationError
	if errors.As(err, &ve) {
		rows := map[string]map[string]string{id: maps.Clone(ve.Fields)}
		var codes map[string]map[string]string
		var coded interface{ FieldErrorCodes() map[string]string }
		if errors.As(err, &coded) {
			if fieldCodes := coded.FieldErrorCodes(); len(fieldCodes) > 0 {
				codes = map[string]map[string]string{id: maps.Clone(fieldCodes)}
			}
		}
		return &resource.BatchEditValidationError{Rows: rows, Codes: codes}
	}
	return err
}
