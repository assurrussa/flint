package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"go.laravel.com/model"
	"golang.org/x/text/currency"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/resource"
)

const maxReadPage = 100

// ReadSpec is an explicit ceiling for external operations. A nil field list
// disables that operation. No model registration grants access by default.
type ReadSpec struct {
	DirectCreate  []string `json:"directCreate,omitempty"`
	DirectUpdate  []string `json:"directUpdate,omitempty"`
	BulkUpdate    []string `json:"bulkUpdate,omitempty"`
	QueueUpdate   []string `json:"queueUpdate,omitempty"`
	Summary       []string `json:"summary,omitempty"`
	Key           string   `json:"key"`
	List          []string `json:"list,omitempty"`
	Detail        []string `json:"detail,omitempty"`
	ProposeCreate []string `json:"proposeCreate,omitempty"`
	ProposeUpdate []string `json:"proposeUpdate,omitempty"`
	Filters       []string `json:"filters,omitempty"`
	Sorts         []string `json:"sorts,omitempty"`
	PageSize      int      `json:"pageSize,omitempty"`
}

// ReadField describes one visible scalar or a permitted input filter.
// Choice keys are filter inputs. Select fields return display labels.
type ReadField struct {
	Key            string            `json:"key"`
	Label          string            `json:"label"`
	Kind           string            `json:"kind"`
	Currency       string            `json:"currency,omitempty"`
	MinorUnits     bool              `json:"minorUnits,omitempty"`
	FractionDigits *int              `json:"fractionDigits,omitempty"`
	Target         string            `json:"target,omitempty"`
	Nullable       bool              `json:"nullable,omitempty"`
	Choices        []resource.Choice `json:"choices,omitempty"`
}

// ReadCatalog only includes capabilities enabled for the caller.
type ReadCatalog struct {
	DirectCreate  []string    `json:"directCreate,omitempty"`
	DirectUpdate  []string    `json:"directUpdate,omitempty"`
	BulkUpdate    []string    `json:"bulkUpdate,omitempty"`
	QueueUpdate   []string    `json:"queueUpdate,omitempty"`
	Summary       []ReadField `json:"summary,omitempty"`
	Key           string      `json:"key"`
	Title         string      `json:"title"`
	List          []ReadField `json:"list,omitempty"`
	Detail        []ReadField `json:"detail,omitempty"`
	ProposeCreate []ReadField `json:"proposeCreate,omitempty"`
	ProposeUpdate []ReadField `json:"proposeUpdate,omitempty"`
	Filters       []ReadField `json:"filters,omitempty"`
	Sorts         []string    `json:"sorts,omitempty"`
	PageSize      int         `json:"pageSize,omitempty"`
}

// ReadPage contains no navigation URLs, editor data or action descriptors.
type ReadPage struct {
	Items    []map[string]any `json:"items"`
	Page     int              `json:"page"`
	PageSize int              `json:"pageSize"`
	HasNext  bool             `json:"hasNext"`
}

// ReadPlan binds an immutable read ceiling to a registered model. Authorize
// guards catalog visibility. List and Read enforce their own policy checks.
type ReadPlan interface {
	Catalog() ReadCatalog
	Authorize(ctx context.Context) error
	List(ctx context.Context, query resource.Query) (ReadPage, error)
	Read(ctx context.Context, id string) (map[string]any, error)
}

type readProjection[T any] struct {
	store    *store[T]
	list     []binding
	sums     []binding
	detail   []binding
	filters  []ReadField
	sorts    []string
	pageSize int
}

// CompileRead validates an external read against the original bindings.
// Public descriptors omit the formatters and types needed for this check.
func CompileRead(source Compiled, spec ReadSpec) (ReadPlan, error) {
	reader, ok := source.(interface {
		compileRead(spec ReadSpec) (ReadPlan, error)
	})
	if !ok {
		return nil, fmt.Errorf("unknown read resource %q", spec.Key)
	}
	return reader.compileRead(spec)
}

func (s *store[T]) compileRead(spec ReadSpec) (ReadPlan, error) {
	if spec.Key != s.descriptor.Key || spec.List == nil && spec.Detail == nil {
		return nil, fmt.Errorf("resource %q requires an explicit read projection", spec.Key)
	}
	// Reserve revisions, lifecycle columns, relation keys and aliases (e.g.
	// the disk key of an upload published under a second text field).
	reserved := s.reservedModelColumns()
	available := make(map[string]binding, len(s.fields))
	for _, b := range s.fields {
		// A dynamic select gets its labels from a draft-only callback. Its
		// stored choice key is not a display value for an external reader.
		// A select on the primary key also conflicts with returning exact IDs.
		if b.field.Kind == resource.Select && (b.choices == nil || b.field.Column == s.key.field.Column) {
			continue
		}
		if !reserved[b.field.Column] && b.readablePrimitive() && b.field.Kind != resource.MultiSelect {
			available[b.field.Key] = b
		}
	}
	list, err := readBindings(available, spec.List, false)
	if err != nil {
		return nil, err
	}
	detail, err := readBindings(available, spec.Detail, true)
	if err != nil {
		return nil, err
	}
	p := &readProjection[T]{store: s.scalarReadStore(), list: list, detail: detail}
	if err := p.compileSummary(spec, available); err != nil {
		return nil, err
	}
	if err := p.compileQuery(spec, available); err != nil {
		return nil, err
	}
	return p, nil
}

// Skip automatic panel preloads, which can include entire child collections.
// Preserve the host's Scope and any relations a row scope resolver may inspect.
// Only the copy loses presentation bindings. Other users of the store keep them.
func (s *store[T]) scalarReadStore() *store[T] {
	if s.options.AccessScopes != nil || s.hasRecordFieldPolicy() || len(s.relations)+len(s.projectedRelations)+len(s.managers) == 0 {
		return s
	}
	scalar := *s
	scalar.relations, scalar.projectedRelations, scalar.managers = nil, nil, nil
	return &scalar
}

func readBindings(available map[string]binding, keys []string, detail bool) ([]binding, error) {
	if keys != nil && len(keys) == 0 {
		return nil, errors.New("an enabled read operation requires fields")
	}
	fields := make([]binding, 0, len(keys))
	for i, key := range keys {
		b, ok := available[key]
		if !ok || slices.Contains(keys[:i], key) || detail && b.field.HideOnDetail || !detail && b.field.HideOnIndex {
			return nil, fmt.Errorf("invalid or duplicate read field %q", key)
		}
		fields = append(fields, b)
	}
	return fields, nil
}

func (p *readProjection[T]) compileQuery(spec ReadSpec, available map[string]binding) error {
	if len(p.list) == 0 {
		if spec.PageSize != 0 || spec.Filters != nil || spec.Sorts != nil {
			return errors.New("read query options require list fields")
		}
		return nil
	}
	paging := p.store.pagination
	_, size, err := paging.Resolve(1, spec.PageSize, "")
	if err != nil || size > 25 || paging.Strategy == datagrid.Cursor {
		return errors.New("unsupported read pagination")
	}
	p.pageSize = size
	for i, key := range spec.Sorts {
		if !slices.Contains(spec.List, key) || !available[key].field.Sortable || slices.Contains(spec.Sorts[:i], key) {
			return fmt.Errorf("invalid or duplicate read sort %q", key)
		}
	}
	p.sorts = slices.Clone(spec.Sorts)
	for i, key := range spec.Filters {
		if slices.Contains(spec.Filters[:i], key) || !slices.Contains(spec.List, key) && !slices.Contains(spec.Detail, key) {
			return fmt.Errorf("invalid or duplicate read filter %q", key)
		}
		filter, err := p.store.readFilter(available[key])
		if err != nil {
			return err
		}
		p.filters = append(p.filters, filter)
	}
	return nil
}

func (s *store[T]) readFilter(b binding) (ReadField, error) {
	for _, compiled := range s.filters {
		f := compiled.descriptor
		if f.Key != b.field.Key || f.Key == trashKey || f.Kind == resource.Search || f.Key == resource.Search {
			continue
		}
		// A named field toggle may reuse the public key of another field.
		// Matching that key alone would allow filtering an undisclosed value.
		if f.Kind == resource.Toggle && slices.ContainsFunc(s.fields, func(other binding) bool {
			return other.field.ToggleFilter.Key == f.Key && other.field.Key != f.Key
		}) {
			continue
		}
		field := ReadField{Key: f.Key, Kind: f.Kind, Label: f.Label}
		// A typed scope can take a boolean or number even when the displayed
		// field with the same key has string choices.
		if f.Kind == resource.Text || f.Kind == resource.Select {
			field.Choices = b.field.Options
		}
		return field, nil
	}
	return ReadField{}, fmt.Errorf("unknown or unavailable read filter %q", b.field.Key)
}

func readFields(fields []binding) []ReadField {
	out := make([]ReadField, 0, len(fields))
	for _, b := range fields {
		out = append(out, b.readField())
	}
	return out
}

func (b binding) readField() ReadField {
	f := b.field
	field := ReadField{
		Key: f.Key, Label: f.Label, Kind: f.Kind, Nullable: f.Nullable || f.Kind == resource.Select,
		Currency: f.Currency, MinorUnits: f.Currency != "",
	}
	if f.Currency != "" {
		if unit, err := currency.ParseISO(f.Currency); err == nil {
			digits, _ := currency.Standard.Rounding(unit)
			field.FractionDigits = &digits
		}
	}
	return field
}

// ReadCatalogFor returns the catalog narrowed by the caller's dynamic field policy.
func ReadCatalogFor(ctx context.Context, plan ReadPlan) (ReadCatalog, error) {
	if scoped, ok := plan.(interface {
		catalogFor(ctx context.Context) (ReadCatalog, error)
	}); ok {
		return scoped.catalogFor(ctx)
	}
	return plan.Catalog(), nil
}

func (p *readProjection[T]) Catalog() ReadCatalog {
	return p.catalogForPolicy(resolvedFieldPolicy{})
}

func (p *readProjection[T]) catalogFor(ctx context.Context) (ReadCatalog, error) {
	fp, err := p.store.schemaFieldPolicy(ctx)
	if err != nil {
		return ReadCatalog{}, err
	}
	return p.catalogForPolicy(fp), nil
}

func (p *readProjection[T]) catalogForPolicy(fp resolvedFieldPolicy) ReadCatalog {
	list := filterReadableBindings(p.list, fp)
	detail := filterReadableBindings(p.detail, fp)
	var sums []binding
	var sorts []string
	var filters []ReadField
	if len(list) > 0 {
		sums = filterReadableBindings(p.sums, fp)
		sorts = p.sortsFor(fp)
		filters = p.filtersFor(fp)
	}
	return ReadCatalog{
		Key: p.store.descriptor.Key, Title: p.store.descriptor.Title,
		Summary: readFields(sums), List: readFields(list), Detail: readFields(detail), Filters: filters,
		Sorts: sorts, PageSize: p.pageSize,
	}
}

func filterReadableBindings(fields []binding, fp resolvedFieldPolicy) []binding {
	if !fp.restricted {
		return fields
	}
	out := make([]binding, 0, len(fields))
	for _, b := range fields {
		if fp.canRead(b.field) {
			out = append(out, b)
		}
	}
	return out
}

func (p *readProjection[T]) sortsFor(fp resolvedFieldPolicy) []string {
	if !fp.restricted {
		return slices.Clone(p.sorts)
	}
	out := make([]string, 0, len(p.sorts))
	for _, key := range p.sorts {
		if f, ok := p.store.fieldByKey(key); ok && fp.canRead(f) {
			out = append(out, key)
		}
	}
	return out
}

func (p *readProjection[T]) filtersFor(fp resolvedFieldPolicy) []ReadField {
	out := make([]ReadField, 0, len(p.filters))
	for _, filter := range p.filters {
		if fp.restricted {
			f, ok := p.store.fieldByKey(filter.Key)
			if !ok || !fp.canRead(f) {
				continue
			}
		}
		copied := filter
		copied.Choices = slices.Clone(filter.Choices)
		out = append(out, copied)
	}
	return out
}

func (p *readProjection[T]) Authorize(ctx context.Context) error {
	return p.store.Authorize(ctx, resource.List)
}

func (p *readProjection[T]) acceptsFor(q resource.Query, sorts []string, filters []ReadField) bool {
	if q.View != "" || q.PageURL != nil || q.Cursor != "" || q.Page < 0 || q.Page > maxReadPage ||
		q.PageSize != 0 && q.PageSize != p.pageSize || q.Sort != (resource.Sort{}) && !slices.Contains(sorts, q.Sort.Key) {
		return false
	}
	for key, value := range q.Filters {
		i := slices.IndexFunc(filters, func(f ReadField) bool { return f.Key == key })
		if i < 0 || value == "" {
			return false
		}
		choices := filters[i].Choices
		if len(choices) != 0 && !slices.ContainsFunc(choices, func(c resource.Choice) bool { return c.Value == value }) {
			return false
		}
	}
	return true
}

func (p *readProjection[T]) List(ctx context.Context, q resource.Query) (ReadPage, error) {
	if len(p.list) == 0 {
		return ReadPage{}, resource.ErrForbidden
	}
	if err := p.Authorize(ctx); err != nil {
		return ReadPage{}, err
	}
	schemaFP, err := p.store.schemaFieldPolicy(ctx)
	if err != nil {
		return ReadPage{}, err
	}
	listCols := filterReadableBindings(p.list, schemaFP)
	if len(listCols) == 0 {
		return ReadPage{}, resource.ErrForbidden
	}
	if !p.acceptsFor(q, p.sortsFor(schemaFP), p.filtersFor(schemaFP)) {
		return ReadPage{}, resource.ErrInvalidQuery
	}
	q.PageSize = p.pageSize
	result, err := p.store.readPageFor(ctx, q, schemaFP, func() (*model.Builder[T], error) {
		return p.store.listQueryFor(ctx, q.Filters, false, schemaFP)
	})
	if err != nil {
		return ReadPage{}, err
	}
	next := result.Navigation.Next || result.Page*result.PageSize < result.Total
	out := ReadPage{
		Page: result.Page, PageSize: result.PageSize, HasNext: next && result.Page < maxReadPage,
		Items: make([]map[string]any, 0, len(result.Rows)),
	}
	for i := range result.Rows {
		if err := p.store.checkVisibility(ctx, &result.Rows[i]); err != nil {
			return ReadPage{}, err
		}
		rowFP, err := p.store.recordFieldPolicy(ctx, schemaFP, result.Rows[i])
		if err != nil {
			return ReadPage{}, err
		}
		item, err := p.values(result.Rows[i], filterReadableBindings(listCols, rowFP))
		if err != nil {
			return ReadPage{}, err
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (p *readProjection[T]) Read(ctx context.Context, id string) (map[string]any, error) {
	if len(p.detail) == 0 {
		return nil, resource.ErrForbidden
	}
	row, err := p.store.detailRow(ctx, id)
	if err != nil {
		return nil, err
	}
	rowFP, err := p.store.effectiveFieldPolicy(ctx, row)
	if err != nil {
		return nil, err
	}
	detailCols := filterReadableBindings(p.detail, rowFP)
	if len(detailCols) == 0 {
		return nil, resource.ErrForbidden
	}
	return p.values(*row, detailCols)
}

func (p *readProjection[T]) values(row T, fields []binding) (map[string]any, error) {
	v := reflect.ValueOf(row)
	values := make(map[string]any, len(fields))
	for _, b := range fields {
		if b.field.Column == p.store.key.field.Column {
			id, err := p.store.id(v)
			if err != nil {
				return nil, err
			}
			values[b.field.Key] = id
			continue
		}
		raw, err := v.FieldByIndexErr(b.index)
		if err != nil {
			values[b.field.Key] = nil
			continue
		}
		scalar, err := detailValue(b.readScalar(raw))
		if err != nil {
			return nil, err
		}
		values[b.field.Key] = scalar
	}
	return values, nil
}

func (b binding) readScalar(raw reflect.Value) any {
	value := b.publicValue(raw)
	if b.field.Kind != resource.Select {
		return value
	}
	// A stored key can outlive its label. Only a current label is public,
	// so even a non-nullable column can produce null for an external reader.
	key, ok := value.(string)
	if label, exists := b.choices[key]; ok && exists {
		return label
	}
	return nil
}

// ReadVersion returns the revision and projected fields from the very same
// authorized row. Only an opaque token derived from that revision is public.
func ReadVersion(ctx context.Context, plan ReadPlan, id string) (map[string]any, string, error) {
	p, ok := plan.(interface {
		ReadVersion(ctx context.Context, id string) (map[string]any, string, error)
	})
	if !ok {
		return nil, "", resource.ErrForbidden
	}
	return p.ReadVersion(ctx, id)
}

func (p *readProjection[T]) ReadVersion(ctx context.Context, id string) (map[string]any, string, error) {
	if len(p.detail) == 0 || !p.store.descriptor.Versioned {
		return nil, "", resource.ErrForbidden
	}
	row, err := p.store.detailRow(ctx, id)
	if err != nil {
		return nil, "", err
	}
	rowFP, err := p.store.effectiveFieldPolicy(ctx, row)
	if err != nil {
		return nil, "", err
	}
	detailCols := filterReadableBindings(p.detail, rowFP)
	if len(detailCols) == 0 {
		return nil, "", resource.ErrForbidden
	}
	out, err := p.values(*row, detailCols)
	return out, p.store.historyRevision(*row), err
}

// UpdateReader checks visibility and edit policy against the same version
// before projecting fields for a proposed change.
type UpdateReader interface {
	ReadUpdateVersion(ctx context.Context, plan ProposalPlan, id string) (map[string]any, string, error)
}

func (p *readProjection[T]) ReadUpdateVersion(ctx context.Context, plan ProposalPlan, id string) (map[string]any, string, error) {
	w, ok := plan.(*proposalPlan[T])
	if !ok || w.store.descriptor.Key != p.store.descriptor.Key || len(p.detail) == 0 {
		return nil, "", resource.ErrForbidden
	}
	if err := w.Authorize(ctx, resource.Update); err != nil {
		return nil, "", err
	}
	// The edit policy may need relations omitted from ordinary scalar reads.
	row, err := w.store.detailRow(ctx, id)
	if err != nil {
		return nil, "", err
	}
	if err = w.store.authorize(ctx, resource.Update, row); err != nil {
		return nil, "", err
	}
	rowFP, err := w.store.effectiveFieldPolicy(ctx, row)
	if err != nil {
		return nil, "", err
	}
	detailCols := filterReadableBindings(p.detail, rowFP)
	if len(detailCols) == 0 {
		return nil, "", resource.ErrForbidden
	}
	out, err := p.values(*row, detailCols)
	return out, w.store.historyRevision(*row), err
}
