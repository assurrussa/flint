package operations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	opExecRef      = "exec_ref"
	opExecStore    = "exec_store"
	opExecBinding  = "exec_binding"
	opExecVersion  = "exec_version"
	opExecWrites   = "exec_writes"
	opExecDeadline = "exec_deadline"
	opExecAck      = "exec_ack"
)

// Keep the technical link outside the sealed payload. Recovery must still work
// after the original encryption key, file or principal is no longer available.
// Version zero preserves the transaction protocol of existing operations.
func operationExecutionMigration() db.Migration {
	return db.Migration{Name: "2026_12_17_120000_add_flint_operation_execution", Run: func(ctx context.Context) error {
		ops := panelstore.Table(ctx, operationsTable)
		for _, column := range []string{opExecRef, opExecStore, opExecBinding, opExecVersion, opExecWrites, opExecDeadline, opExecAck} {
			if err := addExecutionColumn(ctx, ops, column); err != nil {
				return err
			}
		}
		name := panelstore.Table(ctx, "op_exec_ack_idx")
		if exists, err := schema.HasIndex(ctx, ops, name); err != nil || exists {
			return err
		}
		return schema.Alter(ctx, ops, func(t *schema.Blueprint) {
			t.Index(opExecAck, "id").Name(name)
		})
	}}
}

func addExecutionColumn(ctx context.Context, ops, column string) error {
	if exists, err := schema.HasColumn(ctx, ops, column); exists || err != nil {
		return err
	}
	return schema.Alter(ctx, ops, func(t *schema.Blueprint) {
		switch column {
		case opExecRef, opExecStore, opExecBinding:
			t.String(column).Length(64).Default("")
		default:
			t.BigInteger(column).Default(0)
		}
	})
}
