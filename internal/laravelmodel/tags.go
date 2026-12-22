package laravelmodel

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/tags"
)

// CreateOnSaveUsing creates pending labels inside the parent transaction.
func (m ManyRelation[T, R]) CreateOnSaveUsing(service tags.Creator) ManyRelation[T, R] {
	m.creation = tags.Policy{Mode: tags.OnSave, Creator: service}
	return m
}

// CreateOnEnterUsing creates a visible, permanent option before parent submission.
func (m ManyRelation[T, R]) CreateOnEnterUsing(service tags.Creator) ManyRelation[T, R] {
	m.creation = tags.Policy{Mode: tags.OnEnter, Creator: service}
	return m
}

// CreateTemporaryUsing stages a private option and promotes it on successful save.
func (m ManyRelation[T, R]) CreateTemporaryUsing(drafts tags.Drafts) ManyRelation[T, R] {
	m.creation = tags.Policy{Mode: tags.Temporary, Creator: drafts}
	return m
}

func (m *manyField[T, R]) tagPolicy() tags.Policy { return m.spec.creation }

func (s *store[T]) resolveTags(
	ctx context.Context, draft *Draft[T], m manyBinding[T], raw json.RawMessage,
) (json.RawMessage, error) {
	if raw == nil || m.tagPolicy().Mode == "" {
		return raw, nil
	}
	f := m.metadata()
	var values []string
	if json.Unmarshal(raw, &values) != nil || values == nil || len(values) > f.MaxItems {
		return nil, codedValidation(map[string]fieldProblem{f.Key: invalidChoice()})
	}
	if !slices.ContainsFunc(values, tags.Pending) {
		return raw, nil
	}
	target := tags.Target{Resource: s.descriptor.Key, Field: f.Key}
	if draft.Original != nil {
		id, err := s.id(reflect.ValueOf(*draft.Original))
		if err != nil {
			return nil, err
		}
		target.Record = id
	}
	ids, err := m.tagPolicy().Resolve(ctx, writeAuthorityContext(ctx), target, values, draft.Saving)
	if err != nil {
		return nil, err
	}
	return json.Marshal(ids)
}

// TagResource exposes creation only for explicitly configured selectors.
type TagResource interface {
	HasTags() bool
	TagModes(ctx context.Context, id string) (map[string]tags.Mode, error)
	CreateTag(ctx context.Context, id string, input tags.Request) (resource.Choice, error)
}

func (s *store[T]) HasTags() bool {
	return slices.ContainsFunc(s.many, func(m manyBinding[T]) bool { return m.tagPolicy().Mode != "" })
}

func writableSelector(f resource.Field, id string) bool {
	return f.Read && (id == "" && f.Create || id != "" && f.Update)
}

// TagModes is called only for an already authorized top-level resource form.
func (s *store[T]) TagModes(ctx context.Context, id string) (map[string]tags.Mode, error) {
	modes := map[string]tags.Mode{}
	for _, m := range s.many {
		f, p := m.metadata(), m.tagPolicy()
		if p.Mode == "" || !writableSelector(f, id) {
			continue
		}
		_, err := p.Open(ctx, tags.Target{Resource: s.descriptor.Key, Field: f.Key, Record: id})
		if errors.Is(err, resource.ErrForbidden) {
			continue
		}
		if err != nil {
			return nil, err
		}
		modes[f.Key] = p.Mode
	}
	return modes, nil
}

func (s *store[T]) CreateTag(ctx context.Context, id string, input tags.Request) (resource.Choice, error) {
	var empty resource.Choice
	m := s.manyByKey(input.Field)
	if m == nil || !writableSelector(m.metadata(), id) || m.tagPolicy().Mode == "" || m.tagPolicy().Mode == tags.OnSave {
		return empty, resource.ErrForbidden
	}
	ctx, err := s.formContext(ctx)
	if err != nil {
		return empty, err
	}
	return db.TransactionValue(ctx, func(tx context.Context) (resource.Choice, error) {
		draft, err := s.formDraft(tx, id)
		if err != nil {
			return empty, err
		}
		target := tags.Target{Resource: s.descriptor.Key, Record: id, Field: input.Field}
		session, err := m.tagPolicy().Open(writeAuthorityContext(tx), target)
		if err != nil {
			return empty, err
		}
		option, err := session.Apply(tx, input)
		if err != nil || m.tagPolicy().Mode != tags.OnEnter {
			return option, err
		}
		if option.Value == "" || tags.Pending(option.Value) {
			return empty, resource.ErrForbidden
		}
		// Never expose the creator's raw label or an out-of-scope ID. Reuse the
		// native selector and the same exact key check as a normal form save.
		return m.createdChoice(tx, draft, option.Value)
	})
}

func (m *manyField[T, R]) createdChoice(ctx context.Context, draft Draft[T], id string) (resource.Choice, error) {
	if !m.validID(id) {
		return resource.Choice{}, resource.ErrForbidden
	}
	query, err := m.choices(ctx, draft)
	if err != nil {
		return resource.Choice{}, err
	}
	rows, ok, err := m.matching(ctx, query, []string{id}, true)
	if err != nil {
		return resource.Choice{}, err
	}
	if !ok {
		return resource.Choice{}, resource.ErrForbidden
	}
	return m.target.choice(rows[0]), nil
}
