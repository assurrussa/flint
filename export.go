package flint

import (
	"context"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/exporting"
	"github.com/assurrussa/flint/internal/laravelmodel"
)

type (
	// ExportOptions declares the fields, formats, limits and policy of a model export.
	ExportOptions[T any] = laravelmodel.ExportOptions[T]
	// ExportRequest selects the records, fields, order and format for a download.
	ExportRequest = exporting.Request
	// ExportFile is a read-only download. The caller must close it to release storage.
	ExportFile = exporting.File
	// StandaloneExport describes the host policy and row source for a list without CRUD.
	StandaloneExport = exporting.StandaloneSource
)

var (
	// ErrExportLimit means the complete export would exceed a configured limit.
	ErrExportLimit = laravelmodel.ErrExportLimit
	// ErrExportSelectionEmpty means none of the explicitly selected IDs are available.
	ErrExportSelectionEmpty = exporting.ErrSelectionEmpty
	// ErrExportTransaction means a caller could roll back the export audit event.
	ErrExportTransaction = exporting.ErrTransaction
)

// Export opts in to downloading a model-backed collection.
func Export[T any]() *ExportOptions[T] { return &ExportOptions[T]{} }

// ExportRecords prepares the whole authorized selection. The caller must
// close the returned file even if it does not finish reading it. With a
// journal configured, call ExportRecords outside any host transaction.
func (p *Panel) ExportRecords(ctx context.Context, key string, request ExportRequest) (*ExportFile, error) {
	ctx, model, err := p.resourceOperation(db.ReadFromWriter(ctx), key, p.operationContext)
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
// registration. The caller owns the route and supplies a server-controlled
// source. The context must carry the verified panel principal. Close the
// returned file even if it is not delivered.
func (p *Panel) ExportRows(ctx context.Context, source StandaloneExport, format excel.Format) (*ExportFile, error) {
	return p.ExportRowsWithOptions(ctx, source, format, excel.FormatOptions{})
}

// ExportRowsWithOptions applies server-controlled codec options to ExportRows.
// Set a CSV delimiter only when exporting CSV. The default delimiter is a comma.
func (p *Panel) ExportRowsWithOptions(
	ctx context.Context, source StandaloneExport, format excel.Format, options excel.FormatOptions,
) (*ExportFile, error) {
	ctx, _, err := p.operationContext(db.ReadFromWriter(ctx))
	if err != nil {
		return nil, err
	}
	return exporting.PrepareStandalone(ctx, source, format, options)
}
