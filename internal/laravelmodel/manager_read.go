package laravelmodel

import (
	"context"
	"errors"
	"reflect"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/resource"
)

// DescribeManagers loads the parent once per open card. It never enumerates
// children to produce counts and never evaluates policies for actions on a row.
func (s *store[T]) DescribeManagers(ctx context.Context, parentID string) (map[string]ManagerInfo, error) {
	ctx = db.Writer(ctx)
	parent, err := s.managerParent(ctx, parentID, false)
	if err != nil {
		return nil, err
	}
	writable := false
	if accesscheck.AllowsMutation(ctx) && slices.ContainsFunc(s.managers, func(m boundManager[T]) bool { return m.mutable() }) {
		writable, err = s.permission(ctx, resource.Update, parent)
		if err != nil {
			return nil, err
		}
	}
	result := make(map[string]ManagerInfo, len(s.managers))
	for _, m := range s.managers {
		info, err := m.describe(ctx, parent, writable)
		if errors.Is(err, resource.ErrForbidden) {
			continue
		}
		if err != nil {
			return nil, err
		}
		result[m.Key()] = info
	}
	return result, nil
}

func (s *store[T]) managerParent(ctx context.Context, id string, lock bool) (*T, error) {
	if err := s.Authorize(ctx, resource.List); err != nil {
		return nil, err
	}
	q, err := s.filter(ctx, nil, false)
	if err != nil {
		return nil, err
	}
	if lock {
		if err := s.checkMutationConnection(ctx, q); err != nil {
			return nil, err
		}
	}
	return s.exactRow(ctx, q, id, lock)
}

// exactRow checks canonical IDs even when the database ignores case or
// normalizes UUIDs. The input query must already include the visible SQL scope.
func (s *store[T]) exactRow(ctx context.Context, q *model.Builder[T], id string, lock bool) (*T, error) {
	if !s.validBatchID(id) {
		return nil, resource.ErrInvalidQuery
	}
	q = q.WhereEq(s.key.field.Column, id).Limit(1)
	if lock {
		q = q.LockForUpdate()
	}
	rows, err := s.rowsByID(ctx, q)
	if err != nil {
		return nil, err
	}
	return s.resolvedRow(ctx, rows, id)
}

func (m *manager[T, R]) describe(ctx context.Context, parent *T, writable bool) (ManagerInfo, error) {
	if err := m.target.Authorize(ctx, resource.List); err != nil {
		return ManagerInfo{}, err
	}
	fp, err := m.parent.effectiveFieldPolicy(ctx, parent)
	if err != nil {
		return ManagerInfo{}, err
	}
	var allowedPivot []resource.Field
	var allowedSpecs []compiledPivotField
	canWritePivot := false
	for _, spec := range m.pivot {
		pf := spec.field
		pf.Read = pivotFieldAllowed(fp, m.Key(), spec.field, resource.List)
		pf.Create = pivotFieldAllowed(fp, m.Key(), spec.field, resource.Create)
		pf.Update = pivotFieldAllowed(fp, m.Key(), spec.field, resource.Update)
		if !pf.Read && !pf.Create && !pf.Update {
			continue
		}
		if pf.Update {
			canWritePivot = true
		}
		pub := pf
		pub.Options = nil
		allowedPivot = append(allowedPivot, pub)
		allowedSpecs = append(allowedSpecs, spec)
	}
	info := ManagerInfo{
		Title:          m.target.descriptor.Title,
		Titles:         m.target.descriptor.Titles,
		CanAttach:      writable && m.spec.attach != nil,
		CanUpdatePivot: writable && canWritePivot && m.spec.attach != nil,
	}
	if len(allowedPivot) > 0 {
		info.PivotFields = allowedPivot
		info.PivotChoices = pivotChoicesMap(allowedSpecs, "")
	}
	if m.spec.title != "" {
		info.Title = m.spec.title
		info.Titles = nil
	}
	if m.spec.titles != nil {
		info.Titles = m.spec.titles
	}
	if writable && m.spec.create {
		ok, err := m.target.permission(ctx, resource.Create, nil)
		if err != nil {
			return ManagerInfo{}, err
		}
		info.CanCreate = ok
	}
	if m.spec.count && (m.target.options.AccessScopes == nil || accesscheck.From(ctx) == nil) {
		q, err := m.query(ctx, parent, nil, false)
		if err != nil {
			return ManagerInfo{}, err
		}
		count, err := q.Count(ctx)
		if err != nil {
			return ManagerInfo{}, err
		}
		info.Count = &count
	}
	return info, nil
}

// query intersects the visible child resource with Laravel's native relation
// before filtering, counting or paging. The pivot never becomes a grid row.
func (m *manager[T, R]) query(
	ctx context.Context, parent *T, filters map[string]string, candidates bool,
) (*model.Builder[R], error) {
	q, err := m.target.filter(ctx, filters, false)
	if err != nil {
		return nil, err
	}
	source, err := m.parent.scopeConnection(ctx, m.parent.scoped(ctx))
	if err != nil {
		return nil, err
	}
	target, err := m.target.scopeConnection(ctx, q)
	if err != nil {
		return nil, err
	}
	if source != target {
		return nil, errors.New("relation requires the same database connection for both resources")
	}
	key := m.target.key.field.Column
	linked := model.Related[R](parent, m.Key()).Reorder().Select(key)
	if candidates {
		if m.parent.descriptor.Key == m.target.descriptor.Key {
			q = q.Where(key, "!=", reflect.ValueOf(*parent).FieldByIndex(m.parent.key.index).Interface())
		}
		return q.WhereNotIn(key, linked), nil
	}
	return q.WhereIn(key, linked), nil
}

func (m *manager[T, R]) open(ctx context.Context, parentID string, lock bool) (*T, error) {
	parent, err := m.parent.managerParent(ctx, parentID, lock)
	if err != nil {
		return nil, err
	}
	if err := m.target.Authorize(ctx, resource.List); err != nil {
		return nil, err
	}
	if lock {
		if err := m.target.checkMutationConnection(ctx, m.target.scoped(ctx)); err != nil {
			return nil, err
		}
	}
	return parent, nil
}

func (m *manager[T, R]) List(ctx context.Context, parentID string, query resource.Query, candidates bool) (ManagerPage, error) {
	ctx = db.Writer(ctx)
	parent, err := m.open(ctx, parentID, false)
	if err != nil {
		return ManagerPage{}, err
	}
	canChange := false
	if accesscheck.AllowsMutation(ctx) && (m.spec.edit || m.spec.detach != nil || len(m.pivot) > 0 || candidates) {
		canChange, err = m.parent.permission(ctx, resource.Update, parent)
		if err != nil {
			return ManagerPage{}, err
		}
	}
	if candidates && (!canChange || m.spec.attach == nil) {
		return ManagerPage{}, resource.ErrForbidden
	}
	if _, ok := query.Filters[trashKey]; ok && m.target.descriptor.SoftDelete {
		return ManagerPage{}, resource.ErrInvalidQuery
	}
	result, err := m.target.readPage(ctx, query, func() (*model.Builder[R], error) {
		return m.query(ctx, parent, query.Filters, candidates)
	})
	if err != nil {
		return ManagerPage{}, err
	}
	schemaFP, err := m.target.schemaFieldPolicy(ctx)
	if err != nil {
		return ManagerPage{}, err
	}
	page := ManagerPage{
		Page: resource.Page{
			Records: make([]resource.Record, 0, len(result.Rows)), Page: result.Page, PageSize: result.PageSize,
			Total: result.Total, Navigation: result.Navigation,
		},
		CanAttach:      map[string]bool{},
		CanDetach:      map[string]bool{},
		CanUpdatePivot: !candidates && canChange && len(m.pivot) > 0 && m.spec.attach != nil,
	}
	morphLabels, err := m.target.resolveMorphLabels(ctx, result.Rows, schemaFP)
	if err != nil {
		return ManagerPage{}, err
	}
	for i := range result.Rows {
		if err := m.appendRow(ctx, &page, parent, &result.Rows[i], schemaFP, morphLabels, canChange, candidates); err != nil {
			return ManagerPage{}, err
		}
	}
	if err := m.attachPagePivots(ctx, parent, &page, candidates); err != nil {
		return ManagerPage{}, err
	}
	return page, nil
}

func (m *manager[T, R]) attachPagePivots(ctx context.Context, parent *T, page *ManagerPage, candidates bool) error {
	if candidates || len(m.pivot) == 0 || len(page.Records) == 0 {
		return nil
	}
	parentKeyVal, ok := relationID(reflect.ValueOf(*parent).FieldByIndex(m.parent.key.index))
	if !ok {
		return nil
	}
	ids := make([]string, len(page.Records))
	for i, rec := range page.Records {
		ids[i] = rec.ID
	}
	conn, err := m.parent.scopeConnection(ctx, m.parent.scoped(ctx))
	if err != nil {
		return err
	}
	fp, err := m.parent.effectiveFieldPolicy(ctx, parent)
	if err != nil {
		return err
	}
	allowRead := func(pf resource.Field) bool {
		return pivotFieldAllowed(fp, m.Key(), pf, resource.List)
	}
	pivotRows, err := readPivotRows(conn.Context(ctx), m.join, parentKeyVal, ids, m.pivot, allowRead)
	if err != nil {
		return err
	}
	for i := range page.Records {
		if pvals, found := pivotRows[page.Records[i].ID]; found {
			page.Records[i].Pivot = pvals
		}
	}
	return nil
}

func (m *manager[T, R]) appendRow(
	ctx context.Context, page *ManagerPage, parent *T, row *R, schemaFP resolvedFieldPolicy,
	morphLabels map[string]map[string]string, canChange, candidates bool,
) error {
	if err := m.target.checkVisibility(ctx, row); err != nil {
		return err
	}
	rowFP, err := m.target.recordFieldPolicy(ctx, schemaFP, *row)
	if err != nil {
		return err
	}
	v := reflect.ValueOf(*row)
	id, err := m.target.id(v)
	if err != nil {
		return err
	}
	record := resource.Record{ID: id, Values: m.target.visibleValuesFor(v, rowFP)}
	m.target.formatDisplayValuesFor(*row, record.Values, rowFP, morphLabels, func(f *resource.Field) bool {
		return f.Read && !f.HideOnIndex && (len(m.spec.columns) == 0 || slices.Contains(m.spec.columns, f.Key))
	})
	switch {
	case candidates:
		page.CanAttach[id], err = checkPair(ctx, m.spec.attach, *parent, *row)
	case canChange && m.spec.detach != nil:
		page.CanDetach[id], err = checkPair(ctx, m.spec.detach, *parent, *row)
	case canChange && m.spec.edit:
		record.CanUpdate, err = m.target.permission(ctx, resource.Update, row)
	}
	if err != nil {
		return err
	}
	page.Records = append(page.Records, record)
	return nil
}

func checkPair[T, R any](ctx context.Context, check func(context.Context, T, R) error, parent T, row R) (bool, error) {
	err := check(ctx, parent, row)
	if errors.Is(err, resource.ErrForbidden) {
		return false, nil
	}
	return err == nil, err
}
