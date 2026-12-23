package laravelmodel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/batchconfirm"
	"github.com/assurrussa/flint/resource"
)

func (s *store[T]) compileBatchEdit(keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	if !s.descriptor.Versioned || s.options.Update != nil {
		return errors.New("batch edit requires a versioned resource using the native model writer")
	}
	if s.pagination.Style == datagrid.LoadMore {
		return errors.New("batch edit is not supported with load-more pagination")
	}
	if s.HasRepeaters() || s.HasReactiveForm() {
		return errors.New("batch edit does not support repeaters or reactive forms")
	}

	byKey := make(map[string]binding, len(s.fields))
	for _, f := range s.fields {
		byKey[f.field.Key] = f
	}
	seenKeys := make(map[string]bool, len(keys))
	seenCols := make(map[string]bool, len(keys))
	compiled := make([]binding, 0, len(keys))

	for _, key := range keys {
		if seenKeys[key] {
			return fmt.Errorf("batch edit field %q is duplicated", key)
		}
		b, ok := byKey[key]
		if !ok {
			return fmt.Errorf("unknown batch edit field %q", key)
		}
		if err := s.validateBatchEditField(b, seenCols); err != nil {
			return fmt.Errorf("batch edit field %q: %w", key, err)
		}
		seenKeys[key] = true
		seenCols[b.field.Column] = true
		compiled = append(compiled, b)
	}
	s.batchEdit = compiled
	s.descriptor.BatchEdit = slices.Clone(keys)
	return nil
}

func (s *store[T]) validateBatchEditField(b binding, seenCols map[string]bool) error {
	f := b.field
	if seenCols[f.Column] {
		return fmt.Errorf("duplicate column %q", f.Column)
	}
	if !f.Read || !f.Update || f.HideOnIndex || f.Display != "" {
		return errors.New("requires a readable, editable field visible on the index")
	}
	if b.relation || b.projection != nil || f.Component != "" || f.ListText != nil ||
		f.Upload != nil || f.UploadProfile != nil || f.ConfigureUpload != nil ||
		f.RichTextImages != nil || f.RichTextUpload != nil || f.RichTextMedia != nil {
		return errors.New("must be a plain scalar field without relations, uploads, custom components, or computed display")
	}
	if b.customInitialDecoder() {
		return errors.New("uses custom decoding and cannot be batch-edited")
	}
	if b.ruleDriver || (s.hasFormRules() && s.hasRuleFor(f.Key)) {
		return errors.New("cannot participate in conditional form rules")
	}
	if s.actionWritesColumn(f.Column) {
		return errors.New("column is managed by an explicit record action")
	}
	if !batchEditScalarKind(f) {
		return fmt.Errorf("unsupported batch edit field kind %q", f.Kind)
	}
	if f.Currency != "" && b.readField().FractionDigits == nil {
		return fmt.Errorf("unsupported ISO currency code %q", f.Currency)
	}
	return nil
}

func (s *store[T]) hasRuleFor(key string) bool {
	if s.descriptor.Presentation == nil {
		return false
	}
	_, ok := s.descriptor.Presentation.Rules[key]
	return ok
}

func batchEditScalarKind(f resource.Field) bool {
	switch f.Kind {
	case resource.Text, resource.Integer, resource.Boolean, resource.Date, resource.Decimal:
		return true
	case resource.Select:
		return len(f.Options) > 0
	default:
		return false
	}
}

// HasBatchEdit reports whether this resource exposes multi-row table batch editing.
func (s *store[T]) HasBatchEdit() bool {
	return len(s.batchEdit) > 0
}

// BatchEditColumns returns the public metadata for every batch-editable scalar column.
func (s *store[T]) BatchEditColumns() []resource.BatchEditColumn {
	return s.batchEditColumnsFor(resolvedFieldPolicy{})
}

// BatchEditColumnsFor returns batch-editable columns permitted by dynamic field policies.
func (s *store[T]) BatchEditColumnsFor(ctx context.Context) ([]resource.BatchEditColumn, error) {
	if len(s.batchEdit) == 0 {
		return nil, nil
	}
	fp, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return nil, err
	}
	return s.batchEditColumnsFor(fp), nil
}

func (s *store[T]) batchEditFieldsFor(fp resolvedFieldPolicy) []binding {
	if len(s.batchEdit) == 0 || !fp.restricted {
		return s.batchEdit
	}
	out := make([]binding, 0, len(s.batchEdit))
	for _, b := range s.batchEdit {
		if fp.canRead(b.field) && fp.canUpdate(b.field) {
			out = append(out, b)
		}
	}
	return out
}

func (s *store[T]) batchEditColumnsFor(fp resolvedFieldPolicy) []resource.BatchEditColumn {
	fields := s.batchEditFieldsFor(fp)
	if len(fields) == 0 {
		return nil
	}
	cols := make([]resource.BatchEditColumn, 0, len(fields))
	for _, b := range fields {
		f := b.field
		cols = append(cols, resource.BatchEditColumn{
			Key:      f.Key,
			Label:    f.Label,
			Labels:   maps.Clone(f.Labels),
			Kind:     f.Kind,
			Currency: f.Currency,
			Required: f.Required,
			Nullable: f.Nullable,
			Choices:  slices.Clone(f.Options),
		})
	}
	return cols
}

// DescribeBatchEdit returns batch editing columns and authorized baseline values for the supplied rows.
func (s *store[T]) DescribeBatchEdit(ctx context.Context, refs []resource.RevisionedID) (*resource.BatchEditDescriptor, error) {
	if !s.HasBatchEdit() || !accesscheck.AllowsMutation(ctx) || len(refs) == 0 {
		return nil, nil //nolint:nilnil // No visible batch edit.
	}
	if err := s.Authorize(ctx, resource.List); err != nil {
		return nil, err
	}
	schemaFP, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return nil, err
	}
	cols := s.batchEditColumnsFor(schemaFP)
	if len(cols) == 0 {
		return nil, nil //nolint:nilnil // No batch edit columns permitted.
	}
	rows, err := s.actionRows(ctx, refs)
	if err != nil {
		return nil, err
	}
	editable := make(map[string]resource.BatchEditRow, len(rows))
	for _, ref := range refs {
		row, ok := rows[ref.ID]
		if !ok {
			continue
		}
		if err := s.authorizeBatchEditRow(ctx, &row); err != nil {
			if failure := displayPolicyError(err); failure != nil {
				return nil, failure
			}
			continue
		}
		rowFP, err := s.recordFieldPolicy(ctx, schemaFP, row)
		if err != nil {
			if failure := displayPolicyError(err); failure != nil {
				return nil, failure
			}
			continue
		}
		vals := s.batchEditValuesFor(row, rowFP)
		if len(vals) == 0 {
			continue
		}
		rev, _ := s.version(row)
		editable[ref.ID] = resource.BatchEditRow{
			ID:       ref.ID,
			Revision: strconv.FormatInt(rev, 10),
			Values:   vals,
		}
	}
	if len(editable) == 0 {
		return nil, nil //nolint:nilnil // Hide batch editor when no visible row can be edited.
	}
	return &resource.BatchEditDescriptor{
		Columns: cols,
		Rows:    editable,
	}, nil
}

func (s *store[T]) authorizeBatchEditRow(ctx context.Context, row *T) error {
	if err := s.checkVisibility(ctx, row); err != nil {
		return err
	}
	return s.authorize(ctx, resource.Update, row)
}

func (s *store[T]) batchEditValuesFor(row T, fp resolvedFieldPolicy) map[string]any {
	fields := s.batchEditFieldsFor(fp)
	if len(fields) == 0 {
		return nil
	}
	modelVal := reflect.ValueOf(row)
	out := make(map[string]any, len(fields))
	for _, b := range fields {
		val, err := modelVal.FieldByIndexErr(b.index)
		if err != nil {
			out[b.field.Key] = nil
			continue
		}
		out[b.field.Key] = b.initialFormValue(val.Interface())
	}
	return out
}

func (s *store[T]) validateBatchEditInputFor(
	records []resource.BatchEditRecordInput, fp resolvedFieldPolicy,
) ([]resource.RevisionedID, error) {
	if !s.HasBatchEdit() {
		return nil, resource.ErrNotFound
	}
	if len(records) == 0 || len(records) > datagrid.MaxPageSize {
		return nil, resource.ErrInvalidQuery
	}
	fields := s.batchEditFieldsFor(fp)
	if len(fields) == 0 {
		return nil, resource.ErrForbidden
	}
	allowed := make(map[string]bool, len(fields))
	for _, b := range fields {
		allowed[b.field.Key] = true
	}
	refs := make([]resource.RevisionedID, 0, len(records))
	seen := make(map[string]bool, len(records))
	for _, rec := range records {
		if !s.validBatchID(rec.ID) || seen[rec.ID] ||
			strings.HasPrefix(rec.Revision, "-") || !canonicalInt(rec.Revision, 64) ||
			len(rec.Values) == 0 {
			return nil, resource.ErrInvalidQuery
		}
		for key := range rec.Values {
			if !allowed[key] {
				return nil, resource.ErrInvalidQuery
			}
		}
		seen[rec.ID] = true
		refs = append(refs, resource.RevisionedID{ID: rec.ID, Revision: rec.Revision})
	}
	return refs, nil
}

func (s *store[T]) decodeBatchEditValuesFor(
	supplied map[string]json.RawMessage, fp resolvedFieldPolicy,
) (map[string]any, error) {
	validated := make(map[string]any, len(supplied))
	problems := make(map[string]fieldProblem)
	for _, field := range s.batchEdit {
		raw, provided := supplied[field.field.Key]
		if !provided {
			continue
		}
		if !fp.canRead(field.field) {
			return nil, resource.ErrForbidden
		}
		if !fp.canUpdate(field.field) {
			problems[field.field.Key] = fieldProblem{code: fieldReadOnlyCode, message: fieldReadOnlyMessage}
			continue
		}
		value, problem := field.decode(raw, true, resource.Update)
		if problem.code != "" {
			problems[field.field.Key] = problem
		} else {
			validated[field.field.Column] = value
		}
	}
	if len(problems) != 0 {
		return nil, codedValidation(problems)
	}
	return validated, nil
}

type evaluatedBatchRow[T any] struct {
	input       resource.BatchEditRecordInput
	row         T
	changes     map[string]any
	previewRow  resource.BatchEditPreviewRow
	plan        batchconfirm.RowPlan
	changed     bool
	planChanges map[string]any
}

func (s *store[T]) evaluateBatchRows(
	ctx context.Context, records []resource.BatchEditRecordInput, loaded map[string]T, schemaFP resolvedFieldPolicy,
) ([]evaluatedBatchRow[T], int, error) {
	if err := s.verifyBatchRowsAuthorized(ctx, records, loaded); err != nil {
		return nil, 0, err
	}
	if err := s.checkBatchRowRevisionsFor(ctx, records, loaded, schemaFP); err != nil {
		return nil, 0, err
	}

	var (
		evaluated      []evaluatedBatchRow[T]
		unchangedCount int
		valCollector   batchValidationCollector
	)
	for _, rec := range records {
		item, changed, err := s.evaluateSingleBatchRow(ctx, rec, loaded[rec.ID], schemaFP)
		if err != nil {
			if valCollector.record(rec.ID, err) {
				continue
			}
			return nil, 0, err
		}
		if !changed {
			unchangedCount++
			continue
		}
		evaluated = append(evaluated, item)
	}
	if err := valCollector.err(); err != nil {
		return nil, 0, err
	}
	return evaluated, unchangedCount, nil
}

func (s *store[T]) verifyBatchRowsAuthorized(
	ctx context.Context, records []resource.BatchEditRecordInput, loaded map[string]T,
) error {
	for _, rec := range records {
		row, ok := loaded[rec.ID]
		if !ok {
			return resource.ErrNotFound
		}
		if err := s.authorizeBatchEditRow(ctx, &row); err != nil {
			return err
		}
	}
	return nil
}

func (s *store[T]) checkBatchRowRevisionsFor(
	ctx context.Context, records []resource.BatchEditRecordInput, loaded map[string]T, schemaFP resolvedFieldPolicy,
) error {
	var conflicts []resource.BatchEditConflict
	for _, rec := range records {
		row := loaded[rec.ID]
		currentRev, _ := s.version(row)
		revText := strconv.FormatInt(currentRev, 10)
		if revText != rec.Revision {
			rowFP, err := s.recordFieldPolicy(ctx, schemaFP, row)
			if err != nil {
				return err
			}
			conflicts = append(conflicts, resource.BatchEditConflict{
				ID:       rec.ID,
				Revision: revText,
				Values:   s.batchEditValuesFor(row, rowFP),
			})
		}
	}
	if len(conflicts) > 0 {
		return &resource.BatchEditConflictError{Conflicts: conflicts}
	}
	return nil
}

func (s *store[T]) evaluateSingleBatchRow(
	ctx context.Context, rec resource.BatchEditRecordInput, row T, schemaFP resolvedFieldPolicy,
) (evaluatedBatchRow[T], bool, error) {
	rowFP, err := s.recordFieldPolicy(ctx, schemaFP, row)
	if err != nil {
		return evaluatedBatchRow[T]{}, false, err
	}
	decoded, err := s.decodeBatchEditValuesFor(rec.Values, rowFP)
	if err != nil {
		return evaluatedBatchRow[T]{}, false, err
	}
	candidate, err := s.evaluateUpdateCandidate(withResolvedFieldPolicy(ctx, rowFP), row, decoded, candidateOptions[T]{
		Fields:           s.batchEdit,
		CloneChanges:     true,
		DiscardUnchanged: true,
		SkipUnchanged:    true,
		IsPatch:          true,
	})
	if err != nil {
		return evaluatedBatchRow[T]{}, false, err
	}
	if !candidate.Changed {
		return evaluatedBatchRow[T]{}, false, nil
	}
	previewChanges, planChanges := s.diffBatchEditRow(row, candidate.Changes)
	scope := ""
	if s.options.AccessScopes != nil {
		scope, err = s.exactScope(ctx, row)
		if err != nil {
			return evaluatedBatchRow[T]{}, false, err
		}
	}
	return evaluatedBatchRow[T]{
		input:   rec,
		row:     row,
		changes: candidate.Changes,
		previewRow: resource.BatchEditPreviewRow{
			ID:       rec.ID,
			Revision: rec.Revision,
			Changes:  previewChanges,
		},
		plan: batchconfirm.RowPlan{
			ID:       rec.ID,
			Revision: rec.Revision,
			Scope:    scope,
			Changes:  planChanges,
		},
		changed:     true,
		planChanges: planChanges,
	}, true, nil
}

type batchValidationCollector struct {
	rows  map[string]map[string]string
	codes map[string]map[string]string
}

func (c *batchValidationCollector) record(id string, err error) bool {
	var ve *resource.ValidationError
	if !errors.As(err, &ve) {
		return false
	}
	if c.rows == nil {
		c.rows = make(map[string]map[string]string)
	}
	rowMsgs := maps.Clone(ve.Fields)
	if len(rowMsgs) == 0 {
		rowMsgs = map[string]string{formErrorKey: "Invalid values."}
	}
	c.rows[id] = rowMsgs
	var coded interface{ FieldErrorCodes() map[string]string }
	if errors.As(err, &coded) {
		if codes := coded.FieldErrorCodes(); len(codes) > 0 {
			if c.codes == nil {
				c.codes = make(map[string]map[string]string)
			}
			c.codes[id] = maps.Clone(codes)
		}
	}
	return true
}

func (c *batchValidationCollector) err() error {
	if len(c.rows) == 0 {
		return nil
	}
	return &resource.BatchEditValidationError{Rows: c.rows, Codes: c.codes}
}

func (s *store[T]) diffBatchEditRow(
	original T, changes map[string]any,
) (map[string]resource.BatchEditChange, map[string]any) {
	origVal := reflect.ValueOf(original)
	diff := make(map[string]resource.BatchEditChange, len(changes))
	plan := make(map[string]any, len(changes))
	for _, b := range s.batchEdit {
		nextRaw, ok := changes[b.field.Column]
		if !ok {
			continue
		}
		var fromVal any
		if fieldVal, err := origVal.FieldByIndexErr(b.index); err == nil {
			fromVal = b.initialFormValue(fieldVal.Interface())
		}
		toVal := b.initialFormValue(nextRaw)
		diff[b.field.Key] = resource.BatchEditChange{From: fromVal, To: toVal}
		plan[b.field.Key] = toVal
	}
	return diff, plan
}

// PreviewBatchEdit evaluates candidate edits in a single query with zero side effects and returns a signed confirmation.
func (s *store[T]) PreviewBatchEdit(
	ctx context.Context, records []resource.BatchEditRecordInput,
) (resource.BatchEditPreview, error) {
	if !accesscheck.AllowsMutation(ctx) {
		return resource.BatchEditPreview{}, resource.ErrForbidden
	}
	if err := s.Authorize(ctx, resource.List); err != nil {
		return resource.BatchEditPreview{}, err
	}
	schemaFP, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return resource.BatchEditPreview{}, err
	}
	refs, err := s.validateBatchEditInputFor(records, schemaFP)
	if err != nil {
		return resource.BatchEditPreview{}, err
	}
	loaded, err := s.actionRows(ctx, refs)
	if err != nil {
		return resource.BatchEditPreview{}, err
	}
	evaluated, unchangedCount, err := s.evaluateBatchRows(ctx, records, loaded, schemaFP)
	if err != nil {
		return resource.BatchEditPreview{}, err
	}
	preview := resource.BatchEditPreview{
		Rows:           make([]resource.BatchEditPreviewRow, 0, len(evaluated)),
		UnchangedCount: unchangedCount,
	}
	if len(evaluated) == 0 {
		return preview, nil
	}
	plans := make([]batchconfirm.RowPlan, 0, len(evaluated))
	for _, item := range evaluated {
		preview.Rows = append(preview.Rows, item.previewRow)
		plans = append(plans, item.plan)
	}
	token, err := batchconfirm.Sign(ctx, s.descriptor.Key, plans)
	if err != nil {
		return resource.BatchEditPreview{}, err
	}
	preview.Confirmation = token
	return preview, nil
}
