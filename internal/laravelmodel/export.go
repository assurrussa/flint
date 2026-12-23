package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"reflect"
	"slices"
	"strconv"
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

// ExportSelection narrows an authorized list. Nil slices keep the complete
// list and declared field order. Explicit empty selections are invalid.
type ExportSelection struct {
	RecordIDs []string
	Fields    []string
	// Observe receives each accepted row, including its key even when hidden
	// from the file. It runs inside the cursor and must never issue SQL.
	Observe func(id string, row excel.Row)
}

// exportProjection belongs to one cursor. Its columns may reference the
// immutable registration, and its remaining IDs are consumed as rows arrive.
type exportProjection struct {
	keys      []string
	columns   []binding
	remaining map[string]bool
	observe   func(string, excel.Row)
	schemaFP  resolvedFieldPolicy
}

// ExportOptions declares the allowed projection for one resource's list operation.
type ExportOptions[T any] struct {
	keys         []string
	formats      []excel.Format
	policy       func(context.Context) error
	resolveScope func(context.Context) (string, error)
	columns      []binding
	maxRows      int
	maxBytes     int64
	limitsSet    bool
	queue        bool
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

// AllowQueue enables background exports when the panel installs BackgroundOperations.
// The host's policies and scope must also work outside a browser request.
func (o *ExportOptions[T]) AllowQueue() *ExportOptions[T] {
	o.queue = true
	return o
}

func (s *store[T]) CanQueueExport() bool {
	return s.options.Export != nil && s.options.Export.queue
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

func (s *store[T]) ExportFields() []string {
	if s.options.Export == nil {
		return nil
	}
	return slices.Clone(s.options.Export.keys)
}

// ExportFieldsFor returns the readable export columns available to the caller.
func (s *store[T]) ExportFieldsFor(ctx context.Context) ([]string, error) {
	if s.options.Export == nil {
		return nil, nil
	}
	fp, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return nil, err
	}
	keys, _ := s.exportColumnsFor(fp)
	return slices.Clone(keys), nil
}

func (s *store[T]) exportColumnsFor(fp resolvedFieldPolicy) ([]string, []binding) {
	o := s.options.Export
	if o == nil {
		return nil, nil
	}
	if !fp.restricted {
		return o.keys, o.columns
	}
	keys := make([]string, 0, len(o.keys))
	cols := make([]binding, 0, len(o.columns))
	for i, b := range o.columns {
		if fp.canRead(b.field) {
			keys = append(keys, o.keys[i])
			cols = append(cols, b)
		}
	}
	return keys, cols
}

func (s *store[T]) ExportMaxSelected() int {
	maxRows, _ := s.ExportLimits()
	return min(500, maxRows)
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
		if err := o.policy(ctx); err != nil {
			return scope, err
		}
	}
	fp, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return scope, err
	}
	if keys, _ := s.exportColumnsFor(fp); len(keys) == 0 {
		return scope, resource.ErrForbidden
	}
	return scope, nil
}

func (s *store[T]) exportProjectionFor(ctx context.Context, selection ExportSelection) (exportProjection, error) {
	fp, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return exportProjection{}, err
	}
	allowedKeys, allowedCols := s.exportColumnsFor(fp)
	if len(allowedKeys) == 0 {
		return exportProjection{}, resource.ErrForbidden
	}
	p := exportProjection{keys: allowedKeys, columns: allowedCols, observe: selection.Observe, schemaFP: fp}
	if keys := selection.Fields; keys != nil {
		if len(keys) == 0 || len(keys) > len(allowedKeys) {
			return exportProjection{}, resource.ErrInvalidQuery
		}
		p.keys = slices.Clone(keys)
		p.columns = make([]binding, len(keys))
		for i, key := range keys {
			n := slices.Index(allowedKeys, key)
			if n < 0 || slices.Contains(keys[:i], key) {
				return exportProjection{}, resource.ErrInvalidQuery
			}
			p.columns[i] = allowedCols[n]
		}
	}
	ids := selection.RecordIDs
	if ids == nil {
		return p, nil
	}
	if len(ids) == 0 {
		return exportProjection{}, resource.ErrInvalidQuery
	}
	if len(ids) > s.ExportMaxSelected() {
		return exportProjection{}, ErrExportLimit
	}
	p.remaining = make(map[string]bool, len(ids))
	for _, id := range ids {
		if !s.validBatchID(id) || p.remaining[id] {
			return exportProjection{}, resource.ErrInvalidQuery
		}
		p.remaining[id] = true
	}
	return p, nil
}

// ValidateExport prepares the same authorized query as Export without opening a cursor.
func (s *store[T]) ValidateExport(
	ctx context.Context, q resource.Query, selection ExportSelection, format excel.Format, scope string,
) error {
	_, _, err := s.prepareExport(ctx, q, selection, format, scope)
	return err
}

func (s *store[T]) prepareExport(
	ctx context.Context, q resource.Query, selection ExportSelection, format excel.Format, scope string,
) (*model.Builder[T], exportProjection, error) {
	o := s.options.Export
	if o == nil || !slices.Contains(o.formats, format) {
		return nil, exportProjection{}, resource.ErrInvalidQuery
	}
	projection, err := s.exportProjectionFor(ctx, selection)
	if err != nil {
		return nil, exportProjection{}, err
	}
	builder, err := s.orderedFor(q.Sort, projection.schemaFP, func() (*model.Builder[T], error) {
		return s.exportQueryFor(ctx, q.Filters, scope, projection.schemaFP)
	})
	if err != nil {
		return nil, exportProjection{}, err
	}
	if selection.RecordIDs != nil {
		builder = builder.WhereIn(s.key.field.Column, selection.RecordIDs)
	}
	builder = s.withAggregatesFor(builder, projection.schemaFP)
	return builder, projection, nil
}

// Export consumes the trusted scope returned by AuthorizeExport in this operation.
// A nil destination scans the same rows for verification without encoding a file.
// Output is provisional until the entire write succeeds.
func (s *store[T]) Export(
	ctx context.Context, q resource.Query, selection ExportSelection, format excel.Format, scope string, dst io.Writer, limit int,
) (int, error) {
	maxRows, _ := s.ExportLimits()
	if limit <= 0 || limit > maxRows || (dst == nil && selection.Observe == nil) {
		return 0, resource.ErrInvalidQuery
	}
	builder, projection, err := s.prepareExport(ctx, q, selection, format, scope)
	if err != nil {
		return 0, err
	}
	if s.options.AccessScopes == nil && selection.RecordIDs == nil {
		return s.writeExport(ctx, builder, projection, format, scope, dst, limit)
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
		return s.writeExport(tx, builder.On(db.From(tx)), projection, format, scope, dst, limit)
	}
	// PostgreSQL may reject a route-safe UUID or a Go integer wider than
	// its SQL column. Isolate invalid parameters from the caller's transaction.
	checkIDs := selection.RecordIDs != nil && conn.Dialect() == db.Postgres
	if !checkIDs && (conn.InTransaction() || s.options.AccessScopes == nil) {
		return write(conn.Context(ctx))
	}
	n, err := db.TransactionValue(conn.Context(ctx), write)
	if checkIDs && db.FailureOf(err) == db.InvalidValue {
		return 0, resource.ErrInvalidQuery
	}
	return n, err
}

func (s *store[T]) writeExport(
	ctx context.Context, builder *model.Builder[T], p exportProjection, format excel.Format, scope string, dst io.Writer, limit int,
) (int, error) {
	count := 0
	rows := laravel.Rows(ctx, builder, func(row T) (excel.Row, error) {
		if count >= limit {
			return nil, ErrExportLimit
		}
		record, err := s.exportRow(ctx, row, scope, p)
		if len(record) > 0 {
			count++
		}
		return record, err
	})
	if dst == nil {
		for _, err := range rows {
			if err != nil {
				return 0, err
			}
		}
		return count, ctx.Err()
	}
	if p.remaining != nil {
		// Peek once on the same cursor. An empty explicit selection has no
		// file, even if the headers alone would exceed the byte budget.
		next, stop := iter.Pull2(matchingExportRows(rows))
		defer stop()
		row, err, ok := next()
		if !ok || err != nil {
			return 0, err
		}
		rows = func(yield func(excel.Row, error) bool) {
			for ok && yield(row, err) {
				row, err, ok = next()
			}
		}
	}
	if err := excel.Write(ctx, dst, format, p.keys, rows); err != nil {
		if errors.Is(err, excel.ErrLimit) {
			return 0, ErrExportLimit
		}
		return 0, err
	}
	return count, nil
}

func matchingExportRows(rows iter.Seq2[excel.Row, error]) iter.Seq2[excel.Row, error] {
	return func(yield func(excel.Row, error) bool) {
		for row, err := range rows {
			if len(row) == 0 && err == nil {
				continue
			}
			if !yield(row, err) {
				return
			}
		}
	}
}

func (s *store[T]) exportQueryFor(
	ctx context.Context, filters map[string]string, scope string, fp resolvedFieldPolicy,
) (*model.Builder[T], error) {
	filtered, trashedMode, err := s.trashFilter(filters)
	if err != nil {
		return nil, err
	}
	query, err := s.listQueryForMode(ctx, filtered, trashedMode, fp)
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
	// listQuery already restricts rows to the list policy. Intersect that SQL
	// predicate with the one partition approved for the export.
	predicate, err := s.accessScopePredicate(ctx, []rbac.ScopeRef{ref})
	if err != nil {
		return nil, err
	}
	if predicate == nil {
		return nil, resource.ErrForbidden
	}
	return query.WhereExists(predicate), nil
}

func (s *store[T]) exportRow(ctx context.Context, row T, scope string, p exportProjection) (excel.Row, error) {
	if s.options.AccessScopes != nil {
		actual, err := s.exactScope(ctx, row)
		if err != nil {
			return nil, err
		}
		if actual != scope {
			return nil, resource.ErrForbidden
		}
	}
	rowFP, err := s.recordFieldPolicy(ctx, p.schemaFP, row)
	if err != nil {
		return nil, err
	}
	value := reflect.ValueOf(row)
	var id string
	if p.remaining != nil || p.observe != nil {
		id, err = s.id(value)
		if err != nil {
			return nil, err
		}
	}
	if p.remaining != nil {
		if !p.remaining[id] {
			// The SQL collation may equate different keys. A zero-width
			// projection is never a data row, even without an ID column.
			return excel.Row{}, nil
		}
		delete(p.remaining, id)
	}
	cells, err := s.exportCellsFor(value, p.columns, rowFP)
	if err == nil && p.observe != nil {
		p.observe(id, cells)
	}
	return cells, err
}

func (s *store[T]) exportCellsFor(value reflect.Value, columns []binding, fp resolvedFieldPolicy) (excel.Row, error) {
	cells := make(excel.Row, len(columns))
	for i, b := range columns {
		if !fp.canRead(b.field) {
			continue
		}
		if b.field.Column != "" && b.field.Column == s.key.field.Column {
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
		case reflect.Float32, reflect.Float64:
			cells[i] = strconv.FormatFloat(field.Float(), 'f', -1, field.Type().Bits())
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			cells[i] = field.Uint()
		default:
			cells[i] = field.Int() // compileField permits only signed integer scalars here.
		}
	}
	return cells, nil
}
