package dashboard

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/identifier"
)

// Period defines a current time window and its equal-length previous window
// for declarative dashboard metric comparisons.
type Period struct {
	loc  *time.Location
	now  func() time.Time
	days int
	kind string
	from time.Time
	to   time.Time
}

const (
	periodKindDays   = "days"
	periodKindMonth  = "month"
	periodKindCustom = "custom"
)

// Last7Days returns a rolling 7-day window compared to the preceding 7 days.
func Last7Days() Period { return Period{days: 7, kind: periodKindDays} }

// Last30Days returns a rolling 30-day window compared to the preceding 30 days.
func Last30Days() Period { return Period{days: 30, kind: periodKindDays} }

// Last90Days returns a rolling 90-day window compared to the preceding 90 days.
func Last90Days() Period { return Period{days: 90, kind: periodKindDays} }

// ThisMonth returns the current calendar month compared to the previous month.
func ThisMonth() Period { return Period{kind: periodKindMonth} }

// CustomPeriod compares [from, to) against the immediately preceding window of equal duration.
func CustomPeriod(from, to time.Time) Period {
	return Period{kind: periodKindCustom, from: from, to: to}
}

// In sets the timezone used to compute period boundaries (defaults to time.UTC).
func (p Period) In(loc *time.Location) Period {
	p.loc = loc
	return p
}

// WithNow overrides the clock source for deterministic tests.
func (p Period) WithNow(now func() time.Time) Period {
	p.now = now
	return p
}

func (p Period) bounds() (curStart, curEnd, prevStart, prevEnd time.Time, ok bool) {
	loc := p.loc
	if loc == nil {
		loc = time.UTC
	}
	clock := p.now
	if clock == nil {
		clock = time.Now
	}
	now := clock().In(loc)
	switch p.kind {
	case periodKindDays:
		if p.days <= 0 {
			return curStart, curEnd, prevStart, prevEnd, false
		}
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		curEnd = today.AddDate(0, 0, 1)
		curStart = curEnd.AddDate(0, 0, -p.days)
		prevEnd = curStart
		prevStart = prevEnd.AddDate(0, 0, -p.days)
		return curStart, curEnd, prevStart, prevEnd, true
	case periodKindMonth:
		curStart = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		curEnd = curStart.AddDate(0, 1, 0)
		prevStart = curStart.AddDate(0, -1, 0)
		prevEnd = curStart
		return curStart, curEnd, prevStart, prevEnd, true
	case periodKindCustom:
		if !p.to.After(p.from) {
			return curStart, curEnd, prevStart, prevEnd, false
		}
		dur := p.to.Sub(p.from)
		return p.from, p.to, p.from.Add(-dur), p.from, true
	default:
		return curStart, curEnd, prevStart, prevEnd, false
	}
}

func formatDelta(current, previous float64) *WidgetDelta {
	if previous == 0 {
		if current == 0 {
			return &WidgetDelta{Text: "0%", Tone: "neutral"}
		}
		if current > 0 {
			return &WidgetDelta{Text: "+100%", Tone: "success"}
		}
		return &WidgetDelta{Text: "-100%", Tone: "danger"}
	}
	pct := ((current - previous) / math.Abs(previous)) * 100
	rounded := math.Round(pct*10) / 10
	switch {
	case rounded > 0:
		return &WidgetDelta{Text: fmt.Sprintf("+%.1f%%", rounded), Tone: "success"}
	case rounded < 0:
		return &WidgetDelta{Text: fmt.Sprintf("%.1f%%", rounded), Tone: "danger"}
	default:
		return &WidgetDelta{Text: "0%", Tone: "neutral"}
	}
}

func validColumn(name string) bool {
	return name != "" && identifier.Field.MatchString(name)
}

func modelAggregateQuery[T any](
	r *web.Request, scope func(*web.Request, *model.Builder[T]) (*model.Builder[T], error),
) (*model.Builder[T], error) {
	q := model.Query[T]()
	if scope != nil {
		var err error
		q, err = scope(r, q)
		if err != nil {
			return nil, err
		}
		if q == nil {
			return nil, errors.New("dashboard: metric scope returned nil builder")
		}
	}
	return q, nil
}

// CountModel counts rows of T matching scope within period's current window
// and computes the delta badge against the preceding equal-length window.
// Scope is required to keep viewer/tenant authorization explicit.
func CountModel[T any](
	s MetricSpec, timeCol string, period Period,
	scope func(*web.Request, *model.Builder[T]) (*model.Builder[T], error),
) Widget {
	if scope == nil || !validColumn(timeCol) {
		return s.build(nil)
	}
	if _, _, _, _, ok := period.bounds(); !ok {
		return s.build(nil)
	}
	return s.MetricValue(func(r *web.Request) (string, *WidgetDelta, error) {
		curStart, curEnd, prevStart, prevEnd, ok := period.bounds()
		if !ok {
			return "", nil, errors.New("dashboard: invalid metric period")
		}
		curQ, err := modelAggregateQuery(r, scope)
		if err != nil {
			return "", nil, err
		}
		cur, err := curQ.Where(timeCol, ">=", curStart).Where(timeCol, "<", curEnd).Count(r)
		if err != nil {
			return "", nil, err
		}
		prevQ, err := modelAggregateQuery(r, scope)
		if err != nil {
			return "", nil, err
		}
		prev, err := prevQ.Where(timeCol, ">=", prevStart).Where(timeCol, "<", prevEnd).Count(r)
		if err != nil {
			return "", nil, err
		}
		return strconv.Itoa(cur), formatDelta(float64(cur), float64(prev)), nil
	})
}

// SumModel sums valueCol on rows of T matching scope within period's current window
// and computes the delta badge against the preceding equal-length window.
func SumModel[T any](
	s MetricSpec, valueCol, timeCol string, period Period, format func(float64) string,
	scope func(*web.Request, *model.Builder[T]) (*model.Builder[T], error),
) Widget {
	if scope == nil || !validColumn(valueCol) || !validColumn(timeCol) {
		return s.build(nil)
	}
	if _, _, _, _, ok := period.bounds(); !ok {
		return s.build(nil)
	}
	if format == nil {
		format = func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	}
	return s.MetricValue(func(r *web.Request) (string, *WidgetDelta, error) {
		curStart, curEnd, prevStart, prevEnd, ok := period.bounds()
		if !ok {
			return "", nil, errors.New("dashboard: invalid metric period")
		}
		curQ, err := modelAggregateQuery(r, scope)
		if err != nil {
			return "", nil, err
		}
		cur, err := curQ.Where(timeCol, ">=", curStart).Where(timeCol, "<", curEnd).Sum[float64](r, valueCol)
		if err != nil {
			return "", nil, err
		}
		prevQ, err := modelAggregateQuery(r, scope)
		if err != nil {
			return "", nil, err
		}
		prev, err := prevQ.Where(timeCol, ">=", prevStart).Where(timeCol, "<", prevEnd).Sum[float64](r, valueCol)
		if err != nil {
			return "", nil, err
		}
		return format(cur), formatDelta(cur, prev), nil
	})
}

// AvgModel averages valueCol on rows of T matching scope within period's current window
// and computes the delta badge against the preceding equal-length window.
func AvgModel[T any](
	s MetricSpec, valueCol, timeCol string, period Period, format func(float64) string,
	scope func(*web.Request, *model.Builder[T]) (*model.Builder[T], error),
) Widget {
	if scope == nil || !validColumn(valueCol) || !validColumn(timeCol) {
		return s.build(nil)
	}
	if _, _, _, _, ok := period.bounds(); !ok {
		return s.build(nil)
	}
	if format == nil {
		format = func(v float64) string { return fmt.Sprintf("%.2f", v) }
	}
	return s.MetricValue(func(r *web.Request) (string, *WidgetDelta, error) {
		curStart, curEnd, prevStart, prevEnd, ok := period.bounds()
		if !ok {
			return "", nil, errors.New("dashboard: invalid metric period")
		}
		curQ, err := modelAggregateQuery(r, scope)
		if err != nil {
			return "", nil, err
		}
		curPtr, err := curQ.Where(timeCol, ">=", curStart).Where(timeCol, "<", curEnd).Avg[*float64](r, valueCol)
		if err != nil {
			return "", nil, err
		}
		prevQ, err := modelAggregateQuery(r, scope)
		if err != nil {
			return "", nil, err
		}
		prevPtr, err := prevQ.Where(timeCol, ">=", prevStart).Where(timeCol, "<", prevEnd).Avg[*float64](r, valueCol)
		if err != nil {
			return "", nil, err
		}
		var cur, prev float64
		if curPtr != nil {
			cur = *curPtr
		}
		if prevPtr != nil {
			prev = *prevPtr
		}
		return format(cur), formatDelta(cur, prev), nil
	})
}

// TrendInterval selects the bucket granularity for time-series chart helpers.
type TrendInterval string

const (
	ByDay   TrendInterval = "day"
	ByWeek  TrendInterval = "week"
	ByMonth TrendInterval = "month"
)

// TrendBuckets configures a zero-filled sequence of time-series buckets.
type TrendBuckets struct {
	Interval TrendInterval
	Count    int
	loc      *time.Location
	now      func() time.Time
}

// LastNDays builds n daily buckets ending with today.
func LastNDays(n int) TrendBuckets { return TrendBuckets{Interval: ByDay, Count: n} }

// LastNWeeks builds n weekly buckets (Monday start) ending with the current week.
func LastNWeeks(n int) TrendBuckets { return TrendBuckets{Interval: ByWeek, Count: n} }

// LastNMonths builds n monthly buckets ending with the current month.
func LastNMonths(n int) TrendBuckets { return TrendBuckets{Interval: ByMonth, Count: n} }

// In sets the timezone used to compute bucket boundaries (defaults to time.UTC).
func (b TrendBuckets) In(loc *time.Location) TrendBuckets {
	b.loc = loc
	return b
}

// WithNow overrides the clock source for deterministic tests.
func (b TrendBuckets) WithNow(now func() time.Time) TrendBuckets {
	b.now = now
	return b
}

func (b TrendBuckets) resolve() (starts []time.Time, labels []string, end time.Time, loc *time.Location, ok bool) {
	if b.Count <= 0 || b.Count > 366 {
		return nil, nil, time.Time{}, nil, false
	}
	loc = b.loc
	if loc == nil {
		loc = time.UTC
	}
	clock := b.now
	if clock == nil {
		clock = time.Now
	}
	now := clock().In(loc)
	starts = make([]time.Time, b.Count)
	labels = make([]string, b.Count)
	switch b.Interval {
	case ByDay:
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		end = today.AddDate(0, 0, 1)
		for i := range b.Count {
			t := today.AddDate(0, 0, -(b.Count - 1 - i))
			starts[i] = t
			labels[i] = t.Format("2006-01-02")
		}
		return starts, labels, end, loc, true
	case ByWeek:
		offset := (int(now.Weekday()) + 6) % 7
		monday := time.Date(now.Year(), now.Month(), now.Day()-offset, 0, 0, 0, 0, loc)
		end = monday.AddDate(0, 0, 7)
		for i := range b.Count {
			t := monday.AddDate(0, 0, -7*(b.Count-1-i))
			starts[i] = t
			labels[i] = t.Format("2006-01-02")
		}
		return starts, labels, end, loc, true
	case ByMonth:
		first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		end = first.AddDate(0, 1, 0)
		for i := range b.Count {
			t := first.AddDate(0, -(b.Count - 1 - i), 0)
			starts[i] = t
			labels[i] = t.Format("2006-01")
		}
		return starts, labels, end, loc, true
	default:
		return nil, nil, time.Time{}, nil, false
	}
}

func (b TrendBuckets) bucketKey(t time.Time, loc *time.Location) string {
	t = t.In(loc)
	switch b.Interval {
	case ByDay:
		return t.Format("2006-01-02")
	case ByWeek:
		offset := (int(t.Weekday()) + 6) % 7
		monday := time.Date(t.Year(), t.Month(), t.Day()-offset, 0, 0, 0, 0, loc)
		return monday.Format("2006-01-02")
	case ByMonth:
		return t.Format("2006-01")
	default:
		return ""
	}
}

func fieldIndexByColumn(typ reflect.Type, col string) ([]int, bool) {
	for _, f := range db.Fields(typ) {
		if f.Column == col {
			return f.Index, true
		}
	}
	return nil, false
}

func extractTime(val reflect.Value, loc *time.Location) (time.Time, bool) {
	val = reflect.Indirect(val)
	if !val.IsValid() {
		return time.Time{}, false
	}
	if t, ok := val.Interface().(time.Time); ok {
		return t, !t.IsZero()
	}
	if d, ok := val.Interface().(date.Date); ok {
		if d.IsZero() {
			return time.Time{}, false
		}
		return d.In(loc), true
	}
	if val.Kind() == reflect.String {
		s := strings.TrimSpace(val.String())
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", time.DateOnly} {
			if t, err := time.ParseInLocation(layout, s, loc); err == nil {
				return t, true
			}
		}
	}
	return time.Time{}, false
}

func extractFloat(val reflect.Value) (float64, bool) {
	val = reflect.Indirect(val)
	if !val.IsValid() {
		return 0, false
	}
	switch val.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(val.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(val.Uint()), true
	case reflect.Float32, reflect.Float64:
		return val.Float(), true
	default:
		return 0, false
	}
}

// TrendCount groups scoped rows of T into zero-filled day/week/month count buckets
// compatible across SQLite, PostgreSQL, and MySQL.
func TrendCount[T any](
	s RowsSpec, seriesName, timeCol string, buckets TrendBuckets,
	scope func(*web.Request, *model.Builder[T]) (*model.Builder[T], error),
) Widget {
	return trendModel(s, seriesName, "", timeCol, buckets, scope, false)
}

// TrendSum groups scoped rows of T into zero-filled day/week/month sum buckets
// compatible across SQLite, PostgreSQL, and MySQL.
func TrendSum[T any](
	s RowsSpec, seriesName, valueCol, timeCol string, buckets TrendBuckets,
	scope func(*web.Request, *model.Builder[T]) (*model.Builder[T], error),
) Widget {
	if !validColumn(valueCol) {
		return s.build(nil)
	}
	return trendModel(s, seriesName, valueCol, timeCol, buckets, scope, true)
}

func trendModel[T any](
	s RowsSpec, seriesName, valueCol, timeCol string, buckets TrendBuckets,
	scope func(*web.Request, *model.Builder[T]) (*model.Builder[T], error),
	sum bool,
) Widget {
	if scope == nil || !validColumn(timeCol) {
		return s.build(nil)
	}
	if _, _, _, _, ok := buckets.resolve(); !ok {
		return s.build(nil)
	}
	typ := reflect.TypeFor[T]()
	timeIdx, ok := fieldIndexByColumn(typ, timeCol)
	if !ok {
		return s.build(nil)
	}
	var valIdx []int
	if sum {
		valIdx, ok = fieldIndexByColumn(typ, valueCol)
		if !ok {
			return s.build(nil)
		}
	}
	seriesKey := strings.ToLower(strings.TrimSpace(seriesName))
	if seriesKey == "" {
		seriesKey = "series"
		seriesName = s.widget.Title
	}
	return s.Series(func(r *web.Request) (WidgetChart, error) {
		starts, labels, end, loc, ok := buckets.resolve()
		if !ok {
			return WidgetChart{}, errors.New("dashboard: invalid trend buckets")
		}
		q, err := modelAggregateQuery(r, scope)
		if err != nil {
			return WidgetChart{}, err
		}
		selectCols := []string{timeCol}
		if sum {
			selectCols = append(selectCols, valueCol)
		}
		rows, err := q.Select(selectCols...).
			Where(timeCol, ">=", starts[0]).
			Where(timeCol, "<", end).
			Get[T](r)
		if err != nil {
			return WidgetChart{}, err
		}
		totals := sumTrendRows(rows, timeIdx, valIdx, sum, buckets, loc, len(labels))
		points := make([]ChartPoint, len(labels))
		for i, label := range labels {
			points[i] = ChartPoint{Label: label, Value: totals[label]}
		}
		return WidgetChart{
			Type: "area",
			Series: []ChartSeries{{
				Key:    seriesKey,
				Label:  seriesName,
				Points: points,
			}},
		}, nil
	})
}

func sumTrendRows[T any](
	rows []T, timeIdx, valIdx []int, sum bool, buckets TrendBuckets, loc *time.Location, capacity int,
) map[string]float64 {
	totals := make(map[string]float64, capacity)
	for _, row := range rows {
		rv := reflect.ValueOf(row)
		tv, err := rv.FieldByIndexErr(timeIdx)
		if err != nil {
			continue
		}
		ts, valid := extractTime(tv, loc)
		if !valid {
			continue
		}
		key := buckets.bucketKey(ts, loc)
		if !sum {
			totals[key]++
			continue
		}
		vv, err := rv.FieldByIndexErr(valIdx)
		if err != nil {
			continue
		}
		if num, ok := extractFloat(vv); ok {
			totals[key] += num
		}
	}
	return totals
}
