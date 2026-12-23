package laravelmodel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

const (
	importBatchSize  = 64
	importQueryLimit = 2048
	importConflict   = "conflict"
	importInvalid    = "invalid"
)

type importLine struct {
	importing.Row
	problems []importing.Problem
	values   db.Values
	keys     map[string]string
	id       string
	revision int64
	digest   [32]byte
	stored   [32]byte
}

func (l *importLine) problem(field, code, message string) *importing.Problem {
	l.problems = append(l.problems, importing.Problem{Number: l.Number, Field: field, Code: code, Message: message})
	if l.Status != importConflict {
		l.Status = importInvalid
	}
	return &l.problems[len(l.problems)-1]
}

func (l *importLine) conflict(field, code, message string) {
	l.Status = importConflict
	l.problem(field, code, message)
}

// Keep the first occurrence until EOF so a duplicate in a later batch
// invalidates both rows. Only the displayed sample retains its cell values.
type importSeen struct {
	matches importValues
	unique  map[string]importValues
}

type importValues map[string]*importLine

func (seen importValues) track(id, field, code, message string, line *importLine) {
	first, exists := seen[id]
	if !exists {
		seen[id] = line
		return
	}
	if first != nil {
		first.conflict(field, code, message)
		seen[id] = nil
	}
	line.conflict(field, code, message)
}

func (s *store[T]) previewImportFor(
	ctx context.Context, req importing.Request, fields []importing.Field, allowed []string, schemaFP resolvedFieldPolicy,
) (importing.Preview, error) {
	o := s.options.Import
	seen := o.newSeen()
	var lines []*importLine
	start := 0
	var validating time.Duration
	flush := func() error {
		batch := lines[start:]
		if len(batch) == 0 {
			return nil
		}
		elapsed, err := s.measureImportBatchFor(ctx, batch, seen, allowed, schemaFP)
		validating += elapsed
		if err != nil {
			return err
		}
		for i, line := range batch {
			line.values, line.keys = nil, nil
			if start+i >= 50 {
				line.Values = nil
			}
		}
		start = len(lines)
		importing.Progress(ctx, start)
		return ctx.Err()
	}
	reading := o.observer.Read()
	result, err := importing.Read(ctx, req, fields, o.maxRows, o.maxBytes, func(row importing.Row) error {
		lines = append(lines, &importLine{Row: row})
		if len(lines)-start == importBatchSize {
			return flush()
		}
		return nil
	})
	reading.Finish(validating)
	if err != nil {
		return importing.Preview{}, err
	}
	if err := flush(); err != nil {
		return importing.Preview{}, err
	}
	if err := o.checkFileCollations(ctx, seen.unique); err != nil {
		return importing.Preview{}, err
	}
	for _, line := range lines {
		result.Add(line.Row, line.problems)
	}
	if err := ctx.Err(); err != nil {
		return importing.Preview{}, err
	}
	if o.apply && result.Ready && result.ErrorCount == 0 && s.historyEnabled(ctx) {
		ctx, err = s.importProofContext(ctx)
		if err != nil {
			return importing.Preview{}, err
		}
		req.Mapping = result.Mapping
		result.Confirmation, err = importing.Sign(ctx, s.descriptor.Key, req, importDigest(lines))
		if err != nil {
			return importing.Preview{}, err
		}
	}
	return result, nil
}

func (o *ImportOptions[T]) newSeen() importSeen {
	seen := importSeen{matches: make(importValues), unique: make(map[string]importValues, len(o.unique))}
	for _, key := range o.unique {
		seen.unique[key] = make(importValues)
	}
	return seen
}

func (s *store[T]) measureImportBatchFor(
	ctx context.Context, batch []*importLine, seen importSeen, allowed []string, schemaFP resolvedFieldPolicy,
) (time.Duration, error) {
	validation := s.options.Import.observer.Validate()
	err := s.checkImportBatchFor(ctx, batch, seen, allowed, schemaFP)
	return validation.Finish(0), err
}

func (s *store[T]) checkImportBatchFor(
	ctx context.Context, batch []*importLine, seen importSeen, allowed []string, schemaFP resolvedFieldPolicy,
) error {
	o := s.options.Import
	if err := o.decodeBatchFor(ctx, batch, allowed); err != nil {
		return err
	}
	matches, err := s.importMatches(ctx, batch)
	if err != nil {
		return err
	}
	for i, line := range batch {
		if line.Status == "" {
			if err := s.checkImportCandidateFor(ctx, line, matches[i], schemaFP); err != nil {
				return err
			}
		}
	}
	if err := s.checkImportUnique(ctx, batch, matches); err != nil {
		return err
	}
	// A duplicate must not suppress the row's own validation errors. Run
	// these checks last so diagnostics do not depend on batch boundaries.
	for _, line := range batch {
		o.trackDuplicates(line, seen)
	}
	return nil
}

func (o *ImportOptions[T]) decodeBatchFor(ctx context.Context, batch []*importLine, allowed []string) error {
	relations := make(map[string]map[string]string, len(o.relations))
	for _, spec := range o.relations {
		if !slices.Contains(allowed, spec.key) {
			continue
		}
		names := make([]string, 0, len(batch))
		for _, line := range batch {
			name := line.Values[spec.key]
			if strings.TrimSpace(name) != "" && !strings.ContainsRune(name, 0) {
				names = append(names, name)
			}
		}
		if len(names) == 0 {
			continue
		}
		resolved, err := o.columns[spec.key].resolve(ctx, names, false)
		if err != nil {
			return err
		}
		relations[spec.key] = resolved
	}
	for _, line := range batch {
		o.decodeLineFor(line, relations, allowed)
	}
	return nil
}

func (o *ImportOptions[T]) decodeLineFor(line *importLine, relations map[string]map[string]string, allowed []string) {
	line.values = make(db.Values)
	line.keys = make(map[string]string, len(allowed))
	for _, key := range allowed {
		o.columns[key].decodeValue(line, line.Values[key], relations[key])
	}
}

func (o *ImportOptions[T]) deriveSlugsFor(line *importLine, fp resolvedFieldPolicy) {
	for _, plan := range o.derivedSlugs {
		column := o.columns[plan.target.field.Key]
		if !fp.canCreate(column.field) {
			continue
		}
		value := plan.firstSuggestion(func(source binding) string {
			if !fp.canCreate(source.field) {
				return ""
			}
			return line.keys[source.field.Key]
		})
		if value != "" || column.field.Required {
			column.decodeValue(line, value, nil)
		}
	}
}

func (c *importColumn) decodeValue(line *importLine, raw string, relations map[string]string) {
	if c.projection != nil {
		raw = strings.TrimSpace(raw)
	}
	switch {
	case strings.TrimSpace(raw) == "":
		line.problem(c.key, "field_required", "This field is required.")
	case c.maxChars > 0 && utf8.RuneCountInString(raw) > c.maxChars:
		problem := line.problem(c.key, "import_max_length", fmt.Sprintf("Use at most %d characters.", c.maxChars))
		problem.Params = map[string]int{"limit": c.maxChars}
	case strings.ContainsRune(raw, 0):
		line.problem(c.key, "invalid_value", "Provide a valid value.")
	case c.projection != nil:
		line.keys[c.key] = raw
	case c.relation && relations[raw] == "":
		line.problem(c.key, "unavailable_relation", "No available record matches this value.")
	default:
		if c.relation {
			raw = relations[raw]
		}
		c.decodeImport(line, raw)
	}
}

func (o *ImportOptions[T]) trackDuplicates(line *importLine, seen importSeen) {
	if id := importKey(o.match, line.keys); id != "" {
		seen.matches.track(id, o.match[len(o.match)-1], "duplicate_key", "The file repeats this match key.", line)
	}
	for _, key := range o.unique {
		if value := line.keys[key]; value != "" {
			seen.unique[key].track(value, key, "duplicate_value", duplicateValueMessage, line)
		}
	}
}

func (c *importColumn) decodeImport(line *importLine, raw string) {
	encoded, err := json.Marshal(raw)
	if err != nil {
		line.problem(c.key, "invalid_value", "Provide a valid value.")
		return
	}
	if c.field.Kind == resource.Boolean {
		encoded = []byte(raw)
		if raw != "true" && raw != "false" {
			line.problem(c.key, "invalid_value", "Provide a valid boolean value.")
			return
		}
	}
	// Import fields are writable for every enabled operation and exclude
	// operation-dependent decoders (uploads and rich text).
	value, problem := c.decode(encoded, true, resource.Create)
	if problem.code != "" {
		line.problem(c.key, "invalid_value", problem.message)
		return
	}
	line.values[c.field.Column] = value
	line.keys[c.key] = importScalar(reflect.ValueOf(value))
}

// Length prefixes distinguish arbitrary combinations of user-provided text.
func importKey(fields []string, values map[string]string) string {
	var out strings.Builder
	for _, key := range fields {
		v := values[key]
		if v == "" {
			return ""
		}
		_, _ = fmt.Fprintf(&out, "%d:%s", len(v), v)
	}
	return out.String()
}

func (s *store[T]) checkImportCandidateFor(
	ctx context.Context, l *importLine, matched []T, schemaFP resolvedFieldPolicy,
) error {
	o := s.options.Import
	for i := range matched {
		for _, permission := range []resource.Operation{resource.List, resource.Import} {
			if err := s.checkAccess(ctx, permission, &matched[i]); err != nil {
				return o.importProblem(l, err)
			}
		}
	}
	field := o.match[len(o.match)-1]
	if len(matched) > 1 {
		l.conflict(field, "ambiguous_match", "More than one record matches this key.")
		return nil
	}
	var candidate T
	op := resource.Create
	if len(matched) == 1 {
		candidate, op = matched[0], resource.Update
		if o.apply {
			id, err := s.id(reflect.ValueOf(candidate))
			if err != nil {
				return err
			}
			l.id = id
			l.revision, _ = s.version(candidate)
			l.stored = o.storedDigest(&candidate)
		}
		if s.isTrashed(candidate) {
			l.conflict(field, "trashed_match", "A matching record is in the trash.")
			return nil
		}
	}
	if op == resource.Create {
		o.initializeMatch(&candidate, l)
		o.deriveSlugsFor(l, schemaFP)
		if l.Status != "" {
			return nil
		}
	}
	if err := s.validateImportFor(ctx, op, candidate, l.values, schemaFP); err != nil {
		return o.importProblem(l, err)
	}
	l.Status = string(op)
	if o.apply {
		l.digest = s.lineDigestFor(l, schemaFP)
	}
	return nil
}

func (s *store[T]) checkImportFieldWrite(op resource.Operation, original *T, changes db.Values, fp resolvedFieldPolicy) error {
	if !fp.restricted {
		return nil
	}
	effective := changes
	if op == resource.Update && original != nil {
		effective = maps.Clone(changes)
		s.dropUnchanged(*original, effective)
	}
	for col := range effective {
		if !s.columnWritableFor(col, op, fp) {
			return resource.ErrForbidden
		}
	}
	return nil
}

func (s *store[T]) columnWritableFor(column string, op resource.Operation, fp resolvedFieldPolicy) bool {
	matched := false
	for _, b := range s.fields {
		if b.field.Column == column && b.writable(op) {
			matched = true
			if fp.canWrite(b.field, op) {
				return true
			}
		}
	}
	return !matched
}

func (s *store[T]) validateImportFor(
	ctx context.Context, op resource.Operation, candidate T, changes db.Values, schemaFP resolvedFieldPolicy,
) error {
	if op == resource.Create && !s.options.Import.create || op == resource.Update && !s.options.Import.update {
		return resource.ErrForbidden
	}
	if op == resource.Create {
		if err := s.Authorize(ctx, op); err != nil {
			return err
		}
		if err := s.checkImportFieldWrite(op, nil, changes, schemaFP); err != nil {
			return err
		}
		if s.descriptor.Versioned {
			reflect.ValueOf(&candidate).Elem().FieldByIndex(s.revision.index).SetInt(1)
		}
	}
	if op == resource.Update {
		if err := s.authorize(ctx, op, &candidate); err != nil {
			return err
		}
		rowFP, err := s.recordFieldPolicy(ctx, schemaFP, candidate)
		if err != nil {
			return err
		}
		if err := s.checkImportFieldWrite(op, &candidate, changes, rowFP); err != nil {
			return err
		}
		// Mirror recordupdate.Run without dropping inputs needed later by
		// uniqueness checks. Unchanged fields are not edits to locked controls.
		_, err = s.evaluateUpdateCandidate(withResolvedFieldPolicy(ctx, rowFP), candidate, changes, candidateOptions[T]{
			CloneChanges:     true,
			DiscardUnchanged: true,
			SkipUnchanged:    true,
			IsPatch:          true,
			AccessOps:        []resource.Operation{resource.List, resource.Import, op},
		})
		return err
	}
	candidate = s.applyCandidate(candidate, nil, op, changes)
	for _, permission := range []resource.Operation{resource.List, resource.Import, op} {
		if err := s.checkAccess(ctx, permission, &candidate); err != nil {
			return err
		}
	}
	if err := s.checkFormRules(op, candidate, changes); err != nil {
		return err
	}
	return s.validateModel(withResolvedFieldPolicy(ctx, schemaFP), op, candidate)
}

func (o *ImportOptions[T]) importProblem(l *importLine, err error) error {
	if errors.Is(err, rbac.ErrUnavailable) {
		return err
	}
	if importDenied(err) {
		l.problem("", "operation_denied", "This operation is unavailable.")
		return nil
	}
	var validation *resource.ValidationError
	if !errors.As(err, &validation) {
		return err
	}
	if len(validation.Fields) == 0 {
		l.problem("", "validation_failed", "Check the submitted values.")
	}
	for _, key := range slices.Sorted(maps.Keys(validation.Fields)) {
		if o.columns[key] == nil {
			l.problem("", "validation_failed", "Check the submitted values.")
			continue
		}
		l.problem(key, "validation_failed", validation.Fields[key])
	}
	return nil
}
