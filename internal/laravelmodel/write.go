package laravelmodel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"reflect"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/recordupdate"
	"github.com/assurrussa/flint/resource"
)

func (s *store[T]) Create(ctx context.Context, mutation resource.Mutation) (resource.Record, error) {
	return s.create(ctx, mutation, nil)
}

func (s *store[T]) create(ctx context.Context, mutation resource.Mutation, initialize func(*T)) (resource.Record, error) {
	if err := s.Authorize(ctx, resource.Create); err != nil {
		return resource.Record{}, err
	}
	schemaFP, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return resource.Record{}, err
	}
	if err := s.checkManyMutationPolicy(resource.Create, mutation.Values, schemaFP); err != nil {
		return resource.Record{}, err
	}
	values, err := s.validateFor(resource.Create, mutation, schemaFP)
	if err != nil {
		return resource.Record{}, err
	}

	var row T
	modelValue := reflect.ValueOf(&row).Elem()
	s.assign(modelValue, values, resource.Create, false)
	if initialize != nil {
		initialize(&row)
	}
	if s.descriptor.Versioned {
		modelValue.FieldByIndex(s.revision.index).SetInt(1)
	}

	ctx = withResolvedFieldPolicy(ctx, schemaFP)
	ctx, err = s.writeContext(ctx)
	if err != nil {
		return resource.Record{}, err
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (resource.Record, error) {
		return s.createWizard(ctx, row, values, mutation)
	})
}

func (s *store[T]) checkManyMutationPolicy(
	op resource.Operation, values map[string]json.RawMessage, fp resolvedFieldPolicy,
) error {
	if !fp.restricted || len(s.many) == 0 || len(values) == 0 {
		return nil
	}
	problems := make(map[string]fieldProblem)
	for _, m := range s.many {
		f := m.metadata()
		if _, provided := values[f.Key]; !provided || fp.canWrite(f, op) {
			continue
		}
		if fp.canRead(f) {
			problems[f.Key] = fieldProblem{code: fieldReadOnlyCode, message: fieldReadOnlyMessage}
		} else {
			problems[formErrorKey] = fieldProblem{code: unknownFieldCode, message: unknownFieldMessage}
		}
	}
	if len(problems) != 0 {
		return codedValidation(problems)
	}
	return nil
}

func (s *store[T]) createInTransaction(
	ctx context.Context, row T, values db.Values, mutation resource.Mutation, plan writePlan[T],
) (resource.Record, error) {
	create := s.options.Create
	if create == nil {
		create = model.Create[T]
	}
	writes, err := s.prepareCreate(ctx, &row, values, mutation)
	if err != nil {
		return resource.Record{}, err
	}
	if err := s.validateCreateCandidate(ctx, row, values); err != nil {
		return resource.Record{}, err
	}
	if err := s.checkRatings(ctx, row, values, true); err != nil {
		return resource.Record{}, err
	}
	if plan.beforeWrite != nil {
		if err := plan.beforeWrite(); err != nil {
			return resource.Record{}, err
		}
	}
	if err := create(ctx, &row); err != nil {
		return resource.Record{}, err
	}
	if err := persistGroups(ctx, row, writes); err != nil {
		return resource.Record{}, err
	}
	if len(mutation.StoredFiles) != 0 {
		if err := s.admitFiles(ctx, row, mutation); err != nil {
			return resource.Record{}, err
		}
	}

	return s.after(ctx, resource.Create, row, plan, audit.Entry{
		Action: plan.action, GroupID: plan.group, Metadata: plan.metadata,
	})
}

func (s *store[T]) validateCreateCandidate(ctx context.Context, row T, values db.Values) error {
	if err := s.checkAccess(ctx, resource.Create, &row); err != nil {
		return err
	}
	if s.requiredConnection(ctx) != nil || s.options.Create == nil {
		if _, err := s.writeScope(ctx, resource.Create); err != nil {
			return err
		}
	} else if s.historyEnabled(ctx) || (len(s.relations) != 0 || len(s.morphs) != 0) && !s.HasReactiveForm() {
		if err := s.checkMutationConnection(ctx, s.scoped(ctx)); err != nil {
			return err
		}
	}
	if (len(s.relations) != 0 || len(s.morphs) != 0) && !s.HasReactiveForm() {
		if err := s.validateRelations(ctx, values); err != nil {
			return err
		}
	}
	return s.checkCreateValues(ctx, row, values)
}

func (s *store[T]) checkCreateValues(ctx context.Context, row T, values db.Values) error {
	if err := s.checkFormRules(resource.Create, row, values); err != nil {
		return err
	}
	if err := s.checkSteps(ctx, row, -1); err != nil {
		return err
	}
	return s.validateModel(ctx, resource.Create, row)
}

func (s *store[T]) Update(ctx context.Context, id string, mutation resource.Mutation) (resource.Record, error) {
	outcome, err := s.UpdateWithOutcome(ctx, id, mutation)
	return outcome.Record, err
}

func (s *store[T]) UpdateWithOutcome(
	ctx context.Context, id string, mutation resource.Mutation,
) (resource.UpdateOutcome, error) {
	return s.update(ctx, id, mutation.Revision, func(fp resolvedFieldPolicy) (map[string]any, error) {
		if err := s.checkManyMutationPolicy(resource.Update, mutation.Values, fp); err != nil {
			return nil, err
		}
		return s.validateFor(resource.Update, mutation, fp)
	}, mutation)
}

func (s *store[T]) UpdateRecord(
	ctx context.Context, id string, command resource.UpdateCommand,
) (resource.UpdateOutcome, error) {
	values := maps.Clone(command.Values)
	input := resource.Mutation{Snapshot: command.Snapshot, Values: make(map[string]json.RawMessage)}
	for _, m := range s.many {
		key := m.metadata().Key
		if value, ok := values[key]; ok {
			ids, valid := value.([]string)
			if !valid {
				return resource.UpdateOutcome{}, codedValidation(map[string]fieldProblem{key: invalidChoice()})
			}
			raw, err := json.Marshal(ids)
			if err != nil {
				return resource.UpdateOutcome{}, err
			}
			input.Values[key] = raw
			delete(values, key)
		}
	}
	morphRaw := make(map[string]json.RawMessage)
	for _, m := range s.morphs {
		key := m.field.Key
		if value, ok := values[key]; ok {
			raw, err := json.Marshal(value)
			if err != nil {
				return resource.UpdateOutcome{}, err
			}
			morphRaw[key] = raw
			delete(values, key)
		}
	}
	return s.update(ctx, id, command.Revision, func(fp resolvedFieldPolicy) (map[string]any, error) {
		if err := s.checkManyMutationPolicy(resource.Update, input.Values, fp); err != nil {
			return nil, err
		}
		morphVals, err := s.validateMorphValues(resource.Update, maps.Clone(morphRaw), fp)
		if err != nil {
			return nil, err
		}
		validated, err := validateValuesFor(s.fields, resource.Update, values, binding.decodeValue, fp)
		if err != nil {
			return nil, err
		}
		maps.Copy(validated, morphVals)
		return validated, nil
	}, input)
}

func (s *store[T]) update(
	ctx context.Context, id, revision string, validate func(resolvedFieldPolicy) (map[string]any, error), mutation resource.Mutation,
) (resource.UpdateOutcome, error) {
	if err := s.checkGroups(mutation, nil); err != nil {
		return resource.UpdateOutcome{}, err
	}
	var plan writePlan[T]
	if restore, ok := ctx.Value(restoreKey{}).(restoreVersion); ok {
		plan.restore = &restore
		ctx = context.WithValue(ctx, restoreKey{}, nil)
	}
	operations := s.operationsFor(mutation, plan)
	if len(mutation.StoredFiles) != 0 {
		after := operations.AfterWrite
		operations.AfterWrite = func(ctx context.Context, row T) (resource.Record, error) {
			if err := s.admitFiles(ctx, row, mutation); err != nil {
				return resource.Record{}, err
			}
			return after(ctx, row)
		}
	}
	if len(mutation.StoredFiles) != 0 && len(mutation.Uploads) != 0 {
		write := operations.Write
		operations.Write = func(ctx context.Context, row *T, changes map[string]any, revision int64) error {
			if err := s.claimReplacements(ctx, id, mutation, changes); err != nil {
				return err
			}
			return write(ctx, row, changes, revision)
		}
	}
	ctx, err := s.writeContext(ctx)
	if err != nil {
		return resource.UpdateOutcome{}, err
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (resource.UpdateOutcome, error) {
		return recordupdate.Run(ctx, operations, id, revision, func(row T) (map[string]any, error) {
			fp, err := s.effectiveFieldPolicy(ctx, &row)
			if err != nil {
				return nil, err
			}
			changes, err := validate(fp)
			if err != nil {
				return nil, err
			}
			return changes, s.validateRelationsFor(ctx, id, changes)
		})
	})
}

func (s *store[T]) claimReplacements(ctx context.Context, id string, mutation resource.Mutation, changes map[string]any) error {
	for _, compiled := range s.fields {
		field := compiled.field
		receipt, key := mutation.Uploads[field.Key], mutation.StoredFiles[field.Key]
		if field.Upload == nil || key == "" || receipt == "" || changes[field.Column] == nil {
			continue
		}
		tracker, ok := field.Upload.Resumable.(resource.UploadReplacementTracking)
		if !ok {
			continue
		}
		if err := s.checkMutationConnection(ctx, s.scoped(ctx)); err != nil {
			return err
		}
		target := resource.UploadTarget{Resource: s.descriptor.Key, RecordID: id, Field: field.Key}
		if err := tracker.ClaimReplacement(ctx, target, receipt, key); err != nil {
			if errors.Is(err, resource.ErrNotFound) || errors.Is(err, resource.ErrForbidden) {
				return &resource.ValidationError{Fields: map[string]string{field.Key: "The upload is not ready to attach."}}
			}
			return err
		}
	}
	return nil
}

func (s *store[T]) operationsFor(input resource.Mutation, plan writePlan[T]) recordupdate.Store[T] {
	var before audit.Entry
	ops := recordupdate.Store[T]{
		Prepare: s.prepareUpdate(input),
		Lock: func(ctx context.Context, id string) (T, error) {
			query, err := s.writeScope(ctx, resource.Update)
			if err != nil {
				var empty T
				return empty, err
			}
			builder := s.trashScope(query, false)
			if len(s.relations) != 0 || len(s.morphs) != 0 || s.HasReactiveForm() || s.historyEnabled(ctx) {
				var empty T
				if err := s.checkMutationConnection(ctx, builder); err != nil {
					return empty, err
				}
			}
			return s.findOn(ctx, builder, id, true, true)
		},
		Authorize: func(ctx context.Context, row *T) error {
			if err := s.authorize(ctx, resource.Update, row); err != nil {
				return err
			}
			if err := s.checkSnapshot(ctx, *row, input.Snapshot, true); err != nil {
				return err
			}
			return s.verifyHistoryRestore(ctx, *row, input, plan)
		},
		Revision:         s.version,
		DiscardUnchanged: s.dropUnchanged,
		Project:          s.projectWithRows,
		Write: func(ctx context.Context, row *T, changes map[string]any, revision int64) error {
			if s.HasHistory() {
				entry, err := s.updateHistory(ctx, *row, plan)
				if err != nil {
					return err
				}
				before = entry
			}
			return s.writeUpdate(ctx, row, changes, revision, plan)
		},
		AfterWrite: func(ctx context.Context, row T) (resource.Record, error) {
			return s.after(ctx, resource.Update, row, plan, before)
		},
	}
	return ops
}

func (s *store[T]) writeUpdate(ctx context.Context, row *T, changes map[string]any, revision int64, plan writePlan[T]) error {
	if err := s.checkRatings(ctx, *row, changes, false); err != nil {
		return err
	}
	if err := s.validateRichTextImages(ctx, row, changes); err != nil {
		return err
	}
	if s.descriptor.Versioned {
		changes[s.revision.field.Column] = reflect.ValueOf(revision).Convert(s.revision.typ).Interface()
	}
	update := s.options.Update
	if update == nil {
		update = model.Update[T]
	}
	if plan.beforeWrite != nil {
		if err := plan.beforeWrite(); err != nil {
			return err
		}
	}

	if len(changes) == 0 {
		return nil
	}
	return update(ctx, row, changes)
}

func (s *store[T]) validateUpdateCandidate(
	ctx context.Context, original T, prospective *T, changes map[string]any,
) error {
	writable := 0
	for _, f := range s.fields {
		if f.field.Update {
			writable++
		}
	}
	next, err := s.evaluateUpdateCandidate(ctx, original, changes, candidateOptions[T]{
		Prospective: prospective,
		IsPatch:     len(changes) < writable,
	})
	if err != nil {
		return err
	}
	return s.checkRequiredTranslations(next.Prospective)
}

func (s *store[T]) dropUnchanged(row T, values map[string]any) {
	current := reflect.ValueOf(row)
	for _, field := range s.fields {
		value, supplied := values[field.field.Column]
		if !supplied {
			continue
		}
		stored, err := current.FieldByIndexErr(field.index)
		if err == nil && reflect.DeepEqual(stored.Interface(), value) {
			delete(values, field.field.Column)
		}
	}
	for _, morph := range s.morphs {
		for _, col := range []binding{morph.typeCol, morph.idCol} {
			value, supplied := values[col.field.Column]
			if !supplied {
				continue
			}
			stored, err := current.FieldByIndexErr(col.index)
			if err == nil && reflect.DeepEqual(stored.Interface(), value) {
				delete(values, col.field.Column)
			}
		}
	}
}

func (s *store[T]) Delete(ctx context.Context, id, revision string) error {
	if !s.deleteEnabled() {
		return resource.ErrForbidden
	}
	if s.descriptor.SoftDelete {
		return s.transitionTrash(ctx, id, revision, resource.Delete)
	}
	ctx, err := s.writeContext(ctx)
	if err != nil {
		return err
	}
	remove := s.options.Delete
	if remove == nil {
		remove = model.Delete[T]
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		row, err := s.prepareDelete(ctx, id, revision)
		if err != nil {
			return err
		}
		entry, err := s.historyBefore(ctx, row, audit.Deleted)
		if err != nil {
			return err
		}
		if err := remove(ctx, &row); err != nil {
			return err
		}

		if err := s.notify(ctx, resource.Delete, row); err != nil {
			return err
		}
		if s.historyEnabled(ctx) {
			if err := s.appendHistory(ctx, entry); err != nil {
				return err
			}
		}
		if deletedID, idErr := s.id(reflect.ValueOf(row)); idErr == nil {
			dispatchAfterCommit(ctx, resource.Deleted[T]{
				Resource: s.descriptor.Key, ID: deletedID, Record: row, Soft: false,
			})
		}
		return nil
	})
}

func (s *store[T]) after(
	ctx context.Context, operation resource.Operation, row T, plan writePlan[T], before audit.Entry,
) (resource.Record, error) {
	id, err := s.id(reflect.ValueOf(row))
	if err != nil {
		return resource.Record{}, err
	}
	// Both the native writer and the transactional hook can change the
	// destination. Recheck any additional grant on each stored version.
	reload := func() (T, error) {
		written, err := s.findWritten(ctx, id, operation)
		if err == nil && plan.checkScope != nil {
			err = plan.checkScope(ctx, &written)
		}
		return written, err
	}
	scoped, err := reload()
	if err != nil {
		return resource.Record{}, err
	}
	if err := s.notify(ctx, operation, scoped); err != nil {
		return resource.Record{}, err
	}
	if s.options.AfterWrite != nil {
		// Project the row after the hook. A host-only create that leaves the
		// viewer's scope still commits, but must not return its former fields.
		reloaded, reloadErr := reload()
		if operation == resource.Create && plan.checkScope == nil && accesscheck.From(ctx) == nil && !s.historyEnabled(ctx) &&
			errors.Is(reloadErr, resource.ErrNotFound) {
			if plan.onWritten != nil {
				plan.onWritten(scoped)
			}
			s.emitWriteEvent(ctx, operation, plan.recordAction, id, scoped)
			return resource.Record{ID: id}, nil
		}
		if reloadErr != nil {
			return resource.Record{}, reloadErr
		}
		scoped = reloaded
	}
	if operation == resource.Create || before.Kind != "" {
		if err := s.historyAfter(ctx, scoped, before, plan.history); err != nil {
			return resource.Record{}, err
		}
	}
	if plan.onWritten != nil {
		plan.onWritten(scoped)
	}
	s.emitWriteEvent(ctx, operation, plan.recordAction, id, scoped)
	if err := s.checkVisibility(ctx, &scoped); errors.Is(err, resource.ErrNotFound) {
		// Permission to write does not grant permission to read the resulting record.
		return resource.Record{ID: id}, nil
	} else if err != nil {
		return resource.Record{}, err
	}
	record, err := s.project(ctx, scoped)
	if err == nil && record.CanUpdate {
		err = s.editState(ctx, scoped, &record, true)
	}
	return record, err
}

func (s *store[T]) emitWriteEvent(ctx context.Context, operation resource.Operation, recordAction, id string, row T) {
	if operation == resource.Create {
		dispatchAfterCommit(ctx, resource.Created[T]{
			Resource: s.descriptor.Key, ID: id, Record: row,
		})
		return
	}
	if operation != resource.Update {
		return
	}
	if recordAction != "" {
		dispatchAfterCommit(ctx, resource.RecordActionExecuted[T]{
			Resource: s.descriptor.Key, Action: recordAction, ID: id, Record: row,
		})
		return
	}
	dispatchAfterCommit(ctx, resource.Updated[T]{
		Resource: s.descriptor.Key, ID: id, Record: row,
	})
}

func (s *store[T]) notify(ctx context.Context, operation resource.Operation, row T) error {
	if s.options.AfterWrite == nil {
		return nil
	}

	return s.options.AfterWrite(ctx, operation, row)
}

func (s *store[T]) prepareDelete(ctx context.Context, id, revision string) (T, error) {
	builder, err := s.writeScope(ctx, resource.Delete)
	if err != nil {
		var empty T
		return empty, err
	}
	if s.historyEnabled(ctx) {
		if err := s.checkMutationConnection(ctx, builder); err != nil {
			var empty T
			return empty, err
		}
	}
	row, err := s.findOn(ctx, builder, id, true, true)
	if err != nil {
		return row, err
	}
	if err := s.authorize(ctx, resource.Delete, &row); err != nil {
		return row, err
	}
	if err := s.checkRevision(ctx, row, revision); err != nil {
		return row, err
	}
	if err := s.validateDelete(ctx, resource.Delete, row); err != nil {
		return row, err
	}

	return row, nil
}

func (s *store[T]) checkRevision(ctx context.Context, row T, revision string) error {
	current, versioned := s.version(row)
	if !versioned {
		return nil
	}

	return recordupdate.CheckRevision(revision, current, func() (resource.Record, error) {
		return s.project(ctx, row)
	})
}

func (s *store[T]) version(row T) (int64, bool) {
	if !s.descriptor.Versioned {
		return 0, false
	}

	return reflect.ValueOf(row).FieldByIndex(s.revision.index).Int(), true
}

func (s *store[T]) assign(row reflect.Value, values db.Values, operation resource.Operation, detachEmbedded bool) {
	applyBindings(s.fields, row, values, operation, detachEmbedded)
	if len(s.morphs) > 0 {
		extra := make([]binding, 0, len(s.morphs)*2)
		for _, m := range s.morphs {
			extra = append(extra, m.typeCol, m.idCol)
		}
		applyBindings(extra, row, values, operation, detachEmbedded)
	}
}

func (s *store[T]) validate(operation resource.Operation, mutation resource.Mutation) (db.Values, error) {
	return s.validateFor(operation, mutation, resolvedFieldPolicy{})
}

func (s *store[T]) validateFor(
	operation resource.Operation, mutation resource.Mutation, fp resolvedFieldPolicy,
) (db.Values, error) {
	supplied := maps.Clone(mutation.Values)
	for _, m := range s.many {
		delete(supplied, m.metadata().Key)
	}
	morphValues, err := s.validateMorphValues(operation, supplied, fp)
	if err != nil {
		return nil, err
	}
	if supplied == nil {
		supplied = make(map[string]json.RawMessage, len(mutation.StoredFiles))
	}
	for key, value := range mutation.StoredFiles {
		if _, duplicate := supplied[key]; duplicate {
			return nil, &resource.ValidationError{Fields: map[string]string{key: "Send one value for this field."}}
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		supplied[key] = encoded
	}

	decode := func(b binding, raw json.RawMessage, provided bool, operation resource.Operation) (any, fieldProblem) {
		_, stored := mutation.StoredFiles[b.field.Key]
		if stored && b.field.Upload == nil {
			return nil, uploadValueProblem()
		}
		if b.field.Upload != nil && provided && !stored {
			if operation == resource.Update && s.descriptor.Versioned && !b.field.Required &&
				bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
				// Detach the reference only. A client never chooses a disk key
				// or requests physical storage deletion through this mutation.
				return reflect.Zero(b.typ).Interface(), fieldProblem{}
			}
			return nil, uploadValueProblem()
		}
		return b.decode(raw, provided, operation)
	}
	if operation == resource.Create {
		if err := supplySlugsFor(s.slugs, supplied, nil, fp); err != nil {
			return nil, err
		}
	}
	validated, err := validateValuesFor(s.fields, operation, supplied, decode, fp)
	if err != nil {
		return nil, err
	}
	maps.Copy(validated, morphValues)
	return validated, nil
}
