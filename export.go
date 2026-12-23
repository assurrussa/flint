package flint

import (
	"context"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/exporting"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
)

// Export prepares the whole authorized selection. The caller must
// close the returned file even if it does not finish reading it. With a
// journal configured, call Export outside any host transaction.
func (s RecordService) Export(ctx context.Context, key string, request operations.ExportRequest) (*operations.ExportFile, error) {
	ctx, model, err := s.panel.resourceOperation(db.ReadFromWriter(ctx), key, s.panel.operationContext)
	if err != nil {
		return nil, err
	}
	exp, ok := model.(laravelmodel.Exportable)
	if !ok || len(exp.ExportFormats()) == 0 {
		return nil, ErrOperationUnavailable
	}
	return exporting.Prepare(ctx, exp, request, "")
}

// ExportRows prepares a bounded download for a host-owned list with no CRUD
// registration. Pass at most one excel.FormatOptions for server-controlled
// codec settings (for example a CSV delimiter). Close the returned file even
// if it is not delivered.
func (s RecordService) ExportRows(
	ctx context.Context, source operations.StandaloneExport, format excel.Format, options ...excel.FormatOptions,
) (*operations.ExportFile, error) {
	if len(options) > 1 {
		return nil, resource.ErrInvalidQuery
	}
	var opts excel.FormatOptions
	if len(options) == 1 {
		opts = options[0]
	}
	ctx, _, err := s.panel.operationContext(db.ReadFromWriter(ctx))
	if err != nil {
		return nil, err
	}
	return exporting.PrepareStandalone(ctx, source, format, opts)
}
