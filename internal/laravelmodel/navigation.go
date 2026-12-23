package laravelmodel

import (
	"context"
	"encoding/json"
	"reflect"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

// NavigationRecords uses the list's policy, host scope, search bindings and
// projected display values. An explicit ID request must never become a search.
func NavigationRecords(ctx context.Context, source Compiled, term string, ids []string) ([]resource.Record, error) {
	reader, ok := source.(interface {
		navigationRecords(ctx context.Context, term string, ids []string) ([]resource.Record, error)
	})
	if !ok {
		return nil, resource.ErrInvalidQuery
	}
	return reader.navigationRecords(ctx, term, ids)
}

func (s *store[T]) navigationRecords(ctx context.Context, term string, ids []string) ([]resource.Record, error) {
	rows, err := s.navigationRows(ctx, term, ids)
	if err != nil {
		return nil, err
	}
	return s.records(ctx, rows)
}

func (s *store[T]) navigationRows(ctx context.Context, term string, ids []string) ([]T, error) {
	if err := s.Authorize(ctx, resource.List); err != nil {
		return nil, err
	}
	fp, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return nil, err
	}
	filters := map[string]string{}
	limit := len(ids)
	// Detail links and recent records identify rows directly. Reapplying the
	// default list here would hide records found with an explicit filter.
	source := s.filterFor
	if ids == nil {
		source = s.listQueryFor
		searchFB, hasSearch := s.filterBindingByKey(resource.Search)
		if term == "" || !hasSearch || searchFB.descriptor.Kind != resource.Search ||
			(fp.restricted && !s.filterAllowed(searchFB, nil, fp)) {
			return nil, nil
		}
		filters[resource.Search] = term
		limit = 5
	} else {
		if limit < 1 || limit > 15 {
			return nil, resource.ErrInvalidQuery
		}
		for _, id := range ids {
			if !s.validBatchID(id) {
				return nil, resource.ErrInvalidQuery
			}
		}
	}
	q, err := source(ctx, filters, false, fp)
	if err != nil {
		return nil, err
	}
	if ids != nil {
		q = q.WhereIn(s.key.field.Column, ids)
	}
	q, err = s.withRelationsFor(ctx, q, fp)
	if err != nil {
		return nil, err
	}
	q = q.OrderBy(s.key.field.Column).Limit(limit)
	if ids != nil {
		return s.rowsByID(ctx, q)
	}
	return q.Get(ctx)
}

// A route-safe string may still be invalid for a PostgreSQL UUID column.
// Use the scoped connection and isolate the lookup from the caller's transaction.
func (s *store[T]) rowsByID(ctx context.Context, q *model.Builder[T]) ([]T, error) {
	if s.key.typ.Kind() != reflect.String {
		return q.Get(ctx)
	}
	conn, err := s.scopeConnection(ctx, q)
	if err != nil {
		return nil, err
	}
	if conn.Dialect() != db.Postgres {
		return q.Get(ctx)
	}
	var rows []T
	if conn.InTransaction() {
		rows, err = db.TransactionValue(conn.Context(ctx), func(tx context.Context) ([]T, error) {
			return q.On(db.From(tx)).Get(tx)
		})
	} else {
		rows, err = q.Get(ctx)
	}
	if db.FailureOf(err) == db.InvalidValue {
		return nil, resource.ErrInvalidQuery
	}
	return rows, err
}

// detailRow checks the exact key even on case-insensitive databases, then
// verifies the resolved row scopes before any display callbacks run.
func (s *store[T]) detailRow(ctx context.Context, id string) (*T, error) {
	rows, err := s.navigationRows(ctx, "", []string{id})
	if err != nil {
		return nil, err
	}
	return s.resolvedRow(ctx, rows, id)
}

func (s *store[T]) resolvedRow(ctx context.Context, rows []T, id string) (*T, error) {
	if len(rows) != 1 {
		return nil, resource.ErrNotFound
	}
	actual, err := s.id(reflect.ValueOf(rows[0]))
	if err != nil {
		return nil, err
	}
	if actual != id {
		return nil, resource.ErrNotFound
	}
	if err := s.checkVisibility(ctx, &rows[0]); err != nil {
		return nil, err
	}
	if err := s.authorize(ctx, resource.List, &rows[0]); err != nil {
		return nil, err
	}
	return &rows[0], nil
}

// FocusedRecord supplies the web index with its normal per-row controls.
func (s *store[T]) FocusedRecord(ctx context.Context, id string) (resource.Record, error) {
	row, err := s.detailRow(ctx, id)
	if err != nil {
		return resource.Record{}, err
	}
	record, err := s.listRecord(ctx, *row)
	if err != nil {
		return resource.Record{}, err
	}
	record.RichTextDocs = s.richTextDocsFor(ctx, *row)
	return record, nil
}

func (s *store[T]) richTextDocsFor(ctx context.Context, row T) map[string]string {
	fp, err := s.effectiveFieldPolicy(ctx, &row)
	if err != nil {
		return nil
	}
	rv := reflect.ValueOf(row)
	var docs map[string]string
	for _, field := range s.fields {
		if field.field.Kind != resource.RichText || field.field.HideOnDetail || !fp.canRead(field.field) {
			continue
		}
		fv, err := rv.FieldByIndexErr(field.index)
		if err != nil {
			continue
		}
		fv = reflect.Indirect(fv)
		if !fv.IsValid() || fv.Kind() != reflect.String {
			continue
		}
		canonical, _, err := canonicalRichText(fv.String())
		if err != nil {
			continue
		}
		if docs == nil {
			docs = make(map[string]string)
		}
		docs[field.field.Key] = canonical
	}
	return docs
}

// ReadRecord shares the web projection without evaluating mutation policies
// or exposing browser controls, inline values, or private storage keys.
func (s *store[T]) ReadRecord(ctx context.Context, id string) (resource.RecordDetail, error) {
	row, err := s.detailRow(ctx, id)
	if err != nil {
		return resource.RecordDetail{}, err
	}
	fp, err := s.effectiveFieldPolicy(ctx, row)
	if err != nil {
		return resource.RecordDetail{}, err
	}
	morphLabels, err := s.resolveMorphLabels(ctx, []T{*row}, fp)
	if err != nil {
		return resource.RecordDetail{}, err
	}
	values := s.visibleValuesFor(reflect.ValueOf(*row), fp)
	s.formatDisplayValuesFor(*row, values, fp, morphLabels, func(f *resource.Field) bool {
		return f.Read && !f.HideOnDetail && f.Upload == nil
	})
	for key, value := range values {
		values[key], err = detailValue(value)
		if err != nil {
			return resource.RecordDetail{}, err
		}
	}
	return resource.RecordDetail{ID: id, Values: values}, nil
}

// Match the value a browser receives for nullable fields and named scalars
// with custom JSON or text encodings. Most display values are already plain.
func detailValue(value any) (any, error) {
	switch value.(type) {
	case nil, string, bool:
		return value, nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var display any
	if err := json.Unmarshal(data, &display); err != nil {
		return nil, err
	}
	return display, nil
}
