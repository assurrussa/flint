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
	if !p.accepts(resource.Query{Filters: filters}) {
		return ReadSummary{}, resource.ErrInvalidQuery
	}
	q, err := p.store.listQuery(ctx, filters, false)
	if err != nil {
		return ReadSummary{}, err
	}
	if err = p.checkSummaryVisibility(ctx); err != nil {
		return ReadSummary{}, err
	}
	return p.streamSummary(ctx, q)
}

// Without row scopes a Check can still deny a request allowed by QueryGrants.
// Check on both sides of the cursor so policy code may run its own queries.
func (p *readProjection[T]) checkSummaryVisibility(ctx context.Context) error {
	if p.store.options.AccessScopes != nil {
		return nil
	}
	return p.store.checkVisibility(ctx, new(T))
}

func (p *readProjection[T]) streamSummary(ctx context.Context, q *model.Builder[T]) (ReadSummary, error) {
	// The fast path streams only the approved columns. A scope resolver can
	// depend on loaded relationships, so retain the host's preloads in that case.
	keys := make([]string, len(p.sums))
	for i, b := range p.sums {
		keys[i] = b.field.Column
	}
	rows := q.Select(keys...).Cursor[T](ctx)
	if p.store.options.AccessScopes != nil {
		rows = q.LazyByID(ctx, 100)
	}
	var result ReadSummary
	totals := make([]big.Int, len(p.sums))
	for row, e := range rows {
		if e != nil {
			return ReadSummary{}, e
		}
		if p.store.options.AccessScopes != nil {
			if e = p.store.checkVisibility(ctx, &row); e != nil {
				return ReadSummary{}, e
			}
		}
		for i, b := range p.sums {
			v, fieldErr := reflect.ValueOf(row).FieldByIndexErr(b.index)
			if fieldErr != nil {
				return ReadSummary{}, resource.ErrInvalidQuery
			}
			var n big.Int
			switch {
			case v.CanInt():
				n.SetInt64(v.Int())
			case v.CanUint():
				n.SetUint64(v.Uint())
			default:
				return ReadSummary{}, resource.ErrInvalidQuery
			}
			totals[i].Add(&totals[i], &n)
		}
		result.Count++
	}
	if err := p.checkSummaryVisibility(ctx); err != nil {
		return ReadSummary{}, err
	}
	result.Sums = make(map[string]string, len(p.sums))
	for i, b := range p.sums {
		result.Sums[b.field.Key] = totals[i].String()
	}
	return result, nil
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
