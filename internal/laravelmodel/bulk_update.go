package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/internal/recordupdate"
	"github.com/assurrussa/flint/resource"
)

func compileBulkUpdates(in []resource.BulkUpdate, fields []binding, versioned, customWriter bool) ([]resource.BulkUpdate, error) {
	if len(in) != 0 && (!versioned || customWriter) {
		return nil, errors.New("bulk updates require a versioned resource using the native model writer")
	}
	result := make([]resource.BulkUpdate, 0, len(in))
	keys := make(map[string]bool, len(in))
	for _, update := range in {
		if !resourceKey.MatchString(update.Key) || keys[update.Key] ||
			strings.TrimSpace(update.Label) == "" || len(update.Values) == 0 {
			return nil, fmt.Errorf("invalid bulk update %q", update.Key)
		}
		if _, err := validateValues(fields, resource.Update, update.Values, binding.decodeValue); err != nil {
			return nil, fmt.Errorf("invalid values for bulk update %q: %w", update.Key, err)
		}
		keys[update.Key] = true
		update.Values, update.Labels = maps.Clone(update.Values), maps.Clone(update.Labels)
		result = append(result, update)
	}
	return result, nil
}

func (s *store[T]) BulkUpdates() []resource.BulkUpdate {
	if s.pagination.Style == datagrid.LoadMore {
		return nil
	}
	return s.bulkUpdates
}

// BulkUpdatesFor returns the declared bulk updates whose target fields are all writable by the caller.
func (s *store[T]) BulkUpdatesFor(ctx context.Context) ([]resource.BulkUpdate, error) {
	updates := s.BulkUpdates()
	if len(updates) == 0 || !s.HasFieldPolicy() {
		return updates, nil
	}
	fp, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]resource.BulkUpdate, 0, len(updates))
	for _, u := range updates {
		if s.bulkUpdateAllowed(u, fp) {
			out = append(out, u)
		}
	}
	return out, nil
}

func (s *store[T]) bulkUpdateAllowed(u resource.BulkUpdate, fp resolvedFieldPolicy) bool {
	if !fp.restricted {
		return true
	}
	for key := range u.Values {
		f, ok := s.fieldByKey(key)
		if !ok || !fp.canUpdate(f) {
			return false
		}
	}
	return true
}

func (s *store[T]) UpdateMany(ctx context.Context, action string, records []resource.RevisionedID) error {
	updates := s.BulkUpdates()
	index := slices.IndexFunc(updates, func(update resource.BulkUpdate) bool { return update.Key == action })
	if index < 0 {
		return resource.ErrForbidden
	}
	ordered, err := s.validBatch(records)
	if err != nil {
		return err
	}
	schemaFP, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return err
	}
	if !s.bulkUpdateAllowed(updates[index], schemaFP) {
		return resource.ErrForbidden
	}
	validate := func(row T) (map[string]any, error) {
		fp, err := s.recordFieldPolicy(ctx, schemaFP, row)
		if err != nil {
			return nil, err
		}
		if !s.bulkUpdateAllowed(updates[index], fp) {
			return nil, resource.ErrForbidden
		}
		return validateValuesFor(s.fields, resource.Update, updates[index].Values, binding.decodeValue, fp)
	}
	txCtx, err := s.writeContext(ctx)
	if err != nil {
		return err
	}
	return db.Transaction(txCtx, func(tx context.Context) error {
		plan := s.batchPlan(tx, action)
		ops := s.operationsFor(resource.Mutation{}, plan)
		ops.Lock = s.lockBulkUpdate
		for _, item := range ordered {
			if err := s.preflightBulkUpdate(tx, item, updates[index], schemaFP); err != nil {
				return err
			}
		}
		for _, item := range ordered {
			// A preceding hook may have changed a later row. Run the ordinary
			// checks again immediately before updating it.
			if _, err := recordupdate.Run(tx, ops, item.ID, item.Revision, validate); err != nil {
				return err
			}
		}
		return s.flushHistory(tx, plan.history)
	})
}

func (s *store[T]) preflightBulkUpdate(
	ctx context.Context, item resource.RevisionedID, update resource.BulkUpdate, schemaFP resolvedFieldPolicy,
) error {
	row, err := s.lockBulkUpdate(ctx, item.ID)
	if err != nil {
		return err
	}
	if err := s.authorize(ctx, resource.Update, &row); err != nil {
		return err
	}
	fp, err := s.recordFieldPolicy(ctx, schemaFP, row)
	if err != nil {
		return err
	}
	if !s.bulkUpdateAllowed(update, fp) {
		return resource.ErrForbidden
	}
	return s.checkRevision(ctx, row, item.Revision)
}

func (s *store[T]) lockBulkUpdate(ctx context.Context, id string) (T, error) {
	var empty T
	query, err := s.mutationScope(ctx)
	if err != nil {
		return empty, err
	}
	row, err := s.findOn(ctx, s.trashScope(query, false), id, true, true)
	if err != nil {
		return empty, err
	}
	actual, err := s.id(reflect.ValueOf(row))
	if err != nil {
		return empty, err
	}
	if actual != id {
		return empty, resource.ErrNotFound
	}
	return row, nil
}

func (s *store[T]) validBatch(records []resource.RevisionedID) ([]resource.RevisionedID, error) {
	if len(records) == 0 || len(records) > datagrid.MaxPageSize {
		return nil, resource.ErrInvalidQuery
	}
	ordered := slices.Clone(records)
	slices.SortFunc(ordered, func(a, b resource.RevisionedID) int { return strings.Compare(a.ID, b.ID) })
	for i, item := range ordered {
		if !s.validBatchID(item.ID) || strings.HasPrefix(item.Revision, "-") || !canonicalInt(item.Revision, 64) ||
			(i > 0 && ordered[i-1].ID == item.ID) {
			return nil, resource.ErrInvalidQuery
		}
	}
	return ordered, nil
}

func (s *store[T]) validBatchID(id string) bool {
	if s.key.typ.Kind() == reflect.String {
		return textID.MatchString(id)
	}
	return canonicalInt(id, s.key.typ.Bits())
}

func canonicalInt(raw string, bits int) bool {
	value, err := strconv.ParseInt(raw, 10, bits)
	return err == nil && strconv.FormatInt(value, 10) == raw
}
