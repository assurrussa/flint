package laravelmodel

import (
	"context"
	"maps"
	"reflect"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/resource"
)

// rowCandidate holds the pure, in-memory result of evaluating prospective update values against a model row.
type rowCandidate[T any] struct {
	Original    T
	Prospective T
	Changes     db.Values
	Changed     bool
}

// candidateOptions controls how evaluateUpdateCandidate builds and validates a prospective update row.
type candidateOptions[T any] struct {
	// Fields overrides s.fields when assigning changes onto Prospective (e.g. action outputs).
	Fields []binding
	// AccessOps checks these operations via AccessScopes/decision on Prospective.
	// When empty, only resource.Update is checked and only when AccessScopes is configured.
	AccessOps []resource.Operation
	// CloneChanges clones Changes before mutating or discarding unchanged values.
	CloneChanges bool
	// PreDiscardFormRules validates FormRules on the submitted values before discarding unchanged fields.
	PreDiscardFormRules bool
	// DiscardUnchanged removes entries whose value already matches Original.
	DiscardUnchanged bool
	// SkipUnchanged returns Changed=false with nil error when no changes remain.
	SkipUnchanged bool
	// SkipAssign skips assigning Changes onto Prospective when the caller already populated Original.
	SkipAssign bool
	// Prospective overrides the computed candidate row when the caller has already
	// applied reactive changes onto a copy separate from Original.
	Prospective *T
	// IsPatch marks partial updates (sections, batch edits, inline edits, partial Update)
	// so ValidateUpdateWith receives IsPatch=true.
	IsPatch bool
	// Prepare runs after Prospective is constructed and before access, form-rule, and model checks.
	Prepare func(ctx context.Context, prospective *T) error
}

// applyBindings writes decoded column values onto row, optionally detaching embedded struct pointers
// so mutating a prospective candidate never aliases the original value.
func applyBindings(fields []binding, row reflect.Value, values db.Values, operation resource.Operation, detachEmbedded bool) {
	for _, field := range fields {
		value, exists := values[field.field.Column]
		if !exists || !field.writable(operation) {
			continue
		}
		parent := row
		for _, index := range field.index[:len(field.index)-1] {
			embedded := parent.Field(index)
			if embedded.Kind() == reflect.Pointer {
				if embedded.IsNil() || detachEmbedded {
					detached := reflect.New(embedded.Type().Elem())
					if !embedded.IsNil() {
						detached.Elem().Set(embedded.Elem())
					}
					embedded.Set(detached)
				}
				embedded = embedded.Elem()
			}
			parent = embedded
		}

		parent.Field(field.index[len(field.index)-1]).Set(reflect.ValueOf(value))
	}
}

func (s *store[T]) applyCandidate(original T, fields []binding, operation resource.Operation, changes db.Values) T {
	candidate := original
	if len(changes) == 0 {
		return candidate
	}
	if fields == nil {
		fields = s.fields
	}
	applyBindings(fields, reflect.ValueOf(&candidate).Elem(), changes, operation, true)
	return candidate
}

// evaluateUpdateCandidate builds a prospective model value and runs access, form-rule, and model checks
// without writing to the database or invoking persistence hooks.
func (s *store[T]) evaluateUpdateCandidate(
	ctx context.Context, original T, changes db.Values, opts candidateOptions[T],
) (rowCandidate[T], error) {
	effective := changes
	if opts.CloneChanges && effective != nil {
		effective = maps.Clone(effective)
	}
	if opts.PreDiscardFormRules && s.hasFormRules() && len(effective) > 0 {
		pre := s.applyCandidate(original, opts.Fields, resource.Update, effective)
		if err := s.checkFormRules(resource.Update, pre, effective); err != nil {
			return rowCandidate[T]{}, err
		}
	}
	if opts.DiscardUnchanged && len(effective) > 0 {
		s.dropUnchanged(original, effective)
	}
	changed := len(effective) > 0
	if !changed && opts.SkipUnchanged {
		return rowCandidate[T]{
			Original:    original,
			Prospective: original,
			Changes:     effective,
			Changed:     false,
		}, nil
	}

	prospective := original
	if opts.Prospective != nil {
		prospective = *opts.Prospective
	} else if !opts.SkipAssign && changed {
		prospective = s.applyCandidate(original, opts.Fields, resource.Update, effective)
	}

	needCheck := opts.Prepare != nil || len(opts.AccessOps) > 0 || s.hasFormRules() ||
		s.options.ValidateUpdate != nil || s.options.ValidateUpdateWith != nil ||
		(accesscheck.From(ctx) != nil && s.options.AccessScopes != nil)
	if !needCheck {
		return rowCandidate[T]{
			Original:    original,
			Prospective: prospective,
			Changes:     effective,
			Changed:     changed,
		}, nil
	}

	if opts.Prepare != nil {
		if err := opts.Prepare(ctx, &prospective); err != nil {
			return rowCandidate[T]{}, err
		}
	}
	if len(opts.AccessOps) > 0 {
		for _, op := range opts.AccessOps {
			if err := s.checkAccess(ctx, op, &prospective); err != nil {
				return rowCandidate[T]{}, err
			}
		}
	} else if s.options.AccessScopes != nil {
		if err := s.checkAccess(ctx, resource.Update, &prospective); err != nil {
			return rowCandidate[T]{}, err
		}
	}
	if err := s.checkFormRules(resource.Update, prospective, effective); err != nil {
		return rowCandidate[T]{}, err
	}
	if err := s.validateModelUpdate(ctx, original, prospective, effective, opts.IsPatch); err != nil {
		return rowCandidate[T]{}, err
	}

	return rowCandidate[T]{
		Original:    original,
		Prospective: prospective,
		Changes:     effective,
		Changed:     changed,
	}, nil
}
