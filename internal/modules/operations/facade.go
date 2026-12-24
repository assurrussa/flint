package operations

import (
	"context"

	"github.com/assurrussa/flint/internal/importing"
)

// FacadeService exposes queued export, import and personal operation tracking for a panel.
type FacadeService struct {
	resolve func() *Service
}

// NewFacadeService binds panel-owned operations resolution to a value facade.
func NewFacadeService(resolve func() *Service) FacadeService {
	return FacadeService{resolve: resolve}
}

func (s FacadeService) svc() *Service { return s.resolve() }

// QueueExport validates and freezes one selection, preserving the resource's existing limits.
func (s FacadeService) QueueExport(ctx context.Context, key string, req QueueExportRequest) (Operation, error) {
	return s.svc().QueueExport(ctx, key, req)
}

// OpenExport rechecks the complete ordered projection on the writer before releasing any bytes.
func (s FacadeService) OpenExport(ctx context.Context, id string) (*ExportDownload, error) {
	return s.svc().OpenExport(ctx, id)
}

// QueueImportPreview stages a bounded input before accepting the command.
func (s FacadeService) QueueImportPreview(
	ctx context.Context, key string, req QueueImportPreviewRequest,
) (Operation, error) {
	return s.svc().QueueImportPreview(ctx, key, req)
}

// ReadImportPreview returns a private sample without minting or extending a confirmation.
func (s FacadeService) ReadImportPreview(ctx context.Context, id string) (OperationPreview, error) {
	return s.svc().ReadImportPreview(ctx, id)
}

// QueueImportApply never extends the original 15-minute write window. The worker
// validates the same token, file, mapping and plan inside the ordinary import path.
func (s FacadeService) QueueImportApply(
	ctx context.Context, id string, req QueueImportApplyRequest,
) (Operation, error) {
	return s.svc().QueueImportApply(ctx, id, req)
}

// ReadImportReport reauthorizes the committed receipt without a write path.
func (s FacadeService) ReadImportReport(ctx context.Context, id string) (importing.Report, error) {
	return s.svc().ReadImportReport(ctx, id)
}

// Read returns one safe status summary for the current owner and partition.
func (s FacadeService) Read(ctx context.Context, id string) (Operation, error) {
	return s.svc().ReadOperation(ctx, id)
}

// MarkRead acknowledges only a terminal operation belonging to this caller.
func (s FacadeService) MarkRead(ctx context.Context, id string) error {
	return s.svc().MarkOperationRead(ctx, id)
}

// Dismiss removes a terminal operation from its owner's history without
// deleting its result, idempotency record or audit data.
func (s FacadeService) Dismiss(ctx context.Context, id string) error {
	return s.svc().DismissOperation(ctx, id)
}

// List returns metadata only, without loading encrypted commands or samples.
func (s FacadeService) List(ctx context.Context, query OperationQuery) (OperationPage, error) {
	return s.svc().ListOperations(ctx, query)
}
