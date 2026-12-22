package flint

import (
	"context"
	"errors"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/modules/operations"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

type (
	// OperationScope recovers trusted host context, never a browser-specified tenant.
	// Current must identify the active partition. Restore must verify membership anew.
	OperationScope = panel.OperationScope
	// OperationsConfig uses a durable Laravel queue and a private disk shared by web and workers.
	// Retention defaults to 24 hours. Import receipts keep their own 24-hour lifetime.
	OperationsConfig = operations.Config
	// Operation never exposes the file key, source, filters, row IDs or credentials.
	Operation = operations.Operation
	// OperationQuery selects a bounded page, newest first.
	OperationQuery = operations.OperationQuery
	// OperationPage includes owner-wide counts independent of pagination.
	OperationPage = operations.OperationPage
	// QueueExportRequest identifies a single command across transport retries.
	QueueExportRequest = operations.QueueExportRequest
	// ExportDownload releases the stream on Close, keeping the stored file for later downloads.
	ExportDownload = operations.ExportDownload
	// QueueImportPreviewRequest either supplies a fresh file or maps a previous preview's private source.
	QueueImportPreviewRequest = operations.QueueImportPreviewRequest
	// QueueImportApplyRequest records explicit acceptance of one immutable preview.
	QueueImportApplyRequest = operations.QueueImportApplyRequest
	// OperationPreview keeps the confirmation proof on the server.
	OperationPreview = operations.OperationPreview
	// OperationNotice lets a host build one message for an authorized operation
	// owner. URL is panel-relative to the host origin. IdempotencyKey is stable
	// across delivery attempts, including recovery after a worker crash.
	OperationNotice = operations.OperationNotice
	// BackgroundJob contains only the operation identifier. The durable command,
	// owner and granted scope are recovered on the application writer.
	BackgroundJob = operations.BackgroundJob
	// OperationNoticeJob carries only the operation ID. Resolve the recipient and
	// delivery route in the worker, after claiming the corresponding outbox row.
	OperationNoticeJob = operations.OperationNoticeJob
)

const (
	OperationQueued  = operations.OperationQueued
	OperationRunning = operations.OperationRunning
	OperationReady   = operations.OperationReady
	OperationFailed  = operations.OperationFailed
	OperationExpired = operations.OperationExpired
)

var (
	ErrOperationConflict = operations.ErrOperationConflict
	ErrOperationExpired  = operations.ErrOperationExpired
	ErrOperationPending  = operations.ErrOperationPending
	ErrExportStale       = operations.ErrExportStale
)

// BackgroundOperations installs an optional personal operation centre.
func BackgroundOperations(cfg OperationsConfig) Module {
	m := operations.Module(cfg)
	panelweb.SetCompileHooks(&m, compileBackgroundBefore, nil)
	return m
}

func compileBackgroundBefore(raw any) error {
	ctx, ok := raw.(*compileContext)
	if !ok {
		return errors.New("flint: invalid background compile context")
	}
	p, ops := ctx.panel, ctx.operations
	host := operations.Host{
		MCPBatch: func(ctx context.Context, id, proposal, key string, start, end, total int) error {
			if ops.mcp == nil {
				return ErrOperationUnavailable
			}
			return ops.mcp.RunBatch(ctx, id, proposal, key, start, end, total)
		},
		CheckApp:       p.checkRegistration(ops),
		Prefix:         func() string { return ops.prefix },
		URL:            p.URL,
		HasAuthPolicy:  p.transportIndependentAuth,
		AuthorizeActor: p.authorizeOperationActor,
		WithJournal:    p.withJournal,
	}
	if n := p.config.notifications; n != nil {
		host.HasNotificationKind = n.HasKind
		host.ResolveNotification = p.Inbox().ResolvePreference
	}
	m, service, err := operations.Bind(ctx.module, host, ops.resources)
	if err != nil {
		return err
	}
	ctx.modules[ctx.index], ops.background = m, service
	return nil
}

func (p *Panel) authorizeOperationActor(ctx context.Context, actor Principal) (context.Context, error) {
	if err := p.directHostPolicy(ctx, actor); err != nil {
		return nil, err
	}
	if p.config.independentAuth {
		if actor.Namespace != panel.AdminNamespace {
			return nil, resource.ErrForbidden
		}
		if err := p.verifyUploadActor(ctx); err != nil {
			return nil, err
		}
	}
	ctx = p.withJournal(ctx, actor, false)
	if p.config.access == nil {
		return ctx, nil
	}
	decision, err := p.operationDecision(ctx, actor)
	if err != nil {
		return nil, err
	}
	ctx = accesscheck.Bind(ctx, decision)
	return context.WithValue(ctx, operationAccessKey{}, p), nil
}

func (p *Panel) backgroundService() *operations.Service {
	ops := p.operations.Load()
	if ops != nil && ops.background != nil {
		return ops.background
	}
	return operations.Unavailable(p.checkRegistration(ops))
}

// OperationService exposes queued export, import and personal operation tracking for a panel.
type OperationService struct {
	panel *Panel
}

// Operations returns the background operation center methods for this panel.
func (p *Panel) Operations() OperationService { return OperationService{panel: p} }

// QueueExport validates and freezes one selection, preserving the resource's existing limits.
func (s OperationService) QueueExport(ctx context.Context, key string, req QueueExportRequest) (Operation, error) {
	return s.panel.backgroundService().QueueExport(ctx, key, req)
}

// OpenExport rechecks the complete ordered projection on the writer before releasing any bytes.
func (s OperationService) OpenExport(ctx context.Context, id string) (*ExportDownload, error) {
	return s.panel.backgroundService().OpenExport(ctx, id)
}

// QueueImportPreview stages a bounded input before accepting the command.
func (s OperationService) QueueImportPreview(
	ctx context.Context, key string, req QueueImportPreviewRequest,
) (Operation, error) {
	return s.panel.backgroundService().QueueImportPreview(ctx, key, req)
}

// ReadImportPreview returns a private sample without minting or extending a confirmation.
func (s OperationService) ReadImportPreview(ctx context.Context, id string) (OperationPreview, error) {
	return s.panel.backgroundService().ReadImportPreview(ctx, id)
}

// QueueImportApply never extends the original 15-minute write window. The worker
// validates the same token, file, mapping and plan inside the ordinary import path.
func (s OperationService) QueueImportApply(
	ctx context.Context, id string, req QueueImportApplyRequest,
) (Operation, error) {
	return s.panel.backgroundService().QueueImportApply(ctx, id, req)
}

// ReadImportReport reauthorizes the committed receipt without a write path.
func (s OperationService) ReadImportReport(ctx context.Context, id string) (ImportReport, error) {
	return s.panel.backgroundService().ReadImportReport(ctx, id)
}

// Read returns one safe status summary for the current owner and partition.
func (s OperationService) Read(ctx context.Context, id string) (Operation, error) {
	return s.panel.backgroundService().ReadOperation(ctx, id)
}

// MarkRead acknowledges only a terminal operation belonging to this caller.
func (s OperationService) MarkRead(ctx context.Context, id string) error {
	return s.panel.backgroundService().MarkOperationRead(ctx, id)
}

// Dismiss removes a terminal operation from its owner's history without
// deleting its result, idempotency record or audit data.
func (s OperationService) Dismiss(ctx context.Context, id string) error {
	return s.panel.backgroundService().DismissOperation(ctx, id)
}

// List returns metadata only, without loading encrypted commands or samples.
func (s OperationService) List(ctx context.Context, query OperationQuery) (OperationPage, error) {
	return s.panel.backgroundService().ListOperations(ctx, query)
}
