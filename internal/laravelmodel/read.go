package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"github.com/assurrussa/flint/datagrid"
	gridlaravel "github.com/assurrussa/flint/datagrid/laravel"
	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/modelscope"
	"github.com/assurrussa/flint/resource"
)

func (s *store[T]) Authorize(ctx context.Context, operation resource.Operation) error {
	return s.authorize(ctx, operation, nil)
}

func (s *store[T]) scoped(ctx context.Context) *model.Builder[T] {
	query := model.Query[T]()
	if conn := s.options.Connection; conn != nil {
		query = query.On(conn.Within(ctx))
	}
	return modelscope.Apply(ctx, query, s.options.Scope)
}

// ValidateListQuery checks return navigation without fetching a page or
// running host predicates. List still authorizes and scopes the actual read.
func (s *store[T]) ValidateListQuery(query resource.Query) error {
	if _, _, err := s.pagination.Resolve(query.Page, query.PageSize, query.Cursor); err != nil {
		return resource.ErrInvalidQuery
	}
	column, err := s.sortColumn(query.Sort)
	if err != nil {
		return err
	}
	if query.Cursor != "" {
		cursor, err := pagination.ParseCursor(query.Cursor)
		if err != nil || !matchesCursorOrder(cursor, s.key.field.Column, column) {
			return resource.ErrInvalidQuery
		}
	}
	filters, _, err := s.trashFilter(query.Filters)
	if err != nil {
		return err
	}
	_, err = s.prepareFilters(filters, nil)
	return err
}

// Laravel orders by the requested column and the record key. Both are
// table-qualified except for unions, which only the host's scope can resolve.
func matchesCursorOrder(cursor pagination.Cursor, key, column string) bool {
	for name := range cursor.Values {
		prefix, ok := strings.CutSuffix(name, key)
		if !ok || prefix != "" && !strings.HasSuffix(prefix, ".") {
			continue
		}
		if column == "" || column == key {
			return len(cursor.Values) == 1
		}
		_, sorted := cursor.Values[prefix+column]
		return sorted && len(cursor.Values) == 2
	}
	return false
}

// Count applies the default list scope without loading rows or their relations.
func (s *store[T]) Count(ctx context.Context) (int, error) {
	if err := s.Authorize(ctx, resource.List); err != nil {
		return 0, err
	}
	builder, err := s.listQuery(ctx, nil, false)
	if err != nil {
		return 0, err
	}
	return builder.Count(ctx)
}

func (s *store[T]) List(ctx context.Context, query resource.Query) (resource.Page, error) {
	if err := s.Authorize(ctx, resource.List); err != nil {
		return resource.Page{}, err
	}
	canCreate, err := s.permission(ctx, resource.Create, nil)
	if err != nil {
		return resource.Page{}, err
	}
	filters, trashed, err := s.trashFilter(query.Filters)
	if err != nil {
		return resource.Page{}, err
	}
	result, err := s.readPage(ctx, query, func() (*model.Builder[T], error) {
		return s.listQuery(ctx, filters, trashed)
	})
	if err != nil {
		return resource.Page{}, err
	}
	records, err := s.records(ctx, result.Rows)
	if err != nil {
		return resource.Page{}, err
	}

	return resource.Page{
		Records: records, Page: result.Page, PageSize: result.PageSize, Total: result.Total,
		Navigation: result.Navigation, CanCreate: canCreate && !trashed,
	}, nil
}

// ObserveSelections connects a table observer at panel compilation time.
// Direct consumers and standalone DataGrid have no inspector dependency.
func ObserveSelections(compiled Compiled, observe func(context.Context, string) context.Context) {
	if store, ok := compiled.(interface {
		observeSelections(observe func(context.Context, string) context.Context)
	}); ok {
		store.observeSelections(observe)
	}
}

func (s *store[T]) observeSelections(observe func(context.Context, string) context.Context) {
	s.observe = observe
}

// readPage applies the same stable order, eager loaders and pagination after
// the caller has restricted the query to the visible resource or collection.
func (s *store[T]) readPage(
	ctx context.Context, query resource.Query, source func() (*model.Builder[T], error),
) (datagrid.Page[T], error) {
	page, size, err := s.pagination.Resolve(query.Page, query.PageSize, query.Cursor)
	if err != nil {
		return datagrid.Page[T]{}, resource.ErrInvalidQuery
	}
	builder, err := s.ordered(query.Sort, source)
	if err != nil {
		return datagrid.Page[T]{}, err
	}
	builder, err = s.withRelations(ctx, builder)
	if err != nil {
		return datagrid.Page[T]{}, err
	}
	if s.observe != nil {
		ctx = s.observe(ctx, s.descriptor.Key)
	}
	result, err := gridlaravel.ReadPage(ctx, builder, datagrid.Query{
		Page: page, PageSize: size, PageURL: query.PageURL, Strategy: s.pagination.Strategy, Cursor: query.Cursor,
	})
	if errors.Is(err, gridlaravel.ErrInvalidQuery) {
		return datagrid.Page[T]{}, resource.ErrInvalidQuery
	}
	if err != nil {
		return datagrid.Page[T]{}, err
	}

	return result, nil
}

// ordered keeps list, collection and export ordering stable before any paging.
func (s *store[T]) ordered(sort resource.Sort, source func() (*model.Builder[T], error)) (*model.Builder[T], error) {
	column, err := s.sortColumn(sort)
	if err != nil {
		return nil, err
	}
	builder, err := source()
	if err != nil {
		return nil, err
	}
	if column != "" || s.pagination.Strategy == datagrid.Cursor {
		builder = builder.Reorder()
	}
	if column != "" {
		if sort.Direction == resource.Descending {
			builder = builder.OrderByDesc(column)
		} else {
			builder = builder.OrderBy(column)
		}
	}
	if column != s.key.field.Column {
		builder = builder.OrderBy(s.key.field.Column)
	}
	return builder, nil
}

func (s *store[T]) sortColumn(sort resource.Sort) (string, error) {
	if sort == (resource.Sort{}) {
		return "", nil
	}
	if sort.Direction != resource.Ascending && sort.Direction != resource.Descending {
		return "", resource.ErrInvalidQuery
	}
	for _, binding := range s.fields {
		if binding.field.Key == sort.Key && binding.field.Sortable {
			return binding.field.Column, nil
		}
	}
	return "", resource.ErrInvalidQuery
}

func (s *store[T]) records(ctx context.Context, rows []T) ([]resource.Record, error) {
	out := make([]resource.Record, 0, len(rows))
	for _, row := range rows {
		record, err := s.listRecord(ctx, row)
		if err != nil {
			return nil, err
		}
		out = append(out, record)
	}

	return out, nil
}

func (s *store[T]) listRecord(ctx context.Context, row T) (resource.Record, error) {
	record, err := s.project(ctx, row)
	if err != nil {
		return resource.Record{}, err
	}
	if s.historyReadable(ctx) && !s.isTrashed(row) {
		if err := s.authorizeHistory(ctx, row); err == nil {
			record.CanViewHistory = true
		} else if failure := displayPolicyError(err); failure != nil {
			return resource.Record{}, failure
		}
	}
	if record.CanUpdate && len(s.actions) != 0 && accesscheck.AllowsMutation(ctx) {
		record.Actions, err = s.availableActions(ctx, row)
		if err != nil {
			return resource.Record{}, err
		}
	}
	if len(s.recordActions) != 0 && !s.isTrashed(row) {
		record.RecordActions, err = s.availableRecordActions(ctx, row, record.CanUpdate)
		if err != nil {
			return resource.Record{}, err
		}
	}
	s.inlineValues(&record)
	if record.CanUpdate && !s.isTrashed(row) && s.HasBatchEdit() && accesscheck.AllowsMutation(ctx) {
		record.BatchEditValues = s.batchEditValues(row)
	}
	s.formatDisplayValues(row, record.Values, func(f *resource.Field) bool {
		// The browser uses the same row to render both the table and the preview.
		index, detail := BrowserVisibility(s.descriptor.Fields, f)
		return index || detail
	})
	s.formatTooltips(&record, row)
	for _, link := range s.listLinks {
		label := reflect.Indirect(reflect.ValueOf(record.Values[link.key]))
		if label.Kind() != reflect.String || strings.TrimSpace(label.String()) == "" {
			continue
		}
		if path := link.href(ctx, row); path != "" {
			if record.FieldLinks == nil {
				record.FieldLinks = make(map[string]string)
			}
			record.FieldLinks[link.key] = path
		}
	}
	return record, nil
}

func (s *store[T]) formatDisplayValues(row T, values map[string]any, include func(*resource.Field) bool) {
	for i := range s.relations {
		related := &s.relations[i]
		if include(&related.field.field) {
			values[related.field.field.Key] = related.label(row)
		}
	}
	for i := range s.fields {
		field := &s.fields[i]
		key := field.field.Key
		if !include(&field.field) {
			delete(values, key)
			continue
		}
		if field.projection != nil {
			values[key] = field.projection.text(reflect.ValueOf(row))
		}
		if field.field.Kind == resource.RichText {
			if raw, ok := values[key].(string); ok {
				values[key] = richTextSummary(raw)
			}
		}
		if field.choices != nil {
			values[key] = field.choiceDisplay(values[key])
		}
	}
	for _, formatter := range s.listText {
		if _, visible := values[formatter.key]; visible {
			values[formatter.key] = formatter.format(row)
		}
	}
}

func (s *store[T]) filter(ctx context.Context, filters map[string]string, trashed bool) (*model.Builder[T], error) {
	var projections map[string]managerProjection[T]
	if len(filters) > 0 && s.HasManagers() {
		var err error
		projections, err = s.projectionScopes(ctx, s.scoped(ctx))
		if err != nil {
			return nil, err
		}
	}
	predicates, err := s.prepareFilters(filters, projections)
	if err != nil {
		return nil, err
	}
	base, err := s.readScope(ctx)
	if err != nil {
		return nil, err
	}
	builder, err := s.visible(ctx, s.trashScope(base, trashed))
	if err != nil {
		return nil, err
	}
	for _, predicate := range predicates {
		builder = builder.WhereGroup(predicate)
	}

	return builder, nil
}

func (b binding) parseFilter(raw string) (any, error) {
	if parsed, handled, err := b.parseExtraFilter(raw); handled {
		return parsed, err
	}
	switch b.field.Kind {
	case resource.Boolean:
		return strconv.ParseBool(raw)
	case resource.Integer:
		return strconv.ParseInt(raw, 10, b.scalarType().Bits())
	default:
		return raw, nil
	}
}

func (b binding) scalarType() reflect.Type {
	if b.typ.Kind() == reflect.Pointer {
		return b.typ.Elem()
	}

	return b.typ
}

func (s *store[T]) Form(ctx context.Context, id string, operation resource.Operation) (resource.Record, error) {
	switch operation {
	case resource.Create:
		return s.CreateForm(ctx, nil)
	case resource.Update:
		for _, field := range s.fields {
			if field.field.RichTextImages != nil {
				// Authorize the parent and project its private media from the same primary.
				ctx = db.Writer(ctx)
				break
			}
		}
		if s.descriptor.Snapshot || len(s.many) > 0 {
			txctx, err := s.writeContext(ctx)
			if err != nil {
				return resource.Record{}, err
			}
			return db.TransactionValue(txctx, func(tx context.Context) (resource.Record, error) {
				q, err := s.writeScope(tx, resource.Update)
				if err != nil {
					return resource.Record{}, err
				}
				q = s.trashScope(q, false)
				row, err := s.findOn(tx, q, id, true, true)
				if err != nil {
					return resource.Record{}, err
				}
				return s.editForm(tx, q, row)
			})
		}
		base, err := s.readScope(ctx)
		if err != nil {
			return resource.Record{}, err
		}
		builder := s.trashScope(base, false)
		row, err := s.findOn(ctx, builder, id, false, true)
		if err != nil {
			return resource.Record{}, err
		}

		return s.editForm(ctx, builder, row)
	default:
		return resource.Record{}, resource.ErrForbidden
	}
}

func (s *store[T]) editForm(ctx context.Context, builder *model.Builder[T], row T) (resource.Record, error) {
	if err := s.authorize(ctx, resource.Update, &row); err != nil {
		return resource.Record{}, err
	}

	record, err := s.project(ctx, row)
	if err != nil {
		return resource.Record{}, err
	}
	if err := s.editState(ctx, row, &record, true); err != nil {
		return resource.Record{}, err
	}
	if err := s.withRichTextImages(ctx, &record); err != nil {
		return resource.Record{}, err
	}
	record.LockedRatings = lockedRatings(ctx, row, s.fields)
	return s.formChoices(ctx, builder, resource.Update, reflect.ValueOf(row), nil, record)
}

func (s *store[T]) find(ctx context.Context, id string, lock bool) (T, error) {
	return s.findRow(ctx, id, lock, true)
}

func (s *store[T]) findRow(ctx context.Context, id string, lock, requireVisible bool) (T, error) {
	return s.findRowIn(ctx, id, lock, requireVisible, false)
}

func (s *store[T]) findRowIn(ctx context.Context, id string, lock, requireVisible, trashed bool) (T, error) {
	builder, err := s.readScope(ctx)
	if err != nil {
		var empty T
		return empty, err
	}
	return s.findOn(ctx, s.trashScope(builder, trashed), id, lock, requireVisible)
}

func (s *store[T]) parseCustomKey(id string) (any, bool) {
	if s.key.typ.Kind() == reflect.String {
		if !textID.MatchString(id) {
			return nil, false
		}
		return reflect.ValueOf(id).Convert(s.key.typ).Interface(), true
	}
	parsed, err := strconv.ParseInt(id, 10, s.key.typ.Bits())
	if err != nil {
		return nil, false
	}
	return reflect.ValueOf(parsed).Convert(s.key.typ).Interface(), true
}

func (s *store[T]) findOn(ctx context.Context, builder *model.Builder[T], id string, lock, requireVisible bool) (T, error) {
	var empty T
	if s.key.typ.Kind() == reflect.String && !textID.MatchString(id) {
		return empty, resource.ErrNotFound
	}
	if requireVisible {
		var err error
		builder, err = s.visible(ctx, builder)
		if err != nil {
			return empty, err
		}
	}
	if lock {
		builder = builder.LockForUpdate()
	}
	var row T
	var err error
	if s.key.custom {
		keyVal, ok := s.parseCustomKey(id)
		if !ok {
			return empty, resource.ErrNotFound
		}
		row, err = builder.WhereEq(s.key.field.Column, keyVal).First(ctx)
	} else {
		row, err = builder.Find(ctx, id)
	}
	if db.IsNotFound(err) {
		return empty, resource.ErrNotFound
	}
	if err == nil && requireVisible {
		err = s.checkVisibility(ctx, &row)
	}
	return row, err
}

func (s *store[T]) project(ctx context.Context, row T) (resource.Record, error) {
	modelValue := reflect.ValueOf(row)
	id, err := s.id(modelValue)
	if err != nil {
		return resource.Record{}, err
	}
	record := resource.Record{ID: id, Values: s.visibleValues(modelValue)}
	if s.isTrashed(row) {
		// Assets of trashed records are not served by FileKey until restored.
		for _, field := range s.fields {
			if field.field.Upload != nil {
				delete(record.Values, field.field.Key)
			}
		}
		record.CanRestore, err = s.permission(ctx, resource.Restore, &row)
	} else {
		record.CanUpdate, err = s.permission(ctx, resource.Update, &row)
		if err == nil {
			record.CanDelete, err = s.permission(ctx, resource.Delete, &row)
		}
	}
	if err != nil {
		return resource.Record{}, err
	}
	if s.descriptor.Versioned {
		record.Revision = strconv.FormatInt(modelValue.FieldByIndex(s.revision.index).Int(), 10)
	}

	return record, nil
}

func (s *store[T]) visibleValues(row reflect.Value) map[string]any {
	values := make(map[string]any, len(s.fields))
	for _, field := range s.fields {
		if field.field.Read && !field.relation && field.projection == nil {
			value, err := row.FieldByIndexErr(field.index)
			switch {
			case err != nil:
				values[field.field.Key] = nil
			case field.ruleDriver:
				// Conditions must compare the same primitive on the server and in the form.
				values[field.field.Key] = field.initialFormValue(value.Interface())
			default:
				values[field.field.Key] = field.publicValue(value)
			}
		}
	}

	return values
}

func (b binding) publicValue(value reflect.Value) any {
	if b.field.Upload != nil {
		value := reflect.Indirect(value)
		if value.IsValid() {
			return value.String()
		}
		return nil
	}
	if b.choices != nil {
		return b.publicChoiceValue(value)
	}
	if b.field.Kind == resource.RichText {
		value := reflect.Indirect(value)
		if !value.IsValid() {
			return nil
		}
		return value.String()
	}
	if out, handled := b.publicExtraValue(value); handled {
		return out
	}
	if b.field.Kind != resource.Integer {
		return value.Interface()
	}
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}

	return strconv.FormatInt(value.Int(), 10)
}

func (s *store[T]) id(row reflect.Value) (string, error) {
	value := row.FieldByIndex(s.key.index)
	if s.key.typ.Kind() != reflect.String {
		return strconv.FormatInt(value.Int(), 10), nil
	}
	if !textID.MatchString(value.String()) {
		return "", fmt.Errorf("resource %s has a record ID that cannot be used in a route", s.descriptor.Key)
	}

	return value.String(), nil
}

func (s *store[T]) permission(ctx context.Context, operation resource.Operation, row *T) (bool, error) {
	if operation == resource.Delete && !s.deleteEnabled() {
		return false, nil
	}
	err := s.authorize(ctx, operation, row)
	return err == nil, displayPolicyError(err)
}

func (s *store[T]) deleteEnabled() bool {
	// A revision policy alone must never enable deletion on an existing
	// resource with an explicit connection.
	if s.options.Connection != nil {
		return s.descriptor.SoftDelete || s.options.Delete != nil
	}
	return s.descriptor.Versioned || s.options.Delete != nil || s.lastWriteWins
}

func (s *store[T]) formatTooltips(record *resource.Record, row T) {
	for _, tip := range s.listTooltips {
		if _, visible := record.Values[tip.key]; !visible {
			continue
		}
		if text := strings.TrimSpace(tip.format(row)); text != "" {
			if record.FieldTooltips == nil {
				record.FieldTooltips = make(map[string]string)
			}
			record.FieldTooltips[tip.key] = text
		}
	}
}
