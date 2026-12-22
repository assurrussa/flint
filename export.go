package flint

import (
	"context"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/exporting"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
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

// Export prepares the whole authorized selection. The caller must
// close the returned file even if it does not finish reading it. With a
// journal configured, call Export outside any host transaction.
func (s RecordService) Export(ctx context.Context, key string, request ExportRequest) (*ExportFile, error) {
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
	ctx context.Context, source StandaloneExport, format excel.Format, options ...excel.FormatOptions,
) (*ExportFile, error) {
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
