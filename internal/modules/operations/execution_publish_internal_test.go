package operations

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/importing"
)

func pendingExecution(t *testing.T) (context.Context, operationRow) {
	t.Helper()
	ctx, _ := cleanupFixture(t)
	if err := operationExecutionMigration().Run(ctx); err != nil {
		t.Fatal(err)
	}
	id := operationID(ctx)
	if err := operationTable(ctx).Insert(ctx, db.Values{
		"id": id, opOwner: "owner", opCommand: "command", "digest": "digest", opKind: applyKind, "format": "csv",
		"resource": "catalog", opStatus: OperationQueued, opPayload: "lost-key", opTotal: 3,
		"created_at": date.Now(ctx).UnixMilli(), opNext: 0,
		opExecVersion: executionV1, opExecBinding: "expected", opAttempt: 10,
	}); err != nil {
		t.Fatal(err)
	}
	row, err := claimOperation(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return ctx, row
}

func TestPublishExecutionAfterLostInput(t *testing.T) {
	ctx, row := pendingExecution(t)
	service := Service{}
	now := date.Now(ctx)
	outcome := importing.Outcome{State: importing.ExecutionCommitted, Total: 3, ExpiresAt: now.Add(time.Hour)}
	old := row
	old.Attempt--
	if err := service.publishExecution(ctx, old, outcome); !errors.Is(err, errLostAttempt) {
		t.Fatal("lost lease published", err)
	}
	if err := service.publishExecution(ctx, row, outcome); err != nil {
		t.Fatal(err)
	}
	if err := service.publishExecution(ctx, row, outcome); !errors.Is(err, errLostAttempt) {
		t.Fatal("duplicate publication", err)
	}
	q := operationTable(ctx).WhereEq("id", row.ID)
	saved, err := lookupOperation(ctx, q)
	if err != nil || saved.Status != OperationReady || saved.Code != "" || saved.Payload != row.Payload ||
		saved.RowsCount != 3 || saved.ExecAck == 0 || saved.ExpiresAt != outcome.ExpiresAt.UnixMilli() {
		t.Fatalf("pending acknowledgement: %+v, %v", saved, err)
	}
	if err := expireOperations(ctx, now.Add(8*24*time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	saved, err = lookupOperation(ctx, q)
	if err != nil || saved.Status != OperationExpired || saved.Code != appliedExpired || saved.ExecAck == 0 || saved.Payload != "" {
		t.Fatalf("lost technical outcome: %+v, %v", saved, err)
	}
}

func TestReconcileUnavailableExecutionDoesNotExhaustWrites(t *testing.T) {
	ctx, row := pendingExecution(t)
	service := Service{}
	if err := service.runOperation(ctx, row); err != nil {
		t.Fatal(err)
	}
	saved, err := lookupOperation(ctx, operationTable(ctx).WhereEq("id", row.ID))
	if err != nil || saved.ExecWrites != 0 || saved.Status != operationRetry || saved.summary(ctx).Status != OperationRunning ||
		saved.Code != reconciling || saved.Unread != 0 || saved.Payload != row.Payload {
		t.Fatalf("retry: %+v, %v", saved, err)
	}
}
