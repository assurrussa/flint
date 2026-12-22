package laravelmodel

import (
	"context"
	"math/big"
	"reflect"
	"slices"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

// ReadSummary reports exact decimal integers. The catalog carries currency and
// scale for each summed field, as it does for individual records.
type ReadSummary struct {
	Count int64             `json:"count"`
	Sums  map[string]string `json:"sums"`
}

// Summarize does not use the external page window. An additional authorization
// failure on any row discards the entire result.
func Summarize(ctx context.Context, plan ReadPlan, filters map[string]string) (ReadSummary, error) {
	reader, ok := plan.(interface {
		summarize(ctx context.Context, filters map[string]string) (ReadSummary, error)
	})
	if !ok {
		return ReadSummary{}, resource.ErrForbidden
	}
	return reader.summarize(ctx, filters)
}

func (p *readProjection[T]) summarize(ctx context.Context, filters map[string]string) (ReadSummary, error) {
	if len(p.sums) == 0 {
		return ReadSummary{}, resource.ErrForbidden
	}
	if err := p.Authorize(ctx); err != nil {
		return ReadSummary{}, err
	}
	schemaFP, err := p.store.schemaFieldPolicy(ctx)
	if err != nil {
		return ReadSummary{}, err
	}
	sums := filterReadableBindings(p.sums, schemaFP)
	if len(sums) == 0 {
		return ReadSummary{}, resource.ErrForbidden
	}
	if !p.acceptsFor(resource.Query{Filters: filters}, p.sortsFor(schemaFP), p.filtersFor(schemaFP)) {
		return ReadSummary{}, resource.ErrInvalidQuery
	}
	q, err := p.store.listQueryFor(ctx, filters, false, schemaFP)
	if err != nil {
		return ReadSummary{}, err
	}
	if err = p.checkSummaryVisibility(ctx); err != nil {
		return ReadSummary{}, err
	}
	return p.streamSummaryFor(ctx, q, sums, schemaFP)
}

// Without row scopes a Check can still deny a request allowed by QueryGrants.
// Check on both sides of the cursor so policy code may run its own queries.
func (p *readProjection[T]) checkSummaryVisibility(ctx context.Context) error {
	if p.store.options.AccessScopes != nil {
		return nil
	}
	return p.store.checkVisibility(ctx, new(T))
}

func (p *readProjection[T]) streamSummaryFor(
	ctx context.Context, q *model.Builder[T], sums []binding, schemaFP resolvedFieldPolicy,
) (ReadSummary, error) {
	// The fast path streams only the approved columns. A scope or record field
	// policy can inspect additional columns or loaded relationships.
	keys := make([]string, len(sums))
	for i, b := range sums {
		keys[i] = b.field.Column
	}
	rows := q.Select(keys...).Cursor[T](ctx)
	if p.store.options.AccessScopes != nil || p.store.hasRecordFieldPolicy() {
		rows = q.LazyByID(ctx, 100)
	}
	var result ReadSummary
	totals := make([]big.Int, len(sums))
	for row, e := range rows {
		if e != nil {
			return ReadSummary{}, e
		}
		if e = p.accumulateSummaryRow(ctx, row, sums, schemaFP, totals); e != nil {
			return ReadSummary{}, e
		}
		result.Count++
	}
	if err := p.checkSummaryVisibility(ctx); err != nil {
		return ReadSummary{}, err
	}
	result.Sums = make(map[string]string, len(sums))
	for i, b := range sums {
		result.Sums[b.field.Key] = totals[i].String()
	}
	return result, nil
}

func (p *readProjection[T]) accumulateSummaryRow(
	ctx context.Context, row T, sums []binding, schemaFP resolvedFieldPolicy, totals []big.Int,
) error {
	if p.store.options.AccessScopes != nil {
		if err := p.store.checkVisibility(ctx, &row); err != nil {
			return err
		}
	}
	if p.store.hasRecordFieldPolicy() {
		rowFP, err := p.store.recordFieldPolicy(ctx, schemaFP, row)
		if err != nil {
			return err
		}
		for _, b := range sums {
			if !rowFP.canRead(b.field) {
				return resource.ErrForbidden
			}
		}
	}
	for i, b := range sums {
		v, fieldErr := reflect.ValueOf(row).FieldByIndexErr(b.index)
		if fieldErr != nil {
			return resource.ErrInvalidQuery
		}
		var n big.Int
		switch {
		case v.CanInt():
			n.SetInt64(v.Int())
		case v.CanUint():
			n.SetUint64(v.Uint())
		default:
			return resource.ErrInvalidQuery
		}
		totals[i].Add(&totals[i], &n)
	}
	return nil
}

func (p *readProjection[T]) compileSummary(spec ReadSpec, available map[string]binding) error {
	for i, k := range spec.Summary {
		b, ok := available[k]
		if !ok || !slices.Contains(spec.List, k) || slices.Contains(spec.Summary[:i], k) || b.field.Kind != resource.Integer ||
			b.field.Nullable || b.field.Column == p.store.key.field.Column || b.typ.Kind() == reflect.Pointer {
			return resource.ErrInvalidQuery
		}
		p.sums = append(p.sums, b)
	}
	return nil
}
