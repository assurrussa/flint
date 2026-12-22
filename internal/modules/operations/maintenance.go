package operations

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
)

// The next handoff deadline is committed first. A crash at either side of
// Dispatch can cause another delivery, but only claimOperation can acquire work.
func (p *Service) offerOperation(ctx context.Context, row operationRow) error {
	now := date.Now(ctx)
	n, err := operationTable(ctx).WhereEq("id", row.ID).WhereEq(opStatus, OperationQueued).
		WhereLe(opNext, now.UnixMilli()).Update(ctx, db.Values{opNext: now.Add(2 * time.Minute).UnixMilli()})
	if err != nil || n != 1 {
		return err
	}
	return p.dispatchOperationJob(ctx, BackgroundJob{ID: row.ID})
}

func (p *Service) recoverOperations(ctx context.Context, now int64) error {
	var result error
	for _, status := range []string{OperationQueued, OperationRunning, operationRetry} {
		rows, err := operationTable(ctx).Select("id", opKind, opProcessed).WhereEq(opStatus, status).WhereLe(opNext, now).
			OrderBy(opNext).Limit(100).Get[operationRow](ctx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if status != OperationQueued {
				if row.Kind != mcpKind {
					row.Processed = 0
				}
				n, err := operationTable(ctx).WhereEq("id", row.ID).WhereEq(opStatus, status).WhereLe(opNext, now).
					Update(ctx, db.Values{opStatus: OperationQueued, opProcessed: row.Processed, opNext: now})
				if err != nil {
					return err
				}
				if n == 0 {
					continue
				}
			}
			if err := p.offerOperation(ctx, row); err != nil {
				result = errors.Join(result, err)
			}
		}
	}
	return result
}

func expireOperations(ctx context.Context, now int64) error {
	for _, status := range []string{OperationReady, OperationFailed} {
		expired := func() *db.Query {
			return operationTable(ctx).WhereEq(opStatus, status).WhereGt(opExpiry, 0).WhereLe(opExpiry, now)
		}
		rows, err := expired().Select("id", opExecVersion, opKind).OrderBy(opExpiry).Limit(100).Get[operationRow](ctx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			changes := db.Values{opPayload: "", opExpiry: 0}
			if status == OperationReady {
				changes = db.Values{opPayload: "", opStatus: OperationExpired, opCode: row.expirationCode()}
			}
			if _, err := expired().WhereEq("id", row.ID).Update(ctx, changes); err != nil {
				return err
			}
		}
	}
	rows, err := operationTable(ctx).Select("id").WhereEq(opExecAck, 0).WhereGt(opPurge, 0).WhereLe(opPurge, now).
		OrderBy(opPurge).Limit(100).Get[struct{ ID string }](ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if _, err := operationTable(ctx).WhereEq("id", row.ID).WhereEq(opExecAck, 0).WhereLe(opPurge, now).Delete(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (p *Service) maintainOperations(ctx context.Context) error {
	now := date.Now(ctx).UnixMilli()
	return errors.Join(p.recoverOperations(ctx, now), expireOperations(ctx, now), cleanupObjects(ctx, now),
		p.pruneImportReceipts(ctx), p.retryAcknowledgements(ctx, now), p.dispatchNotices(ctx))
}

func (p *Service) pruneImportReceipts(ctx context.Context) error {
	// All writable imports on a pool share one prefixed receipt table.
	seen := make(map[*sql.DB]bool)
	pruned := make(map[*sql.DB]bool)
	var errs []error
	for _, model := range p.resources {
		imp, ok := model.(laravelmodel.Importable)
		if !ok || !imp.CanApplyImport() {
			continue
		}
		writer := ctx
		if conn := imp.ImportConnection(); conn != nil {
			writer = conn.Within(ctx).Context(ctx)
		}
		pool := db.From(writer).Pool()
		if !pruned[pool] && separateImport(ctx, imp) && imp.CanQueueImport() {
			pruned[pool] = true
			if err := importing.PruneExecutions(writer); err != nil {
				errs = append(errs, err)
			}
		}
		if !seen[pool] {
			seen[pool] = true
			if err := importing.PruneReceipts(db.Writer(writer)); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}
