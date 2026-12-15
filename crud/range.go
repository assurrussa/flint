package crud

import (
	"math"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"github.com/assurrussa/flint/resource"
)

const rangeSeparator = ".."

// IntRange filters an integer column by an inclusive "min..max" query string.
// Either bound may be omitted (e.g. "100.." or "..500").
func IntRange[T any](key, label, column string) Filter[T] {
	return rangeFilter[T](key, label, resource.IntRange, column, func(raw string) (Predicate[T], error) {
		lowRaw, highRaw, err := splitRange(raw)
		if err != nil {
			return nil, err
		}
		var low, high int64
		var hasLow, hasHigh bool
		if lowRaw != "" {
			low, err = strconv.ParseInt(lowRaw, 10, 64)
			if err != nil {
				return nil, resource.ErrInvalidQuery
			}
			hasLow = true
		}
		if highRaw != "" {
			high, err = strconv.ParseInt(highRaw, 10, 64)
			if err != nil {
				return nil, resource.ErrInvalidQuery
			}
			hasHigh = true
		}
		if hasLow && hasHigh && low > high {
			return nil, resource.ErrInvalidQuery
		}
		return applyRangeBounds[T](column, hasLow, low, hasHigh, high, "<="), nil
	})
}

// DateRange filters a calendar date column (date.Date) by an inclusive "YYYY-MM-DD..YYYY-MM-DD" range.
func DateRange[T any](key, label, column string) Filter[T] {
	return rangeFilter[T](key, label, resource.DateRange, column, func(raw string) (Predicate[T], error) {
		low, hasLow, high, hasHigh, err := parseDateBounds(raw)
		if err != nil {
			return nil, err
		}
		return applyRangeBounds[T](column, hasLow, low, hasHigh, high, "<="), nil
	})
}

// DateTimeRange filters a timestamp column (time.Time) by calendar dates "YYYY-MM-DD..YYYY-MM-DD"
// using a half-open UTC interval [from 00:00:00Z, to+1d 00:00:00Z) so the end day is fully included.
func DateTimeRange[T any](key, label, column string) Filter[T] {
	return rangeFilter[T](key, label, resource.DateRange, column, func(raw string) (Predicate[T], error) {
		low, hasLow, high, hasHigh, err := parseDateBounds(raw)
		if err != nil {
			return nil, err
		}
		var lowTime, highTime time.Time
		if hasLow {
			lowTime = low.In(time.UTC)
		}
		if hasHigh {
			highTime = high.AddDays(1).In(time.UTC)
		}
		return applyRangeBounds[T](column, hasLow, lowTime, hasHigh, highTime, "<"), nil
	})
}

// DecimalRange filters a numeric.Decimal column by an inclusive "min..max" range.
func DecimalRange[T any](key, label, column string) Filter[T] {
	return rangeFilter[T](key, label, resource.DecimalRange, column, func(raw string) (Predicate[T], error) {
		lowRaw, highRaw, err := splitRange(raw)
		if err != nil {
			return nil, err
		}
		var low, high numeric.Decimal
		var hasLow, hasHigh bool
		if lowRaw != "" {
			low, err = numeric.Parse(lowRaw)
			if err != nil {
				return nil, resource.ErrInvalidQuery
			}
			hasLow = true
		}
		if highRaw != "" {
			high, err = numeric.Parse(highRaw)
			if err != nil {
				return nil, resource.ErrInvalidQuery
			}
			hasHigh = true
		}
		if hasLow && hasHigh && low.Cmp(high) > 0 {
			return nil, resource.ErrInvalidQuery
		}
		return applyRangeBounds[T](column, hasLow, low, hasHigh, high, "<="), nil
	})
}

// NumberRange filters a floating-point column by an inclusive "min..max" range, rejecting NaN and Inf.
func NumberRange[T any](key, label, column string) Filter[T] {
	return rangeFilter[T](key, label, resource.NumberRange, column, func(raw string) (Predicate[T], error) {
		lowRaw, highRaw, err := splitRange(raw)
		if err != nil {
			return nil, err
		}
		var low, high float64
		var hasLow, hasHigh bool
		if lowRaw != "" {
			low, err = strconv.ParseFloat(lowRaw, 64)
			if err != nil || math.IsNaN(low) || math.IsInf(low, 0) {
				return nil, resource.ErrInvalidQuery
			}
			hasLow = true
		}
		if highRaw != "" {
			high, err = strconv.ParseFloat(highRaw, 64)
			if err != nil || math.IsNaN(high) || math.IsInf(high, 0) {
				return nil, resource.ErrInvalidQuery
			}
			hasHigh = true
		}
		if hasLow && hasHigh && low > high {
			return nil, resource.ErrInvalidQuery
		}
		return applyRangeBounds[T](column, hasLow, low, hasHigh, high, "<="), nil
	})
}

func rangeFilter[T any](
	key, label, kind, column string, prepare func(string) (Predicate[T], error),
) Filter[T] {
	filter := Filter[T]{descriptor: resource.Filter{Key: key, Label: label, Kind: kind}}
	if strings.TrimSpace(column) == "" {
		return filter
	}
	filter.prepare = prepare
	return filter
}

func splitRange(raw string) (low, high string, err error) {
	var ok bool
	low, high, ok = strings.Cut(raw, rangeSeparator)
	if !ok || strings.Contains(high, rangeSeparator) {
		return "", "", resource.ErrInvalidQuery
	}
	low, high = strings.TrimSpace(low), strings.TrimSpace(high)
	if low == "" && high == "" {
		return "", "", resource.ErrInvalidQuery
	}
	return low, high, nil
}

func parseDateBounds(raw string) (date.Date, bool, date.Date, bool, error) {
	lowRaw, highRaw, err := splitRange(raw)
	if err != nil {
		return date.Date{}, false, date.Date{}, false, err
	}
	var low, high date.Date
	var hasLow, hasHigh bool
	if lowRaw != "" {
		low, err = date.Parse(lowRaw)
		if err != nil {
			return date.Date{}, false, date.Date{}, false, resource.ErrInvalidQuery
		}
		hasLow = true
	}
	if highRaw != "" {
		high, err = date.Parse(highRaw)
		if err != nil {
			return date.Date{}, false, date.Date{}, false, resource.ErrInvalidQuery
		}
		hasHigh = true
	}
	if hasLow && hasHigh && low.After(high) {
		return date.Date{}, false, date.Date{}, false, resource.ErrInvalidQuery
	}
	return low, hasLow, high, hasHigh, nil
}

func applyRangeBounds[T any](
	column string, hasLow bool, low any, hasHigh bool, high any, upperOp string,
) Predicate[T] {
	return func(query *model.Builder[T]) *model.Builder[T] {
		if hasLow {
			query = query.Where(column, ">=", low)
		}
		if hasHigh {
			query = query.Where(column, upperOp, high)
		}
		return query
	}
}
