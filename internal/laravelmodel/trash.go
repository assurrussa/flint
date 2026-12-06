package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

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

// Both transitions are versioned updates. They never call the model's physical
// delete method; Laravel's ordinary Updating and Updated lifecycle applies.
func (s *store[T]) transitionTrash(ctx context.Context, id, expected string, operation resource.Operation) error {
	restoring := operation == resource.Restore
	return db.Transaction(ctx, func(ctx context.Context) error {
		builder := s.trashScope(s.scoped(ctx), restoring)
		if err := s.checkTrashConnection(ctx, builder); err != nil {
			return err
		}
		row, err := s.findOn(ctx, builder, id, true, true)
		if err != nil {
			return err
		}
		if err := s.authorize(ctx, operation, &row); err != nil {
			return err
		}
		if err := s.checkRevision(ctx, row, expected); err != nil {
			return err
		}
		revision, _ := s.version(row)
		if revision == math.MaxInt64 {
			return errors.New("record revision exhausted")
		}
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
	})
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
