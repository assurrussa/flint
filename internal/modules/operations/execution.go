package operations

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
)

const (
	executionV1        = 1
	reconciling        = "reconciling"
	appliedExpired     = "applied_report_expired"
	appliedUnavailable = "applied_report_unavailable"
)

func separateImport(ctx context.Context, imp laravelmodel.Importable) bool {
	conn := imp.ImportConnection()
	return conn != nil && conn.Pool() != db.From(ctx).Pool()
}

// Resolve the same writer that signed the preview before reserving its only
// successor. A configuration change must never move a command to another store.
func (p *Service) bindExecution(ctx context.Context, row *operationRow, in *operationInput) error {
	if row.Kind != applyKind {
		return nil
	}
	imp, ok := p.resources[row.Resource].(laravelmodel.Importable)
	if !ok || separateImport(ctx, imp) != in.Separate {
		return importing.ErrStale
	}
	conn := imp.ImportConnection()
	if conn == nil {
		if in.ImportStore != "" {
			return importing.ErrStale
		}
		return nil
	}
	writer := conn.Writer().Context(ctx)
	tag, err := importing.StoreTag(writer)
	if err != nil {
		return err
	}
	if tag != in.ImportStore {
		return importing.ErrStale
	}
	if !in.Separate {
		return nil
	}
	if importing.MissingExecutionSchema(writer) != "" {
		return panel.ErrOperationUnavailable
	}
	link, err := importing.NewExecution(ctx, in.Confirmation, tag, row.ID, row.Resource, row.Owner, in.Partition, row.Digest)
	if err != nil {
		return err
	}
	row.ExecVersion, row.ExecRef, row.ExecStore, row.ExecBinding = executionV1, link.Ref, link.Store, link.Binding
	row.ExecDeadline = importing.ConfirmationExpires(in.Confirmation).Unix()
	return nil
}

func (row operationRow) execution() importing.Execution {
	return importing.Execution{Ref: row.ExecRef, Binding: row.ExecBinding, Store: row.ExecStore}
}

func (p *Service) executionWriter(ctx context.Context, row operationRow) (context.Context, error) {
	imp, ok := p.resources[row.Resource].(laravelmodel.Importable)
	if row.ExecVersion != executionV1 || row.Kind != applyKind || !ok || !separateImport(ctx, imp) {
		return nil, importing.ErrExecutionConflict
	}
	return imp.ImportConnection().Writer().Context(ctx), nil
}

// Resolve technical outcomes before inspecting private input. An expired
// preview, a missing key or revoked permissions cannot undo a committed write.
func (p *Service) runExecution(ctx context.Context, row operationRow) error {
	writer, err := p.executionWriter(ctx, row)
	if err != nil {
		return row.reconcile(ctx)
	}
	link := row.execution()
	outcome, err := link.Open(writer, row.Attempt, time.Unix(row.ExecDeadline, 0))
	if err != nil {
		return row.reconcile(ctx)
	}
	if !outcome.Terminal() {
		outcome, err = p.applyExecution(ctx, writer, row)
		if errors.Is(err, errLostAttempt) {
			return err
		}
		if err != nil {
			return row.reconcile(ctx)
		}
	}
	if err := p.publishExecution(ctx, row, outcome); err != nil {
		if errors.Is(err, errLostAttempt) {
			return err
		}
		return row.reconcile(ctx)
	}
	// Publication already committed. Maintenance will retry a lost acknowledgement.
	_ = p.acknowledgeExecution(ctx, row)
	return nil
}

// An unknown commit must be resolved through the same serialized outcome as
// the write. Closing an exhausted command returns an earlier winner if any.
func (p *Service) applyExecution(ctx, writer context.Context, row operationRow) (importing.Outcome, error) {
	link := row.execution()
	if row.ExecWrites >= operationAttempts {
		return link.Close(writer, row.Attempt, OperationFailed)
	}
	n, err := row.running(ctx).WhereEq(opExecWrites, row.ExecWrites).Update(ctx, db.Values{opExecWrites: row.ExecWrites + 1})
	if err != nil {
		return importing.Outcome{}, err
	}
	if n != 1 {
		return importing.Outcome{}, errLostAttempt
	}
	run := &operationRun{row: row}
	if err = run.writeExecution(ctx, p); err == nil {
		return link.Open(writer, row.Attempt, time.Unix(row.ExecDeadline, 0))
	}
	if errors.Is(err, importing.ErrExecutionConflict) {
		return importing.Outcome{}, err
	}
	code := operationFailure(err)
	if code == "" && row.ExecWrites+1 < operationAttempts {
		return importing.Outcome{}, err
	}
	if code == "" {
		code = OperationFailed
	}
	return link.Close(writer, row.Attempt, code)
}

func (run *operationRun) writeExecution(ctx context.Context, p *Service) error {
	in, err := run.row.decode(ctx)
	if err != nil {
		return err
	}
	run.in = in
	actor, err := p.restoreOperation(ctx, run.row, &run.in)
	if err != nil {
		return err
	}
	run.model, err = p.operationModel(actor, run.row, &run.in)
	if err != nil {
		return err
	}
	stop := run.observe(ctx)
	defer stop()
	return run.processImport(actor, p)
}

func (row operationRow) reconcile(ctx context.Context) error {
	delay := time.Duration(1<<min(row.Attempt-1, 4)) * time.Minute
	changes := db.Values{
		opStatus: operationRetry, opCode: reconciling, opNext: date.Now(ctx).Add(delay).UnixMilli(),
	}
	// Only the technical link is needed after the source retention window.
	if !date.Now(ctx).Before(time.UnixMilli(row.CreatedAt).Add(operationHistory)) {
		changes[opPayload] = ""
	}
	_, err := row.running(ctx).Update(ctx, changes)
	return err
}
