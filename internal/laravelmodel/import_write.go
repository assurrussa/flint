package laravelmodel

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/recordupdate"
	"github.com/assurrussa/flint/resource"
)

const (
	importCreated   = "created"
	importUpdated   = "updated"
	importUnchanged = "unchanged"
)

func compareImportIDs(a, b *importLine) int { return strings.Compare(a.id, b.id) }

// Resolve again under locks. An exact name may have moved to a different
// seller between the non-locking plan query and this transaction's writes.
func (o *ImportOptions[T]) lockImportRelationsFor(ctx context.Context, lines []*importLine, allowed []string) error {
	for _, spec := range o.relations {
		if !slices.Contains(allowed, spec.key) {
			continue
		}
		expected := make(map[string]string)
		for _, line := range lines {
			name, id := line.Values[spec.key], line.keys[spec.key]
			if prev := expected[name]; prev != "" && prev != id {
				return importing.ErrStale
			}
			expected[name] = id
		}
		for names := range slices.Chunk(slices.Sorted(maps.Keys(expected)), importBatchSize) {
			found, err := o.columns[spec.key].resolve(ctx, names, true)
			if err != nil {
				return err
			}
			for _, name := range names {
				if found[name] != expected[name] {
					return importing.ErrStale
				}
			}
		}
	}
	return nil
}

func (s *store[T]) checkImportedRow(ctx context.Context, line *importLine, row *T) error {
	for _, op := range []resource.Operation{resource.List, resource.Import} {
		if err := s.checkAccess(ctx, op, row); err != nil {
			return err
		}
	}
	o := s.options.Import
	for _, key := range o.match {
		c := o.columns[key]
		b := c.binding
		if c.createMatch != nil {
			b = *c.createMatch
		}
		if importValue(reflect.ValueOf(*row), b) != line.keys[key] {
			return importing.ErrStale
		}
	}
	return nil
}

func (s *store[T]) checkLockedImportFor(ctx context.Context, line *importLine, schemaFP resolvedFieldPolicy) error {
	row, err := s.lockBulkUpdate(ctx, line.id)
	if err != nil {
		return err
	}
	if err := s.checkImportSource(ctx, line, &row); err != nil {
		return err
	}
	if err := s.authorize(ctx, resource.Update, &row); err != nil {
		return err
	}
	rowFP, err := s.recordFieldPolicy(ctx, schemaFP, row)
	if err != nil {
		return err
	}
	if err := s.checkImportFieldWrite(resource.Update, &row, line.values, rowFP); err != nil {
		return err
	}
	return s.checkRevision(ctx, row, strconv.FormatInt(line.revision, 10))
}

func (s *store[T]) checkImportSource(ctx context.Context, line *importLine, row *T) error {
	if err := s.checkImportedRow(ctx, line, row); err != nil {
		return err
	}
	if line.stored != s.options.Import.storedDigest(row) {
		return importing.ErrStale
	}
	return nil
}

func (s *store[T]) writeImportFor(
	ctx context.Context, lines []*importLine, confirmation importing.Confirmation, schemaFP resolvedFieldPolicy,
) (importReceipt, error) {
	plan := s.batchPlan(ctx, "import")
	// Each changed import row needs an event in the same transaction as the receipt.
	plan.requireHistory = true
	// Unchanged rows and final validation can consume the remaining window.
	// Only the first actual create or update must start before the deadline.
	plan.beforeWrite = func() error {
		if !confirmation.CanStartWrite(ctx) {
			return importing.ErrStale
		}
		return nil
	}
	receipt := importReceipt{IDs: make([]string, len(lines)), Report: importing.Report{
		Total: len(lines), Rows: make([]importing.Result, len(lines)), Errors: []importing.Problem{},
	}}
	for i, line := range lines {
		plan.checkScope = func(tx context.Context, row *T) error {
			if err := s.checkImportedRow(tx, line, row); err != nil {
				return err
			}
			line.stored = s.options.Import.storedDigest(row)
			return nil
		}
		id, status, err := s.writeImportLineFor(ctx, line, plan, schemaFP)
		if err != nil {
			return importReceipt{}, s.options.Import.importWriteError(line, err)
		}
		if status != importUnchanged {
			plan.beforeWrite = nil
		}
		receipt.IDs[i] = id
		receipt.Report.Rows[i] = importing.Result{Number: line.Number, Status: status}
		switch status {
		case importCreated:
			receipt.Report.Created++
		case importUpdated:
			receipt.Report.Updated++
		case importUnchanged:
			receipt.Report.Unchanged++
		}
		importing.Progress(ctx, i+1)
	}
	if err := s.flushHistory(ctx, plan.history); err != nil {
		return importReceipt{}, err
	}
	return receipt, nil
}

func (s *store[T]) writeImportLineFor(
	ctx context.Context, line *importLine, plan writePlan[T], schemaFP resolvedFieldPolicy,
) (id, status string, err error) {
	mutation := resource.Mutation{}
	if line.Status == string(resource.Create) {
		if err := s.Authorize(ctx, resource.Create); err != nil {
			return "", "", err
		}
		if err := s.checkImportFieldWrite(resource.Create, nil, line.values, schemaFP); err != nil {
			return "", "", err
		}
		var row T
		target := reflect.ValueOf(&row).Elem()
		s.assign(target, line.values, resource.Create, false)
		s.options.Import.initializeMatch(&row, line)
		target.FieldByIndex(s.revision.index).SetInt(1)
		if err := plan.checkScope(ctx, &row); err != nil {
			return "", "", err
		}
		record, err := s.createInTransaction(withResolvedFieldPolicy(ctx, schemaFP), row, line.values, mutation, plan)
		return record.ID, importCreated, err
	}
	// Recheck the locked source after preceding hooks, before discarding
	// unchanged values. A hook must not silently turn a write into a no-op.
	ops := s.operationsFor(mutation, plan)
	expected := strconv.FormatInt(line.revision, 10)
	outcome, err := recordupdate.Run(ctx, ops, line.id, expected, func(row T) (map[string]any, error) {
		if err := s.checkImportSource(ctx, line, &row); err != nil {
			return nil, err
		}
		rowFP, err := s.recordFieldPolicy(ctx, schemaFP, row)
		if err != nil {
			return nil, err
		}
		if err := s.checkImportFieldWrite(resource.Update, &row, line.values, rowFP); err != nil {
			return nil, err
		}
		return line.values, s.validateRelations(ctx, line.values)
	})
	if err != nil {
		return "", "", err
	}
	if !outcome.Changed {
		return line.id, importUnchanged, nil
	}
	return line.id, importUpdated, nil
}

// A later transactional hook can still change or delete a row we already
// processed. Check its identity, scope and expected revision before committing.
func (s *store[T]) verifyImportWrites(ctx context.Context, lines []*importLine, receipt importReceipt) error {
	return s.visitImportRows(ctx, receipt.IDs, func(i int, row *T) error {
		line := lines[i]
		if row == nil || line.stored != s.options.Import.storedDigest(row) {
			return s.options.Import.importWriteError(line, importing.ErrStale)
		}
		if err := s.checkImportedRow(ctx, line, row); err != nil {
			return s.options.Import.importWriteError(line, err)
		}
		expected, op := line.revision, resource.Update
		switch receipt.Report.Rows[i].Status {
		case importCreated:
			expected, op = 1, resource.Create
		case importUpdated:
			expected++
		}
		if revision, _ := s.version(*row); revision != expected {
			return s.options.Import.importWriteError(line, importing.ErrStale)
		}
		return s.checkAccess(ctx, op, row)
	})
}

func (o *ImportOptions[T]) importWriteError(line *importLine, err error) error {
	var conflict *resource.ConflictError
	var validation *resource.ValidationError
	switch {
	case errors.Is(err, rbac.ErrUnavailable), errors.Is(err, resource.ErrForbidden):
		return err
	case errors.As(err, &conflict), errors.Is(err, resource.ErrNotFound), errors.Is(err, importing.ErrStale):
		line.conflict("", "import_stale", "A matching record changed. Preview the file again.")
	case db.IsUniqueViolation(err):
		line.conflict("", "unique_conflict", "This value is already in use.")
	case errors.As(err, &validation):
		if err := o.importProblem(line, err); err != nil {
			return err
		}
		for key := range validation.Fields {
			if slices.Contains(o.unique, key) || slices.Contains(o.match, key) {
				line.Status = importConflict
				return importing.ErrStale
			}
		}
		return importing.ErrInvalid
	default:
		return err
	}
	return importing.ErrStale
}

func rejectedImport(lines []*importLine) importing.Report {
	result := importing.Report{Total: len(lines), Rows: make([]importing.Result, len(lines)), Errors: []importing.Problem{}}
	for i, line := range lines {
		status := line.Status
		if status != importInvalid && status != importConflict {
			status = "not_applied"
		}
		result.Rows[i] = importing.Result{Number: line.Number, Status: status}
		result.ErrorCount += len(line.problems)
		result.Errors = importing.AppendProblems(result.Errors, line.problems)
	}
	return result
}
