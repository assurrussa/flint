package laravelmodel

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/resource"
)

func (s *store[T]) HasReactiveForm() bool { return s.reactive != nil || s.HasRepeaters() }
func (s *store[T]) HasFormPreview() bool  { return s.HasReactiveForm() || len(s.slugs) != 0 }
func (s *store[T]) HasRepeaters() bool    { return len(s.groups) > 0 }

func (s *store[T]) formSpecFor(fp resolvedFieldPolicy) *resource.ReactiveForm {
	spec := &resource.ReactiveForm{
		Fields:       []resource.ReactiveField{},
		Dependencies: []string{},
		Repeaters:    []resource.Repeater{},
	}
	for _, rf := range s.reactiveFields() {
		if f, ok := s.fieldByKey(rf.Key); !ok || fp.canRead(f) {
			spec.Fields = append(spec.Fields, rf)
		}
	}
	for _, group := range s.groups {
		spec.Repeaters = append(spec.Repeaters, group.metadata())
	}
	return spec
}

func (s *store[T]) formDependencies() []string {
	deps := s.reactiveDeps()
	for _, group := range s.groups {
		for _, key := range group.dependencies() {
			deps = addKey(deps, key)
		}
	}
	return deps
}

func (s *store[T]) previewInputsFor(draft Draft[T], locked []string, fp resolvedFieldPolicy) []string {
	op := resource.Create
	if draft.Original != nil {
		op = resource.Update
	}
	// Use a non-nil allowlist even when all drivers are read-only.
	inputs := []string{}
	deps := s.formDependencies()
	// Sources drive suggestions only. Saving a source in its own section
	// does not change the address or require a dependent write.
	for _, plan := range s.slugs {
		if fp.canWrite(plan.target.field, op) {
			for _, source := range plan.sources {
				if fp.canRead(source.field) {
					deps = addKey(deps, source.field.Key)
				}
			}
		}
	}
	for _, f := range s.fields {
		if !slices.Contains(locked, f.field.Key) && fp.canWrite(f.field, op) && slices.Contains(deps, f.field.Key) {
			inputs = append(inputs, f.field.Key)
		}
	}
	for _, m := range s.many {
		f := m.metadata()
		if fp.canWrite(f, op) {
			inputs = append(inputs, f.Key)
		}
	}
	return inputs
}

// Decode a partial set of dependency values. Required controls can be blank
// during typing. Unknown and server-owned controls never enter the draft.
func (s *store[T]) previewInputFor(
	values map[string]json.RawMessage, op resource.Operation, allowed []string, fp resolvedFieldPolicy,
) (db.Values, error) {
	changes := make(db.Values, len(values))
	for key, raw := range values {
		if allowed != nil && !slices.Contains(allowed, key) {
			return nil, resource.ErrInvalidQuery
		}
		if s.manyByKey(key) != nil {
			continue
		}
		i := slices.IndexFunc(s.fields, func(f binding) bool { return f.field.Key == key })
		if i < 0 {
			return nil, resource.ErrInvalidQuery
		}
		f := s.fields[i]
		if !fp.canWrite(f.field, op) || f.field.Upload != nil {
			return nil, resource.ErrForbidden
		}
		if string(raw) == "null" || string(raw) == `""` {
			changes[f.field.Column] = reflect.Zero(f.typ).Interface()
			continue
		}
		decoded, problem := f.decode(raw, true, op)
		if problem.code != "" {
			return nil, codedValidation(map[string]fieldProblem{key: problem})
		}
		changes[f.field.Column] = decoded
	}
	return changes, nil
}

func (s *store[T]) formContext(ctx context.Context) (context.Context, error) {
	ctx, err := s.writeContext(ctx)
	if err != nil {
		return nil, err
	}
	ctx = db.Writer(ctx)
	conn, err := s.scopeConnection(ctx, s.scoped(ctx))
	if err != nil {
		return nil, err
	}
	return db.Writer(conn.Context(ctx)), nil
}

func (s *store[T]) formDraft(ctx context.Context, id string) (Draft[T], error) {
	var draft Draft[T]
	if !accesscheck.AllowsMutation(ctx) || !s.HasFormPreview() {
		return draft, resource.ErrForbidden
	}
	if id == "" {
		return draft, s.Authorize(ctx, resource.Create)
	}
	row, err := s.managerParent(ctx, id, false)
	if err != nil {
		return draft, err
	}
	if err = s.authorize(ctx, resource.Update, row); err != nil {
		return draft, err
	}
	draft.Current = *row
	draft.Original = row
	return draft, nil
}

func (s *store[T]) ReactiveForm(ctx context.Context, id string, record resource.Record) (*resource.ReactiveForm, error) {
	ctx, err := s.formContext(ctx)
	if err != nil {
		return nil, err
	}
	draft, err := s.formDraft(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.initialForm(ctx, draft, record, nil)
}

func (s *store[T]) initialForm(
	ctx context.Context, draft Draft[T], record resource.Record, locked []string,
) (*resource.ReactiveForm, error) {
	fp, err := s.effectiveFieldPolicy(ctx, draft.Original)
	if err != nil {
		return nil, err
	}
	spec := s.formSpecFor(fp)
	spec.Dependencies = s.previewInputsFor(draft, locked, fp)
	input := resource.Mutation{Snapshot: record.Snapshot, Values: map[string]json.RawMessage{}}
	if draft.Original == nil {
		for _, key := range spec.Dependencies {
			if val, exists := record.Values[key]; exists {
				data, err := json.Marshal(val)
				if err != nil {
					return nil, err
				}
				input.Values[key] = data
			}
		}
	} else if rev, _ := s.version(*draft.Original); record.Revision != "" && record.Revision != strconv.FormatInt(rev, 10) {
		return nil, s.collectionConflict(ctx, draft.Original)
	}
	spec.Initial, err = s.previewFor(ctx, draft, input, nil, spec.Dependencies, fp)
	return spec, err
}

func (s *store[T]) PreviewForm(
	ctx context.Context, id string, input resource.Mutation, search *resource.FormSearch,
) (resource.FormPreview, error) {
	ctx, err := s.formContext(ctx)
	if err != nil {
		return resource.FormPreview{}, err
	}
	draft, err := s.formDraft(ctx, id)
	if err != nil {
		return resource.FormPreview{}, err
	}
	fp, err := s.effectiveFieldPolicy(ctx, draft.Original)
	if err != nil {
		return resource.FormPreview{}, err
	}
	return s.previewFor(ctx, draft, input, search, s.previewInputsFor(draft, nil, fp), fp)
}

func (s *store[T]) previewFor(
	ctx context.Context, draft Draft[T], input resource.Mutation, search *resource.FormSearch, deps []string, fp resolvedFieldPolicy,
) (resource.FormPreview, error) {
	var empty resource.FormPreview
	if search != nil && (!publicKey.MatchString(search.Field) || !utf8.ValidString(search.Term) ||
		utf8.RuneCountInString(search.Term) > maxChoiceSearchRunes || strings.ContainsRune(search.Term, 0)) {
		return empty, resource.ErrInvalidQuery
	}
	op := resource.Create
	if draft.Original != nil {
		op = resource.Update
		if err := s.checkSnapshot(ctx, *draft.Original, input.Snapshot, false); err != nil {
			return empty, err
		}
		if input.Revision != "" {
			current, versioned := s.version(*draft.Original)
			if versioned && input.Revision != strconv.FormatInt(current, 10) {
				return empty, s.collectionConflict(ctx, draft.Original)
			}
		}
	}
	if op == resource.Create && len(s.slugs) != 0 && len(input.Values) != 0 {
		// A native reaction depending on a slug sees the same default as
		// creation. Keep the request and the input allowlist unchanged.
		input.Values = maps.Clone(input.Values)
		if err := supplySlugsFor(s.slugs, input.Values, deps, fp); err != nil {
			return empty, err
		}
	}
	changes, err := s.previewInputFor(input.Values, op, deps, fp)
	if err != nil {
		return empty, err
	}
	s.assign(reflect.ValueOf(&draft.Current).Elem(), changes, op, true)
	if err = s.checkDriverChoices(ctx, draft.Current, deps, false); err != nil {
		return empty, err
	}
	preview, _, err := s.resolveDraftFor(ctx, &draft, input, changes, search, fp)
	if err == nil && len(s.slugs) > 0 {
		preview.SlugSuggestions = slugSuggestionsFor(s.slugs, op, reflect.ValueOf(draft.Current), input.Values, fp)
	}
	if errors.Is(err, errGroupChanged) {
		err = s.collectionConflict(ctx, draft.Original)
	}
	return preview, err
}

// A draft cannot use an unavailable parent selector to probe dependent lists.
func (s *store[T]) checkDriverChoices(ctx context.Context, row T, deps []string, saving bool) error {
	for _, rel := range s.relations {
		key := rel.field.field.Key
		if rel.dependent || rel.check == nil || rel.list == nil || !slices.Contains(deps, key) {
			continue
		}
		value := reflect.ValueOf(row).FieldByIndex(rel.field.index)
		if value.IsZero() {
			continue
		}
		if saving {
			currentID, _ := s.id(reflect.ValueOf(row))
			if err := rel.check(ctx, currentID, value.Interface()); err != nil {
				return err
			}
			continue
		}
		_, found, err := rel.list(ctx, db.From(ctx), value, true)
		if err != nil {
			return err
		}
		if !found {
			return codedValidation(map[string]fieldProblem{key: invalidChoice()})
		}
	}
	return nil
}

func (s *store[T]) DetailGroups(ctx context.Context, id string) (*resource.ReactiveForm, error) {
	ctx, err := s.formContext(ctx)
	if err != nil {
		return nil, err
	}
	parent, err := s.managerParent(ctx, id, false)
	if err != nil {
		return nil, err
	}
	fp, err := s.effectiveFieldPolicy(ctx, parent)
	if err != nil {
		return nil, err
	}
	result := s.formSpecFor(fp)
	result.Initial.Rows, err = s.detailRows(ctx, *parent)
	return result, err
}

func (s *store[T]) detailRows(ctx context.Context, row T) (map[string][]resource.FormRow, error) {
	rows := make(map[string][]resource.FormRow, len(s.groups))
	for _, g := range s.groups {
		items, err := g.detail(ctx, row)
		if err != nil {
			return nil, err
		}
		rows[g.groupKey()] = items
	}
	return rows, nil
}

func (s *store[T]) projectWithRows(ctx context.Context, row T) (resource.Record, error) {
	fp, err := s.effectiveFieldPolicy(ctx, &row)
	if err != nil {
		return resource.Record{}, err
	}
	record, err := s.projectFor(ctx, row, fp)
	if err == nil && record.CanUpdate {
		err = s.editStateFor(ctx, row, &record, false, fp)
	}
	if err == nil && s.HasRepeaters() {
		record.Repeaters, err = s.detailRows(ctx, row)
	}
	return record, err
}

func (s *store[T]) collectionConflict(ctx context.Context, row *T) error {
	if row == nil {
		return resource.ErrInvalidQuery
	}
	current, err := s.projectWithRows(ctx, *row)
	if err != nil {
		return err
	}
	return &resource.ConflictError{Current: current}
}
