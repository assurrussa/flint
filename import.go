package flint

import (
	"context"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelstore"
)

type (
	// ImportOptions declares one resource's allowed inputs, matching rules and policy.
	ImportOptions[T any] = laravelmodel.ImportOptions[T]
	// ImportRequest supplies a caller-owned ReaderAt, actual size, format and optional one-based column mapping.
	ImportRequest = importing.Request
	// ImportPreview reports complete counts and bounded samples. It never authorizes a subsequent write.
	ImportPreview = importing.Preview
	// ImportField describes an input offered for mapping.
	ImportField = importing.Field
	// ImportRow describes one numbered input and its predicted outcome.
	ImportRow = importing.Row
	// ImportProblem is a public row and field diagnostic.
	ImportProblem = importing.Problem
	// ImportApplyRequest supplies the original source, column mapping and signed confirmation.
	ImportApplyRequest = importing.ApplyRequest
	// ImportReport contains the committed counts and one outcome per source record.
	ImportReport = importing.Report
	// ImportResult identifies a source record and its outcome without exposing stored fields.
	ImportResult = importing.Result
)

var (
	// ErrImportLimit means the input exceeds a synchronous preview limit.
	ErrImportLimit = importing.ErrLimit
	// ErrInvalidImport indicates an invalid file, format or column mapping.
	ErrInvalidImport = importing.ErrInvalid
	// ErrImportStale requires a fresh preview before applying the file.
	ErrImportStale = importing.ErrStale
)

// Import opts in to an authorized spreadsheet preview.
func Import[T any]() *ImportOptions[T] { return &ImportOptions[T]{} }

// ImportMigrations returns receipt and execution migrations for a resource with an
// explicit Connection and AllowApply. Run them once per business database,
// alongside the journal migrations. Use the panel's resolved table prefix
// or an empty string for the default flint_ prefix.
func ImportMigrations(prefix string) []db.Migration {
	if prefix == "" {
		prefix = panelstore.DefaultPrefix
	}
	return importing.BusinessMigrations(prefix)
}

// Use the same trusted partition for Go and HTTP confirmations. Resolve it
// on the panel writer, before the model selects its business connection.
func (p *Panel) importOperation(ctx context.Context, key string) (context.Context, laravelmodel.Importable, error) {
	ctx, ops, err := p.operationContext(db.ReadFromWriter(ctx))
	if err != nil {
		return nil, nil, err
	}
	imp, ok := ops.resources[key].(laravelmodel.Importable)
	if !ok || len(imp.ImportFormats()) == 0 {
		return nil, nil, ErrOperationUnavailable
	}
	if imp.ImportConnection() != nil && imp.CanApplyImport() {
		principal, _ := PrincipalFrom(ctx)
		ctx = ops.withPartition(ctx, principal)
	}
	return ctx, imp, nil
}

// PreviewImport checks an entire spreadsheet using the current principal and resource policies.
// The caller retains ownership of the source. A nil mapping asks Flint to suggest a mapping.
func (s RecordService) PreviewImport(ctx context.Context, key string, request ImportRequest) (ImportPreview, error) {
	ctx, imp, err := s.panel.importOperation(ctx, key)
	if err != nil {
		return ImportPreview{}, err
	}
	preview, err := imp.PrepareImport(ctx)
	if err != nil {
		return ImportPreview{}, err
	}
	return preview(request)
}

// ApplyImport atomically applies a confirmed preview under the current principal.
// Retry the identical request after a lost response. A stale or invalid plan
// may include a report describing rejected rows, with zero committed changes.
func (s RecordService) ApplyImport(ctx context.Context, key string, request ImportApplyRequest) (ImportReport, error) {
	ctx, imp, err := s.panel.importOperation(ctx, key)
	if err != nil {
		return ImportReport{}, err
	}
	if !imp.CanApplyImport() {
		return ImportReport{}, ErrOperationUnavailable
	}
	apply, err := imp.PrepareImportApply(ctx)
	if err != nil {
		return ImportReport{}, err
	}
	return apply(request)
}
