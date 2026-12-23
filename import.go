package flint

import (
	"context"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/operations"
)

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
func (s RecordService) PreviewImport(
	ctx context.Context, key string, request operations.ImportRequest,
) (operations.ImportPreview, error) {
	ctx, imp, err := s.panel.importOperation(ctx, key)
	if err != nil {
		return operations.ImportPreview{}, err
	}
	preview, err := imp.PrepareImport(ctx)
	if err != nil {
		return operations.ImportPreview{}, err
	}
	return preview(request)
}

// ApplyImport atomically applies a confirmed preview under the current principal.
// Retry the identical request after a lost response. A stale or invalid plan
// may include a report describing rejected rows, with zero committed changes.
func (s RecordService) ApplyImport(
	ctx context.Context, key string, request operations.ImportApplyRequest,
) (operations.ImportReport, error) {
	ctx, imp, err := s.panel.importOperation(ctx, key)
	if err != nil {
		return operations.ImportReport{}, err
	}
	if !imp.CanApplyImport() {
		return operations.ImportReport{}, ErrOperationUnavailable
	}
	apply, err := imp.PrepareImportApply(ctx)
	if err != nil {
		return operations.ImportReport{}, err
	}
	return apply(request)
}
