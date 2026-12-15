package crud_test

import (
	"errors"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/resource"
)

type rangeModel struct {
	ID        int64
	Price     int64
	Weight    float64
	Rate      numeric.Decimal
	Published date.Date
	CreatedAt time.Time
}

func TestRangeFilterValidation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		filter  crud.Filter[rangeModel]
		kind    string
		valid   []string
		invalid []string
	}{
		{
			name:    "int_range",
			filter:  crud.IntRange[rangeModel]("price", "Price", "price"),
			kind:    resource.IntRange,
			valid:   []string{"10..50", "10..", "..50", "-5..5", "10..10", " 1 .. 2 "},
			invalid: []string{"", "..", "10", "50..10", "1..2..3", "abc..10", "10..abc"},
		},
		{
			name:    "date_range",
			filter:  crud.DateRange[rangeModel]("published", "Published", "published"),
			kind:    resource.DateRange,
			valid:   []string{"2026-01-01..2026-12-31", "2026-01-01..", "..2026-12-31", "2026-05-10..2026-05-10"},
			invalid: []string{"", "..", "2026-01-01", "2026-12-31..2026-01-01", "bad..2026-01-01", "2026-01-01..bad"},
		},
		{
			name:    "datetime_range",
			filter:  crud.DateTimeRange[rangeModel]("created_at", "Created", "created_at"),
			kind:    resource.DateRange,
			valid:   []string{"2026-01-01..2026-01-31", "2026-01-01..", "..2026-01-31"},
			invalid: []string{"", "..", "2026-02-01..2026-01-01", "2026-01-01T00:00:00Z.."},
		},
		{
			name:    "decimal_range",
			filter:  crud.DecimalRange[rangeModel]("rate", "Rate", "rate"),
			kind:    resource.DecimalRange,
			valid:   []string{"1.25..9.75", "0.001..", "..100.5", "2.50..2.50"},
			invalid: []string{"", "..", "9.75..1.25", "NaN..5", "1..Inf", "bad..1"},
		},
		{
			name:    "number_range",
			filter:  crud.NumberRange[rangeModel]("weight", "Weight", "weight"),
			kind:    resource.NumberRange,
			valid:   []string{"0.5..12.75", "-1.5..", "..42.25", "1.5..1.5"},
			invalid: []string{"", "..", "5.5..1.5", "NaN..5", "1..NaN", "-Inf..5", "1..+Inf", "bad..2"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.filter.Descriptor().Kind != tc.kind {
				t.Fatalf("kind = %q, want %q", tc.filter.Descriptor().Kind, tc.kind)
			}
			for _, input := range tc.valid {
				pred, err := tc.filter.Prepare(input)
				if err != nil || pred == nil {
					t.Errorf("Prepare(%q) = (%v, %v), want valid predicate", input, pred, err)
				}
			}
			for _, input := range tc.invalid {
				if _, err := tc.filter.Prepare(input); !errors.Is(err, resource.ErrInvalidQuery) {
					t.Errorf("Prepare(%q) error = %v, want ErrInvalidQuery", input, err)
				}
			}
		})
	}
}

func TestScopeNativeValueTypes(t *testing.T) {
	t.Parallel()

	wantDate := date.Of(time.Date(2026, time.May, 14, 0, 0, 0, 0, time.UTC))
	testZeroInput(t, "2026-05-14", date.Date{}, wantDate)

	wantTime := time.Date(2026, time.May, 14, 10, 30, 0, 0, time.UTC)
	testZeroInput(t, "2026-05-14T12:30:00+02:00", time.Time{}, wantTime)

	wantDec := numeric.MustParse("123.450")
	var gotDec numeric.Decimal
	decFilter := crud.Scope("rate", "Rate", func(q *model.Builder[rangeModel], v numeric.Decimal) *model.Builder[rangeModel] {
		gotDec = v
		return q
	})
	pred, err := decFilter.Prepare("123.450")
	if err != nil {
		t.Fatalf("decimal Prepare: %v", err)
	}
	pred(nil)
	if !gotDec.Equal(wantDec) || gotDec.String() != "123.450" {
		t.Fatalf("decimal got %s, want %s", gotDec.String(), wantDec.String())
	}

	floatFilter := crud.Scope("weight", "Weight", func(q *model.Builder[rangeModel], _ float64) *model.Builder[rangeModel] {
		return q
	})
	for _, bad := range []string{"NaN", "Inf", "-Inf", "+Inf", "abc"} {
		if _, err := floatFilter.Prepare(bad); !errors.Is(err, resource.ErrInvalidQuery) {
			t.Errorf("float Prepare(%q) = %v, want ErrInvalidQuery", bad, err)
		}
	}
}
