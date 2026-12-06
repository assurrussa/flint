package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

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
	fields []binding, filters []filterBinding[T], revision binding,
) (binding, error) {
	if !def.SoftDelete {
		return binding{}, nil
	}
	if revision.typ == nil || options.Delete != nil {
		return binding{}, errors.New("soft delete requires a revision column and no custom delete callback")
	}
	column := columns[deletedAtColumn]
	if column.typ != reflect.TypeFor[*time.Time]() || len(column.index) != 1 {
		return binding{}, errors.New("soft delete requires a directly declared nullable deleted_at timestamp")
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

func (s *store[T]) trashFilter(filters map[string]string) (map[string]string, bool, error) {
	raw, present := filters[trashKey]
	if !s.descriptor.SoftDelete || !present {
		return filters, false, nil
	}
	remaining := maps.Clone(filters)
	delete(remaining, trashKey)
	if raw == "" {
		return remaining, false, nil
	}
	deleted, err := strconv.ParseBool(raw)
	if err != nil {
		return nil, false, resource.ErrInvalidQuery
	}
	return remaining, deleted, nil
}

func (s *store[T]) trashScope(query *model.Builder[T], trashed bool) *model.Builder[T] {
	if !s.descriptor.SoftDelete {
		return query
	}
	if trashed {
		return query.WhereNotNull(deletedAtColumn)
	}
	return query.WhereNull(deletedAtColumn)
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
	if !s.descriptor.BulkRestore || s.pagination.Style == datagrid.LoadMore {
		return resource.ErrForbidden
	}
	if len(records) == 0 || len(records) > datagrid.MaxPageSize {
		return resource.ErrInvalidQuery
	}
	ordered := slices.Clone(records)
	slices.SortFunc(ordered, func(a, b resource.RevisionedID) int { return strings.Compare(a.ID, b.ID) })
	for i, item := range ordered {
		if !s.trashID(item.ID) || !canonicalInt(item.Revision, 64) ||
			(i > 0 && ordered[i-1].ID == item.ID) {
			return resource.ErrInvalidQuery
		}
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		var first T
		for i, item := range ordered {
			row, err := s.prepareBulkRestore(ctx, item)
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
				row, err = s.prepareBulkRestore(ctx, item)
				if err != nil {
					return err
				}
			}
			if err := s.writeTrashTransition(ctx, row, resource.Restore); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *store[T]) prepareBulkRestore(ctx context.Context, item resource.RevisionedID) (T, error) {
	var empty T
	row, err := s.prepareTrashTransition(ctx, item.ID, item.Revision, resource.Restore)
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

func (s *store[T]) trashID(id string) bool {
	if s.key.typ.Kind() == reflect.String {
		return textID.MatchString(id)
	}
	return canonicalInt(id, s.key.typ.Bits())
}

func canonicalInt(raw string, bits int) bool {
	value, err := strconv.ParseInt(raw, 10, bits)
	return err == nil && strconv.FormatInt(value, 10) == raw
}

func (s *store[T]) transitionTrash(ctx context.Context, id, expected string, operation resource.Operation) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		row, err := s.prepareTrashTransition(ctx, id, expected, operation)
		if err != nil {
			return err
		}
		return s.writeTrashTransition(ctx, row, operation)
	})
}

// Both transitions use the same locked, authorized, versioned model update.
// In a batch, validate every row before any write or model event runs.
func (s *store[T]) prepareTrashTransition(ctx context.Context, id, expected string, operation resource.Operation) (T, error) {
	var empty T
	builder := s.trashScope(s.scoped(ctx), operation == resource.Restore)
	if err := s.checkTrashConnection(ctx, builder); err != nil {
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
	if revision, _ := s.version(row); revision == math.MaxInt64 {
		return empty, errors.New("record revision exhausted")
	}
	return row, nil
}

func (s *store[T]) writeTrashTransition(ctx context.Context, row T, operation resource.Operation) error {
	restoring := operation == resource.Restore
	revision, _ := s.version(row)
	values := db.Values{deletedAtColumn: nil, s.revision.field.Column: revision + 1}
	if !restoring {
		values[deletedAtColumn] = date.Now(ctx).UTC()
	}
	if err := model.Update(ctx, &row, values); err != nil {
		return err
	}
	actualRevision, _ := s.version(row)
	if s.isTrashed(row) == restoring || actualRevision != revision+1 {
		return errors.New("model update did not persist the trash transition")
	}
	return s.notify(ctx, operation, row)
}

// Model writes use the connection carried by ctx. Reject a scope that routes
// the locked read elsewhere rather than writing to a different tenant database.
func (s *store[T]) checkTrashConnection(ctx context.Context, builder *model.Builder[T]) error {
	key := s.key.field.Column
	var target *db.DB
	probe := model.Query[T]().Select(key).WhereGroupOn(func(conn *db.DB, group *db.Query) *db.Query {
		target = conn
		return group
	})
	if _, _, err := builder.WhereIn(key, probe).ToSQL(ctx); err != nil {
		return err
	}
	if target == nil || target != db.From(ctx) {
		return errors.New("soft delete scope must use the context database connection")
	}
	return nil
}
