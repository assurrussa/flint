package operations

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

func TestExecutionMigrationResumesAndPreservesExistingCommands(t *testing.T) {
	ctx, _ := cleanupFixture(t)
	ctx = panelstore.WithPrefix(ctx, "catalog_")
	if err := operationMigration().Run(ctx); err != nil {
		t.Fatal(err)
	}
	id := operationID(ctx)
	if err := operationTable(ctx).Insert(ctx, db.Values{
		"id": id, opOwner: "owner", opCommand: "command", "digest": "digest", opKind: applyKind,
		"format": "csv", "resource": "orders", opStatus: OperationQueued, opPayload: "encrypted",
		"total": 2, "created_at": 1, opNext: 0,
	}); err != nil {
		t.Fatal(err)
	}
	ops := panelstore.Table(ctx, operationsTable)
	if err := addExecutionColumn(ctx, ops, opExecRef); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := operationExecutionMigration().Run(ctx); err != nil {
			t.Fatal(err)
		}
		row, err := lookupOperation(ctx, operationTable(ctx).WhereEq("id", id))
		if err != nil || row.Payload != "encrypted" || row.Status != OperationQueued || row.Total != 2 ||
			row.ExecVersion != 0 || row.ExecRef != "" || row.ExecWrites != 0 || row.ExecAck != 0 {
			t.Fatalf("existing operation was changed: %+v %v", row, err)
		}
		if ok, err := schema.HasIndex(ctx, ops, "catalog_op_exec_ack_idx"); err != nil || !ok {
			t.Fatalf("missing index: %v", err)
		}
	}
}
