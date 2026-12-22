package mcp

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

// Section is an application-owned resource or named action. Read and List
// enforce visibility. Validate must be side-effect free. Apply must verify
// ownership and revision under lock and write only in the supplied transaction.
type Section struct {
	Title     string
	Authorize func(context.Context, resource.Operation) error
	Read      func(context.Context, string) (SectionRecord, error)
	List      func(context.Context, resource.Query) (Page, error)
	Validate  func(context.Context, SectionRecord, map[string]any) error
	Apply     func(context.Context, SectionRecord, map[string]any) error
}

type SectionRecord struct {
	ID, Revision string
	Values       map[string]any
}

type sectionPlan struct {
	host Section
	spec Resource
}

func (s *Service) readPlan(spec Resource) (laravelmodel.ReadPlan, error) {
	host, ok := s.sections[spec.Key]
	if !ok {
		return laravelmodel.CompileRead(s.models[spec.Key], spec)
	}
	return CompileSectionRead(host, spec)
}

// CompileSectionRead shares the same host policy and field projection with panel drafts.
func CompileSectionRead(host Section, spec Resource) (laravelmodel.ReadPlan, error) {
	if spec.Key == "" || host.Title == "" || host.Authorize == nil || len(spec.Detail)+len(spec.List) == 0 ||
		len(spec.Detail) > 0 && host.Read == nil || len(spec.List) > 0 && host.List == nil ||
		len(spec.ProposeCreate)+len(spec.Summary) > 0 ||
		len(spec.ProposeUpdate) > 0 && (host.Apply == nil || host.Validate == nil) ||
		!subset(spec.ProposeUpdate, spec.Detail) || !subset(spec.List, spec.List) || !subset(spec.Detail, spec.Detail) ||
		!subset(spec.Filters, spec.List) || !subset(spec.Sorts, spec.List) || spec.PageSize < 0 || spec.PageSize > 100 {
		return nil, resource.ErrInvalidQuery
	}
	if len(spec.List) > 0 && spec.PageSize == 0 {
		spec.PageSize = 25
	}
	return &sectionPlan{host, spec}, nil
}

func sectionFields(keys []string) []Field {
	out := make([]Field, 0, len(keys))
	for _, key := range keys {
		out = append(out, Field{Key: key, Label: key, Kind: resource.Text})
	}
	return out
}

func (p *sectionPlan) Catalog() CatalogEntry {
	s := p.spec
	return CatalogEntry{
		Key: s.Key, Title: p.host.Title, List: sectionFields(s.List), Detail: sectionFields(s.Detail),
		Filters: sectionFields(s.Filters), Sorts: slices.Clone(s.Sorts), PageSize: s.PageSize,
	}
}

func (p *sectionPlan) Authorize(ctx context.Context) error {
	return p.host.Authorize(ctx, resource.List)
}

func projectSection(values map[string]any, keys []string) (map[string]any, error) {
	out := make(map[string]any, len(keys))
	for _, key := range keys {
		value, ok := values[key]
		if !ok {
			return nil, resource.ErrInvalidQuery
		}
		switch value.(type) {
		case string, bool, nil:
			out[key] = value
		default:
			return nil, resource.ErrInvalidQuery
		}
	}
	return out, nil
}

func (p *sectionPlan) List(ctx context.Context, q resource.Query) (Page, error) {
	if len(p.spec.List) == 0 {
		return Page{}, resource.ErrForbidden
	}
	if err := p.Authorize(ctx); err != nil {
		return Page{}, err
	}
	if q.Page < 0 || q.Page > 100 || q.Cursor != "" || q.View != "" || q.PageURL != nil ||
		q.PageSize != 0 && q.PageSize != p.spec.PageSize ||
		q.Sort != (resource.Sort{}) && (!slices.Contains(p.spec.Sorts, q.Sort.Key) ||
			q.Sort.Direction != resource.Ascending && q.Sort.Direction != resource.Descending) {
		return Page{}, resource.ErrInvalidQuery
	}
	for k, v := range q.Filters {
		if !slices.Contains(p.spec.Filters, k) || v == "" {
			return Page{}, resource.ErrInvalidQuery
		}
	}
	q.Page = max(1, q.Page)
	q.PageSize = p.spec.PageSize
	result, err := p.host.List(ctx, q)
	if err != nil {
		return Page{}, err
	}
	if len(result.Items) > q.PageSize {
		return Page{}, resource.ErrInvalidQuery
	}
	out := Page{
		Page: q.Page, PageSize: q.PageSize,
		HasNext: result.HasNext && q.Page < 100, Items: make([]map[string]any, 0, len(result.Items)),
	}
	for _, item := range result.Items {
		v, e := projectSection(item, p.spec.List)
		if e != nil {
			return Page{}, e
		}
		out.Items = append(out.Items, v)
	}
	return out, nil
}

func (p *sectionPlan) ReadVersion(ctx context.Context, id string) (map[string]any, string, error) {
	if id == "" || len(p.spec.Detail) == 0 {
		return nil, "", resource.ErrForbidden
	}
	if err := p.Authorize(ctx); err != nil {
		return nil, "", err
	}
	r, err := p.host.Read(ctx, id)
	if err != nil {
		return nil, "", err
	}
	if r.ID != id {
		return nil, "", resource.ErrNotFound
	}
	out, err := projectSection(r.Values, p.spec.Detail)
	return out, r.Revision, err
}

func (p *sectionPlan) Read(ctx context.Context, id string) (map[string]any, error) {
	values, _, err := p.ReadVersion(ctx, id)
	return values, err
}

type sectionWriter struct{ sectionPlan }

func (p *sectionWriter) TitleField() string { return "" }
func (p *sectionWriter) Fields(op resource.Operation) []Field {
	if op != resource.Update {
		return nil
	}
	return sectionFields(p.spec.ProposeUpdate)
}

func (p *sectionWriter) Authorize(ctx context.Context, op resource.Operation) error {
	if op != resource.Update {
		return resource.ErrForbidden
	}
	if err := p.sectionPlan.Authorize(ctx); err != nil {
		return err
	}
	return p.host.Authorize(ctx, op)
}

func (p *sectionWriter) prepare(ctx context.Context, op resource.Operation, id string,
	values map[string]any,
) (laravelmodel.ProposalCandidate, SectionRecord, error) {
	var c laravelmodel.ProposalCandidate
	var record SectionRecord
	if err := p.Authorize(ctx, op); err != nil {
		return c, record, err
	}
	if len(values) == 0 {
		return c, record, resource.ErrInvalidQuery
	}
	for k, v := range values {
		text, ok := v.(string)
		if !ok || !utf8.ValidString(text) || strings.ContainsRune(text, 0) || !slices.Contains(p.spec.ProposeUpdate, k) {
			return c, record, resource.ErrInvalidQuery
		}
	}
	current, revision, err := p.ReadVersion(ctx, id)
	if err != nil {
		return c, record, err
	}
	if revision == "" {
		return c, record, resource.ErrForbidden
	}
	record = SectionRecord{ID: id, Revision: revision, Values: current}
	if err = p.host.Validate(ctx, record, values); err != nil {
		return c, record, err
	}
	c = laravelmodel.ProposalCandidate{ID: id, Revision: revision, Operation: op}
	for _, key := range p.spec.ProposeUpdate {
		if v, ok := values[key]; ok && current[key] != v {
			c.Changes = append(c.Changes, ProposalChange{Field: key, Label: key, Before: current[key], After: v})
		}
	}
	return c, record, nil
}

func (p *sectionWriter) Prepare(ctx context.Context, op resource.Operation, id string,
	values map[string]any,
) (laravelmodel.ProposalCandidate, error) {
	c, _, err := p.prepare(ctx, op, id, values)
	return c, err
}

func (p *sectionWriter) Review(ctx context.Context, c laravelmodel.ProposalCandidate, applied string) (string, error) {
	if applied != "" && applied != c.ID {
		return "", resource.ErrNotFound
	}
	if err := p.Authorize(ctx, c.Operation); err != nil {
		return "", err
	}
	_, err := p.Read(ctx, c.ID)
	return "", err
}

func (p *sectionWriter) Apply(ctx context.Context, c laravelmodel.ProposalCandidate, id string,
	before func() error,
) (string, error) {
	if !db.InTransaction(ctx) || !accesscheck.AllowsMutation(ctx) || id == "" || before == nil {
		return "", resource.ErrForbidden
	}
	values := make(map[string]any)
	for _, item := range c.Changes {
		values[item.Field] = item.After
	}
	fresh, record, err := p.prepare(ctx, c.Operation, c.ID, values)
	if err != nil {
		return "", err
	}
	if !reflect.DeepEqual(fresh, c) {
		return "", laravelmodel.ErrProposalStale
	}
	if err = before(); err != nil {
		return "", err
	}
	if err = p.host.Apply(ctx, record, values); err != nil {
		return "", err
	}
	return c.ID, nil
}
