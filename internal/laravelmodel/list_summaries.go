package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"github.com/assurrussa/flint/resource"
)

func validateFieldSummaries(fields []binding) error {
	for _, b := range fields {
		if len(b.field.Summaries) == 0 {
			continue
		}
		if !b.field.Read || b.field.HideOnIndex || b.relation || b.projection != nil {
			return fmt.Errorf("field %q: summaries require a readable, visible scalar column", b.field.Key)
		}
		seen := make(map[resource.SummaryKind]bool, len(b.field.Summaries))
		for _, kind := range b.field.Summaries {
			if seen[kind] {
				return fmt.Errorf("field %q: duplicate summary %q", b.field.Key, kind)
			}
			seen[kind] = true
			if err := validateSummaryKind(b.field, kind); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateSummaryKind(f resource.Field, kind resource.SummaryKind) error {
	switch kind {
	case resource.SummaryCount:
		return nil
	case resource.SummarySum, resource.SummaryAvg:
		if !isNumericSummaryKind(f.Kind) {
			return fmt.Errorf("field %q: summary %q requires an integer, float or decimal column", f.Key, kind)
		}
		return nil
	case resource.SummaryMin, resource.SummaryMax:
		if !isNumericSummaryKind(f.Kind) && f.Kind != resource.Date && f.Kind != resource.DateTime {
			return fmt.Errorf("field %q: summary %q requires a numeric or date column", f.Key, kind)
		}
		return nil
	default:
		return fmt.Errorf("field %q: unknown summary %q", f.Key, kind)
	}
}

func isNumericSummaryKind(kind string) bool {
	return kind == resource.Integer || kind == resource.Float || kind == resource.Decimal
}

type columnSummaryAcc struct {
	binding  binding
	count    int64
	numCount int64
	intSum   big.Int
	ratSum   big.Rat
	hasMin   bool
	hasMax   bool
	minRat   big.Rat
	maxRat   big.Rat
	minStr   string
	maxStr   string
	useRat   bool
	isDate   bool
}

func (s *store[T]) buildSummaryAccumulators(schemaFP resolvedFieldPolicy) []*columnSummaryAcc {
	var accs []*columnSummaryAcc
	for i := range s.fields {
		b := s.fields[i]
		if len(b.field.Summaries) == 0 || !schemaFP.canRead(b.field) {
			continue
		}
		accs = append(accs, &columnSummaryAcc{
			binding: b,
			useRat:  b.field.Kind == resource.Float || b.field.Kind == resource.Decimal,
			isDate:  b.field.Kind == resource.Date || b.field.Kind == resource.DateTime,
		})
	}
	return accs
}

func (s *store[T]) summaryRowIter(
	ctx context.Context, q *model.Builder[T], accs []*columnSummaryAcc,
) func(func(T, error) bool) {
	if s.options.AccessScopes != nil || s.hasRecordFieldPolicy() {
		return q.LazyByID(ctx, 100)
	}
	cols := make([]string, 0, len(accs)+1)
	cols = append(cols, s.key.field.Column)
	for _, a := range accs {
		if !slices.Contains(cols, a.binding.field.Column) {
			cols = append(cols, a.binding.field.Column)
		}
	}
	return q.Select(cols...).Cursor[T](ctx)
}

func (s *store[T]) computeListSummaries(
	ctx context.Context, filters map[string]string, mode resource.TrashedMode, schemaFP resolvedFieldPolicy,
) (map[string][]resource.SummaryItem, error) {
	accs := s.buildSummaryAccumulators(schemaFP)
	if len(accs) == 0 {
		return map[string][]resource.SummaryItem{}, nil
	}
	q, err := s.listQueryForMode(ctx, filters, mode, schemaFP)
	if err != nil {
		return nil, err
	}
	hiddenByRecord := make([]bool, len(accs))
	for row, iterErr := range s.summaryRowIter(ctx, q, accs) {
		if iterErr != nil {
			return nil, iterErr
		}
		if err := s.accumulateListSummaryRow(ctx, row, schemaFP, accs, hiddenByRecord); err != nil {
			return nil, err
		}
	}
	out := make(map[string][]resource.SummaryItem, len(accs))
	for i, a := range accs {
		if !hiddenByRecord[i] {
			out[a.binding.field.Key] = a.finish()
		}
	}
	return out, nil
}

func (s *store[T]) accumulateListSummaryRow(
	ctx context.Context, row T, schemaFP resolvedFieldPolicy, accs []*columnSummaryAcc, hidden []bool,
) error {
	if s.options.AccessScopes != nil {
		if err := s.checkVisibility(ctx, &row); err != nil {
			if errors.Is(err, resource.ErrNotFound) || errors.Is(err, resource.ErrForbidden) {
				return nil
			}
			return err
		}
	}
	rowFP := schemaFP
	if s.hasRecordFieldPolicy() {
		var err error
		rowFP, err = s.recordFieldPolicy(ctx, schemaFP, row)
		if err != nil {
			return err
		}
	}
	rv := reflect.ValueOf(row)
	for i, a := range accs {
		if !rowFP.canRead(a.binding.field) {
			hidden[i] = true
			continue
		}
		a.accumulate(rv)
	}
	return nil
}

func (a *columnSummaryAcc) accumulate(rv reflect.Value) {
	fv, err := rv.FieldByIndexErr(a.binding.index)
	if err != nil {
		return
	}
	if fv.Kind() == reflect.Pointer {
		if fv.IsNil() {
			return
		}
		fv = fv.Elem()
	}
	a.count++
	if a.isDate {
		a.accumulateDate(fv)
		return
	}
	if isNumericSummaryKind(a.binding.field.Kind) {
		a.accumulateNumeric(fv)
	}
}

func (a *columnSummaryAcc) accumulateDate(fv reflect.Value) {
	var formatted string
	switch v := fv.Interface().(type) {
	case date.Date:
		if v.IsZero() {
			return
		}
		formatted = v.String()
	case time.Time:
		if v.IsZero() {
			return
		}
		formatted = v.UTC().Format(time.RFC3339)
	default:
		return
	}
	if !a.hasMin || formatted < a.minStr {
		a.hasMin, a.minStr = true, formatted
	}
	if !a.hasMax || formatted > a.maxStr {
		a.hasMax, a.maxStr = true, formatted
	}
}

func (a *columnSummaryAcc) accumulateNumeric(fv reflect.Value) {
	var rat big.Rat
	switch a.binding.field.Kind {
	case resource.Integer:
		var bi big.Int
		switch {
		case fv.CanInt():
			bi.SetInt64(fv.Int())
		case fv.CanUint():
			bi.SetUint64(fv.Uint())
		default:
			return
		}
		a.intSum.Add(&a.intSum, &bi)
		rat.SetInt(&bi)
	case resource.Float:
		f := fv.Float()
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return
		}
		rat.SetFloat64(f)
		a.ratSum.Add(&a.ratSum, &rat)
	case resource.Decimal:
		d, ok := fv.Interface().(numeric.Decimal)
		if !ok {
			return
		}
		if _, ok := rat.SetString(d.String()); !ok {
			return
		}
		a.ratSum.Add(&a.ratSum, &rat)
	}
	a.numCount++
	if !a.hasMin || rat.Cmp(&a.minRat) < 0 {
		a.hasMin = true
		a.minRat.Set(&rat)
	}
	if !a.hasMax || rat.Cmp(&a.maxRat) > 0 {
		a.hasMax = true
		a.maxRat.Set(&rat)
	}
}

func (a *columnSummaryAcc) finish() []resource.SummaryItem {
	items := make([]resource.SummaryItem, 0, len(a.binding.field.Summaries))
	for _, kind := range a.binding.field.Summaries {
		items = append(items, resource.SummaryItem{
			Kind:  kind,
			Label: summaryDefaultLabel(kind),
			Value: a.formatValue(kind),
		})
	}
	return items
}

func (a *columnSummaryAcc) formatValue(kind resource.SummaryKind) string {
	switch kind {
	case resource.SummaryCount:
		return strconv.FormatInt(a.count, 10)
	case resource.SummarySum:
		switch {
		case a.numCount == 0:
			return "0"
		case a.useRat:
			return formatRat(&a.ratSum)
		default:
			return a.intSum.String()
		}
	case resource.SummaryAvg:
		if a.numCount == 0 {
			return "—"
		}
		var avg big.Rat
		if a.useRat {
			avg.Set(&a.ratSum)
		} else {
			avg.SetInt(&a.intSum)
		}
		var denom big.Rat
		denom.SetInt64(a.numCount)
		avg.Quo(&avg, &denom)
		return formatRat(&avg)
	case resource.SummaryMin:
		switch {
		case !a.hasMin:
			return "—"
		case a.isDate:
			return a.minStr
		case !a.useRat:
			return a.minRat.Num().String()
		default:
			return formatRat(&a.minRat)
		}
	case resource.SummaryMax:
		switch {
		case !a.hasMax:
			return "—"
		case a.isDate:
			return a.maxStr
		case !a.useRat:
			return a.maxRat.Num().String()
		default:
			return formatRat(&a.maxRat)
		}
	default:
		return "—"
	}
}

func formatRat(r *big.Rat) string {
	if r.IsInt() {
		return r.Num().String()
	}
	f, _ := r.Float64()
	return strconv.FormatFloat(f, 'f', 2, 64)
}

func summaryDefaultLabel(kind resource.SummaryKind) string {
	switch kind {
	case resource.SummarySum:
		return "Sum"
	case resource.SummaryAvg:
		return "Avg"
	case resource.SummaryMin:
		return "Min"
	case resource.SummaryMax:
		return "Max"
	case resource.SummaryCount:
		return "Count"
	default:
		return string(kind)
	}
}
