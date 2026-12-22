package operations

import (
	"context"
	"errors"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	mcpKind      = "mcp.update"
	mcpBatchSize = 100
)

// QueueMCP joins the proposal decision's transaction. No token, raw input
// or visible row data enters the Laravel job envelope.
func (p *Service) QueueMCP(ctx context.Context, proposal, key string, total int) (string, error) {
	if !p.host.CheckApp(ctx) || p.host.MCPBatch == nil || !db.InTransaction(ctx) || !accesscheck.AllowsMutation(ctx) || total <= 0 {
		return "", resource.ErrForbidden
	}
	owner, err := p.mcpOwner(ctx)
	if err != nil {
		return "", err
	}
	cmd := operationCommand{
		kind: mcpKind, resource: key, key: "mcp." + proposal, total: total,
		in: operationInput{MCPProposal: proposal},
	}
	saved, err := p.submit(ctx, owner, cmd)
	return saved.ID, err
}

func (p *Service) mcpOwner(ctx context.Context) (operationOwner, error) {
	actor, err := panelweb.VerifiedPrincipal(ctx)
	if err != nil {
		return operationOwner{}, err
	}
	owner := operationOwner{principal: actor}
	if p.cfg.Scope != nil {
		owner.partition, err = p.cfg.Scope.Current(ctx, actor)
		if err != nil || owner.partition == "" || !utf8.ValidString(owner.partition) {
			return operationOwner{}, resource.ErrForbidden
		}
		if partition, ok := panelstore.Partition(ctx); ok && partition != owner.partition {
			return operationOwner{}, resource.ErrForbidden
		}
	}
	owner.key = panel.OperationHash(panel.PreferenceKey(actor), owner.partition)
	return owner, nil
}

// MCPStatus is read-only and bound to the original employee, partition and
// command. It exposes neither the operation payload nor unrelated operations.
func (p *Service) MCPStatus(ctx context.Context, id, proposal, key string) (string, error) {
	if !p.host.CheckApp(ctx) || p.unavailable || p.host.MCPBatch == nil {
		return "", resource.ErrForbidden
	}
	owner, err := p.mcpOwner(ctx)
	if err != nil {
		return "", err
	}
	row, err := findOperation(ctx, owner, id)
	if err != nil {
		return "", err
	}
	if row.Kind != mcpKind || row.Resource != key || row.CommandKey != panel.OperationHash(owner.key, "", "mcp."+proposal) {
		return "", resource.ErrNotFound
	}
	op := row.summary(ctx)
	switch op.Status {
	case OperationReady:
		return "applied", nil
	case OperationFailed:
		if op.Code == "mcp_stopped" {
			return "stopped", nil
		}
		return OperationFailed, nil
	case OperationRunning, OperationQueued, OperationExpired:
		return op.Status, nil
	default:
		return "", resource.ErrNotFound
	}
}

// Claim one batch per queue delivery. A worker replacement never repeats a
// committed batch: the business rows and their cursor commit in one unit.
func (p *Service) runMCP(ctx context.Context, row operationRow) error {
	in, err := row.decode(ctx)
	if err != nil || in.MCPProposal == "" || p.host.MCPBatch == nil {
		return p.endMCP(ctx, row, "forbidden")
	}
	restored, err := p.restoreOperation(ctx, row, &in)
	if err != nil {
		return p.endMCP(ctx, row, "forbidden")
	}
	end := min(row.Processed+mcpBatchSize, row.Total)
	if row.Processed < 0 || end <= row.Processed || row.RowsCount != row.Processed {
		return p.endMCP(ctx, row, OperationFailed)
	}
	err = db.Transaction(restored, func(tx context.Context) error {
		if e := p.host.MCPBatch(tx, row.ID, in.MCPProposal, row.Resource, row.Processed, end, row.Total); e != nil {
			return e
		}
		changes := db.Values{opStatus: OperationQueued, opProcessed: end, opRowsCount: end, opNext: date.Now(tx).UnixMilli()}
		if end == row.Total {
			changes = p.mcpTerminal(tx, row.Total, end, "")
		}
		n, e := row.running(tx).WhereEq(opProcessed, row.Processed).Update(tx, changes)
		if e != nil {
			return e
		}
		if n != 1 {
			return errLostAttempt
		}
		return nil
	})
	if err == nil {
		if end < row.Total {
			_ = p.offerOperation(ctx, row)
		}
		return nil
	}
	if errors.Is(err, errLostAttempt) {
		return err
	}
	if errors.Is(err, laravelmodel.ErrProposalStale) {
		return p.endMCP(ctx, row, "mcp_stale")
	}
	if errors.Is(err, resource.ErrNotFound) {
		return p.endMCP(ctx, row, "forbidden")
	}
	if code := operationFailure(err); code != "" {
		return p.endMCP(ctx, row, code)
	}
	// Unknown commit: never overwrite a cursor that may already have advanced.
	// A lost connection leaves a recoverable running lease for maintenance.
	if row.Attempt-row.Processed/mcpBatchSize >= operationAttempts {
		return p.endMCP(ctx, row, OperationFailed)
	}
	_, err = row.running(ctx).Update(ctx, db.Values{
		opStatus: operationRetry,
		opNext:   date.Now(ctx).Add(operationLease - operationTimeout).UnixMilli(),
	})
	return err
}

func (p *Service) mcpTerminal(ctx context.Context, total, done int, code string) db.Values {
	now := date.Now(ctx)
	status := OperationReady
	if code != "" {
		status = OperationFailed
	}
	return db.Values{
		opStatus: status, opCode: code, opUnread: 1, opProcessed: done, opRowsCount: done, opSkipped: total - done,
		opExpiry: now.Add(p.cfg.Retention).UnixMilli(), opPurge: now.Add(max(operationHistory, p.cfg.Retention)).UnixMilli(),
	}
}

func (p *Service) endMCP(ctx context.Context, row operationRow, code string) error {
	_, err := row.running(ctx).WhereEq(opProcessed, row.Processed).Update(ctx, p.mcpTerminal(ctx, row.Total, row.Processed, code))
	return err
}

func (p *Service) stopMCP(r *web.Request) *web.Response {
	ctx, owner, err := p.operationActor(r.Context())
	if err != nil {
		return operationError(err)
	}
	id := r.PathValue("id")
	err = db.Transaction(ctx, func(tx context.Context) error {
		row, e := lookupOperation(tx, operationTable(tx).WhereEq("id", id).WhereEq(opOwner, owner.key).
			WhereEq(opKind, mcpKind).LockForUpdate())
		if e != nil {
			return e
		}
		if row.Status != OperationQueued && row.Status != OperationRunning && row.Status != operationRetry {
			return nil
		}
		_, e = operationTable(tx).WhereEq("id", row.ID).Update(tx, p.mcpTerminal(tx, row.Total, row.Processed, "mcp_stopped"))
		return e
	})
	if err != nil {
		return operationError(err)
	}
	return p.singleOperation(r)
}
