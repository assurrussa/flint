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
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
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
	if s.observe != nil {
		ctx = s.observe(ctx, s.descriptor.Key)
	}
	if s.options.AccessScopes == nil && !s.hasRecordFieldPolicy() {
		return s.computeSQLSummaries(ctx, q, accs)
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

type summarySlot struct {
	acc  *columnSummaryAcc
	kind resource.SummaryKind
}

func (s *store[T]) computeSQLSummaries(
	ctx context.Context, q *model.Builder[T], accs []*columnSummaryAcc,
) (map[string][]resource.SummaryItem, error) {
	conn, err := s.scopeConnection(ctx, q)
	if err != nil {
		return nil, err
	}
	cols := make([]string, 0, len(accs))
	var slots []summarySlot
	for _, a := range accs {
		if !slices.Contains(cols, a.binding.field.Column) {
			cols = append(cols, a.binding.field.Column)
		}
		for _, kind := range a.binding.field.Summaries {
			slots = append(slots, summarySlot{acc: a, kind: kind})
		}
	}
	dialect := conn.Dialect()
	exprs := make([]string, 0, len(slots))
	for i, slot := range slots {
		col := dialect.Quote(slot.acc.binding.field.Column)
		alias := dialect.Quote("s" + strconv.Itoa(i))
		exprs = append(exprs, summarySQLExpr(dialect, slot.acc.binding.field.Kind, slot.kind, col)+" AS "+alias)
	}
	sub := q.Reorder().Select(cols...)
	agg := db.TableSub(sub, "flint_summary").On(conn).SelectRaw(strings.Join(exprs, ", "))
	connCtx := conn.Context(ctx)
	sqlQuery, args, err := agg.ToSQL(connCtx)
	if err != nil {
		return nil, err
	}
	rawVals := make([]any, len(slots))
	ptrs := make([]any, len(slots))
	for i := range rawVals {
		ptrs[i] = &rawVals[i]
	}
	if err := conn.QueryRowContext(connCtx, sqlQuery, args...).Scan(ptrs...); err != nil {
		return nil, err
	}
	out := make(map[string][]resource.SummaryItem, len(accs))
	for i, slot := range slots {
		key := slot.acc.binding.field.Key
		out[key] = append(out[key], resource.SummaryItem{
			Kind:  slot.kind,
			Label: summaryDefaultLabel(slot.kind),
			Value: formatSQLSummaryValue(slot.acc.binding.field.Kind, slot.kind, rawVals[i]),
		})
	}
	return out, nil
}

func summarySQLExpr(dialect db.Dialect, fieldKind string, kind resource.SummaryKind, quotedCol string) string {
	switch kind {
	case resource.SummaryCount:
		return "COUNT(" + quotedCol + ")"
	case resource.SummarySum:
		return "SUM(" + quotedCol + ")"
	case resource.SummaryAvg:
		return "AVG(" + quotedCol + ")"
	case resource.SummaryMin:
		if dialect == db.SQLite && fieldKind == resource.Decimal {
			return "MIN(CAST(" + quotedCol + " AS REAL))"
		}
		return "MIN(" + quotedCol + ")"
	case resource.SummaryMax:
		if dialect == db.SQLite && fieldKind == resource.Decimal {
			return "MAX(CAST(" + quotedCol + " AS REAL))"
		}
		return "MAX(" + quotedCol + ")"
	default:
		return "COUNT(" + quotedCol + ")"
	}
}

func formatSQLSummaryValue(fieldKind string, kind resource.SummaryKind, raw any) string {
	if raw == nil {
		switch kind {
		case resource.SummaryCount, resource.SummarySum:
			return "0"
		default:
			return "—"
		}
	}
	switch kind {
	case resource.SummaryCount:
		if r, ok := parseSQLRat(raw); ok && r.IsInt() {
			return r.Num().String()
		}
		return fmt.Sprint(raw)
	case resource.SummarySum, resource.SummaryAvg:
		if r, ok := parseSQLRat(raw); ok {
			return formatRat(r)
		}
		return "—"
	case resource.SummaryMin, resource.SummaryMax:
		if fieldKind == resource.Date || fieldKind == resource.DateTime {
			return formatSQLDateSummary(fieldKind, raw)
		}
		if r, ok := parseSQLRat(raw); ok {
			if fieldKind == resource.Integer && r.IsInt() {
				return r.Num().String()
			}
			return formatRat(r)
		}
		return "—"
	default:
		return "—"
	}
}

func parseSQLRat(raw any) (*big.Rat, bool) {
	var r big.Rat
	switch v := raw.(type) {
	case int64:
		r.SetInt64(v)
		return &r, true
	case int32:
		r.SetInt64(int64(v))
		return &r, true
	case int:
		r.SetInt64(int64(v))
		return &r, true
	case uint64:
		var bi big.Int
		bi.SetUint64(v)
		r.SetInt(&bi)
		return &r, true
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, false
		}
		r.SetFloat64(v)
		return &r, true
	case float32:
		f := float64(v)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, false
		}
		r.SetFloat64(f)
		return &r, true
	case []byte:
		return parseSQLRatString(string(v))
	case string:
		return parseSQLRatString(v)
	default:
		return parseSQLRatString(fmt.Sprint(v))
	}
}

func parseSQLRatString(s string) (*big.Rat, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, false
	}
	var r big.Rat
	if _, ok := r.SetString(s); ok {
		return &r, true
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		r.SetFloat64(f)
		return &r, true
	}
	return nil, false
}

func formatSQLDateSummary(fieldKind string, raw any) string {
	switch v := raw.(type) {
	case date.Date:
		if v.IsZero() {
			return "—"
		}
		return v.String()
	case time.Time:
		if v.IsZero() {
			return "—"
		}
		if fieldKind == resource.Date {
			return v.Format("2006-01-02")
		}
		return v.UTC().Format(time.RFC3339)
	case []byte:
		return formatSQLDateString(fieldKind, string(v))
	case string:
		return formatSQLDateString(fieldKind, v)
	default:
		return formatSQLDateString(fieldKind, fmt.Sprint(v))
	}
}

func formatSQLDateString(fieldKind, s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "—"
	}
	if fieldKind == resource.Date {
		if len(s) >= 10 {
			if d, err := date.Parse(s[:10]); err == nil && !d.IsZero() {
				return d.String()
			}
		}
		return s
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999 -0700 MST",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			if t.IsZero() {
				return "—"
			}
			return t.UTC().Format(time.RFC3339)
		}
	}
	return s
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
	if a.isDate {
		if a.accumulateDate(fv) {
			a.count++
		}
		return
	}
	if isNumericSummaryKind(a.binding.field.Kind) {
		if a.accumulateNumeric(fv) {
			a.count++
		}
		return
	}
	a.count++
}

func (a *columnSummaryAcc) accumulateDate(fv reflect.Value) bool {
	var formatted string
	switch v := fv.Interface().(type) {
	case date.Date:
		if v.IsZero() {
			return false
		}
		formatted = v.String()
	case time.Time:
		if v.IsZero() {
			return false
		}
		formatted = v.UTC().Format(time.RFC3339)
	default:
		return false
	}
	if !a.hasMin || formatted < a.minStr {
		a.hasMin, a.minStr = true, formatted
	}
	if !a.hasMax || formatted > a.maxStr {
		a.hasMax, a.maxStr = true, formatted
	}
	return true
}

func (a *columnSummaryAcc) accumulateNumeric(fv reflect.Value) bool {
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
			return false
		}
		a.intSum.Add(&a.intSum, &bi)
		rat.SetInt(&bi)
	case resource.Float:
		f := fv.Float()
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return false
		}
		rat.SetFloat64(f)
		a.ratSum.Add(&a.ratSum, &rat)
	case resource.Decimal:
		d, ok := fv.Interface().(numeric.Decimal)
		if !ok {
			return false
		}
		if _, ok := rat.SetString(d.String()); !ok {
			return false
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
	return true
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
	return r.FloatString(2)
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
