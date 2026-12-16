package operations

import (
	"testing"

	"go.laravel.com/db"
)

func TestOperationDismissMigrationPreservesExistingHistory(t *testing.T) {
	ctx, _ := cleanupFixture(t)
	id := operationID(ctx)
	if err := operationTable(ctx).Insert(ctx, db.Values{
		"id": id, opOwner: "owner", opCommand: "command", "digest": "digest",
		opKind: exportKind, "format": "csv", "resource": "orders", opStatus: OperationReady,
		opPayload: "encrypted", opUnread: 1, "total": 0, "created_at": 1, opNext: 0,
	}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := operationDismissMigration().Run(ctx); err != nil {
			t.Fatal(err)
		}
		type storedOperation struct {
			Status, Payload     string
			Unread, DismissedAt int64
		}
		row, err := operationTable(ctx).WhereEq("id", id).First[storedOperation](ctx)
		if err != nil || row.Status != OperationReady || row.Payload != "encrypted" || row.Unread != 1 || row.DismissedAt != 0 {
			t.Fatalf("migration lost existing operation: %+v, %v", row, err)
		}
	}
}
