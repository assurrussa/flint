package laravelmodel

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/model"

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
	case def.SoftDelete || def.BulkTrash || def.BulkRestore || options.Delete != nil:
		return errors.New("resource connection does not support delete or restore")
	case len(def.Actions)+len(def.BulkUpdates)+len(options.RecordActions) != 0:
		return errors.New("resource connection does not support actions or batch writes")
	case len(options.Relations)+len(options.RelationManagers)+len(options.Repeaters)+len(options.Reactive) != 0:
		return errors.New("resource connection does not support relation or reactive writes")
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
// permission database. Only ordinary create and update can opt in.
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

// A host may still call On with its read connection. Laravel's Builder.On
// replaces the ambient connection, so rebind a matching pool to its active
// transaction after rejecting any route to a different database.
func (s *store[T]) writeScope(ctx context.Context) (*model.Builder[T], error) {
	query := s.scoped(ctx)
	if s.options.Connection == nil {
		return query, nil
	}
	conn, err := s.scopeConnection(ctx, query)
	if err != nil {
		return nil, err
	}
	tx := db.From(ctx)
	if !db.InTransaction(ctx) || conn.Within(ctx) != tx {
		return nil, errors.New("resource write scope must use the configured database transaction")
	}
	return query.On(tx), nil
}
