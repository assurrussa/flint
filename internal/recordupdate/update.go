// Package recordupdate coordinates scoped updates of compiled resources.
package recordupdate

import (
	"context"
	"errors"
	"math"
	"strconv"

	"github.com/assurrussa/flint/resource"
)

// Store supplies operations scoped to the current caller and transaction.
// AfterWrite reloads the written row in scope and runs its transactional hook
// before returning the public projection.
type Store[T any] struct {
	// Prepare may derive columns and stage related rows under the same lock.
	// A non-nil continuation is a change even if no scalar changed.
	Prepare          func(context.Context, T, map[string]any) (func(context.Context, T) error, error)
	Lock             func(ctx context.Context, id string) (T, error)
	Authorize        func(ctx context.Context, row *T) error
	Revision         func(row T) (revision int64, versioned bool)
	DiscardUnchanged func(row T, changes map[string]any)
	Project          func(ctx context.Context, row T) (resource.Record, error)
	Write            func(ctx context.Context, row *T, changes map[string]any, revision int64) error
	AfterWrite       func(ctx context.Context, row T) (resource.Record, error)
}

// Run updates one record. The caller runs it inside a transaction and
// supplies field validation for the selected model and input format.
func Run[T any](
	ctx context.Context, store Store[T], id, expected string, validate func(T) (map[string]any, error),
) (resource.UpdateOutcome, error) {
	return RunChecked(ctx, store, id, func(row T) error {
		revision, versioned := store.Revision(row)
		if !versioned {
			return nil
		}
		return CheckRevision(expected, revision, func() (resource.Record, error) {
			return store.Project(ctx, row)
		})
	}, validate)
}

// RunChecked verifies the caller's concurrency condition on the authorized,
// locked row. Writes always advance the stored revision, including for sections.
func RunChecked[T any](
	ctx context.Context, store Store[T], id string, check func(T) error, validate func(T) (map[string]any, error),
) (resource.UpdateOutcome, error) {
	row, err := store.Lock(ctx, id)
	if err != nil {
		return resource.UpdateOutcome{}, err
	}
	if err := store.Authorize(ctx, &row); err != nil {
		return resource.UpdateOutcome{}, err
	}
	if err := check(row); err != nil {
		return resource.UpdateOutcome{}, err
	}
	revision, versioned := store.Revision(row)

	changes, err := validate(row)
	if err != nil {
		return resource.UpdateOutcome{}, err
	}
	store.DiscardUnchanged(row, changes)
	var children func(context.Context, T) error
	if store.Prepare != nil {
		children, err = store.Prepare(ctx, row, changes)
		if err != nil {
			return resource.UpdateOutcome{}, err
		}
	}
	if len(changes) == 0 && children == nil {
		record, err := store.Project(ctx, row)
		return resource.UpdateOutcome{Record: record}, err
	}
	if versioned {
		if revision == math.MaxInt64 {
			return resource.UpdateOutcome{}, errors.New("record revision exhausted")
		}
		revision++
	}
	if err := store.Write(ctx, &row, changes, revision); err != nil {
		return resource.UpdateOutcome{}, err
	}
	if children != nil {
		if err := children(ctx, row); err != nil {
			return resource.UpdateOutcome{}, err
		}
	}
	record, err := store.AfterWrite(ctx, row)

	return resource.UpdateOutcome{Record: record, Changed: err == nil}, err
}

// CheckRevision rejects invalid or stale input before changes are evaluated.
func CheckRevision(expected string, current int64, project func() (resource.Record, error)) error {
	submitted, err := strconv.ParseInt(expected, 10, 64)
	if err != nil || submitted < 0 {
		return &invalidRevisionError{&resource.ValidationError{Fields: map[string]string{
			"_form": "Provide a valid record revision.",
		}}}
	}
	if submitted == current {
		return nil
	}
	record, err := project()
	if err != nil {
		return err
	}

	return &resource.ConflictError{Current: record}
}

type invalidRevisionError struct{ *resource.ValidationError }

func (e *invalidRevisionError) Unwrap() error { return e.ValidationError }

func (*invalidRevisionError) FieldErrorCodes() map[string]string {
	return map[string]string{"_form": "invalid_revision"}
}
