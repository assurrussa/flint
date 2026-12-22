package fields

import (
	"context"

	"github.com/assurrussa/flint/resource"
)

// Rating displays an integer as stars. Pass Editable to accept a rating.
func Rating(key, label string, options ...Option) resource.Field {
	f := Integer(key, label)
	f.Rating = &resource.RatingOptions{Stars: 5}
	for _, apply := range options {
		if apply != nil {
			apply(&f)
		}
	}
	return f
}

func ratingOption(configure func(*resource.RatingOptions)) Option {
	return func(f *resource.Field) {
		if f.Rating == nil {
			f.Rating = &resource.RatingOptions{Stars: 5}
		}
		configure(f.Rating)
	}
}

// Stars sets the size of a rating scale.
func Stars(count int) Option {
	return ratingOption(func(r *resource.RatingOptions) { r.Stars = count })
}

// Confirm asks the editor to confirm a selected rating before committing it.
func Confirm() Option {
	return ratingOption(func(r *resource.RatingOptions) { r.Confirm = true })
}

// RateOnce rejects changes to an existing non-zero rating.
func RateOnce() Option {
	return ratingOption(func(r *resource.RatingOptions) { r.Once = true })
}

// CanRateUsing adds an application policy to the ordinary write permission.
// The callback receives the locked original on update, or the proposed model
// on create. It is also called to determine editability, so keep it read-only.
func CanRateUsing[T any](allowed func(context.Context, T) bool) Option {
	return ratingOption(func(r *resource.RatingOptions) { r.CanRate = allowed })
}
