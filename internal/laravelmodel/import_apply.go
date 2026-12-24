package laravelmodel

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

func (s *store[T]) CanApplyImport() bool {
	return s.options.Import != nil && s.options.Import.apply
}

func (s *store[T]) bindImportApply() error {
	o := s.options.Import
	if !o.apply && len(o.createMatches) == 0 {
		return nil
	}
	if !o.apply || !s.descriptor.Versioned || !s.HasJournalHistory() {
		return errors.New("import writes require AllowApply, revisions and history")
	}
	columns, err := mappedColumns(reflect.TypeFor[T]())
	if err != nil {
		return err
	}
	for _, spec := range o.createMatches {
		c := o.columns[spec.key]
		b, ok := columns[spec.projection]
		if c == nil || c.projection == nil || c.createMatch != nil || !ok ||
			len(b.index) != 1 || b.typ != reflect.TypeFor[*string]() ||
			slices.ContainsFunc(s.fields, func(f binding) bool { return f.field.Column == spec.projection }) {
			return fmt.Errorf("invalid import match initializer for %q", spec.key)
		}
		c.createMatch = &b
		delete(columns, spec.projection)
	}
	o.createMatches = nil
	for _, alias := range o.aliases {
		if o.columns[alias.key].createMatch == nil {
			return fmt.Errorf("import writes require a matching model column for %q", alias.key)
		}
	}
	return nil
}

func (o *ImportOptions[T]) initializeMatch(row *T, line *importLine) {
	for _, alias := range o.aliases {
		if b := o.columns[alias.key].createMatch; b != nil {
			value := line.keys[alias.key]
			reflect.ValueOf(row).Elem().FieldByIndex(b.index).Set(reflect.ValueOf(&value))
		}
	}
}

// Include each resolved key and decoded scalar before discarding the preview's
// off-screen values. The source bytes and effective mapping are bound separately.
func (s *store[T]) lineDigestFor(line *importLine, fp resolvedFieldPolicy) [32]byte {
	o := s.options.Import
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%d:%s:%d:%s:%d:", line.Number, line.Status, len(line.id), line.id, line.revision)
	_, _ = h.Write(line.stored[:])
	if fp.restricted {
		d := fp.digest(s.descriptor.Fields)
		_, _ = fmt.Fprintf(h, "fp:%d:%s", len(d), d)
	}
	for _, key := range o.planFields {
		field := o.columns[key]
		column := field.field.Column
		if field.createMatch != nil {
			column = field.createMatch.field.Column
		}
		value := line.keys[key]
		_, _ = fmt.Fprintf(h, "%d:%s%d:%s%d:%s", len(key), key, len(column), column, len(value), value)
	}
	return [32]byte(h.Sum(nil))
}

func importDigest(lines []*importLine) [32]byte {
	h := sha256.New()
	for _, line := range lines {
		_, _ = h.Write(line.digest[:])
	}
	return [32]byte(h.Sum(nil))
}

// Compare imported columns before and after each write. A host may change
// them with raw SQL without advancing the revision. Keep NULL distinct from "".
// Projection keys are verified separately against their mapped columns.
func (o *ImportOptions[T]) storedDigest(row *T) [32]byte {
	h := sha256.New()
	v := reflect.ValueOf(row).Elem()
	for _, key := range o.planFields {
		column := o.columns[key]
		if column.projection != nil {
			continue
		}
		field, err := v.FieldByIndexErr(column.index)
		if err != nil || !reflect.Indirect(field).IsValid() {
			_, _ = h.Write([]byte("-:"))
			continue
		}
		value := importScalar(field)
		_, _ = fmt.Fprintf(h, "%d:%s", len(value), value)
	}
	return [32]byte(h.Sum(nil))
}

func (s *store[T]) PrepareImportApply(ctx context.Context) (func(importing.ApplyRequest) (importing.Report, error), error) {
	if !s.CanApplyImport() || !s.historyEnabled(ctx) {
		return nil, resource.ErrForbidden
	}
	if err := s.authorizeImport(ctx); err != nil {
		return nil, err
	}
	return func(in importing.ApplyRequest) (importing.Report, error) {
		writer, err := s.importWriter(ctx)
		if err != nil {
			return importing.Report{}, err
		}
		confirmation, lines, err := s.parseImport(writer, in)
		if err != nil {
			return importing.Report{}, err
		}
		return s.transactImport(writer, confirmation, lines)
	}, nil
}

// ReadImportReport reauthorizes a committed import without a path to a new write.
func (s *store[T]) ReadImportReport(ctx context.Context, in importing.ApplyRequest) (importing.Report, error) {
	if !s.CanQueueImport() || !s.CanApplyImport() || !s.historyEnabled(ctx) {
		return importing.Report{}, resource.ErrForbidden
	}
	ctx, err := s.importWriter(ctx)
	if err != nil {
		return importing.Report{}, err
	}
	if err := s.authorizeImport(ctx); err != nil {
		return importing.Report{}, err
	}
	confirmation, lines, err := s.parseImport(ctx, in)
	if err != nil {
		return importing.Report{}, err
	}
	return db.TransactionValue(ctx, func(tx context.Context) (importing.Report, error) {
		saved, err := importing.ReadReceipt(tx, confirmation)
		if err != nil {
			return importing.Report{}, err
		}
		if err := s.authorizeImport(tx); err != nil {
			return importing.Report{}, err
		}
		return s.replayImport(tx, lines, saved)
	})
}

// Parse the bounded file before opening the transaction. Only the decoded
// input survives the read. No client-supplied ID, revision or operation is used.
func (s *store[T]) parseImport(
	ctx context.Context, in importing.ApplyRequest,
) (importing.Confirmation, []*importLine, error) {
	o := s.options.Import
	if !slices.Contains(o.formats, in.Format) || in.Confirmation == "" {
		return importing.Confirmation{}, nil, importing.ErrInvalid
	}
	_, allowed, err := s.importSchemaFor(ctx)
	if err != nil {
		return importing.Confirmation{}, nil, err
	}
	var lines []*importLine
	reading := o.observer.Read()
	mapping, err := importing.Read(ctx, in.Request, o.inputFieldsFor(allowed), o.maxRows, o.maxBytes, func(row importing.Row) error {
		lines = append(lines, &importLine{Row: row})
		return nil
	})
	reading.Finish(0)
	if err != nil {
		return importing.Confirmation{}, nil, err
	}
	if !mapping.Ready {
		return importing.Confirmation{}, nil, importing.ErrInvalid
	}
	in.Mapping = mapping.Mapping
	ctx, err = s.importProofContext(ctx)
	if err != nil {
		return importing.Confirmation{}, nil, err
	}
	confirmation, err := importing.Verify(ctx, s.descriptor.Key, in.Request, in.Confirmation)
	if err != nil {
		return importing.Confirmation{}, nil, err
	}
	return confirmation, lines, nil
}

func (s *store[T]) importProofContext(ctx context.Context) (context.Context, error) {
	if s.options.Connection == nil {
		return ctx, nil
	}
	bound, err := importing.BindStore(ctx)
	if err != nil {
		return nil, fmt.Errorf("resource %q: check operations.ImportMigrations on the resource connection: %w", s.descriptor.Key, err)
	}
	return bound, nil
}

func (s *store[T]) transactImport(
	ctx context.Context, confirmation importing.Confirmation, lines []*importLine,
) (importing.Report, error) {
	var claimed bool
	report, err := db.TransactionValue(ctx, func(tx context.Context) (importing.Report, error) {
		saved, err := importing.Claim(tx, confirmation)
		if err != nil {
			return importing.Report{}, err
		}
		if err := s.authorizeImport(tx); err != nil {
			return importing.Report{}, err
		}
		var result importing.Report
		if len(saved) == 0 {
			claimed = true
			result, err = s.commitImport(tx, confirmation, lines)
		} else {
			result, err = s.replayImport(tx, lines, saved)
		}
		if err != nil {
			return importing.Report{}, err
		}
		if len(saved) != 0 {
			importing.Progress(tx, result.Total)
		}
		if err := importing.Complete(tx, result, confirmation); err != nil {
			return importing.Report{}, err
		}
		return result, nil
	})
	if errors.Is(err, rbac.ErrUnavailable) {
		return importing.Report{}, rbac.ErrUnavailable
	}
	if errors.Is(err, resource.ErrForbidden) {
		return importing.Report{}, resource.ErrForbidden
	}
	if db.FailureOf(err) == db.Deadlock {
		err = importing.ErrStale
	}
	// An expired or no longer visible receipt might represent a successful
	// commit. Only report a rollback for a newly claimed operation.
	if claimed && (errors.Is(err, importing.ErrStale) || errors.Is(err, importing.ErrInvalid)) {
		return rejectedImport(lines), err
	}
	return report, err
}

// Only the receipt contains internal record IDs. Use them to check the
// original operation against the current caller's scope on each replay.
type importReceipt struct {
	Report importing.Report `json:"report"`
	IDs    []string         `json:"ids"`
}

func (s *store[T]) commitImport(
	ctx context.Context, confirmation importing.Confirmation, lines []*importLine,
) (importing.Report, error) {
	schemaFP, allowed, err := s.importSchemaFor(ctx)
	if err != nil {
		return importing.Report{}, err
	}
	if err := s.checkImportPlanFor(ctx, lines, confirmation, allowed, schemaFP); err != nil {
		return importing.Report{}, err
	}
	// Waiting for catalogue and relation locks can exhaust the original preview window.
	if !confirmation.CanStartWrite(ctx) {
		return importing.Report{}, importing.ErrStale
	}
	writing := s.options.Import.observer.Write()
	receipt, err := s.writeImportFor(ctx, lines, confirmation, schemaFP)
	writing.Finish(0)
	if err != nil {
		return importing.Report{}, err
	}
	// A transactional writer can change a previously resolved lookup itself.
	if err := s.options.Import.lockImportRelationsFor(ctx, lines, allowed); err != nil {
		return importing.Report{}, err
	}
	if err := s.verifyImportWrites(ctx, lines, receipt); err != nil {
		return importing.Report{}, err
	}
	data, err := json.Marshal(receipt)
	if err != nil {
		return importing.Report{}, err
	}
	if err := importing.Finish(ctx, confirmation, data); err != nil {
		return importing.Report{}, err
	}
	if err := s.options.Import.observer.Committed(ctx, receipt.Report.Created+receipt.Report.Updated); err != nil {
		return importing.Report{}, err
	}
	return receipt.Report, ctx.Err()
}

func (s *store[T]) checkImportPlanFor(
	ctx context.Context, lines []*importLine, confirmation importing.Confirmation, allowed []string, schemaFP resolvedFieldPolicy,
) error {
	o := s.options.Import
	seen := o.newSeen()
	for batch := range slices.Chunk(lines, importBatchSize) {
		if _, err := s.measureImportBatchFor(ctx, batch, seen, allowed, schemaFP); err != nil {
			return err
		}
	}
	if err := o.checkFileCollations(ctx, seen.unique); err != nil {
		return err
	}
	for _, line := range lines {
		if slices.ContainsFunc(line.problems, func(p importing.Problem) bool { return p.Code == "operation_denied" }) {
			return resource.ErrForbidden
		}
	}
	if !confirmation.MatchesPlan(importDigest(lines)) ||
		slices.ContainsFunc(lines, func(l *importLine) bool { return len(l.problems) > 0 }) {
		return importing.ErrStale
	}
	if err := o.lockImportRelationsFor(ctx, lines, allowed); err != nil {
		return err
	}
	ordered := slices.Clone(lines)
	slices.SortFunc(ordered, compareImportIDs)
	for _, line := range ordered {
		if line.id == "" {
			continue
		}
		if err := s.checkLockedImportFor(ctx, line, schemaFP); err != nil {
			return o.importWriteError(line, err)
		}
	}
	return nil
}

func (s *store[T]) replayImport(ctx context.Context, lines []*importLine, data []byte) (importing.Report, error) {
	var receipt importReceipt
	if err := json.Unmarshal(data, &receipt); err != nil {
		return importing.Report{}, err
	}
	if len(lines) != len(receipt.IDs) || len(lines) != len(receipt.Report.Rows) {
		return importing.Report{}, importing.ErrStale
	}
	_, allowed, err := s.importSchemaFor(ctx)
	if err != nil {
		return importing.Report{}, err
	}
	for batch := range slices.Chunk(lines, importBatchSize) {
		if err := s.options.Import.decodeBatchFor(ctx, batch, allowed); err != nil {
			return importing.Report{}, err
		}
	}
	err = s.visitImportRows(ctx, receipt.IDs, func(i int, row *T) error {
		if len(lines[i].problems) != 0 {
			return resource.ErrForbidden
		}
		if row == nil {
			return importing.ErrStale
		}
		if err := s.checkImportedRow(ctx, lines[i], row); err != nil {
			return err
		}
		created := receipt.Report.Rows[i].Status == importCreated
		if (created && !s.options.Import.create) || (!created && !s.options.Import.update) {
			return resource.ErrForbidden
		}
		if created {
			if err := s.Authorize(ctx, resource.Create); err != nil {
				return err
			}
			return s.checkAccess(ctx, resource.Create, row)
		}
		return s.authorize(ctx, resource.Update, row)
	})
	if err != nil {
		return importing.Report{}, err
	}
	return receipt.Report, nil
}

// Read back in bounded batches. Index by the actual primary key so even a
// case-insensitive database cannot substitute another record for a receipt ID.
func (s *store[T]) visitImportRows(ctx context.Context, ids []string, visit func(int, *T) error) error {
	offset := 0
	for batch := range slices.Chunk(ids, importBatchSize) {
		q, err := s.importQuery(ctx)
		if err != nil {
			return err
		}
		rows, err := s.trashScope(q, false).WhereIn(s.key.field.Column, batch).Get(ctx)
		if err != nil {
			return err
		}
		byID := make(map[string]*T, len(rows))
		for i := range rows {
			id, err := s.id(reflect.ValueOf(rows[i]))
			if err != nil {
				return err
			}
			byID[id] = &rows[i]
		}
		for i, id := range batch {
			if err := visit(offset+i, byID[id]); err != nil {
				return err
			}
		}
		offset += len(batch)
	}
	return nil
}
