package flint

import (
	"context"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

// Draft contains the candidate and, on edit, the original model.
type Draft[T any] = laravelmodel.Draft[T]

// Reaction resolves a field in the parent form or in a repeater row.
type Reaction[T any] = laravelmodel.Reaction[T]

// Calculation is a server-owned derived value, virtual unless Persist is set.
type Calculation[T, V any] = laravelmodel.Calculation[T, V]

// Computed declares a derived field evaluated from the named controls.
func Computed[T, V any](key string, deps []string, fn func(context.Context, Draft[T]) (V, error)) Calculation[T, V] {
	return laravelmodel.Computed(key, deps, fn)
}

// DynamicChoices supplies the options of a dynamic select.
func DynamicChoices[T any](key string, deps []string, fn func(context.Context, Draft[T]) ([]resource.Choice, error)) Reaction[T] {
	return laravelmodel.DynamicChoices(key, deps, fn)
}

// DependentRelation further restricts the existing BelongsTo scope.
func DependentRelation[T, R any](
	key string, deps []string, fn func(context.Context, Draft[T], *model.Builder[R]) *model.Builder[R],
) Reaction[T] {
	return laravelmodel.DependentRelation(key, deps, fn)
}

// Group is a typed collection of inline children owned by one resource.
type Group[T any] = laravelmodel.Group[T]

// RepeaterSpec configures an inline group before registration.
type RepeaterSpec[T, R any] = laravelmodel.RepeaterSpec[T, R]

// Repeater binds a native has_many relation to an editor saved with its parent.
func Repeater[T, R any](key, label string) RepeaterSpec[T, R] {
	return laravelmodel.Repeater[T, R](key, label)
}
