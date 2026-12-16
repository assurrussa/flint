package laravelmodel

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/modelscope"
	"github.com/assurrussa/flint/resource"
)

type writeAuthorityKey struct{}

func validateResourceConnection[T any](def resource.Definition[T], options Options[T], fields []binding) error {
	switch {
	case options.Connection == nil:
		return nil
	case options.Connection.Pool() == nil:
		return errors.New("resource connection must have an available writer")
	case options.History != nil || options.Import != nil:
		return errors.New("resource connection does not support built-in history or import")
	case def.BulkTrash || def.BulkRestore || len(def.Actions)+len(def.BulkUpdates)+len(def.BatchEdit)+len(options.RecordActions) != 0:
		return errors.New("resource connection does not support actions or batch writes")
	case len(options.RelationManagers)+len(options.Repeaters) != 0:
		return errors.New("resource connection does not support relation managers or repeaters")
	case options.MediaScope != nil:
		return errors.New("resource connection does not support file fields")
	}
	for _, binding := range fields {
		f := binding.field
		if f.Upload != nil || f.UploadProfile != nil || f.ConfigureUpload != nil ||
			f.RichTextImages != nil || f.RichTextUpload != nil || f.RichTextMedia != nil {
			return errors.New("resource connection does not support file fields")
		}
	}
	return nil
}

// Select the business writer without changing the caller's admission or
// permission database for individual resource writes.
func (s *store[T]) writeContext(ctx context.Context) (context.Context, error) {
	conn := s.options.Connection
	if conn == nil {
		return ctx, nil
	}
	caller := db.From(ctx)
	if db.InTransaction(ctx) {
		if conn.Within(ctx) != caller {
			return nil, errors.New("resource connection cannot join a transaction on another database")
		}
		return ctx, nil
	}
	if caller.Pool() != conn.Pool() {
		ctx = context.WithValue(ctx, writeAuthorityKey{}, caller)
	}
	return conn.Context(ctx), nil
}

func writeAuthorityContext(ctx context.Context) context.Context {
	if conn, ok := ctx.Value(writeAuthorityKey{}).(*db.DB); ok {
		return conn.Context(ctx)
	}
	return ctx
}

// UsesSeparateWriter reports whether a resource selected a business pool
// distinct from the panel's. Panel writes cannot join that transaction.
func UsesSeparateWriter(ctx context.Context) bool {
	_, ok := ctx.Value(writeAuthorityKey{}).(*db.DB)
	return ok
}

// Snapshots and membership queries read through the transaction context.
// A custom writer must not route just the parent to a different database.
func (s *store[T]) requiredConnection(ctx context.Context) *db.DB {
	if s.options.Connection == nil && (s.descriptor.Snapshot || len(s.many) != 0 || s.HasSections()) {
		return db.From(ctx)
	}
	return s.options.Connection
}

// Check the declared pool even when another resource owns the operation.
// For example, import and proposal lookups also have to share the caller's
// connection. An old scope must not silently redirect those reads to it.
func (s *store[T]) scopeConnection(ctx context.Context, builder *model.Builder[T]) (*db.DB, error) {
	selected, err := modelscope.Connection(ctx, s.key.field.Column, builder)
	if err != nil {
		return nil, err
	}
	if conn := s.requiredConnection(ctx); conn != nil && selected.Pool() != conn.Pool() {
		return nil, errors.New("resource scope must use the configured database")
	}
	return selected, nil
}

// A scope may choose a tenant connection when no pool was declared.
func (s *store[T]) readScope(ctx context.Context) (*model.Builder[T], error) {
	query := s.scoped(ctx)
	conn := s.requiredConnection(ctx)
	if conn == nil {
		return query, nil
	}
	if _, err := s.scopeConnection(ctx, query); err != nil {
		return nil, err
	}
	// Restore the selected pool's transaction and explicit writer preference
	// even when a legacy scope binds its own handle to the same pool.
	return query.On(conn.Within(ctx)), nil
}

// Native model writes always use the transaction carried by ctx, even when
// a legacy scope pins a different connection. Require the same pool before
// locking or writing and rebind a matching handle to the active transaction.
func (s *store[T]) writeScope(ctx context.Context, op resource.Operation) (*model.Builder[T], error) {
	query := s.scoped(ctx)
	if s.requiredConnection(ctx) == nil && s.customWriter(op) {
		return query, nil
	}
	conn, err := s.scopeConnection(ctx, query)
	if err != nil {
		return nil, err
	}
	tx := db.From(ctx)
	if !db.InTransaction(ctx) || conn.Within(ctx) != tx {
		return nil, errors.New("resource write scope must use the active transaction on the context database connection")
	}
	return query.On(tx), nil
}

func (s *store[T]) customWriter(op resource.Operation) bool {
	switch op {
	case resource.Create:
		return s.options.Create != nil
	case resource.Update:
		return s.options.Update != nil
	case resource.Delete:
		return s.options.Delete != nil
	default:
		return false
	}
}
