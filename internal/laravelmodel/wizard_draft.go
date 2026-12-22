package laravelmodel

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/resource"
)

type wizardSession struct {
	key     string
	config  *WizardDrafts
	current WizardDraft
}

func draftDigest(parts ...string) string {
	var raw []byte
	for _, part := range parts {
		raw = binary.AppendUvarint(raw, uint64(len(part)))
		raw = append(raw, part...)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// Resolve the actor, panel partition and business scope on every request.
// The browser receives an opaque precondition, never a storage key.
func (p *wizardPlan) open(ctx context.Context, resourceKey string) (wizardSession, error) {
	var empty wizardSession
	actor, ok := panel.PrincipalFrom(ctx)
	partition, configured := panelstore.Partition(ctx)
	if !ok || !actor.Valid() || !accesscheck.AllowsMutation(ctx) || configured && partition == "" {
		return empty, resource.ErrForbidden
	}
	scope, err := p.drafts.Scope(writeAuthorityContext(ctx))
	if err != nil {
		return empty, err
	}
	if strings.TrimSpace(scope) == "" {
		return empty, resource.ErrForbidden
	}
	key := draftDigest(panelstore.Table(ctx, ""), partition, panel.PreferenceKey(actor), resourceKey, scope)
	current, err := p.drafts.Store.Load(ctx, key)
	if err != nil {
		return empty, err
	}
	if current.Step != "" && (current.Revision == "" || current.Version != p.drafts.Version ||
		current.Step != wizardReview && !slices.Contains(p.steps, current.Step)) {
		return empty, ErrDraftChanged
	}
	return wizardSession{key: key, config: p.drafts, current: current}, nil
}

func (w wizardSession) token(d WizardDraft) string {
	return draftDigest(w.key, w.config.Version, d.Revision, d.Step)
}

func (w wizardSession) matches(expected string) bool {
	return expected == w.token(w.current)
}

func (w wizardSession) write(ctx context.Context, next WizardDraft) (WizardState, error) {
	next.Revision = rand.Text()
	ok, err := w.config.Store.CompareAndSwap(ctx, w.key, w.current.Revision, next)
	if err != nil {
		return WizardState{}, err
	}
	if !ok {
		return WizardState{}, ErrDraftChanged
	}
	return WizardState{Revision: w.token(next)}, nil
}

func (s *store[T]) LoadDraft(ctx context.Context) (WizardState, error) {
	return s.wizardDraft(ctx, nil)
}

func (s *store[T]) SaveDraft(ctx context.Context, input WizardInput) (WizardState, error) {
	return s.wizardDraft(ctx, &input)
}

func (s *store[T]) wizardDraft(ctx context.Context, input *WizardInput) (WizardState, error) {
	if s.wizard == nil || s.wizard.drafts == nil {
		return WizardState{}, resource.ErrNotFound
	}
	if err := s.Authorize(ctx, resource.Create); err != nil {
		return WizardState{}, err
	}
	fp, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return WizardState{}, err
	}
	ctx, err = s.writeContext(ctx)
	if err != nil {
		return WizardState{}, err
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (WizardState, error) {
		if _, err := s.writeScope(ctx, resource.Create); err != nil {
			return WizardState{}, err
		}
		session, err := s.wizard.open(ctx, s.descriptor.Key)
		if err != nil {
			return WizardState{}, err
		}
		if input != nil {
			if !session.matches(input.Revision) {
				return WizardState{}, ErrDraftChanged
			}
			if input.Step != wizardReview && !slices.Contains(s.wizard.steps, input.Step) {
				return WizardState{}, resource.ErrInvalidQuery
			}
			return s.saveWizardFor(ctx, session, *input, fp)
		}
		state := WizardState{Revision: session.token(session.current)}
		if session.current.Step == "" {
			return state, nil
		}
		state.Step = session.current.Step
		return s.draftStateFor(ctx, state, session.current.Values, fp)
	})
}

func (s *store[T]) saveWizardFor(
	ctx context.Context, session wizardSession, input WizardInput, fp resolvedFieldPolicy,
) (WizardState, error) {
	for key := range input.Values {
		if !slices.Contains(s.wizard.settings.DraftFields, key) {
			return WizardState{}, resource.ErrInvalidQuery
		}
		if f, ok := s.fieldByKey(key); !ok || !fp.canCreate(f) {
			return WizardState{}, resource.ErrForbidden
		}
	}
	state, err := s.draftStateFor(ctx, WizardState{Step: input.Step}, input.Values, fp)
	if err != nil {
		return WizardState{}, err
	}
	if len(state.Unavailable) > 0 {
		return WizardState{}, unavailableDraftFields(state.Unavailable)
	}
	next := WizardDraft{Version: session.config.Version, Step: state.Step, Values: state.Values}
	return session.write(ctx, next)
}

func unavailableDraftFields(keys []string) error {
	problems := make(map[string]fieldProblem)
	for _, key := range keys {
		problems[key] = fieldProblem{code: invalidChoiceCode, message: "This choice is no longer available."}
	}
	return codedValidation(problems)
}

// A draft can contain unfinished text. Only primitive field input is
// restorable. Check choice bindings again before returning even an ID.
func (s *store[T]) draftStateFor(
	ctx context.Context, state WizardState, raw map[string]json.RawMessage, fp resolvedFieldPolicy,
) (WizardState, error) {
	var row T
	state.Values = make(map[string]json.RawMessage)
	changes := make(db.Values)
	for _, b := range s.wizard.fields {
		key := b.field.Key
		data, ok := raw[key]
		if !ok || !slices.Contains(s.wizard.settings.DraftFields, key) || !fp.canCreate(b.field) {
			continue
		}
		if !draftScalar(b.field, data) {
			return WizardState{}, resource.ErrInvalidQuery
		}
		state.Values[key] = data
		if !b.ruleDriver && !b.relation && b.field.Kind != resource.Select {
			continue
		}
		value, problem := b.decode(data, true, resource.Create)
		if problem.code != "" || b.relation && !b.field.Nullable && value == nil {
			delete(state.Values, key)
			state.Unavailable = append(state.Unavailable, key)
			continue
		}
		if b.relation {
			err := s.validateRelations(ctx, db.Values{b.field.Column: value})
			if err != nil {
				var invalid *resource.ValidationError
				if !errors.As(err, &invalid) && !errors.Is(err, resource.ErrForbidden) && !errors.Is(err, resource.ErrNotFound) {
					return WizardState{}, err
				}
				delete(state.Values, key)
				state.Unavailable = append(state.Unavailable, key)
				continue
			}
		}
		changes[b.field.Column] = value
	}
	s.assign(reflect.ValueOf(&row).Elem(), changes, resource.Create, false)
	values := s.ruleValues(row)
	s.wizard.restoreStepFor(&state, values, fp)
	// Only a fresh read has a revision here. Never store labels in a draft.
	if state.Revision != "" {
		choices, err := s.wizardChoices(ctx, "", state.Values, changes)
		if err != nil {
			return WizardState{}, err
		}
		state.Choices = choices
	}
	return state, nil
}

func (p *wizardPlan) restoreStepFor(state *WizardState, values map[string]any, fp resolvedFieldPolicy) {
	for key := range state.Values {
		if !fieldEnabled(p.rules[key], values) {
			delete(state.Values, key)
		}
	}
	state.Unavailable = slices.DeleteFunc(state.Unavailable, func(key string) bool { return !fieldEnabled(p.rules[key], values) })
	pos := slices.Index(p.steps, state.Step)
	if pos < 0 {
		pos = len(p.steps)
	}
	for pos < len(p.steps) && !p.visibleFor(pos, values, fp) {
		pos++
	}
	for _, key := range state.Unavailable {
		pos = min(pos, p.order[key])
	}
	if pos < len(p.steps) {
		state.Step = p.steps[pos]
	} else {
		state.Step = wizardReview
	}
}

func draftScalar(field resource.Field, raw json.RawMessage) bool {
	data := bytes.TrimSpace(raw)
	if len(data) == 0 || !json.Valid(data) {
		return false
	}
	if bytes.Equal(data, []byte("null")) {
		return field.Nullable
	}
	if field.Kind == resource.Boolean {
		return bytes.Equal(data, []byte("true")) || bytes.Equal(data, []byte("false"))
	}
	return data[0] == '"' || field.Kind == resource.Integer && (data[0] == '-' || data[0] >= '0' && data[0] <= '9')
}
