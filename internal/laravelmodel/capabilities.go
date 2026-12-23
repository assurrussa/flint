package laravelmodel

import (
	"context"
	"io"
	"reflect"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/resource"
)

// EditAuthorizer checks the saved live row without loading form choices or attachments.
type EditAuthorizer interface {
	AuthorizeEditRow(ctx context.Context, id string) error
}

// Exportable is implemented by compiled resources that support spreadsheet exports.
type Exportable interface {
	Definition() resource.Descriptor
	ExportFormats() []excel.Format
	ExportFields() []string
	ExportMaxSelected() int
	ExportLimits() (int, int64)
	CanQueueExport() bool
	AuthorizeExport(ctx context.Context) (string, error)
	ValidateExport(ctx context.Context, q resource.Query, selection ExportSelection, format excel.Format, scope string) error
	Export(
		ctx context.Context, q resource.Query, selection ExportSelection, format excel.Format, scope string, dst io.Writer, limit int,
	) (int, error)
}

// Importable is implemented by compiled resources that support spreadsheet previews and imports.
type Importable interface {
	ImportConnection() *db.DB
	ImportFormats() []excel.Format
	ImportMaxBytes() int64
	CanApplyImport() bool
	CanQueueImport() bool
	ReadImportReport(ctx context.Context, req importing.ApplyRequest) (importing.Report, error)
	PrepareImportApply(ctx context.Context) (func(importing.ApplyRequest) (importing.Report, error), error)
	PrepareImport(ctx context.Context) (func(importing.Request) (importing.Preview, error), error)
}

// Auditable is implemented by compiled resources that expose change history and view logging.
type Auditable interface {
	HasHistory() bool
	HasExternalHistory() bool
	ExternalHistorySource() HistorySource
	TracksViews() bool
	LogView(ctx context.Context, id string) error
	HistoryAccess(ctx context.Context, id string) (HistoryAccess, error)
	HistoryScope(ctx context.Context, id string) (string, error)
}

// SectionEditable is implemented by compiled resources that support section-scoped partial saves.
type SectionEditable interface {
	HasSections() bool
	HasSectionChoices() bool
	SectionChoices(ctx context.Context, id, key string, input SectionSearch) ([]resource.Choice, error)
	EditSections(ctx context.Context, id string) (resource.Record, *SectionState, error)
	SectionForms(ctx context.Context, id string, keys []string) (map[string]resource.SectionForm, error)
	SaveSection(ctx context.Context, id, key string, input SectionInput) (SectionOutcome, error)
}

// ActionExecutable is implemented by compiled resources that declare row or bulk actions.
type ActionExecutable interface {
	BulkUpdates() []resource.BulkUpdate
	HasActions() bool
	HasBulkActions() bool
	HasActionChoiceLoaders() bool
	ActionPermissions() []string
	RecordActionInfo(key string) (resource.RecordActionInfo, bool)
	RecordActionActive(ctx context.Context, key string) bool
	ActionChoices(ctx context.Context, actionKey, fieldKey, term string) ([]resource.Choice, error)
	DescribeAction(ctx context.Context, key string, rows []resource.RevisionedID) (*resource.ActionDescriptor, error)
	ExecuteAction(ctx context.Context, input ActionRequest) (resource.ActionOutcome, error)
	UpdateMany(ctx context.Context, key string, records []resource.RevisionedID) error
}

// ForceDeletable is implemented by soft-deletable resources that support permanent deletion from trash.
type ForceDeletable interface {
	ForceDelete(ctx context.Context, id, revision string) error
	ForceDeleteMany(ctx context.Context, records []resource.RevisionedID) error
}

// ReactiveResource is implemented by compiled resources with reactive forms or repeaters.
type ReactiveResource interface {
	HasReactiveForm() bool
	HasFormPreview() bool
	HasRepeaters() bool
	ReactiveForm(ctx context.Context, id string, record resource.Record) (*resource.ReactiveForm, error)
	PreviewForm(
		ctx context.Context, id string, input resource.Mutation, search *resource.FormSearch,
	) (resource.FormPreview, error)
	DetailGroups(ctx context.Context, id string) (*resource.ReactiveForm, error)
}

// ManagerHost is implemented by compiled resources that host child relation managers.
type ManagerHost interface {
	HasManagers() bool
	Managers() []Manager
	DescribeManagers(ctx context.Context, parentID string) (map[string]ManagerInfo, error)
}

// MediaResource is implemented by compiled resources that handle file uploads, detail attachments, or rich-text media.
type MediaResource interface {
	BindRichTextVideo(field string, upload resource.Upload)
	BindRichTextAttachmentResource(field string, target Compiled)
	ProcessedRichTextVideo(
		ctx context.Context, slot resource.UploadTarget, item resource.RichTextImage,
	) (result resource.ProcessingResult, managed bool, err error)
	HasCreateRelation(key string, target reflect.Type) bool
	EditAuthorizer
	PreflightUpload(ctx context.Context, id string, operation resource.Operation, mutation resource.Mutation) error
	FileKey(ctx context.Context, id, key string) (string, error)
	AuthorizeDetailRow(ctx context.Context, id string) error
	DetailAttachments(
		ctx context.Context, parentID string, binding resource.RichTextAttachmentUpload, id string, limit int,
	) ([]DetailAttachment, error)
	RichTextImage(ctx context.Context, id, field, image string) (resource.RichTextImage, error)
	RichTextImageOptions(ctx context.Context, id, field string) ([]resource.RichTextImage, error)
}

// BatchEditable is implemented by compiled resources that support atomic multi-row cell editing.
type BatchEditable interface {
	HasBatchEdit() bool
	BatchEditColumns() []resource.BatchEditColumn
	DescribeBatchEdit(ctx context.Context, refs []resource.RevisionedID) (*resource.BatchEditDescriptor, error)
	PreviewBatchEdit(ctx context.Context, records []resource.BatchEditRecordInput) (resource.BatchEditPreview, error)
	ApplyBatchEdit(
		ctx context.Context, records []resource.BatchEditRecordInput, confirmation string,
	) (resource.BatchEditApplyResult, error)
}

// TreeChoiceSource is implemented by compiled resources that declare hierarchical tree relation pickers.
type TreeChoiceSource interface {
	HasTreeFields() bool
	TreeChoices(ctx context.Context, id string, op resource.Operation, key, parent, term string) (resource.TreePage, error)
}

// GalleryResource is implemented by compiled resources that declare ordered media gallery fields.
type GalleryResource interface {
	HasGalleries() bool
	GalleryTUS(field string) *resource.Upload
	AuthorizeGalleryTUS(ctx context.Context, parentID, field string) error
	GalleryFields() []resource.Field
	LoadGallery(ctx context.Context, parentID, fieldKey string) (resource.GalleryState, error)
	StageGalleryFile(ctx context.Context, parentID, fieldKey string, upload *web.Upload) (resource.StagedGalleryUpload, error)
	StageGalleryTUS(ctx context.Context, parentID, fieldKey, receipt string) (resource.StagedGalleryUpload, error)
	SaveGallery(ctx context.Context, parentID, fieldKey string, input resource.GallerySaveInput) (resource.GalleryState, error)
	GalleryItemFile(ctx context.Context, parentID, fieldKey, itemID string) (DetailAttachment, error)
}

// QuickCreateHost resolves scoped labels and validates targets for BelongsTo QuickCreate mutations.
type QuickCreateHost interface {
	QuickCreateTarget(fieldKey string) (reflect.Type, bool)
	QuickCreateLabel(ctx context.Context, fieldKey, id string) (string, error)
}

// FieldScoped is implemented by compiled resources that can narrow field
// visibility and editability dynamically per request or per record.
type FieldScoped interface {
	HasFieldPolicy() bool
	DescriptorFor(ctx context.Context, id string, op resource.Operation) (resource.Descriptor, error)
	AuthorizeFieldAccess(ctx context.Context, id, fieldKey string, op resource.Operation) error
	ValidateListQueryFor(ctx context.Context, query resource.Query) error
	ExportFieldsFor(ctx context.Context) ([]string, error)
	BatchEditColumnsFor(ctx context.Context) ([]resource.BatchEditColumn, error)
	BulkUpdatesFor(ctx context.Context) ([]resource.BulkUpdate, error)
}

type importBinder interface {
	ImportConnection() *db.DB
	bindImportTargets(resources map[string]Compiled) error
	importLookup(key string, source any) (importLookup, string, error)
}

type managerBinder interface {
	bindManagers(resources map[string]Compiled) error
}

var (
	_ Compiled         = (*store[struct{}])(nil)
	_ Exportable       = (*store[struct{}])(nil)
	_ Importable       = (*store[struct{}])(nil)
	_ Auditable        = (*store[struct{}])(nil)
	_ BatchEditable    = (*store[struct{}])(nil)
	_ TreeChoiceSource = (*store[struct{}])(nil)
	_ GalleryResource  = (*store[struct{}])(nil)
	_ SectionEditable  = (*store[struct{}])(nil)
	_ ActionExecutable = (*store[struct{}])(nil)
	_ ReactiveResource = (*store[struct{}])(nil)
	_ ManagerHost      = (*store[struct{}])(nil)
	_ MediaResource    = (*store[struct{}])(nil)
	_ FieldScoped      = (*store[struct{}])(nil)
	_ QuickCreateHost  = (*store[struct{}])(nil)
	_ ForceDeletable   = (*store[struct{}])(nil)
	_ importBinder     = (*store[struct{}])(nil)
	_ managerBinder    = (*store[struct{}])(nil)
)
