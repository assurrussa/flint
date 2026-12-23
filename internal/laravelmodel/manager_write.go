package laravelmodel

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/resource"
)

func (m *manager[T, R]) writableParent(ctx context.Context, parentID string, lock bool) (*T, error) {
	if !accesscheck.AllowsMutation(ctx) {
		return nil, resource.ErrForbidden
	}
	parent, err := m.open(ctx, parentID, lock)
	if err != nil {
		return nil, err
	}
	if err := m.parent.authorize(ctx, resource.Update, parent); err != nil {
		return nil, err
	}
	return parent, nil
}

func (m *manager[T, R]) child(ctx context.Context, parent *T, id string, lock bool) (*R, error) {
	q, err := m.query(ctx, parent, nil, false)
	if err != nil {
		return nil, err
	}
	return m.target.exactRow(ctx, q, id, lock)
}

func (m *manager[T, R]) editor(ctx context.Context, parentID, id string, lock bool) (*T, *R, error) {
	if (id == "" && !m.spec.create) || (id != "" && !m.spec.edit) {
		return nil, nil, resource.ErrForbidden
	}
	parent, err := m.writableParent(ctx, parentID, lock)
	if err != nil {
		return nil, nil, err
	}
	if id == "" {
		return parent, nil, nil
	}
	row, err := m.child(ctx, parent, id, lock)
	return parent, row, err
}

func (m *manager[T, R]) Form(ctx context.Context, parentID, id string) (resource.Record, error) {
	ctx = db.Writer(ctx)
	_, row, err := m.editor(ctx, parentID, id, false)
	if err != nil {
		return resource.Record{}, err
	}
	var record resource.Record
	if row == nil {
		record, err = m.target.CreateForm(ctx, nil)
	} else {
		record, err = m.target.editForm(ctx, m.target.scoped(ctx), *row)
	}
	if err != nil {
		return resource.Record{}, err
	}
	for _, key := range m.ParentFields() {
		delete(record.Values, key)
		delete(record.Choices, key)
		record.SearchableChoices = slices.DeleteFunc(record.SearchableChoices, func(k string) bool { return k == key })
	}
	return record, nil
}

func childOperation(id string) resource.Operation {
	if id == "" {
		return resource.Create
	}
	return resource.Update
}

func (m *manager[T, R]) prepareMorphType(id string, mutation resource.Mutation) (resource.Mutation, error) {
	typeKey := m.morphType.field.Key
	if typeKey == "" {
		return mutation, nil
	}
	if _, ok := mutation.Values[typeKey]; ok {
		return resource.Mutation{}, resource.ErrForbidden
	}
	if id != "" || !m.morphType.field.Create {
		return mutation, nil
	}
	data, err := json.Marshal(m.morphTypeVal)
	if err != nil {
		return resource.Mutation{}, err
	}
	mutation.Values = maps.Clone(mutation.Values)
	if mutation.Values == nil {
		mutation.Values = make(map[string]json.RawMessage)
	}
	mutation.Values[typeKey] = data
	return mutation, nil
}

// Supply the parent through the target's own field decoder when the ordinary
// create form has a selector. Never allow a nested form to reparent a child.
func (m *manager[T, R]) prepare(parentID, id string, mutation resource.Mutation) (resource.Mutation, error) {
	for _, key := range m.ParentFields() {
		if _, ok := mutation.Values[key]; ok {
			return resource.Mutation{}, resource.ErrForbidden
		}
	}
	var err error
	if mutation, err = m.prepareMorphType(id, mutation); err != nil {
		return resource.Mutation{}, err
	}
	if mutation, err = m.prepareMorphSelectParent(parentID, id, mutation); err != nil {
		return resource.Mutation{}, err
	}
	key := m.ParentField()
	if key == "" {
		return mutation, nil
	}
	if id == "" && m.foreign.field.Create {
		data, err := json.Marshal(parentID)
		if err != nil {
			return resource.Mutation{}, err
		}
		mutation.Values = maps.Clone(mutation.Values)
		if mutation.Values == nil {
			mutation.Values = make(map[string]json.RawMessage)
		}
		mutation.Values[key] = data
	}
	return mutation, nil
}

func (m *manager[T, R]) prepareMorphSelectParent(
	parentID, id string, mutation resource.Mutation,
) (resource.Mutation, error) {
	if id != "" || m.kind != morphManyKind {
		return mutation, nil
	}
	for _, morph := range m.target.morphs {
		if morph.typeCol.field.Column != m.morphType.field.Column ||
			morph.idCol.field.Column != m.foreign.field.Column || !morph.field.Create {
			continue
		}
		data, err := json.Marshal(m.morphTypeVal + ":" + parentID)
		if err != nil {
			return resource.Mutation{}, err
		}
		mutation.Values = maps.Clone(mutation.Values)
		if mutation.Values == nil {
			mutation.Values = make(map[string]json.RawMessage)
		}
		mutation.Values[morph.field.Key] = data
	}
	return mutation, nil
}

func (m *manager[T, R]) PreflightUpload(ctx context.Context, parentID, id string, mutation resource.Mutation) error {
	ctx = db.Writer(ctx)
	if _, _, err := m.editor(ctx, parentID, id, false); err != nil {
		return err
	}
	input, err := m.prepare(parentID, id, mutation)
	if err != nil {
		return err
	}
	return m.target.PreflightUpload(ctx, id, childOperation(id), input)
}

func (m *manager[T, R]) Create(ctx context.Context, parentID string, mutation resource.Mutation) (resource.Record, error) {
	txCtx, err := m.parent.writeContext(ctx)
	if err != nil {
		return resource.Record{}, err
	}
	return db.TransactionValue(txCtx, func(tx context.Context) (resource.Record, error) {
		parent, _, err := m.editor(tx, parentID, "", true)
		if err != nil {
			return resource.Record{}, err
		}
		input, err := m.prepare(parentID, "", mutation)
		if err != nil {
			return resource.Record{}, err
		}
		// A child need not expose its foreign key as a field. Initialize it before
		// the target's validation, scope checks, hooks and native/custom writer.
		record, err := m.target.create(tx, input, func(row *R) {
			key := reflect.ValueOf(*parent).FieldByIndex(m.parent.key.index)
			dest := reflect.ValueOf(row).Elem().FieldByIndex(m.foreign.index)
			if dest.Kind() == reflect.Pointer {
				dest.Set(reflect.New(dest.Type().Elem()))
				dest = dest.Elem()
			}
			dest.Set(key.Convert(dest.Type()))
			if m.kind == morphManyKind && len(m.morphType.index) > 0 {
				mtDest := reflect.ValueOf(row).Elem().FieldByIndex(m.morphType.index)
				if mtDest.Kind() == reflect.Pointer {
					mtDest.Set(reflect.New(mtDest.Type().Elem()))
					mtDest = mtDest.Elem()
				}
				mtDest.SetString(m.morphTypeVal)
			}
		})
		if err != nil {
			return resource.Record{}, err
		}
		if _, err := m.child(tx, parent, record.ID, false); err != nil {
			return resource.Record{}, err
		}
		return record, nil
	})
}

func (m *manager[T, R]) Update(
	ctx context.Context, parentID, id string, mutation resource.Mutation,
) (resource.UpdateOutcome, error) {
	if id == "" {
		return resource.UpdateOutcome{}, resource.ErrInvalidQuery
	}
	txCtx, err := m.parent.writeContext(ctx)
	if err != nil {
		return resource.UpdateOutcome{}, err
	}
	return db.TransactionValue(txCtx, func(tx context.Context) (resource.UpdateOutcome, error) {
		parent, _, err := m.editor(tx, parentID, id, true)
		if err != nil {
			return resource.UpdateOutcome{}, err
		}
		input, err := m.prepare(parentID, id, mutation)
		if err != nil {
			return resource.UpdateOutcome{}, err
		}
		result, err := m.target.UpdateWithOutcome(tx, id, input)
		if err != nil {
			return resource.UpdateOutcome{}, err
		}
		if _, err := m.child(tx, parent, id, false); err != nil {
			return resource.UpdateOutcome{}, err
		}
		return result, nil
	})
}

const maxAttach = 100

func (m *manager[T, R]) Attach(ctx context.Context, parentID string, ids []string) error {
	return m.AttachWithPivot(ctx, parentID, ids, nil)
}

func (m *manager[T, R]) AttachWithPivot(
	ctx context.Context, parentID string, ids []string, pivot map[string]json.RawMessage,
) error {
	if m.spec.attach == nil {
		return resource.ErrForbidden
	}
	if len(ids) == 0 || len(ids) > maxAttach {
		return resource.ErrInvalidQuery
	}
	if len(m.pivot) == 0 && len(pivot) > 0 {
		return resource.ErrInvalidQuery
	}
	// Always acquire child locks in the same order. A repeated selection is a
	// single operation, and an already existing link is never inserted twice.
	ids = slices.Clone(ids)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	txCtx, err := m.parent.writeContext(ctx)
	if err != nil {
		return err
	}
	return db.Transaction(txCtx, func(tx context.Context) error {
		parent, err := m.writableParent(tx, parentID, true)
		if err != nil {
			return err
		}
		var pivotVals db.Values
		if len(m.pivot) > 0 {
			fp, err := m.parent.effectiveFieldPolicy(tx, parent)
			if err != nil {
				return err
			}
			allowCreate := func(pf resource.Field) bool {
				return pivotFieldAllowed(fp, m.Key(), pf, resource.Create)
			}
			pivotVals, _, err = decodePivotInput(m.pivot, pivot, resource.Create, true, allowCreate, "")
			if err != nil {
				return err
			}
		}
		return m.attachRows(tx, parent, ids, pivotVals)
	})
}

func (m *manager[T, R]) attachRows(ctx context.Context, parent *T, ids []string, pivotVals db.Values) error {
	q, err := m.query(ctx, parent, nil, true)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if !m.target.validBatchID(id) {
			return resource.ErrInvalidQuery
		}
	}
	key := m.target.key.field.Column
	q = q.WhereIn(key, ids).Reorder().OrderBy(key).LockForUpdate()
	rows, err := m.target.rowsByID(ctx, q)
	if err != nil {
		return err
	}
	if len(rows) != len(ids) {
		return resource.ErrNotFound
	}
	for i := range rows {
		id, err := m.target.id(reflect.ValueOf(rows[i]))
		if err != nil {
			return err
		}
		if _, ok := slices.BinarySearch(ids, id); !ok {
			return resource.ErrNotFound
		}
		if err := m.target.checkVisibility(ctx, &rows[i]); err != nil {
			return err
		}
		if err := m.spec.attach(writeAuthorityContext(ctx), *parent, rows[i]); err != nil {
			return err
		}
	}
	var attachErr error
	if len(pivotVals) > 0 {
		links := make(map[*R]db.Values, len(rows))
		for i := range rows {
			links[&rows[i]] = maps.Clone(pivotVals)
		}
		attachErr = model.AttachWith(ctx, parent, links, m.Key())
	} else {
		attachErr = model.AttachTo(ctx, parent, m.Key(), rows...)
	}
	if attachErr != nil {
		if db.IsUniqueViolation(attachErr) {
			return &resource.ValidationError{Fields: map[string]string{"ids": "A selected record is already linked."}}
		}
		return attachErr
	}
	// A native scope may filter on the pivot. Attach does not enforce that
	// scope, so a link which would disappear must roll back the entire batch.
	linked, err := m.query(ctx, parent, nil, false)
	if err != nil {
		return err
	}
	n, err := linked.WhereIn(m.target.key.field.Column, ids).Count(ctx)
	if err != nil {
		return err
	}
	if n != len(ids) {
		return resource.ErrForbidden
	}
	return m.logLinks(ctx, parent, "relation.attached", ids)
}

func (m *manager[T, R]) Detach(ctx context.Context, parentID, id string) error {
	if m.spec.detach == nil {
		return resource.ErrForbidden
	}
	txCtx, err := m.parent.writeContext(ctx)
	if err != nil {
		return err
	}
	return db.Transaction(txCtx, func(tx context.Context) error {
		parent, err := m.writableParent(tx, parentID, true)
		if err != nil {
			return err
		}
		row, err := m.child(tx, parent, id, true)
		if err != nil {
			return err
		}
		if err := m.spec.detach(writeAuthorityContext(tx), *parent, *row); err != nil {
			return err
		}
		n, err := model.DetachFrom(tx, parent, m.Key(), *row)
		if err != nil {
			return err
		}
		if n == 0 {
			return resource.ErrNotFound
		}
		if n != 1 {
			return errors.New("relation requires unique parent and target pairs")
		}
		return m.logLinks(tx, parent, "relation.detached", []string{id})
	})
}

func (m *manager[T, R]) UpdatePivot(
	ctx context.Context, parentID, id string, pivot map[string]json.RawMessage,
) error {
	if len(m.pivot) == 0 || m.spec.attach == nil {
		return resource.ErrForbidden
	}
	if !accesscheck.AllowsMutation(ctx) {
		return resource.ErrForbidden
	}
	txCtx, err := m.parent.writeContext(ctx)
	if err != nil {
		return err
	}
	return db.Transaction(txCtx, func(tx context.Context) error {
		parent, err := m.writableParent(tx, parentID, true)
		if err != nil {
			return err
		}
		fp, err := m.parent.effectiveFieldPolicy(tx, parent)
		if err != nil {
			return err
		}
		allowUpdate := func(pf resource.Field) bool {
			return pivotFieldAllowed(fp, m.Key(), pf, resource.Update)
		}
		dbVals, pubVals, err := decodePivotInput(m.pivot, pivot, resource.Update, false, allowUpdate, "")
		if err != nil {
			return err
		}
		if len(dbVals) == 0 {
			return nil
		}
		row, err := m.child(tx, parent, id, true)
		if err != nil {
			return err
		}
		if err := m.spec.attach(writeAuthorityContext(tx), *parent, *row); err != nil {
			return err
		}
		if err := model.UpdateJoinRow(tx, parent, row, dbVals, m.Key()); err != nil {
			return err
		}
		return m.logPivotUpdate(tx, parent, id, pubVals)
	})
}
