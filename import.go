package flint

import (
	"context"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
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

// PreviewImport checks an entire spreadsheet using the current principal and resource policies.
// The caller retains ownership of the source. A nil mapping asks Flint to suggest a mapping.
func (p *Panel) PreviewImport(ctx context.Context, key string, request ImportRequest) (ImportPreview, error) {
	// Read admission and import policies from the same writer as the catalogue.
	ctx, model, err := p.resourceOperation(db.ReadFromWriter(ctx), key, p.operationContext)
	if err != nil {
		return ImportPreview{}, err
	}
	imp, ok := model.(laravelmodel.Importable)
	if !ok || len(imp.ImportFormats()) == 0 {
		return ImportPreview{}, ErrOperationUnavailable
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
func (p *Panel) ApplyImport(ctx context.Context, key string, request ImportApplyRequest) (ImportReport, error) {
	ctx, model, err := p.resourceOperation(db.ReadFromWriter(ctx), key, p.operationContext)
	if err != nil {
		return ImportReport{}, err
	}
	imp, ok := model.(laravelmodel.Importable)
	if !ok || !imp.CanApplyImport() {
		return ImportReport{}, ErrOperationUnavailable
	}
	apply, err := imp.PrepareImportApply(ctx)
	if err != nil {
		return ImportReport{}, err
	}
	return apply(request)
}
