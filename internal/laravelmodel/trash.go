package laravelmodel

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/resource"
)

const (
	trashKey        = "deleted"
	deletedAtColumn = "deleted_at"
)

func compileTrash[T any](def resource.Definition[T], options Options[T], columns map[string]binding,
	fields []binding, filters []filterBinding[T], _ binding,
) (binding, error) {
	if !def.SoftDelete {
		switch {
		case def.BulkTrash:
			return binding{}, errors.New("bulk trash requires soft delete")
		case def.BulkRestore:
			return binding{}, errors.New("bulk restore requires soft delete")
		case def.ForceDelete:
			return binding{}, errors.New("force delete requires soft delete")
		case def.BulkForceDelete:
			return binding{}, errors.New("bulk force delete requires soft delete")
		default:
			return binding{}, nil
		}
	}
	if def.BulkForceDelete && !def.ForceDelete {
		return binding{}, errors.New("bulk force delete requires force delete")
	}
	if def.Concurrency.RevisionColumn == "" && !def.Concurrency.Snapshot && !def.Concurrency.LastWriteWins {
		return binding{}, errors.New("soft delete requires an explicit concurrency policy")
	}
	if options.Delete != nil {
		return binding{}, errors.New("soft delete requires no custom delete callback")
	}
	typ := reflect.TypeFor[T]()
	column := columns[deletedAtColumn]
	if column.typ != reflect.TypeFor[*time.Time]() || len(column.index) == 0 || hasPointerStep(typ, column.index) {
		return binding{}, errors.New("soft delete requires a non-pointer-embedded nullable deleted_at timestamp")
	}
	for _, field := range fields {
		if field.field.Column == deletedAtColumn {
			return binding{}, errors.New("soft delete owns the deleted_at column")
		}
	}
	for _, filter := range filters {
		if filter.descriptor.Key == trashKey {
			return binding{}, fmt.Errorf("soft delete reserves filter %q", trashKey)
		}
	}
	return column, nil
}

func (s *store[T]) trashFilter(filters map[string]string) (map[string]string, resource.TrashedMode, error) {
	raw, present := filters[trashKey]
	if !s.descriptor.SoftDelete || !present {
		return filters, resource.TrashedWithout, nil
	}
	remaining := maps.Clone(filters)
	delete(remaining, trashKey)
	normalized := strings.ToLower(strings.TrimSpace(raw))
	switch normalized {
	case "", string(resource.TrashedWithout):
		return remaining, resource.TrashedWithout, nil
	case string(resource.TrashedOnly):
		return remaining, resource.TrashedOnly, nil
	case string(resource.TrashedWith):
		return remaining, resource.TrashedWith, nil
	default:
		deleted, err := strconv.ParseBool(normalized)
		if err != nil {
			return nil, resource.TrashedWithout, resource.ErrInvalidQuery
		}
		if deleted {
			return remaining, resource.TrashedOnly, nil
		}
		return remaining, resource.TrashedWithout, nil
	}
}

func (s *store[T]) trashScope(query *model.Builder[T], trashed bool) *model.Builder[T] {
	if trashed {
		return s.trashModeScope(query, resource.TrashedOnly)
	}
	return s.trashModeScope(query, resource.TrashedWithout)
}

func (s *store[T]) trashModeScope(query *model.Builder[T], mode resource.TrashedMode) *model.Builder[T] {
	if !s.descriptor.SoftDelete {
		return query
	}
	switch mode {
	case resource.TrashedOnly:
		return query.WhereNotNull(deletedAtColumn)
	case resource.TrashedWith:
		return query
	default:
		return query.WhereNull(deletedAtColumn)
	}
}

func (s *store[T]) isTrashed(row T) bool {
	return s.descriptor.SoftDelete && !reflect.ValueOf(row).FieldByIndex(s.deletedAt.index).IsNil()
}

func (s *store[T]) Restore(ctx context.Context, id, revision string) error {
	if !s.descriptor.SoftDelete {
		return resource.ErrForbidden
	}
	return s.transitionTrash(ctx, id, revision, resource.Restore)
}

// RestoreMany validates the complete command before locking any rows. Ordering
// locks consistently reduces deadlocks between overlapping requests.
func (s *store[T]) RestoreMany(ctx context.Context, records []resource.RevisionedID) error {
	if !s.descriptor.BulkRestore {
		return resource.ErrForbidden
	}
	return s.transitionTrashMany(ctx, records, resource.Restore)
}

// TrashMany moves the whole selection to trash, or leaves every row unchanged.
func (s *store[T]) TrashMany(ctx context.Context, records []resource.RevisionedID) error {
	if !s.descriptor.BulkTrash {
		return resource.ErrForbidden
	}
	return s.transitionTrashMany(ctx, records, resource.Delete)
}

// ForceDelete permanently removes a soft-deleted record from trash.
func (s *store[T]) ForceDelete(ctx context.Context, id, revision string) error {
	if !s.descriptor.SoftDelete || !s.descriptor.ForceDelete {
		return resource.ErrForbidden
	}
	return s.transitionForceDelete(ctx, id, revision)
}

// ForceDeleteMany permanently removes a selection of soft-deleted records atomically.
func (s *store[T]) ForceDeleteMany(ctx context.Context, records []resource.RevisionedID) error {
	if !s.descriptor.SoftDelete || !s.descriptor.BulkForceDelete {
		return resource.ErrForbidden
	}
	if s.pagination.Style == datagrid.LoadMore {
		return resource.ErrForbidden
	}
	ordered, err := s.validTrashBatch(records)
	if err != nil {
		return err
	}
	txCtx, err := s.writeContext(ctx)
	if err != nil {
		return err
	}
	return db.Transaction(txCtx, func(ctx context.Context) error {
		group := s.actionPlan(ctx, "", true).group
		var first T
		for i, item := range ordered {
			row, err := s.prepareBatchTrashTransition(ctx, item, resource.ForceDelete)
			if err != nil {
				return err
			}
			if i == 0 {
				first = row
			}
		}
		for i, item := range ordered {
			row := first
			if i > 0 {
				var err error
				row, err = s.prepareBatchTrashTransition(ctx, item, resource.ForceDelete)
				if err != nil {
					return err
				}
			}
			if err := s.writeForceDelete(ctx, row, group); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *store[T]) transitionForceDelete(ctx context.Context, id, expected string) error {
	ctx, err := s.writeContext(ctx)
	if err != nil {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		row, err := s.prepareTrashTransition(ctx, id, expected, resource.ForceDelete)
		if err != nil {
			return err
		}
		return s.writeForceDelete(ctx, row, "")
	})
}

func (s *store[T]) writeForceDelete(ctx context.Context, row T, group string) error {
	entry, err := s.historyBefore(ctx, row, audit.Deleted)
	if err != nil {
		return err
	}
	entry.GroupID = group
	if err := model.Delete(ctx, &row); err != nil {
		return err
	}
	if err := s.notify(ctx, resource.ForceDelete, row); err != nil {
		return err
	}
	if s.historyEnabled(ctx) {
		if err := s.appendHistory(ctx, entry); err != nil {
			return err
		}
	}
	if deletedID, idErr := s.id(reflect.ValueOf(row)); idErr == nil {
		dispatchAfterCommit(ctx, resource.Deleted[T]{
			Resource: s.descriptor.Key, ID: deletedID, Record: row, Soft: false,
		})
	}
	return nil
}

func (s *store[T]) transitionTrashMany(ctx context.Context, records []resource.RevisionedID, operation resource.Operation) error {
	if s.pagination.Style == datagrid.LoadMore {
		return resource.ErrForbidden
	}
	ordered, err := s.validTrashBatch(records)
	if err != nil {
		return err
	}
	txCtx, err := s.writeContext(ctx)
	if err != nil {
		return err
	}
	return db.Transaction(txCtx, func(ctx context.Context) error {
		group := s.actionPlan(ctx, "", true).group
		var first T
		for i, item := range ordered {
			row, err := s.prepareBatchTrashTransition(ctx, item, operation)
			if err != nil {
				return err
			}
			if i == 0 {
				first = row
			}
		}
		for i, item := range ordered {
			row := first
			if i > 0 {
				// A prior model hook can change a later row in this transaction.
				var err error
				row, err = s.prepareBatchTrashTransition(ctx, item, operation)
				if err != nil {
					return err
				}
			}
			if err := s.writeTrashTransition(ctx, row, operation, group); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *store[T]) prepareBatchTrashTransition(
	ctx context.Context, item resource.RevisionedID, operation resource.Operation,
) (T, error) {
	var empty T
	row, err := s.prepareTrashTransition(ctx, item.ID, item.Revision, operation)
	if err != nil {
		return empty, err
	}
	id, err := s.id(reflect.ValueOf(row))
	if err != nil {
		return empty, err
	}
	if id != item.ID { // A case-insensitive collation may otherwise alias a selected row.
		return empty, resource.ErrNotFound
	}
	return row, nil
}

func (s *store[T]) transitionTrash(ctx context.Context, id, expected string, operation resource.Operation) error {
	ctx, err := s.writeContext(ctx)
	if err != nil {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		row, err := s.prepareTrashTransition(ctx, id, expected, operation)
		if err != nil {
			return err
		}
		return s.writeTrashTransition(ctx, row, operation, "")
	})
}

func (s *store[T]) validTrashBatch(records []resource.RevisionedID) ([]resource.RevisionedID, error) {
	if s.descriptor.Versioned {
		return s.validBatch(records)
	}
	if len(records) == 0 || len(records) > datagrid.MaxPageSize {
		return nil, resource.ErrInvalidQuery
	}
	ordered := slices.Clone(records)
	slices.SortFunc(ordered, func(a, b resource.RevisionedID) int { return strings.Compare(a.ID, b.ID) })
	for i, item := range ordered {
		if !s.validBatchID(item.ID) || (i > 0 && ordered[i-1].ID == item.ID) {
			return nil, resource.ErrInvalidQuery
		}
		if s.descriptor.Snapshot {
			if len(item.Revision) != 2*sha256.Size || !validSnapshotEncoding(item.Revision) {
				return nil, resource.ErrInvalidQuery
			}
		} else if item.Revision != "" {
			return nil, resource.ErrInvalidQuery
		}
	}
	return ordered, nil
}

// Both transitions use the same locked, authorized, versioned model update.
// In a batch, validate every row before any write or model event runs.
func (s *store[T]) prepareTrashTransition(ctx context.Context, id, expected string, operation resource.Operation) (T, error) {
	var empty T
	scope, err := s.writeScope(ctx, operation)
	if err != nil {
		return empty, err
	}
	requireTrashed := operation == resource.Restore || operation == resource.ForceDelete
	builder := s.trashScope(scope, requireTrashed)
	if err := s.checkMutationConnection(ctx, builder); err != nil {
		return empty, err
	}
	row, err := s.findOn(ctx, builder, id, true, true)
	if err != nil {
		return empty, err
	}
	if err := s.authorize(ctx, operation, &row); err != nil {
		return empty, err
	}
	if err := s.checkRevision(ctx, row, expected); err != nil {
		return empty, err
	}
	if err := s.checkSnapshot(ctx, row, expected, true); err != nil {
		return empty, err
	}
	if err := s.validateDelete(ctx, operation, row); err != nil {
		return empty, err
	}
	if revision, versioned := s.version(row); versioned && revision == math.MaxInt64 {
		return empty, errors.New("record revision exhausted")
	}
	return row, nil
}

func (s *store[T]) writeTrashTransition(ctx context.Context, row T, operation resource.Operation, group string) error {
	restoring := operation == resource.Restore
	kind := "record.trashed"
	if restoring {
		kind = "record.restored"
	}
	entry, err := s.historyBefore(ctx, row, kind)
	if err != nil {
		return err
	}
	entry.GroupID = group
	revision, versioned := s.version(row)
	values := db.Values{deletedAtColumn: nil}
	if versioned {
		values[s.revision.field.Column] = revision + 1
	}
	if !restoring {
		values[deletedAtColumn] = date.Now(ctx).UTC()
	}
	if err := model.Update(ctx, &row, values); err != nil {
		return err
	}
	if s.isTrashed(row) == restoring {
		return errors.New("model update did not persist the trash transition")
	}
	if versioned {
		actualRevision, _ := s.version(row)
		if actualRevision != revision+1 {
			return errors.New("model update did not persist the trash transition")
		}
	}
	if err := s.notify(ctx, operation, row); err != nil {
		return err
	}
	emitted := row
	if s.historyEnabled(ctx) {
		current, err := s.findRowIn(ctx, entry.RecordID, false, false, !restoring)
		if err != nil {
			return err
		}
		if err := s.checkAccess(ctx, operation, &current); err != nil {
			return err
		}
		if err := s.historyAfter(ctx, current, entry, nil); err != nil {
			return err
		}
		emitted = current
	}
	if recordID, idErr := s.id(reflect.ValueOf(emitted)); idErr == nil {
		if restoring {
			dispatchAfterCommit(ctx, resource.Restored[T]{
				Resource: s.descriptor.Key, ID: recordID, Record: emitted,
			})
		} else {
			dispatchAfterCommit(ctx, resource.Deleted[T]{
				Resource: s.descriptor.Key, ID: recordID, Record: emitted, Soft: true,
			})
		}
	}
	return nil
}

// Model writes use the connection carried by ctx. Reject a scope that routes
// the locked read elsewhere rather than writing to a different tenant database.
func (s *store[T]) checkMutationConnection(ctx context.Context, builder *model.Builder[T]) error {
	conn, err := s.scopeConnection(ctx, builder)
	if err != nil {
		return err
	}
	if conn != db.From(ctx) {
		return errors.New("resource mutation scope must use the context database connection")
	}
	return nil
}
