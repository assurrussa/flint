package laravelmodel

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

func (p *proposalPlan[T]) fieldPolicyFor(ctx context.Context, op resource.Operation, original *T) (resolvedFieldPolicy, error) {
	if op == resource.Update && original != nil {
		return p.store.effectiveFieldPolicy(ctx, original)
	}
	return p.store.schemaFieldPolicy(ctx)
}

func (p *proposalPlan[T]) decodeFor(
	op resource.Operation, values map[string]any, fp resolvedFieldPolicy,
) (db.Values, error) {
	fields := p.allowedFieldsFor(op, fp)
	if len(fields) == 0 {
		return nil, resource.ErrForbidden
	}
	if len(values) == 0 {
		return nil, resource.ErrInvalidQuery
	}
	typed := make(map[string]any, len(values))
	for _, f := range fields {
		key := f.field.Key
		raw, ok := values[key]
		if !ok {
			continue
		}
		if raw == nil {
			return nil, resource.ErrInvalidQuery
		}
		if f.field.Kind == resource.Integer {
			text, isText := raw.(string)
			if !isText || !canonicalInt(text, f.typ.Bits()) {
				return nil, resource.ErrInvalidQuery
			}
			raw, _ = strconv.ParseInt(text, 10, f.typ.Bits())
		}
		if text, ok := raw.(string); ok && (!utf8.ValidString(text) || strings.ContainsRune(text, 0)) {
			return nil, resource.ErrInvalidQuery
		}
		typed[key] = raw
	}
	if len(typed) != len(values) {
		for key := range values {
			if _, ok := typed[key]; !ok && slices.ContainsFunc(p.fields[op], func(f proposalField) bool {
				return f.field.Key == key
			}) {
				return nil, resource.ErrForbidden
			}
		}
		return nil, resource.ErrInvalidQuery
	}
	if op == resource.Create && len(typed) != len(fields) {
		return nil, resource.ErrInvalidQuery
	}
	return validateValuesFor(p.store.fields, op, typed, binding.decodeValue, fp)
}

func proposalScalar(v reflect.Value) any {
	if v.Kind() == reflect.Bool {
		return v.Bool()
	}
	return importScalar(v)
}

func (p *proposalPlan[T]) changes(op resource.Operation, original T, values db.Values) []ProposalChange {
	var changes []ProposalChange
	for _, f := range p.fields[op] {
		value, ok := values[f.field.Column]
		if !ok {
			continue
		}
		desc := f.readField()
		change := ProposalChange{
			Field: f.field.Key, After: proposalScalar(reflect.ValueOf(value)),
			Label: f.field.Label, Currency: desc.Currency, FractionDigits: desc.FractionDigits,
		}
		if len(f.field.Labels) > 0 {
			change.Labels = maps.Clone(f.field.Labels)
		}
		if op == resource.Update {
			change.Before = proposalScalar(reflect.ValueOf(original).FieldByIndex(f.index))
		}
		changes = append(changes, change)
	}
	return changes
}

// PostgreSQL may reject a route-safe UUID or a Go integer wider than its
// column. Return the input error to the caller, which rolls back the proposal.
func (s *store[T]) proposalRow(ctx context.Context, query *model.Builder[T], id string, lock bool) (T, error) {
	row, err := s.findOn(ctx, query, id, lock, true)
	if err != nil {
		if db.From(ctx).Dialect() == db.Postgres && db.FailureOf(err) == db.InvalidValue {
			return row, resource.ErrInvalidQuery
		}
		return row, err
	}
	actual, err := s.id(reflect.ValueOf(row))
	if err != nil || actual != id {
		return row, resource.ErrNotFound
	}
	return row, nil
}

func (p *proposalPlan[T]) source(ctx context.Context, op resource.Operation, id string, lock bool) (T, error) {
	s := p.store
	var row T
	if err := p.Authorize(ctx, op); err != nil {
		return row, err
	}
	query := s.trashScope(s.scoped(ctx), false)
	if err := s.checkMutationConnection(ctx, query); err != nil {
		return row, err
	}
	if id == "" && op == resource.Create {
		return row, nil
	}
	if !s.validBatchID(id) {
		return row, resource.ErrNotFound
	}
	row, err := s.proposalRow(ctx, query, id, lock)
	if err != nil {
		return row, err
	}
	if op == resource.Update {
		err = s.authorize(ctx, op, &row)
	} else {
		err = s.checkAccess(ctx, op, &row)
	}
	return row, err
}

func (p *proposalPlan[T]) candidate(ctx context.Context, original T, op resource.Operation, values db.Values) (T, string, error) {
	s := p.store
	row := s.applyCandidate(original, nil, op, values)
	if op == resource.Create {
		reflect.ValueOf(&row).Elem().FieldByIndex(s.revision.index).SetInt(1)
	}
	for _, permission := range []resource.Operation{resource.List, op} {
		if err := s.checkAccess(ctx, permission, &row); err != nil {
			return row, "", err
		}
	}
	scope, err := s.historyScope(ctx, row)
	if err != nil || op == resource.Create {
		return row, scope, err
	}
	before, err := s.historyScope(ctx, original)
	if err == nil && before != scope {
		return row, "", resource.ErrForbidden
	}
	return row, scope, err
}

func (p *proposalPlan[T]) Prepare(
	ctx context.Context, op resource.Operation, id string, values map[string]any,
) (ProposalCandidate, error) {
	if op == resource.Create && id != "" {
		return ProposalCandidate{}, resource.ErrInvalidQuery
	}
	original, err := p.source(ctx, op, id, false)
	if err != nil {
		return ProposalCandidate{}, err
	}
	fp, err := p.fieldPolicyFor(ctx, op, &original)
	if err != nil {
		return ProposalCandidate{}, err
	}
	decoded, err := p.decodeFor(op, values, fp)
	if err != nil {
		return ProposalCandidate{}, err
	}
	c, _, err := p.preview(withResolvedFieldPolicy(ctx, fp), original, op, id, decoded, false)
	return c, err
}

// Compute the diff and run normal form/model checks without calling any writer,
// transactional hook, or history operation. Rebuild under locks before applying.
func (p *proposalPlan[T]) preview(
	ctx context.Context, original T, op resource.Operation, id string, values db.Values, lock bool,
) (ProposalCandidate, T, error) {
	s := p.store
	c := ProposalCandidate{Operation: op, ID: id}
	if op == resource.Update {
		c.Revision = s.historyRevision(original)
		s.dropUnchanged(original, values)
	}
	c.Changes = p.changes(op, original, values)
	if err := p.choices(ctx, &c, lock); err != nil {
		return ProposalCandidate{}, original, err
	}
	row, scope, err := p.candidate(ctx, original, op, values)
	c.Scope = scope
	if err == nil && !lock && len(values) != 0 {
		if op == resource.Create {
			err = s.checkCreateValues(ctx, row, values)
		} else {
			_, err = s.evaluateUpdateCandidate(ctx, row, values, candidateOptions[T]{SkipAssign: true, IsPatch: true})
		}
	}
	if err != nil {
		return ProposalCandidate{}, row, err
	}
	return c, row, nil
}

func (c ProposalCandidate) values() map[string]any {
	values := make(map[string]any, len(c.Changes))
	for _, change := range c.Changes {
		values[change.Field] = change.After
	}
	return values
}

func sameReferenceScopes(expected, actual map[string]ProposalReference) bool {
	return maps.EqualFunc(expected, actual, func(a, b ProposalReference) bool {
		return a.Resource == b.Resource && a.Scope == b.Scope
	})
}

func (p *proposalPlan[T]) Review(ctx context.Context, c ProposalCandidate, appliedID string) (string, error) {
	id := c.ID
	if c.Operation == resource.Create {
		id = appliedID
	} else if appliedID != "" && appliedID != id {
		return "", resource.ErrNotFound
	}
	original, err := p.source(ctx, c.Operation, id, false)
	if err != nil {
		return "", err
	}
	fp, err := p.fieldPolicyFor(ctx, c.Operation, &original)
	if err != nil {
		return "", err
	}
	if c.Operation == resource.Update && len(c.Changes) == 0 {
		scope, err := p.store.historyScope(ctx, original)
		if err != nil {
			return "", err
		}
		if scope != c.Scope {
			return "", resource.ErrNotFound
		}
		return p.rowTitleFor(original, fp), nil
	}
	decoded, err := p.decodeFor(c.Operation, c.values(), fp)
	if err != nil {
		return "", err
	}
	fresh := ProposalCandidate{Operation: c.Operation, Changes: p.changes(c.Operation, original, decoded)}
	if err = p.choices(ctx, &fresh, false); err != nil {
		return "", err
	}
	if !sameReferenceScopes(c.Relations, fresh.Relations) {
		return "", resource.ErrNotFound
	}
	var scope string
	if id == "" {
		original, scope, err = p.candidate(ctx, original, c.Operation, decoded)
	} else {
		scope, err = p.store.historyScope(ctx, original)
	}
	if err != nil {
		return "", err
	}
	if scope != c.Scope {
		return "", resource.ErrNotFound
	}
	return p.rowTitleFor(original, fp), nil
}
