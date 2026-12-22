package operations

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/queue"

	"github.com/assurrussa/flint/internal/exporting"
	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

const (
	operationAttempts = 3
	operationTimeout  = 10 * time.Minute
	operationLease    = operationTimeout + time.Minute
	// Only maintenance can make a delayed retry claimable again. The public
	// status stays queued while earlier copies of the job drain harmlessly.
	operationRetry = "retry"
)

// BackgroundJob contains only the operation identifier. The durable command,
// owner and granted scope are recovered on the application writer.
type BackgroundJob struct {
	ID string `json:"id"`
}

func (BackgroundJob) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: operationTimeout}
}

// JobName preserves jobs queued before the module moved out of flint.
func (BackgroundJob) JobName() string { return "github.com/assurrussa/flint.BackgroundJob" }

func (job BackgroundJob) Handle(ctx context.Context) error {
	p, err := workerService(ctx)
	if err != nil {
		return err
	}
	ctx = p.backgroundContext(ctx)
	row, err := claimOperation(ctx, job.ID)
	if err != nil || row.ID == "" {
		return err
	}
	err = p.runOperation(ctx, row)
	if errors.Is(err, errLostAttempt) {
		return nil
	}
	if err != nil {
		return errors.New("flint: operation finalization deferred")
	}
	return p.dispatchNotices(ctx)
}

func claimOperation(ctx context.Context, id string) (operationRow, error) {
	row, err := lookupOperation(ctx, operationTable(ctx).WhereEq("id", id))
	if errors.Is(err, resource.ErrNotFound) {
		return operationRow{}, nil
	}
	if err != nil || row.Status != OperationQueued {
		return operationRow{}, err
	}
	if row.Kind != mcpKind {
		row.Processed = 0
	}
	row.NextAt = date.Now(ctx).Add(operationLease).UnixMilli()
	n, err := operationTable(ctx).WhereEq("id", id).WhereEq(opStatus, OperationQueued).WhereEq(opAttempt, row.Attempt).
		Update(ctx, db.Values{opStatus: OperationRunning, opAttempt: row.Attempt + 1, opProcessed: row.Processed, opNext: row.NextAt})
	if err != nil || n == 0 {
		return operationRow{}, err
	}
	row.Attempt++
	row.Status = OperationRunning
	return row, nil
}

func (row operationRow) running(ctx context.Context) *db.Query {
	return operationTable(ctx).WhereEq("id", row.ID).WhereEq(opStatus, OperationRunning).
		WhereEq(opAttempt, row.Attempt).WhereGt(opNext, date.Now(ctx).UnixMilli())
}

type operationRun struct {
	row      operationRow
	in       operationInput
	model    laravelmodel.Compiled
	progress atomic.Int64
}

func (p *Service) runOperation(ctx context.Context, row operationRow) error {
	if row.Kind == mcpKind {
		return p.runMCP(ctx, row)
	}
	if row.ExecVersion != 0 {
		return p.runExecution(ctx, row)
	}
	run := &operationRun{row: row}
	in, err := row.decode(ctx)
	if err != nil {
		return run.deferOrFail(ctx, p, err)
	}
	run.in = in
	actorCtx, err := p.restoreOperation(ctx, row, &run.in)
	if err != nil {
		return run.deferOrFail(p.host.WithJournal(ctx, in.Actor, in.Browser), p, err)
	}
	run.model, err = p.operationModel(actorCtx, row, &run.in)
	if err == nil && row.Attempt > operationAttempts {
		err = errors.New("flint: operation retry limit")
	}
	if err == nil {
		stop := run.observe(ctx)
		defer stop()
		if row.Kind == exportKind {
			err = run.export(actorCtx, p)
		} else {
			err = run.processImport(actorCtx, p)
		}
	}
	if err == nil || errors.Is(err, errLostAttempt) {
		return err
	}
	return run.deferOrFail(actorCtx, p, err)
}

// Never query on a cursor or import transaction. A saturated one-connection
// pool may miss progress updates, but the final result is still authoritative.
func (run *operationRun) observe(ctx context.Context) func() {
	watch, cancel := context.WithCancel(ctx)
	row := run.row
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-watch.Done():
				return
			case <-ticker.C:
				flush, release := context.WithTimeout(watch, 500*time.Millisecond)
				_, _ = row.running(flush).Update(flush, db.Values{
					opProcessed: run.progress.Load(), opNext: date.Now(flush).Add(operationLease).UnixMilli(),
				})
				release()
			}
		}
	}()
	return func() { cancel(); <-done }
}

func (run *operationRun) count(n int) { run.progress.Store(int64(n)) }

func (run *operationRun) export(ctx context.Context, p *Service) error {
	exp, ok := run.model.(laravelmodel.Exportable)
	if !ok {
		return panel.ErrOperationUnavailable
	}
	in := &run.in
	file, fingerprint, err := exporting.Generate(ctx, exp, in.Export, in.Scope, run.count)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	if err := p.stageObject(ctx, in, file, file.Size); err != nil {
		return err
	}
	in.Name, in.ContentType, in.Fingerprint = file.Name, file.ContentType, fingerprint
	run.row.RowsCount, run.row.Skipped = file.Rows, file.Skipped
	if run.row.Total < 0 {
		run.row.Total = file.Rows
	}
	run.count(file.Rows)
	return run.publish(ctx, p)
}

func (run *operationRun) processImport(ctx context.Context, p *Service) error {
	imp, ok := run.model.(laravelmodel.Importable)
	if !ok {
		return panel.ErrOperationUnavailable
	}
	ctx = importing.WithProgress(importing.WithScope(ctx, run.in.Partition), run.count)
	req, err := p.readSource(ctx, run.row, &run.in)
	if err != nil {
		return err
	}
	if run.row.Kind == applyKind {
		return run.applyImport(ctx, p, imp, req)
	}
	run.in.Separate = separateImport(ctx, imp)
	ctx = importing.WithStoreObserver(ctx, func(tag string) { run.in.ImportStore = tag })
	preview, err := imp.PrepareImport(ctx)
	if err != nil {
		return err
	}
	result, err := preview(req)
	if err != nil {
		return err
	}
	run.in.Confirmation, result.Confirmation = result.Confirmation, ""
	run.in.Preview = &result
	run.in.Mapping = result.Mapping
	run.row.Total, run.row.RowsCount = result.Total, result.Total
	run.count(result.Total)
	return run.publish(ctx, p)
}

func (run *operationRun) publish(ctx context.Context, p *Service) error {
	fresh, err := p.restoreOperation(ctx, run.row, &run.in)
	if err != nil {
		return err
	}
	if _, err := p.operationModel(fresh, run.row, &run.in); err != nil {
		return err
	}
	return db.Transaction(fresh, func(tx context.Context) error { return run.complete(tx, p, nil) })
}

func operationFailure(err error) string {
	switch {
	case errors.Is(err, exporting.ErrSelectionEmpty):
		return "selection_empty"
	case errors.Is(err, laravelmodel.ErrExportLimit):
		return "export_limit"
	case errors.Is(err, importing.ErrLimit):
		return importing.FailureLimit
	case errors.Is(err, importing.ErrStale):
		return importing.FailureStale
	case errors.Is(err, importing.ErrInvalid):
		return importing.FailureInvalid
	case errors.Is(err, resource.ErrForbidden), errors.Is(err, rbac.ErrDenied), errors.Is(err, panel.ErrOperationUnavailable):
		return "forbidden"
	case errors.Is(err, resource.ErrInvalidQuery), errors.Is(err, ErrOperationExpired):
		return OperationFailed
	default:
		return ""
	}
}

func (run *operationRun) deferOrFail(ctx context.Context, p *Service, cause error) error {
	if run.row.Attempt < operationAttempts && operationFailure(cause) == "" {
		_, err := run.row.running(ctx).Update(ctx, db.Values{
			opStatus: operationRetry, opProcessed: 0, opNext: date.Now(ctx).Add(time.Minute).UnixMilli(),
		})
		return err
	}
	return db.Transaction(ctx, func(tx context.Context) error { return run.complete(tx, p, cause) })
}

func (run *operationRun) complete(ctx context.Context, p *Service, cause error) error {
	row := run.row
	in := run.in
	now := date.Now(ctx)
	lifetime := p.cfg.Retention
	if row.Kind == applyKind && cause == nil {
		lifetime = time.UnixMilli(row.ExpiresAt).Sub(now)
	}
	row.Status = OperationReady
	if cause != nil {
		row.Status, row.Code = OperationFailed, operationFailure(cause)
		row.RowsCount = 0
		if row.Code == "" {
			row.Code = OperationFailed
		}
		in = operationInput{ID: row.ID, Actor: in.Actor, Partition: in.Partition, Scope: in.Scope}
		if errors.Is(cause, exporting.ErrSelectionEmpty) {
			row.Skipped = len(run.in.Export.RecordIDs)
		}
	}
	row.Processed, row.Unread = int(run.progress.Load()), 1
	row.ExpiresAt = now.Add(lifetime).UnixMilli()
	row.PurgeAt = now.Add(max(operationHistory, lifetime)).UnixMilli()
	payload, err := in.seal(ctx)
	if err != nil {
		return err
	}
	n, err := row.running(ctx).Update(ctx, db.Values{
		opStatus: row.Status, opCode: row.Code, opUnread: 1, opPayload: payload,
		opProcessed: row.Processed, opTotal: row.Total, opRowsCount: row.RowsCount, opSkipped: row.Skipped,
		opExpiry: row.ExpiresAt, opPurge: row.PurgeAt,
	})
	if err != nil {
		return err
	}
	if n != 1 {
		return errLostAttempt
	}
	if run.in.Object != "" {
		err := holdObject(ctx, run.in.Object, now.Add(lifetime))
		if err != nil && (cause == nil || !errors.Is(err, ErrOperationExpired)) {
			return err
		}
	}
	if row.Kind == exportKind {
		if exp, ok := p.resources[row.Resource].(laravelmodel.Exportable); ok && run.in.Actor.Valid() {
			if err := exporting.LogOutcome(ctx, exp, run.in.Scope, run.in.Export, row.RowsCount, row.Skipped, cause); err != nil {
				return err
			}
		}
	}
	return p.enqueueNotice(ctx, row.summary(ctx))
}

func (run *operationRun) applyImport(ctx context.Context, p *Service, imp laravelmodel.Importable, req importing.Request) error {
	switch {
	case separateImport(ctx, imp):
		if run.row.ExecVersion != executionV1 || !run.in.Separate {
			return importing.ErrExecutionConflict
		}
		ctx = importing.WithExecution(ctx, run.row.execution(), run.row.Attempt)
	case run.row.ExecVersion != 0:
		return importing.ErrExecutionConflict
	default:
		ctx = importing.WithCompletion(ctx, func(tx context.Context, report importing.Report, expires time.Time) error {
			run.row.Total, run.row.RowsCount = report.Total, report.Total
			run.row.ExpiresAt = expires.UnixMilli()
			run.count(report.Total)
			return run.complete(tx, p, nil)
		})
	}
	apply, err := imp.PrepareImportApply(ctx)
	if err != nil {
		return err
	}
	_, err = apply(importing.ApplyRequest{Request: req, Confirmation: run.in.Confirmation})
	return err
}
