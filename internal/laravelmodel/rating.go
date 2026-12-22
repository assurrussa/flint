package laravelmodel

import (
	"context"
	"errors"
	"reflect"

	"github.com/assurrussa/flint/resource"
)

func compileRating[T any](b *binding) error {
	f := &b.field
	if f.Rating == nil {
		return nil
	}
	spec := *f.Rating
	if f.Kind != resource.Integer || f.Component != "" || f.Currency != "" || f.Upload != nil ||
		f.ChoiceSearchColumn != "" || spec.Stars < 1 || spec.Stars > 100 {
		return errors.New("rating requires a plain integer and a scale of 1–100 stars")
	}
	if policy, ok := spec.CanRate.(func(context.Context, T) bool); spec.CanRate != nil && (!ok || policy == nil) {
		return errors.New("rating policy must accept this resource's model")
	}
	f.Rating = &spec
	return nil
}

func canRate[T any](ctx context.Context, row T, b binding, create bool) bool {
	spec := b.field.Rating
	if spec.Once && !create {
		v, err := reflect.ValueOf(row).FieldByIndexErr(b.index)
		if err != nil {
			return false
		}
		if v = reflect.Indirect(v); v.IsValid() && !v.IsZero() {
			return false
		}
	}
	if spec.CanRate == nil {
		return true
	}
	policy, ok := spec.CanRate.(func(context.Context, T) bool)
	return ok && policy != nil && policy(writeAuthorityContext(ctx), row)
}

func lockedRatingsFor[T any](ctx context.Context, row T, fields []binding, fp resolvedFieldPolicy) map[string]bool {
	var locked map[string]bool
	for _, b := range fields {
		if b.field.Rating != nil && fp.canRead(b.field) && fp.canUpdate(b.field) && !canRate(ctx, row, b, false) {
			if locked == nil {
				locked = make(map[string]bool)
			}
			locked[b.field.Key] = true
		}
	}
	return locked
}

// Check decoded requests before no-op elimination, and final values again
// because host actions can generate changes outside the form decoder.
func (b binding) ratingProblem(raw any) fieldProblem {
	value := reflect.Indirect(reflect.ValueOf(raw))
	if !value.CanInt() || value.Int() < 1 || value.Int() > int64(b.field.Rating.Stars) {
		return fieldProblem{code: "invalid_rating", message: "Choose a rating from 1 to the number of stars."}
	}
	return fieldProblem{}
}

// Run after the row lock and just before the native write. This also covers
// section saves, model actions, batch edits, imports and resource commands.
func (s *store[T]) checkRatings(ctx context.Context, row T, changes map[string]any, create bool) error {
	for _, b := range s.fields {
		if b.field.Rating == nil {
			continue
		}
		raw, ok := changes[b.field.Column]
		if !ok {
			continue
		}
		if !canRate(ctx, row, b, create) {
			return resource.ErrForbidden
		}
		if problem := b.ratingProblem(raw); problem.code != "" {
			return codedValidation(map[string]fieldProblem{b.field.Key: problem})
		}
	}
	return nil
}
