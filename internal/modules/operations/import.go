package operations

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"time"

	"go.laravel.com/date"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
)

// QueueImportPreviewRequest either supplies a fresh file or maps a previous preview's private source.
type QueueImportPreviewRequest struct {
	IdempotencyKey string
	Request        importing.Request
	PreviewID      string
}

// QueueImportApplyRequest records explicit acceptance of one immutable preview.
type QueueImportApplyRequest struct {
	IdempotencyKey string
	Confirmed      bool
}

type ImportPreview = importing.Preview

// OperationPreview keeps the confirmation proof on the server.
type OperationPreview struct {
	ImportPreview
	CanApply      bool       `json:"canApply"`
	ConfirmBefore *time.Time `json:"confirmBefore,omitempty"`
}

// QueueImportPreview stages a bounded input before accepting the command.
func (p *Service) QueueImportPreview(ctx context.Context, key string, req QueueImportPreviewRequest) (Operation, error) {
	return p.queuePreview(ctx, key, req, false)
}

func (p *Service) queuePreview(ctx context.Context, key string, req QueueImportPreviewRequest, browser bool) (Operation, error) {
	if !validCommandKey(req.IdempotencyKey) {
		return Operation{}, resource.ErrInvalidQuery
	}
	ctx, owner, err := p.operationActor(ctx)
	if err != nil {
		return Operation{}, err
	}
	source := req.Request
	c := operationCommand{
		key: req.IdempotencyKey, kind: previewKind, resource: key, parent: req.PreviewID, total: -1,
		in: operationInput{Mapping: source.Mapping, Browser: browser},
	}
	if c.parent != "" {
		if !browser && key == "" {
			return Operation{}, panel.ErrOperationUnavailable
		}
		return p.remapPreview(ctx, owner, c, source)
	}
	imp, ok := p.resources[key].(laravelmodel.Importable)
	if !ok || !imp.CanQueueImport() {
		return Operation{}, panel.ErrOperationUnavailable
	}
	if _, err := imp.PrepareImport(ctx); err != nil {
		return Operation{}, err
	}
	if source.Reader == nil || source.Size <= 0 || !slices.Contains(imp.ImportFormats(), source.Format) {
		return Operation{}, importing.ErrInvalid
	}
	if source.Size > imp.ImportMaxBytes() {
		return Operation{}, importing.ErrLimit
	}
	c.in.Export.Format, c.format = source.Format, string(source.Format)
	return p.stagePreview(ctx, owner, c, source)
}

func (p *Service) remapPreview(
	ctx context.Context, owner operationOwner, c operationCommand, source importing.Request,
) (Operation, error) {
	if source.Reader != nil || source.Size != 0 || source.Format != "" {
		return Operation{}, importing.ErrInvalid
	}
	if op, found, err := p.repeatChild(ctx, owner, c); found || err != nil {
		return op, err
	}
	_, parent, previous, err := p.ownedResult(ctx, owner, c.parent, previewKind)
	if err != nil {
		return Operation{}, err
	}
	if (c.resource != "" && parent.Resource != c.resource) || parent.Owner != owner.key {
		return Operation{}, resource.ErrNotFound
	}
	c.resource = parent.Resource
	c.in.Export.Format, c.format = previous.Export.Format, parent.Format
	c.in.Object, c.in.Size, c.in.Checksum = previous.Object, previous.Size, previous.Checksum
	return p.submit(ctx, owner, c)
}

func (p *Service) repeatChild(ctx context.Context, owner operationOwner, c operationCommand) (Operation, bool, error) {
	if c.parent == "" {
		return Operation{}, false, resource.ErrNotFound
	}
	q := operationTable(ctx).WhereEq(opOwner, owner.key).WhereEq(opCommand, panel.OperationHash(owner.key, "", c.key))
	prev, err := lookupOperation(ctx, q)
	if errors.Is(err, resource.ErrNotFound) {
		return Operation{}, false, nil
	}
	if err != nil {
		return Operation{}, false, err
	}
	// The remap URL identifies the parent only. Its summary can be purged
	// before the command, so recover the resource from the owner's retry.
	if c.kind == previewKind && c.resource == "" {
		c.resource = prev.Resource
	}
	digest, err := c.digest()
	if err != nil || prev.Digest != digest {
		return Operation{}, false, ErrOperationConflict
	}
	model, err := p.operationModel(ctx, prev, &operationInput{})
	if err != nil {
		return Operation{}, false, err
	}
	if c.kind == applyKind {
		imp, ok := model.(laravelmodel.Importable)
		if !ok {
			return Operation{}, false, panel.ErrOperationUnavailable
		}
		if _, err := imp.PrepareImportApply(ctx); err != nil {
			return Operation{}, false, err
		}
	}
	return prev.summary(ctx), true, nil
}

func (p *Service) stagePreview(
	ctx context.Context, owner operationOwner, c operationCommand, source importing.Request,
) (Operation, error) {
	// Compare retries before allocating more private storage.
	hash := sha256.New()
	if _, err := io.CopyN(hash, io.NewSectionReader(source.Reader, 0, source.Size), source.Size); err != nil {
		return Operation{}, importing.ErrInvalid
	}
	checksum := hex.EncodeToString(hash.Sum(nil))
	c.in.Checksum = checksum
	row, err := c.prepare(ctx, owner)
	if err != nil {
		return Operation{}, err
	}
	previous, err := lookupOperation(ctx, operationTable(ctx).WhereEq(opCommand, row.CommandKey))
	if err == nil {
		if previous.Digest != row.Digest {
			return Operation{}, ErrOperationConflict
		}
		return previous.summary(ctx), nil
	}
	if !errors.Is(err, resource.ErrNotFound) {
		return Operation{}, err
	}
	if err := p.stageObject(ctx, &c.in, io.NewSectionReader(source.Reader, 0, source.Size), source.Size); err != nil {
		return Operation{}, err
	}
	if c.in.Checksum != checksum {
		return Operation{}, importing.ErrInvalid
	}
	return p.submit(ctx, owner, c)
}

// ReadImportPreview returns a private sample without minting or extending a confirmation.
func (p *Service) ReadImportPreview(ctx context.Context, id string) (OperationPreview, error) {
	ctx, row, in, err := p.readResult(ctx, id, previewKind)
	if err != nil {
		return OperationPreview{}, err
	}
	if in.Preview == nil {
		return OperationPreview{}, panel.ErrOperationUnavailable
	}
	out := OperationPreview{ImportPreview: *in.Preview}
	if imp, ok := p.resources[row.Resource].(laravelmodel.Importable); ok &&
		in.Confirmation != "" && row.Successor == "" && imp.CanApplyImport() {
		deadline := importing.ConfirmationExpires(in.Confirmation)
		out.CanApply = date.Now(ctx).Before(deadline)
		out.ConfirmBefore = &deadline
	}
	return out, nil
}

// QueueImportApply never extends the original 15-minute write window. The worker
// validates the same token, file, mapping and plan inside the ordinary import path.
func (p *Service) QueueImportApply(ctx context.Context, id string, req QueueImportApplyRequest) (Operation, error) {
	return p.queueImportApply(ctx, id, req, false)
}

func (p *Service) queueImportApply(
	ctx context.Context, id string, req QueueImportApplyRequest, browser bool,
) (Operation, error) {
	if !req.Confirmed || !validCommandKey(req.IdempotencyKey) {
		return Operation{}, importing.ErrInvalid
	}
	ctx, owner, err := p.operationActor(ctx)
	if err != nil {
		return Operation{}, err
	}
	c := operationCommand{key: req.IdempotencyKey, kind: applyKind, parent: id}
	if op, found, err := p.repeatChild(ctx, owner, c); found || err != nil {
		return op, err
	}
	_, row, in, err := p.ownedResult(ctx, owner, id, previewKind)
	if err != nil {
		return Operation{}, err
	}
	imp, ok := p.resources[row.Resource].(laravelmodel.Importable)
	if !ok {
		return Operation{}, panel.ErrOperationUnavailable
	}
	if _, err := imp.PrepareImportApply(ctx); err != nil {
		return Operation{}, err
	}
	if in.Preview == nil || in.Confirmation == "" {
		return Operation{}, importing.ErrStale
	}
	if row.Successor == "" && !date.Now(ctx).Before(importing.ConfirmationExpires(in.Confirmation)) {
		return Operation{}, importing.ErrStale
	}
	c.total = in.Preview.Total
	in.Preview = nil
	in.Browser = browser
	c.resource, c.format, c.in = row.Resource, row.Format, in
	return p.submit(ctx, owner, c)
}

// ReadImportReport reauthorizes the committed receipt without a write path.
func (p *Service) ReadImportReport(ctx context.Context, id string) (importing.Report, error) {
	ctx, row, in, err := p.readResult(ctx, id, applyKind)
	if err != nil {
		return importing.Report{}, err
	}
	req, err := p.readSource(ctx, row, &in)
	if err != nil {
		return importing.Report{}, row.reportSourceError(ctx, in, err)
	}
	imp, ok := p.resources[row.Resource].(laravelmodel.Importable)
	if !ok {
		return importing.Report{}, panel.ErrOperationUnavailable
	}
	return imp.ReadImportReport(importing.WithScope(ctx, in.Partition),
		importing.ApplyRequest{Request: req, Confirmation: in.Confirmation})
}
