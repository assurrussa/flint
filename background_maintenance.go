package flint

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
)

// The next handoff deadline is committed first. A crash at either side of
// Dispatch can cause another delivery, but only claimOperation can acquire work.
func (p *Panel) offerOperation(ctx context.Context, row operationRow) error {
	now := date.Now(ctx)
	n, err := operationTable(ctx).WhereEq("id", row.ID).WhereEq(opStatus, OperationQueued).
		WhereLe(opNext, now.UnixMilli()).Update(ctx, db.Values{opNext: now.Add(2 * time.Minute).UnixMilli()})
	if err != nil || n != 1 {
		return err
	}
	return p.dispatchOperationJob(ctx, BackgroundJob{ID: row.ID})
}

func (p *Panel) recoverOperations(ctx context.Context, now int64) error {
	var result error
	for _, status := range []string{OperationQueued, OperationRunning, operationRetry} {
		rows, err := operationTable(ctx).Select("id").WhereEq(opStatus, status).WhereLe(opNext, now).
			OrderBy(opNext).Limit(100).Get[operationRow](ctx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if status != OperationQueued {
				n, err := operationTable(ctx).WhereEq("id", row.ID).WhereEq(opStatus, status).WhereLe(opNext, now).
					Update(ctx, db.Values{opStatus: OperationQueued, opProcessed: 0, opNext: now})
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
		rows, err := expired().Select("id").OrderBy(opExpiry).Limit(100).Get[struct{ ID string }](ctx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			changes := db.Values{opPayload: "", opExpiry: 0}
			if status == OperationReady {
				changes = db.Values{opPayload: "", opStatus: OperationExpired, opCode: OperationExpired}
			}
			if _, err := expired().WhereEq("id", row.ID).Update(ctx, changes); err != nil {
				return err
			}
		}
	}
	rows, err := operationTable(ctx).Select("id").WhereGt(opPurge, 0).WhereLe(opPurge, now).
		OrderBy(opPurge).Limit(100).Get[struct{ ID string }](ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if _, err := operationTable(ctx).WhereEq("id", row.ID).WhereLe(opPurge, now).Delete(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (p *Panel) maintainOperations(ctx context.Context) error {
	now := date.Now(ctx).UnixMilli()
	return errors.Join(p.recoverOperations(ctx, now), expireOperations(ctx, now), cleanupObjects(ctx, now),
		p.pruneImportReceipts(ctx), p.dispatchNotices(ctx))
}

func (p *Panel) pruneImportReceipts(ctx context.Context) error {
	// CRUD installs the shared receipt table only for a writable import.
	for _, model := range p.operations.Load().resources {
		if imp, ok := model.(laravelmodel.Importable); ok && imp.CanApplyImport() {
			return importing.PruneReceipts(ctx)
		}
	}
	return nil
}
