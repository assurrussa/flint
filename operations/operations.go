// Package operations exposes Flint's optional personal background operations center
// and CSV/XLSX import and export configuration types.
package operations

import (
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/exporting"
	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	opsmod "github.com/assurrussa/flint/internal/modules/operations"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
)

const (
	// Queued marks an accepted operation waiting for a queue worker.
	Queued = opsmod.OperationQueued
	// Running marks an operation currently executing on a worker.
	Running = opsmod.OperationRunning
	// Ready marks an operation whose result is ready for inspection or download.
	Ready = opsmod.OperationReady
	// Failed marks an operation that terminated with an error.
	Failed = opsmod.OperationFailed
	// Expired marks an operation whose stored artifact has passed retention.
	Expired = opsmod.OperationExpired
)

var (
	// ErrConflict indicates reuse of an idempotency key with different input.
	ErrConflict = opsmod.ErrOperationConflict
	// ErrExpired indicates the operation result has expired.
	ErrExpired = opsmod.ErrOperationExpired
	// ErrPending indicates the operation result is not ready yet.
	ErrPending = opsmod.ErrOperationPending
	// ErrExportStale indicates the underlying export projection changed.
	ErrExportStale = opsmod.ErrExportStale

	// ErrImportLimit means the input exceeds a synchronous preview limit.
	ErrImportLimit = importing.ErrLimit
	// ErrInvalidImport indicates an invalid file, format or column mapping.
	ErrInvalidImport = importing.ErrInvalid
	// ErrImportStale requires a fresh preview before applying the file.
	ErrImportStale = importing.ErrStale

	// ErrExportLimit means the complete export would exceed a configured limit.
	ErrExportLimit = laravelmodel.ErrExportLimit
	// ErrExportSelectionEmpty means none of the explicitly selected IDs are available.
	ErrExportSelectionEmpty = exporting.ErrSelectionEmpty
	// ErrExportTransaction means a caller could roll back the export audit event.
	ErrExportTransaction = exporting.ErrTransaction
)

type (
	// Service exposes queued export, import and personal operation tracking for a panel.
	Service = opsmod.FacadeService
	// Scope recovers trusted host context, never a browser-specified tenant.
	Scope = panel.OperationScope
	// Config uses a durable Laravel queue and a private disk shared by web and workers.
	Config = opsmod.Config
	// Operation never exposes the file key, source, filters, row IDs or credentials.
	Operation = opsmod.Operation
	// Query selects a bounded page, newest first.
	Query = opsmod.OperationQuery
	// Page includes owner-wide counts independent of pagination.
	Page = opsmod.OperationPage
	// Preview keeps the confirmation proof on the server.
	Preview = opsmod.OperationPreview
	// Notice lets a host build one message for an authorized operation owner.
	Notice = opsmod.OperationNotice
	// NoticeJob carries only the operation ID.
	NoticeJob = opsmod.OperationNoticeJob
	// BackgroundJob contains only the operation identifier.
	BackgroundJob = opsmod.BackgroundJob
	// QueueExportRequest identifies a single command across transport retries.
	QueueExportRequest = opsmod.QueueExportRequest
	// QueueImportPreviewRequest either supplies a fresh file or maps a previous preview's private source.
	QueueImportPreviewRequest = opsmod.QueueImportPreviewRequest
	// QueueImportApplyRequest records explicit acceptance of one immutable preview.
	QueueImportApplyRequest = opsmod.QueueImportApplyRequest
	// ExportDownload releases the stream on Close, keeping the stored file for later downloads.
	ExportDownload = opsmod.ExportDownload

	// ImportOptions declares one resource's allowed inputs, matching rules and policy.
	ImportOptions[T any] = laravelmodel.ImportOptions[T]
	// ImportRequest supplies a caller-owned ReaderAt, actual size, format and optional mapping.
	ImportRequest = importing.Request
	// ImportPreview reports complete counts and bounded samples.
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

	// ExportOptions declares the fields, formats, limits and policy of a model export.
	ExportOptions[T any] = laravelmodel.ExportOptions[T]
	// ExportRequest selects the records, fields, order and format for a download.
	ExportRequest = exporting.Request
	// ExportFile is a read-only download. The caller must close it to release storage.
	ExportFile = exporting.File
	// StandaloneExport describes the host policy and row source for a list without CRUD.
	StandaloneExport = exporting.StandaloneSource
)

// Module installs an optional personal operation centre.
func Module(cfg Config) panelweb.Module { return opsmod.Module(cfg) }

// Import opts in to an authorized spreadsheet preview.
func Import[T any]() *ImportOptions[T] { return &ImportOptions[T]{} }

// Export opts in to downloading a model-backed collection.
func Export[T any]() *ExportOptions[T] { return &ExportOptions[T]{} }

// ImportMigrations returns receipt and execution migrations for a resource with an
// explicit Connection and AllowApply. Run them once per business database,
// alongside the journal migrations.
func ImportMigrations(prefix string) []db.Migration {
	if prefix == "" {
		prefix = panelstore.DefaultPrefix
	}
	return importing.BusinessMigrations(prefix)
}
