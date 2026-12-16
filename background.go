package flint

import (
	"context"
	"errors"

	"go.laravel.com/config"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/modules/operations"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

type (
	OperationScope            = panel.OperationScope
	OperationsConfig          = operations.Config
	Operation                 = operations.Operation
	OperationQuery            = operations.OperationQuery
	OperationPage             = operations.OperationPage
	QueueExportRequest        = operations.QueueExportRequest
	ExportDownload            = operations.ExportDownload
	QueueImportPreviewRequest = operations.QueueImportPreviewRequest
	QueueImportApplyRequest   = operations.QueueImportApplyRequest
	OperationPreview          = operations.OperationPreview
	OperationNotice           = operations.OperationNotice
	BackgroundJob             = operations.BackgroundJob
	OperationNoticeJob        = operations.OperationNoticeJob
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
		CheckApp:       func(ctx context.Context) bool { return p.operations.Load() == ops && ops.app == config.From(ctx) },
		Prefix:         func() string { return ops.prefix },
		URL:            p.URL,
		HasAuthPolicy:  p.transportIndependentAuth,
		AuthorizeActor: p.authorizeOperationActor,
		WithJournal:    p.withJournal,
	}
	if n := p.config.notifications; n != nil {
		host.HasNotificationKind = n.HasKind
		host.ResolveNotification = p.ResolveNotification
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

func (p *Panel) backgroundService(ctx context.Context) *operations.Service {
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return operations.Unavailable(ErrPanelNotRegistered)
	}
	if ops.background == nil {
		return operations.Unavailable(ErrOperationUnavailable)
	}
	return ops.background
}

// QueueExport validates and freezes one selection, preserving the resource's existing limits.
func (p *Panel) QueueExport(ctx context.Context, key string, req QueueExportRequest) (Operation, error) {
	return p.backgroundService(ctx).QueueExport(ctx, key, req)
}

// OpenExport rechecks the complete ordered projection on the writer before releasing any bytes.
func (p *Panel) OpenExport(ctx context.Context, id string) (*ExportDownload, error) {
	return p.backgroundService(ctx).OpenExport(ctx, id)
}

// QueueImportPreview stages a bounded input before accepting the command.
func (p *Panel) QueueImportPreview(ctx context.Context, key string, req QueueImportPreviewRequest) (Operation, error) {
	return p.backgroundService(ctx).QueueImportPreview(ctx, key, req)
}

// ReadImportPreview returns a private sample without minting or extending a confirmation.
func (p *Panel) ReadImportPreview(ctx context.Context, id string) (OperationPreview, error) {
	return p.backgroundService(ctx).ReadImportPreview(ctx, id)
}

// QueueImportApply never extends the original 15-minute write window. The worker
// validates the same token, file, mapping and plan inside the ordinary import path.
func (p *Panel) QueueImportApply(ctx context.Context, id string, req QueueImportApplyRequest) (Operation, error) {
	return p.backgroundService(ctx).QueueImportApply(ctx, id, req)
}

// ReadImportReport reauthorizes the committed receipt without a write path.
func (p *Panel) ReadImportReport(ctx context.Context, id string) (ImportReport, error) {
	return p.backgroundService(ctx).ReadImportReport(ctx, id)
}

// ReadOperation returns one safe status summary for the current owner and partition.
func (p *Panel) ReadOperation(ctx context.Context, id string) (Operation, error) {
	return p.backgroundService(ctx).ReadOperation(ctx, id)
}

// MarkOperationRead acknowledges only a terminal operation belonging to this caller.
func (p *Panel) MarkOperationRead(ctx context.Context, id string) error {
	return p.backgroundService(ctx).MarkOperationRead(ctx, id)
}

// DismissOperation removes a terminal operation from its owner's history without
// deleting its result, idempotency record or audit data.
func (p *Panel) DismissOperation(ctx context.Context, id string) error {
	return p.backgroundService(ctx).DismissOperation(ctx, id)
}

// ListOperations returns metadata only, without loading encrypted commands or samples.
func (p *Panel) ListOperations(ctx context.Context, query OperationQuery) (OperationPage, error) {
	return p.backgroundService(ctx).ListOperations(ctx, query)
}
