package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"

	excel "github.com/assurrussa/laravel-go-excel"
	"github.com/assurrussa/laravel-go-excel/laravel"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

// ErrExportLimit indicates that the result cannot fit a synchronous export.
var ErrExportLimit = errors.New("flint: export limit exceeded")

// ExportOptions selects a fixed projection for one resource's list operation.
type ExportOptions[T any] struct {
	keys         []string
	formats      []excel.Format
	policy       func(context.Context) error
	resolveScope func(context.Context) (string, error)
	columns      []binding
	maxRows      int
	maxBytes     int64
	limitsSet    bool
}

// Fields declares the readable list fields in file order.
func (o *ExportOptions[T]) Fields(keys ...string) *ExportOptions[T] {
	o.keys = slices.Clone(keys)
	return o
}

// Formats declares the downloads available for this resource.
func (o *ExportOptions[T]) Formats(formats ...excel.Format) *ExportOptions[T] {
	o.formats = slices.Clone(formats)
	return o
}

// Authorize adds a host policy. This policy is required when Access is absent.
func (o *ExportOptions[T]) Authorize(policy func(context.Context) error) *ExportOptions[T] {
	o.policy = policy
	return o
}

// Scope selects one trusted kind/id partition for a resource using AccessScopes.
// The partition must be available before the query, even for an empty result.
// AccessScopes must resolve each row in memory while its cursor is open.
func (o *ExportOptions[T]) Scope(resolve func(context.Context) (string, error)) *ExportOptions[T] {
	o.resolveScope = resolve
	return o
}

// Limits sets the maximum number of data rows and file bytes. Both must be positive.
func (o *ExportOptions[T]) Limits(rows int, bytes int64) *ExportOptions[T] {
	o.maxRows, o.maxBytes, o.limitsSet = rows, bytes, true
	return o
}

func (s *store[T]) bindExport() error {
	if s.options.Export == nil {
		return nil
	}
	o := *s.options.Export
	if len(o.keys) == 0 || len(o.formats) == 0 {
		return errors.New("export requires fields and formats")
	}
	if (o.resolveScope != nil) != (s.options.AccessScopes != nil) {
		return errors.New("export scope must be declared together with the resource scope adapters")
	}
	if !o.limitsSet {
		o.maxRows, o.maxBytes = 100_000, 32<<20
	}
	if o.maxRows <= 0 || o.maxBytes <= 0 {
		return errors.New("export limits must be positive")
	}
	for i, format := range o.formats {
		if format != excel.CSV && format != excel.XLSX || slices.Contains(o.formats[:i], format) {
			return fmt.Errorf("unsupported or duplicate export format %q", format)
		}
	}
	o.columns = make([]binding, len(o.keys))
	for i, key := range o.keys {
		n := slices.IndexFunc(s.fields, func(b binding) bool { return b.field.Key == key })
		if n < 0 || slices.Contains(o.keys[:i], key) {
			return fmt.Errorf("unknown or duplicate export field %q", key)
		}
		b := s.fields[n]
		if !b.readablePrimitive() || b.field.HideOnIndex || b.field.Kind == resource.MultiSelect {
			return fmt.Errorf("unsupported export field %q", key)
		}
		o.columns[i] = b
	}
	o.keys = slices.Clone(o.keys)
	o.formats = slices.Clone(o.formats)
	s.options.Export = &o
	return nil
}

func (s *store[T]) ExportFormats() []excel.Format {
	if s.options.Export == nil {
		return nil
	}
	return slices.Clone(s.options.Export.formats)
}

func (s *store[T]) ExportLimits() (int, int64) {
	if s.options.Export == nil {
		return 0, 0
	}
	return s.options.Export.maxRows, s.options.Export.maxBytes
}

func exportScope(scope string) (rbac.ScopeRef, error) {
	kind, id, ok := strings.Cut(scope, "/")
	ref := rbac.ScopeRef{Kind: kind, ID: id}
	if !ok || ref.Global() || !ref.Valid() {
		return rbac.ScopeRef{}, resource.ErrForbidden
	}
	return ref, nil
}

// AuthorizeExport checks List and Export against the same operation decision.
// A grant in another partition cannot authorize this download.
func (s *store[T]) AuthorizeExport(ctx context.Context) (string, error) {
	o := s.options.Export
	if o == nil || !accesscheck.AllowsMutation(ctx) {
		return "", resource.ErrForbidden
	}
	if err := s.Authorize(ctx, resource.List); err != nil {
		return "", err
	}
	var (
		scope string
		refs  []rbac.ScopeRef
	)
	if o.resolveScope != nil {
		resolved, err := o.resolveScope(ctx)
		if err != nil {
			return "", err
		}
		ref, err := exportScope(resolved)
		if err != nil {
			return "", err
		}
		scope, refs = resolved, []rbac.ScopeRef{ref}
	}
	if decision := accesscheck.From(ctx); decision != nil {
		for _, op := range []resource.Operation{resource.List, resource.Export} {
			if err := decision.Check(ctx, s.permissionKey(op), refs...); err != nil {
				return scope, err
			}
		}
	} else if o.policy == nil {
		return scope, resource.ErrForbidden
	}
	if err := s.options.Authorize(ctx, resource.Export, nil); err != nil {
		return scope, err
	}
	if o.policy != nil {
		return scope, o.policy(ctx)
	}
	return scope, nil
}

// Export consumes the trusted scope returned by AuthorizeExport in this operation.
// Output is provisional until the entire write succeeds.
func (s *store[T]) Export(
	ctx context.Context, q resource.Query, format excel.Format, scope string, dst io.Writer, limit int,
) (int, error) {
	o := s.options.Export
	if o == nil || !slices.Contains(o.formats, format) || limit <= 0 || limit > o.maxRows {
		return 0, resource.ErrInvalidQuery
	}
	builder, err := s.ordered(q.Sort, func() (*model.Builder[T], error) {
		return s.exportQuery(ctx, q.Filters, scope)
	})
	if err != nil {
		return 0, err
	}
	if s.options.AccessScopes == nil {
		return s.writeExport(ctx, builder, format, scope, dst, limit)
	}
	// Scope may pin a tenant connection with On. Bind both the cursor and
	// AccessScopes to its transaction so nested SQL fails with db.ErrCursorOpen
	// instead of waiting for another connection from an exhausted pool.
	conn, err := s.scopeConnection(ctx, builder)
	if err != nil {
		return 0, err
	}
	conn = conn.Within(ctx)
	write := func(tx context.Context) (int, error) {
		return s.writeExport(tx, builder.On(db.From(tx)), format, scope, dst, limit)
	}
	if conn.InTransaction() {
		return write(conn.Context(ctx))
	}
	return db.TransactionValue(conn.Context(ctx), write)
}

func (s *store[T]) writeExport(
	ctx context.Context, builder *model.Builder[T], format excel.Format, scope string, dst io.Writer, limit int,
) (int, error) {
	count := 0
	rows := laravel.Rows(ctx, builder, func(row T) (excel.Row, error) {
		if count >= limit {
			return nil, ErrExportLimit
		}
		record, err := s.exportRow(ctx, row, scope)
		if err != nil {
			return nil, err
		}
		count++
		return record, nil
	})
	if err := excel.Write(ctx, dst, format, s.options.Export.keys, rows); err != nil {
		if errors.Is(err, excel.ErrLimit) {
			return 0, ErrExportLimit
		}
		return 0, err
	}
	return count, nil
}

func (s *store[T]) exportQuery(ctx context.Context, filters map[string]string, scope string) (*model.Builder[T], error) {
	filtered, trashed, err := s.trashFilter(filters)
	if err != nil {
		return nil, err
	}
	query, err := s.filter(ctx, filtered, trashed)
	if err != nil {
		return nil, err
	}
	if s.options.AccessScopeQuery == nil {
		if scope != "" {
			return nil, resource.ErrForbidden
		}
		return query, nil
	}
	ref, err := exportScope(scope)
	if err != nil {
		return nil, err
	}
	// s.filter already restricts rows to the list policy. Intersect that SQL
	// predicate with the one partition approved for the export.
	predicate, err := s.options.AccessScopeQuery(ctx, []rbac.ScopeRef{ref})
	if err != nil {
		return nil, err
	}
	if predicate == nil {
		return nil, resource.ErrForbidden
	}
	return query.WhereExists(predicate), nil
}

func (s *store[T]) exportRow(ctx context.Context, row T, scope string) (excel.Row, error) {
	if s.options.AccessScopes != nil {
		actual, err := s.exactScope(ctx, row)
		if err != nil {
			return nil, err
		}
		if actual != scope {
			return nil, resource.ErrForbidden
		}
	}
	value := reflect.ValueOf(row)
	cells := make(excel.Row, len(s.options.Export.columns))
	for i, b := range s.options.Export.columns {
		if b.field.Column == s.key.field.Column {
			id, err := s.id(value)
			if err != nil {
				return nil, err
			}
			cells[i] = id
			continue
		}
		field, err := value.FieldByIndexErr(b.index)
		if err != nil {
			continue // A nil embedded pointer has no value.
		}
		field = reflect.Indirect(field)
		if !field.IsValid() {
			continue
		}
		switch field.Kind() {
		case reflect.String:
			cells[i] = field.String()
		case reflect.Bool:
			cells[i] = field.Bool()
		default:
			cells[i] = field.Int() // compileField permits only signed integer scalars here.
		}
	}
	return cells, nil
}
