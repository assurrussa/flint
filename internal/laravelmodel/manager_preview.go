package laravelmodel

import (
	"context"
	"reflect"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/resource"
)

// Nested forms resolve ownership from the authorized URL on every request.
// The locked key is available to Go dependencies but absent from browser inputs.
func (m *manager[T, R]) nestedDraft(ctx context.Context, parentID, id string) (Draft[R], error) {
	var draft Draft[R]
	parent, row, err := m.editor(ctx, parentID, id, false)
	if err != nil {
		return draft, err
	}
	if !m.target.HasFormPreview() {
		return draft, resource.ErrNotFound
	}
	if err := m.parent.checkMutationConnection(ctx, m.parent.scoped(ctx)); err != nil {
		return draft, err
	}
	if err := m.target.checkMutationConnection(ctx, m.target.scoped(ctx)); err != nil {
		return draft, err
	}
	if err := m.target.authorize(ctx, childOperation(id), row); err != nil {
		return draft, err
	}
	if row != nil {
		draft.Original = row
		draft.Current = *row
		return draft, nil
	}
	m.initNestedDraftParent(parent, &draft.Current)
	return draft, nil
}

func (m *manager[T, R]) initNestedDraftParent(parent *T, target *R) {
	key := reflect.ValueOf(*parent).FieldByIndex(m.parent.key.index)
	dest := reflect.ValueOf(target).Elem().FieldByIndex(m.foreign.index)
	if dest.Kind() == reflect.Pointer {
		dest.Set(reflect.New(dest.Type().Elem()))
		dest = dest.Elem()
	}
	dest.Set(key.Convert(dest.Type()))
	if m.kind == morphManyKind && len(m.morphType.index) > 0 {
		mtDest := reflect.ValueOf(target).Elem().FieldByIndex(m.morphType.index)
		if mtDest.Kind() == reflect.Pointer {
			mtDest.Set(reflect.New(mtDest.Type().Elem()))
			mtDest = mtDest.Elem()
		}
		mtDest.SetString(m.morphTypeVal)
	}
}

func (m *manager[T, R]) ReactiveForm(
	ctx context.Context, parentID, id string, record resource.Record,
) (*resource.ReactiveForm, error) {
	ctx, err := m.parent.writeContext(ctx)
	if err != nil {
		return nil, err
	}
	ctx = db.Writer(ctx)
	draft, err := m.nestedDraft(ctx, parentID, id)
	if err != nil {
		return nil, err
	}
	return m.target.initialForm(ctx, draft, record, m.ParentFields())
}

func (m *manager[T, R]) PreviewForm(
	ctx context.Context, parentID, id string, input resource.Mutation, search *resource.FormSearch,
) (resource.FormPreview, error) {
	ctx, err := m.parent.writeContext(ctx)
	if err != nil {
		return resource.FormPreview{}, err
	}
	ctx = db.Writer(ctx)
	draft, err := m.nestedDraft(ctx, parentID, id)
	if err != nil {
		return resource.FormPreview{}, err
	}
	fp, err := m.target.effectiveFieldPolicy(ctx, draft.Original)
	if err != nil {
		return resource.FormPreview{}, err
	}
	deps := m.target.previewInputsFor(draft, m.ParentFields(), fp)
	return m.target.previewFor(ctx, draft, input, search, deps, fp)
}
