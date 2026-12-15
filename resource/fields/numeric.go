package fields

import "github.com/assurrussa/flint/resource"

// Decimal declares an exact decimal field backed by go.laravel.com/numeric.Decimal or *numeric.Decimal.
// Keep Integer(..., Currency("...")) for monetary amounts stored in minor units.
func Decimal(key, label string, options ...Option) resource.Field {
	return field(key, label, resource.Decimal, options)
}

// Float declares an opt-in floating-point field backed by float64 or *float64.
// NaN and Inf values are rejected during writes and filters.
func Float(key, label string, options ...Option) resource.Field {
	return field(key, label, resource.Float, options)
}
