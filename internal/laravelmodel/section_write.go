package laravelmodel

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"reflect"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/recordupdate"
	"github.com/assurrussa/flint/resource"
)

// SectionInput deliberately has no revision, file or collection operations.
type SectionInput struct {
	Snapshot string                     `json:"snapshot"`
	Values   map[string]json.RawMessage `json:"values"`
}

type SectionOutcome struct {
	Key     string        `json:"key"`
	Changed bool          `json:"changed"`
	State   *SectionState `json:"sectionState,omitempty"`
}

type SectionConflictError struct{ Current *SectionState }

func (*SectionConflictError) Error() string { return "the section changed since it was opened" }

func (s *store[T]) SaveSection(ctx context.Context, id, key string, input SectionInput) (SectionOutcome, error) {
	group, ok := s.sections[key]
	if !ok {
		return SectionOutcome{}, resource.ErrNotFound
	}
	if !accesscheck.AllowsMutation(ctx) {
		return SectionOutcome{}, resource.ErrForbidden
	}
	ctx, err := s.writeContext(ctx)
	if err != nil {
		return SectionOutcome{}, err
	}
	return db.TransactionValue(ctx, func(tx context.Context) (SectionOutcome, error) {
		ops := s.operationsFor(resource.Mutation{}, writePlan[T]{})
		// This route uses the section guard instead of the full-record snapshot.
		// Local dependent choices cannot drive computations or collection writes.
		ops.Authorize = func(ctx context.Context, row *T) error { return s.authorize(ctx, resource.Update, row) }
		ops.Prepare = func(ctx context.Context, row T, changes map[string]any) (func(context.Context, T) error, error) {
			return nil, s.validateSectionCandidate(ctx, row, changes)
		}
		out, err := recordupdate.RunChecked(tx, ops, id, func(row T) error {
			return s.checkSection(tx, row, key, group, input.Snapshot)
		}, func(row T) (map[string]any, error) {
			changes, err := s.sectionChanges(row, group, input.Values)
			if err != nil {
				return nil, err
			}
			return changes, s.checkSectionRelations(tx, row, group, changes)
		})
		if err != nil {
			return SectionOutcome{}, err
		}
		result := SectionOutcome{Key: key, Changed: out.Changed}
		if out.Record.CanUpdate && out.Record.Values != nil {
			row, err := s.findWritten(tx, id, resource.Update)
			if err != nil {
				return SectionOutcome{}, err
			}
			result.State, err = s.currentSections(tx, row)
			if err != nil {
				return SectionOutcome{}, err
			}
		}
		return result, nil
	})
}

// Validate against the stored links and children without replacing either
// collection or recalculating prices for an unrelated scalar change.
func (s *store[T]) validateSectionCandidate(ctx context.Context, row T, changes map[string]any) error {
	opts := candidateOptions[T]{SkipUnchanged: true}
	if len(s.many) != 0 || len(s.groups) != 0 {
		opts.Prepare = func(ctx context.Context, prospective *T) error {
			return s.prepareSectionCandidate(ctx, &row, prospective)
		}
	}
	_, err := s.evaluateUpdateCandidate(ctx, row, changes, opts)
	return err
}

func (s *store[T]) prepareSectionCandidate(ctx context.Context, original, prospective *T) error {
	if len(s.many) != 0 {
		draft := Draft[T]{Current: *prospective, Original: original, Saving: true}
		if err := s.checkDriverChoices(ctx, draft.Current, s.formDependencies(), true); err != nil {
			return err
		}
		writes, err := s.resolveMany(ctx, &draft, resource.Mutation{}, nil, &resource.FormPreview{}, nil)
		if err != nil {
			return err
		}
		if len(writes) != 0 {
			return resource.ErrForbidden
		}
		*prospective = draft.Current
	}
	for _, group := range s.groups {
		if _, err := group.sectionRows(ctx, prospective); err != nil {
			return err
		}
	}
	return nil
}

func (s *store[T]) sectionChanges(row T, group editSection, values map[string]json.RawMessage) (map[string]any, error) {
	if values == nil {
		return nil, formValidation("invalid_section_values", "Provide the values for this section.")
	}
	changes, err := validateValues(group.fields, resource.Update, values, binding.decode)
	if err != nil {
		return nil, err
	}
	// Check even unchanged submitted controls before RunChecked drops no-ops.
	if s.hasFormRules() {
		candidate := s.applyCandidate(row, nil, resource.Update, changes)
		if err := s.checkFormRules(resource.Update, candidate, changes); err != nil {
			return nil, err
		}
	}
	return changes, nil
}

func (s *store[T]) currentSections(ctx context.Context, row T) (*SectionState, error) {
	record, err := s.project(ctx, row)
	if err != nil {
		return nil, err
	}
	if !record.CanUpdate {
		return nil, resource.ErrForbidden
	}
	if err := s.editState(ctx, row, &record, true); err != nil {
		return nil, err
	}
	return s.sectionState(ctx, row, record)
}

func (s *store[T]) checkSection(ctx context.Context, row T, key string, group editSection, expected string) error {
	signer, err := s.sectionSigner(ctx, row)
	if err != nil {
		return err
	}
	if !signer.valid(key, expected) {
		return invalidSnapshot()
	}
	current, err := group.descriptor(signer, key, reflect.ValueOf(row))
	if err != nil {
		return err
	}
	if hmac.Equal([]byte(expected), []byte(current.Snapshot)) {
		return nil
	}
	state, err := s.currentSections(ctx, row)
	if err != nil {
		return err
	}
	return &SectionConflictError{Current: state}
}
