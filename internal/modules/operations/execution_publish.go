package operations

import (
	"context"
	"errors"
	"io/fs"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint/internal/importing"
)

func (row operationRow) expirationCode() string {
	if row.ExecVersion == executionV1 && row.Kind == applyKind {
		return appliedExpired
	}
	return OperationExpired
}

// A successful commit is independent of the lifetime of its private report.
// Probe storage outside the panel transaction, without reading source bytes.
// A transient metadata failure must not erase a report which can be read later.
func reportMissing(ctx context.Context, in operationInput) bool {
	disk, err := storedDisk(ctx, in.Object)
	if err != nil {
		return errors.Is(err, ErrOperationExpired)
	}
	size, err := disk.Size(ctx, operationPath(ctx, in.Object))
	return errors.Is(err, fs.ErrNotExist) || err == nil && size != in.Size
}

// A source may disappear after publication. Only invalidate a report on a
// definitive source failure after reauthorization. Never change the import
// outcome, renew retention or overwrite a concurrent expiry.
func (row operationRow) reportSourceError(ctx context.Context, in operationInput, cause error) error {
	if row.ExecVersion != executionV1 || row.Kind != applyKind {
		return cause
	}
	if !errors.Is(cause, ErrOperationExpired) && !errors.Is(cause, fs.ErrNotExist) &&
		!errors.Is(cause, storage.ErrTooLarge) && !errors.Is(cause, importing.ErrStale) {
		return cause
	}
	payload, err := in.sealNotice(ctx)
	if err != nil {
		return err
	}
	_, err = operationTable(ctx).WhereEq("id", row.ID).WhereEq(opOwner, row.Owner).
		WhereEq(opExecBinding, row.ExecBinding).WhereEq(opStatus, OperationReady).
		WhereEq(opCode, "").WhereGt(opExpiry, date.Now(ctx).UnixMilli()).
		Update(ctx, db.Values{opCode: appliedUnavailable, opPayload: payload})
	if err != nil {
		return err
	}
	return ErrOperationExpired
}

func (in *operationInput) sealNotice(ctx context.Context) (string, error) {
	minimal := operationInput{ID: in.ID, Actor: in.Actor, Partition: in.Partition, Scope: in.Scope}
	return minimal.seal(ctx)
}

func (p *Service) publishExecution(ctx context.Context, row operationRow, out importing.Outcome) error {
	if !out.Terminal() {
		return importing.ErrExecutionConflict
	}
	now := date.Now(ctx)
	in, decodeErr := row.decode(ctx)
	row.Status, row.Code = OperationFailed, out.Code
	row.Processed, row.RowsCount, row.Unread = 0, 0, 1
	expiry := now.Add(p.cfg.Retention)
	if out.State == importing.ExecutionCommitted {
		expiry = out.ExpiresAt
		row.Status, row.Code = OperationReady, ""
		row.Total, row.RowsCount, row.Processed = out.Total, out.Total, out.Total
		switch {
		case !now.Before(expiry):
			row.Status, row.Code = OperationExpired, appliedExpired
		case decodeErr == nil && reportMissing(ctx, in):
			row.Code = appliedUnavailable
		}
	}
	row.ExpiresAt = expiry.UnixMilli()
	row.PurgeAt = now.Add(max(operationHistory, expiry.Sub(now))).UnixMilli()
	// Record a durable pending acknowledgement with the terminal state. The
	// delivery worker restores current permissions before sending a notice.
	return db.Transaction(ctx, func(tx context.Context) error {
		n, err := row.running(tx).WhereEq(opExecBinding, row.ExecBinding).Update(tx, db.Values{
			opStatus: row.Status, opCode: row.Code, opProcessed: row.Processed, opUnread: 1, opTotal: row.Total,
			opRowsCount: row.RowsCount, opExpiry: row.ExpiresAt, opPurge: row.PurgeAt, opExecAck: now.UnixMilli(),
		})
		if err != nil {
			return err
		}
		if n != 1 {
			return errLostAttempt
		}
		if err = row.finishPrivateInput(tx, in, decodeErr); err != nil {
			return err
		}
		if decodeErr == nil && row.Status != OperationExpired {
			return p.enqueueNotice(tx, row.summary(tx))
		}
		return nil
	})
}

func (row *operationRow) finishPrivateInput(ctx context.Context, in operationInput, decodeErr error) error {
	if decodeErr == nil && in.Object != "" {
		err := holdObject(ctx, in.Object, time.UnixMilli(row.ExpiresAt))
		if err != nil && !errors.Is(err, ErrOperationExpired) {
			return err
		}
		if err != nil && row.Status == OperationReady {
			row.Code = appliedUnavailable
		}
	}
	if row.Status == OperationReady && row.Code == "" {
		return nil
	}
	payload := ""
	if decodeErr == nil && row.Status != OperationExpired {
		sealed, err := in.sealNotice(ctx)
		if err != nil {
			return err
		}
		payload = sealed
	}
	_, err := operationTable(ctx).WhereEq("id", row.ID).Update(ctx, db.Values{opPayload: payload, opCode: row.Code})
	return err
}

func (p *Service) acknowledgeExecution(ctx context.Context, row operationRow) error {
	writer, err := p.executionWriter(ctx, row)
	if err == nil {
		err = row.execution().Acknowledge(writer)
	}
	if err != nil {
		return err
	}
	_, err = operationTable(ctx).WhereEq("id", row.ID).WhereEq(opExecBinding, row.ExecBinding).
		WhereGt(opExecAck, 0).Update(ctx, db.Values{opExecAck: 0})
	return err
}

func (p *Service) retryAcknowledgements(ctx context.Context, now int64) error {
	rows, err := operationTable(ctx).WhereGt(opExecAck, 0).WhereLe(opExecAck, now).
		Select("id", "resource", opKind, opExecRef, opExecBinding, opExecStore, opExecVersion, opExecAck).
		OrderBy(opExecAck).OrderBy("id").Limit(100).Get[operationRow](ctx)
	if err != nil {
		return err
	}
	var result error
	for _, row := range rows {
		if err := p.acknowledgeExecution(ctx, row); err != nil {
			// Rotate unavailable stores out of the next bounded pass.
			_, retryErr := operationTable(ctx).WhereEq("id", row.ID).WhereEq(opExecAck, row.ExecAck).
				Update(ctx, db.Values{opExecAck: now + time.Minute.Milliseconds()})
			result = errors.Join(result, err, retryErr)
		}
	}
	return result
}
