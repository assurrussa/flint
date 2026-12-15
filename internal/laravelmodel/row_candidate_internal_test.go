package laravelmodel

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

type candidateMeta struct {
	Note string
}

type candidateRecord struct {
	ID       int64
	Title    string
	Status   string
	StoreID  string
	Price    int64
	Meta     candidateMeta `db:"meta,embed"`
	Revision int64
}

type stubCandidateDecision struct {
	allowed map[string]map[string]bool
	checked []string
}

func (d *stubCandidateDecision) Grants(_ context.Context, _ string) ([]rbac.ScopeRef, error) {
	return nil, nil
}

func (d *stubCandidateDecision) Check(_ context.Context, key string, scopes ...rbac.ScopeRef) error {
	d.checked = append(d.checked, key)
	byScope, ok := d.allowed[key]
	if !ok {
		return resource.ErrForbidden
	}
	if len(scopes) == 0 {
		if byScope["*"] {
			return nil
		}
		return resource.ErrForbidden
	}
	for _, scope := range scopes {
		if byScope[scope.Kind+"/"+scope.ID] {
			return nil
		}
	}
	return resource.ErrForbidden
}

func compileCandidateStore(
	t *testing.T, def resource.Definition[candidateRecord], opts Options[candidateRecord],
) *store[candidateRecord] {
	t.Helper()
	if opts.Scope == nil {
		opts.Scope = func(_ context.Context, b *model.Builder[candidateRecord]) *model.Builder[candidateRecord] {
			return b
		}
	}
	if opts.Authorize == nil {
		opts.Authorize = func(_ context.Context, _ resource.Operation, _ *candidateRecord) error {
			return nil
		}
	}
	compiled, err := compileModel(def, opts)
	if err != nil {
		t.Fatalf("compileModel: %v", err)
	}
	return compiled
}

func baseCandidateDef() resource.Definition[candidateRecord] {
	return resource.Definition[candidateRecord]{
		Key: "candidate-records", Title: "Candidate Records",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			{Key: "title", Kind: resource.Text, Read: true, Update: true},
			{Key: "status", Kind: resource.Text, Read: true, Update: true},
			{Key: "store_id", Kind: resource.Text, Read: true, Update: true},
			{Key: "price", Kind: resource.Integer, Read: true, Update: true},
			{Key: "meta_note", Kind: resource.Text, Read: true, Update: true},
		},
	}
}

func TestEvaluateUpdateCandidateHasNoSideEffectsAndPreservesOriginal(t *testing.T) {
	t.Parallel()

	var afterWriteCalled, updateCalled bool
	s := compileCandidateStore(t, baseCandidateDef(), Options[candidateRecord]{
		Update: func(context.Context, *candidateRecord, db.Values) error {
			updateCalled = true
			return errors.New("update writer must not be called")
		},
		AfterWrite: func(context.Context, resource.Operation, candidateRecord) error {
			afterWriteCalled = true
			return errors.New("AfterWrite must not be called")
		},
		ValidateUpdate: func(_ context.Context, row candidateRecord) (validation.Errors, error) {
			if row.Meta.Note != "updated" {
				return validation.Errors{{Field: "meta_note", Messages: []string{"expected updated embedded note"}}}, nil
			}
			return nil, nil
		},
	})

	original := candidateRecord{
		ID:       1,
		Title:    "Keyboard",
		Price:    3000,
		Meta:     candidateMeta{Note: "original"},
		Revision: 2,
	}
	changes := db.Values{"meta_note": "updated", "price": int64(3500)}

	res, err := s.evaluateUpdateCandidate(t.Context(), original, changes, candidateOptions[candidateRecord]{
		CloneChanges:     true,
		DiscardUnchanged: true,
		SkipUnchanged:    true,
	})
	if err != nil {
		t.Fatalf("evaluateUpdateCandidate: %v", err)
	}
	if !res.Changed {
		t.Fatal("expected Changed=true")
	}
	if res.Prospective.Price != 3500 || res.Prospective.Meta.Note != "updated" {
		t.Fatalf("unexpected prospective row: %+v", res.Prospective)
	}
	if original.Meta.Note != "original" {
		t.Fatalf("original embedded struct was mutated: got %q, want %q", original.Meta.Note, "original")
	}
	if updateCalled || afterWriteCalled {
		t.Fatalf("expected zero write side effects: update=%v afterWrite=%v", updateCalled, afterWriteCalled)
	}
}

func TestApplyBindingsDetachesEmbeddedStructPointers(t *testing.T) {
	t.Parallel()

	type embeddedPtrRow struct {
		Meta *candidateMeta
	}
	original := embeddedPtrRow{Meta: &candidateMeta{Note: "original"}}
	prospective := original
	fields := []binding{{
		field: resource.Field{Key: "note", Column: "note", Update: true},
		index: []int{0, 0},
		typ:   reflect.TypeFor[string](),
	}}

	applyBindings(fields, reflect.ValueOf(&prospective).Elem(), db.Values{"note": "detached"}, resource.Update, true)

	if prospective.Meta.Note != "detached" {
		t.Fatalf("prospective note = %q, want %q", prospective.Meta.Note, "detached")
	}
	if original.Meta.Note != "original" {
		t.Fatalf("original embedded pointer was mutated: got %q, want %q", original.Meta.Note, "original")
	}
	if prospective.Meta == original.Meta {
		t.Fatal("expected prospective embedded pointer to be detached from original")
	}
}

func TestEvaluateUpdateCandidateDiscardsUnchangedWithoutMutatingCallerMap(t *testing.T) {
	t.Parallel()

	var validateCalled bool
	s := compileCandidateStore(t, baseCandidateDef(), Options[candidateRecord]{
		ValidateUpdate: func(context.Context, candidateRecord) (validation.Errors, error) {
			validateCalled = true
			return nil, errors.New("must not run on unchanged no-op")
		},
	})

	original := candidateRecord{ID: 1, Title: "Mouse", Price: 1500, Revision: 1}
	callerChanges := db.Values{"title": "Mouse", "price": int64(1500)}

	res, err := s.evaluateUpdateCandidate(context.Background(), original, callerChanges, candidateOptions[candidateRecord]{
		CloneChanges:     true,
		DiscardUnchanged: true,
		SkipUnchanged:    true,
	})
	if err != nil {
		t.Fatalf("evaluateUpdateCandidate: %v", err)
	}
	if res.Changed {
		t.Fatal("expected Changed=false for identical values")
	}
	if len(res.Changes) != 0 {
		t.Fatalf("expected empty effective changes, got %v", res.Changes)
	}
	if len(callerChanges) != 2 {
		t.Fatalf("caller map was mutated despite CloneChanges=true: %v", callerChanges)
	}
	if validateCalled {
		t.Fatal("ValidateUpdate should be skipped when SkipUnchanged=true and no changes remain")
	}
}

func TestEvaluateUpdateCandidatePreDiscardFormRules(t *testing.T) {
	t.Parallel()

	def := baseCandidateDef()
	def.Presentation.Rules = map[string]resource.FieldRules{
		"title": {EditableWhen: &resource.When{Field: "status", Equals: "draft"}},
	}
	s := compileCandidateStore(t, def, Options[candidateRecord]{})

	locked := candidateRecord{ID: 1, Title: "Locked", Status: "published", Revision: 1}
	// Submitting unchanged "title" on a published row:
	// - with PreDiscardFormRules=true (sections): rejected as field_readonly
	// - with PreDiscardFormRules=false + DiscardUnchanged=true (import/batch): dropped as no-op
	strictOpts := candidateOptions[candidateRecord]{
		CloneChanges:        true,
		PreDiscardFormRules: true,
		DiscardUnchanged:    true,
		SkipUnchanged:       true,
	}
	_, err := s.evaluateUpdateCandidate(t.Context(), locked, db.Values{"title": "Locked"}, strictOpts)
	var verr *resource.ValidationError
	if !errors.As(err, &verr) || verr.Fields["title"] == "" {
		t.Fatalf("expected form rule validation error before discard, got %v", err)
	}

	discardOpts := candidateOptions[candidateRecord]{
		CloneChanges:        true,
		PreDiscardFormRules: false,
		DiscardUnchanged:    true,
		SkipUnchanged:       true,
	}
	res, err := s.evaluateUpdateCandidate(t.Context(), locked, db.Values{"title": "Locked"}, discardOpts)
	if err != nil {
		t.Fatalf("expected unchanged field to be discarded cleanly, got %v", err)
	}
	if res.Changed {
		t.Fatal("expected Changed=false after discarding unchanged field")
	}
}

func TestEvaluateUpdateCandidateChecksAccessScopesAndOps(t *testing.T) {
	t.Parallel()

	s := compileCandidateStore(t, baseCandidateDef(), Options[candidateRecord]{
		AccessScopes: func(_ context.Context, row candidateRecord) ([]rbac.ScopeRef, error) {
			return []rbac.ScopeRef{{Kind: "store", ID: row.StoreID}}, nil
		},
		AccessScopeQuery: func(_ context.Context, _ []rbac.ScopeRef) (*db.Query, error) {
			return db.Table("candidate_records"), nil
		},
	})

	decision := &stubCandidateDecision{
		allowed: map[string]map[string]bool{
			"resource.candidate-records.list":   {"store/a": true},
			"resource.candidate-records.update": {"store/a": true},
		},
	}
	ctx := accesscheck.Bind(context.Background(), decision)
	original := candidateRecord{ID: 1, Title: "Item", StoreID: "a", Revision: 1}

	// Staying in store/a is allowed.
	emptyOpts := candidateOptions[candidateRecord]{}
	if _, err := s.evaluateUpdateCandidate(ctx, original, db.Values{"title": "Updated"}, emptyOpts); err != nil {
		t.Fatalf("in-scope update denied: %v", err)
	}
	// Moving to store/b is denied by AccessScopes on prospective row.
	_, err := s.evaluateUpdateCandidate(ctx, original, db.Values{"store_id": "b"}, emptyOpts)
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("out-of-scope move error = %v, want ErrForbidden", err)
	}
	// Explicit AccessOps checks all listed operations.
	decision.checked = nil
	if _, err := s.evaluateUpdateCandidate(ctx, original, db.Values{"title": "Updated"}, candidateOptions[candidateRecord]{
		AccessOps: []resource.Operation{resource.List, resource.Import, resource.Update},
	}); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("missing import permission error = %v, want ErrForbidden", err)
	}
}

func TestEvaluateUpdateCandidateSupportsCustomOutputFields(t *testing.T) {
	t.Parallel()

	def := baseCandidateDef()
	// Make "status" non-editable in normal forms, simulating a record action output.
	def.Fields[1].Update = false
	var observedStatus string
	s := compileCandidateStore(t, def, Options[candidateRecord]{
		ValidateUpdate: func(_ context.Context, row candidateRecord) (validation.Errors, error) {
			observedStatus = row.Status
			if row.Status != "archived" {
				return validation.Errors{{Field: "status", Messages: []string{"unexpected status"}}}, nil
			}
			return nil, nil
		},
	})

	var outputBinding binding
	for _, b := range s.fields {
		if b.field.Key == "status" {
			outputBinding = b
			outputBinding.field.Update = true
			break
		}
	}

	original := candidateRecord{ID: 1, Title: "Keyboard", Status: "active", Revision: 1}
	actionOpts := candidateOptions[candidateRecord]{
		Fields:        []binding{outputBinding},
		SkipUnchanged: true,
	}
	res, err := s.evaluateUpdateCandidate(t.Context(), original, db.Values{"status": "archived"}, actionOpts)
	if err != nil {
		t.Fatalf("evaluateUpdateCandidate with custom output fields: %v", err)
	}
	if observedStatus != "archived" || res.Prospective.Status != "archived" {
		t.Fatalf("expected prospective status=archived, got observed=%q prospective=%q", observedStatus, res.Prospective.Status)
	}
}
