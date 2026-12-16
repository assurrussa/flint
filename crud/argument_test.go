package crud_test

import (
	"errors"
	"math"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/numeric"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/resource"
)

func TestArgumentEncode(t *testing.T) {
	t.Parallel()

	const city crud.Key[int64] = "city_id"
	stamp := time.Date(2026, time.May, 14, 12, 30, 0, 123456789, time.FixedZone("local", 5*3600))
	for _, tc := range []struct {
		arg      crud.Argument
		key, raw string
	}{
		{city.Set(0), "city_id", "0"},
		{city.Set(math.MinInt64), "city_id", "-9223372036854775808"},
		{crud.Key[bool]("showcase").Set(false), "showcase", "false"},
		{crud.Key[bool]("showcase").Set(true), "showcase", "true"},
		{crud.Key[string]("name").Set(""), "name", ""},
		{crud.Key[string]("name").Set(" Тюмень & + #1 "), "name", " Тюмень & + #1 "},
		{crud.Key[float64]("weight").Set(1.25), "weight", "1.25"},
		{crud.Key[float64]("weight").Set(math.SmallestNonzeroFloat64), "weight", "5e-324"},
		{crud.Key[date.Date]("day").Set(date.Of(stamp)), "day", "2026-05-14"},
		{crud.Key[time.Time]("created").Set(stamp), "created", "2026-05-14T07:30:00.123456789Z"},
		{crud.Key[time.Time]("created").Set(time.Time{}), "created", "0001-01-01T00:00:00Z"},
		{crud.Key[numeric.Decimal]("rate").Set(numeric.Decimal{}), "rate", "0"},
		{crud.Key[numeric.Decimal]("rate").Set(numeric.MustParse("9007199254740993.0100")), "rate", "9007199254740993.0100"},
	} {
		key, raw, err := tc.arg.Encode()
		if err != nil || key != tc.key || raw != tc.raw {
			t.Errorf("Encode: got %q = %q, %v, want %q = %q", key, raw, err, tc.key, tc.raw)
		}
	}
}

func TestArgumentKindDistinguishesEqualText(t *testing.T) {
	t.Parallel()

	for kind, arg := range map[string]crud.Argument{
		resource.Text:     crud.Key[string]("city").Set("7"),
		resource.Integer:  crud.Key[int64]("city").Set(7),
		resource.Float:    crud.Key[float64]("city").Set(7),
		resource.Decimal:  crud.Key[numeric.Decimal]("city").Set(numeric.FromInt(7)),
		resource.Boolean:  crud.Key[bool]("enabled").Set(false),
		resource.Date:     crud.Key[date.Date]("day").Set(date.Of(time.Time{})),
		resource.DateTime: crud.Key[time.Time]("created").Set(time.Time{}),
	} {
		if got := arg.Kind(); got != kind {
			t.Errorf("Kind = %q, want %q", got, kind)
		}
	}
}

func TestArgumentRejectsInvalidValues(t *testing.T) {
	t.Parallel()

	for i, arg := range []crud.Argument{
		{},
		crud.Key[string]("").Set("value"),
		crud.Key[string]("name").Set("\xff"),
		crud.Key[float64]("weight").Set(math.NaN()),
		crud.Key[float64]("weight").Set(math.Inf(1)),
		crud.Key[float64]("weight").Set(math.Inf(-1)),
		crud.Key[date.Date]("day").Set(date.Date{}),
		crud.Key[date.Date]("day").Set(date.Date{Year: 2026, Month: time.February, Day: 29}),
		crud.Key[time.Time]("created").Set(time.Date(10000, time.January, 1, 0, 0, 0, 0, time.UTC)),
		crud.Key[numeric.Decimal]("rate").Set(numeric.New(1, math.MaxInt32)),
	} {
		if _, _, err := arg.Encode(); !errors.Is(err, resource.ErrInvalidQuery) || arg.Kind() != "" {
			t.Errorf("argument %d: got %v and kind %q, want ErrInvalidQuery and no kind", i, err, arg.Kind())
		}
	}
}
