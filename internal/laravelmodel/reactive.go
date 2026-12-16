package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

// Draft contains the proposed model. Original is nil for creates.
// Parent holds the enclosing model for a Repeater item. Callbacks must
// remain free of side effects during both preview and validation.
type Draft[T any] struct {
	Current  T
	Original *T
	Parent   any
	Saving   bool
}

// Reaction declares one effect in a resource form's dependency graph.
type Reaction[T any] interface {
	reaction() formStep[T]
}

type formStep[T any] struct {
	bindMany         func(manyBinding[T], func(T) bool) error
	key              string
	deps             []string
	field            binding
	resolve          func(*store[T], *formStep[T]) error
	choices          func(context.Context, Draft[T], string) ([]resource.Choice, bool, error)
	compute          func(context.Context, Draft[T]) (reflect.Value, error)
	persist, confirm bool
}

func (r formStep[T]) reaction() formStep[T] { return r }

// DynamicChoices provides all valid choices for a small, draft-dependent
// string select. The result is checked on the server when writing.
func DynamicChoices[T any](
	key string, deps []string, fn func(context.Context, Draft[T]) ([]resource.Choice, error),
) Reaction[T] {
	return formStep[T]{key: key, deps: slices.Clone(deps), resolve: func(_ *store[T], step *formStep[T]) error {
		f := step.field
		if fn == nil || f.field.Kind != resource.Select || f.choices != nil || !f.field.Create && !f.field.Update {
			return errors.New("requires a dynamic select field and choices callback")
		}
		step.choices = func(ctx context.Context, draft Draft[T], _ string) ([]resource.Choice, bool, error) {
			items, err := fn(ctx, draft)
			if err != nil {
				return nil, false, err
			}
			field := f.field
			field.Options = items
			allowed, err := compileChoiceOptions(field, f.scalarType())
			if err != nil {
				return nil, false, err
			}
			curr := reflect.Indirect(reflect.ValueOf(draft.Current).FieldByIndex(f.index))
			_, found := allowed[curr.String()]
			return items, found, nil
		}
		return nil
	}}
}

// DependentRelation narrows a BelongsTo or BelongsToMany field's existing authorization scope.
// The callback may only add WHERE predicates to the supplied builder.
func DependentRelation[T, R any](
	key string, deps []string, fn func(context.Context, Draft[T], *model.Builder[R]) *model.Builder[R],
) Reaction[T] {
	return formStep[T]{key: key, deps: slices.Clone(deps), bindMany: func(b manyBinding[T], ready func(T) bool) error {
		m, ok := b.(*manyField[T, R])
		if !ok || fn == nil || m.spec.field.Tree != nil {
			return fmt.Errorf("invalid dependent collection %q", key)
		}
		m.narrow, m.ready = fn, ready
		return nil
	}, resolve: func(s *store[T], step *formStep[T]) error {
		for i := range s.relations {
			rel := &s.relations[i]
			if rel.field.field.Key != key {
				continue
			}
			target, ok := rel.source.(relatedModel[R])
			if fn == nil || !ok || !rel.field.field.Create && !rel.field.field.Update || rel.field.field.Tree != nil {
				break
			}
			// Regular GET search has no draft. All dependent lookups must
			// use the form preview, including when opening a saved record.
			rel.dependent, rel.search = true, nil
			rel.list = target.currentChoice
			step.choices = dependentChoices(step.field, target, fn)
			return nil
		}
		return fmt.Errorf("requires a writable BelongsTo targeting %s and a scope callback", reflect.TypeFor[R]())
	}}
}

// Calculation maps a computed field to a typed, server-owned value.
type Calculation[T, V any] struct {
	step formStep[T]
}

func (c Calculation[T, V]) reaction() formStep[T] { return c.step }

// Computed declares a read-only form result. Persist opts into storage.
func Computed[T, V any](
	key string, deps []string, fn func(context.Context, Draft[T]) (V, error),
) Calculation[T, V] {
	resolve := func(s *store[T], step *formStep[T]) error {
		f := step.field
		if fn == nil || f.typ != reflect.TypeFor[V]() || f.field.Create || f.field.Update ||
			!scalarControl(f) || f.field.Kind == resource.Select || f.field.Column == s.key.field.Column ||
			f.field.Column == s.revision.field.Column || f.field.Column == s.deletedAt.field.Column {
			return fmt.Errorf("requires a read-only %s scalar and calculation callback", reflect.TypeFor[V]())
		}
		for _, other := range s.fields {
			if other.field.Key != key && other.field.Column == f.field.Column {
				return fmt.Errorf("computed column is also exposed as %q", other.field.Key)
			}
		}
		step.compute = func(ctx context.Context, draft Draft[T]) (reflect.Value, error) {
			value, err := fn(ctx, draft)
			return reflect.ValueOf(value), err
		}
		return nil
	}
	return Calculation[T, V]{step: formStep[T]{key: key, deps: slices.Clone(deps), resolve: resolve}}
}

// Persist writes the result to the declared column in the model transaction.
func (c Calculation[T, V]) Persist() Calculation[T, V] {
	c.step.persist = true
	return c
}

// Confirm requires the draft to acknowledge the new result before saving.
// A submitted comparison value can never determine the stored value.
func (c Calculation[T, V]) Confirm() Calculation[T, V] {
	c.step.confirm = true
	return c
}
