package laravelmodel

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"reflect"
	"strings"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/resource"
)

// SectionState carries a single, authorized view of all section baselines.
// RemainderSnapshot guards rebasing full-form drafts, never authorizes a write.
type SectionState struct {
	Sections          map[string]resource.SectionDescriptor `json:"sections"`
	RemainderSnapshot string                                `json:"remainderSnapshot"`
	Revision          string                                `json:"revision,omitempty"`
	Snapshot          string                                `json:"snapshot,omitempty"`
}

type sectionSigner struct {
	secret    []byte
	binding   []byte
	targetKey string
}

func (s *store[T]) sectionSigner(ctx context.Context, row T) (sectionSigner, error) {
	partition, configured := panelstore.Partition(ctx)
	if configured && partition == "" {
		return sectionSigner{}, resource.ErrForbidden
	}
	principal, ok := panel.PrincipalFrom(ctx)
	if !ok || !principal.Valid() || !accesscheck.AllowsMutation(ctx) {
		return sectionSigner{}, resource.ErrForbidden
	}
	id, err := s.id(reflect.ValueOf(row))
	if err != nil {
		return sectionSigner{}, err
	}
	var scope string
	if s.options.AccessScopes != nil {
		scope, err = s.exactScope(ctx, row)
		if err != nil {
			return sectionSigner{}, err
		}
	}
	enc, err := crypt.From(ctx)
	if err != nil {
		return sectionSigner{}, err
	}
	data, err := json.Marshal([]string{
		panelstore.Table(ctx, ""), panel.PreferenceKey(principal), partition, scope, s.descriptor.Key, id,
	})
	return sectionSigner{secret: enc.Keys()[0], binding: data, targetKey: id}, err
}

// Authenticate the binding separately. A token from another principal, record,
// scope or section is invalid input and cannot elicit a conflict projection.
func (s sectionSigner) sign(domain, key string, data []byte) string {
	mac := hmac.New(sha256.New, s.secret)
	_, _ = mac.Write([]byte("flint/resource/section/v1\x00" + domain + "\x00" + key + "\x00"))
	_, _ = mac.Write(s.binding)
	_, _ = mac.Write(data)
	return hex.EncodeToString(mac.Sum(nil))
}

func (s sectionSigner) token(key string, values map[string]any) (string, error) {
	raw, err := json.Marshal(values)
	if err != nil {
		return "", err
	}
	digest := s.sign("values", key, raw)
	return digest + "." + s.sign("binding", key, []byte(digest)), nil
}

func (s sectionSigner) valid(key, token string) bool {
	digest, sig, ok := strings.Cut(token, ".")
	return ok && len(digest) == sha256.Size*2 && hmac.Equal([]byte(sig), []byte(s.sign("binding", key, []byte(digest))))
}

func (g editSection) descriptor(signer sectionSigner, key string, row reflect.Value) (resource.SectionDescriptor, error) {
	values := make(map[string]any, len(g.fields))
	raw := make(map[string]any, len(g.fields)+len(g.drivers))
	for name, f := range g.drivers {
		raw[name] = f.snapshotValue(row)
	}
	for _, f := range g.fields {
		name := f.field.Key
		raw[name] = f.snapshotValue(row)
		values[name] = f.initialFormValue(raw[name])
	}
	token, err := signer.token(key, raw)
	return resource.SectionDescriptor{Key: key, Snapshot: token, Values: values, Tooltip: g.layout.Tooltip}, err
}

func (s *store[T]) sectionState(ctx context.Context, row T, record resource.Record) (*SectionState, error) {
	signer, err := s.sectionSigner(ctx, row)
	if err != nil {
		return nil, err
	}
	state := &SectionState{
		Sections: make(map[string]resource.SectionDescriptor, len(s.sections)),
		Revision: record.Revision, Snapshot: record.Snapshot,
	}
	model := reflect.ValueOf(row)
	covered := make(map[string]bool)
	for key, group := range s.sections {
		section, err := group.descriptor(signer, key, model)
		if err != nil {
			return nil, err
		}
		if err := s.presentSection(ctx, row, group, &section); err != nil {
			return nil, err
		}
		for field := range section.Values {
			covered[field] = true
		}
		state.Sections[key] = section
	}
	rest := make(map[string]any)
	for _, f := range s.fields {
		if f.field.Update && !covered[f.field.Key] {
			rest[f.field.Key] = f.snapshotValue(model)
		}
	}
	for _, many := range s.many {
		key := many.metadata().Key
		rest[key] = record.Values[key]
	}
	for _, g := range s.groups {
		rows, err := g.sectionRows(ctx, &row)
		if err != nil {
			return nil, err
		}
		rest[g.groupKey()] = rows
	}
	state.RemainderSnapshot, err = signer.token("", rest)
	return state, err
}

func (g *groupBinding[T, R]) sectionRows(ctx context.Context, parent *T) ([]resource.RevisionedID, error) {
	rows, err := g.load(ctx, *parent, true, false)
	if err != nil {
		return nil, err
	}
	reflect.ValueOf(parent).Elem().FieldByIndex(g.association).Set(reflect.ValueOf(rows))
	refs := make([]resource.RevisionedID, len(rows))
	for i, row := range rows {
		refs[i], err = g.identity(row)
		if err != nil {
			return nil, err
		}
	}
	return refs, nil
}

// EditSections reads the form and its section tokens from the same locked row.
func (s *store[T]) EditSections(ctx context.Context, id string) (resource.Record, *SectionState, error) {
	if !s.HasSections() || !accesscheck.AllowsMutation(ctx) {
		record, err := s.Form(ctx, id, resource.Update)
		return record, nil, err
	}
	var record resource.Record
	var state *SectionState
	err := s.withSectionRow(ctx, id, func(tx context.Context, q *model.Builder[T], row T) error {
		var err error
		record, err = s.editForm(tx, q, row)
		if err != nil || !record.CanUpdate {
			return err
		}
		state, err = s.sectionState(tx, row, record)
		return err
	})
	return record, state, err
}

// SectionForms reads only the requested groups. It avoids loading
// unrelated collections, uploads or choices for the full resource editor.
func (s *store[T]) SectionForms(ctx context.Context, id string, keys []string) (map[string]resource.SectionForm, error) {
	if !accesscheck.AllowsMutation(ctx) {
		return nil, resource.ErrForbidden
	}
	if len(keys) == 0 {
		return nil, resource.ErrInvalidQuery
	}
	forms := make(map[string]resource.SectionForm, len(keys))
	for _, key := range keys {
		if _, duplicate := forms[key]; key == "" || duplicate {
			return nil, resource.ErrInvalidQuery
		}
		group, ok := s.sections[key]
		if !ok {
			return nil, resource.ErrNotFound
		}
		if len(group.drivers) != 0 {
			return nil, resource.ErrInvalidQuery
		}
		forms[key] = resource.SectionForm{}
	}
	err := s.withSectionRow(ctx, id, func(tx context.Context, _ *model.Builder[T], row T) error {
		if err := s.authorize(tx, resource.Update, &row); err != nil {
			return err
		}
		signer, err := s.sectionSigner(tx, row)
		if err != nil {
			return err
		}
		for _, key := range keys {
			form, err := s.sections[key].form(signer, key, reflect.ValueOf(row))
			if err != nil {
				return err
			}
			if err := s.presentSection(tx, row, s.sections[key], &form.SectionDescriptor); err != nil {
				return err
			}
			forms[key] = form
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return forms, nil
}

func (g editSection) form(signer sectionSigner, key string, row reflect.Value) (resource.SectionForm, error) {
	d, err := g.descriptor(signer, key, row)
	if err != nil {
		return resource.SectionForm{}, err
	}
	form := resource.SectionForm{
		SectionDescriptor: d, TargetKey: signer.targetKey,
		Fields: make([]resource.Field, 0, len(g.fields)),
	}
	if g.layout.Inline {
		form.Inline, form.Title, form.Titles = true, g.layout.Title, maps.Clone(g.layout.Titles)
	}
	for _, b := range g.fields {
		f := b.field
		form.Fields = append(form.Fields, resource.Field{
			Key: f.Key, Kind: f.Kind, Component: f.Component,
			Rating: f.Rating, Placeholder: f.Placeholder, MaxLength: f.MaxLength, StrictLimit: f.StrictLimit,
			Counter: f.Counter, Tooltip: f.Tooltip, TranslationInput: f.TranslationInput,
			Label: f.Label, Labels: maps.Clone(f.Labels), Currency: f.Currency,
			Read: f.Read, Create: f.Create, Update: f.Update, Required: f.Required, Nullable: f.Nullable,
		})
		if b.choices != nil {
			if form.Choices == nil {
				form.Choices = make(map[string][]resource.Choice)
			}
			form.Choices[f.Key] = b.staticChoices(d.Values[f.Key])
		}
	}
	return form, nil
}

func (s *store[T]) withSectionRow(ctx context.Context, id string, read func(context.Context, *model.Builder[T], T) error) error {
	ctx, err := s.writeContext(ctx)
	if err != nil {
		return err
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		q, err := s.writeScope(tx, resource.Update)
		if err != nil {
			return err
		}
		q = s.trashScope(q, false)
		row, err := s.findOn(tx, q, id, true, true)
		if err != nil {
			return err
		}
		return read(tx, q, row)
	})
}
