package importing

import (
	"context"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	executionTable = "import_executions"
	executionIndex = "import_ack_idx"
	refColumn      = "ref"
	bindingColumn  = "binding"
	attemptColumn  = "attempt"
	stateColumn    = "state"
	codeColumn     = "code"
	totalColumn    = "total"
	decisionColumn = "decided_at"
	ackColumn      = "ack_at"
)

func executions(ctx context.Context) *db.Query {
	return db.Table(panelstore.Table(ctx, executionTable))
}

func createExecutions(ctx context.Context) error {
	table := panelstore.Table(ctx, executionTable)
	index := panelstore.Table(ctx, executionIndex)
	if exists, err := schema.HasTable(ctx, table); err != nil {
		return err
	} else if !exists {
		return schema.Create(ctx, table, func(t *schema.Blueprint) {
			t.String(refColumn).Length(64).Primary()
			t.String(bindingColumn).Length(64)
			t.BigInteger(attemptColumn)
			t.String(stateColumn).Length(16)
			t.String(codeColumn).Length(32).Default("")
			t.BigInteger(totalColumn).Default(0)
			t.BigInteger(expiryColumn).Default(0)
			t.BigInteger(decisionColumn).Default(0)
			t.BigInteger(ackColumn).Default(0)
			t.Index(ackColumn, refColumn).Name(index)
		})
	}
	// MySQL may have committed CREATE TABLE before creating the cleanup index.
	if exists, err := schema.HasIndex(ctx, table, index); exists || err != nil {
		return err
	}
	return schema.Alter(ctx, table, func(t *schema.Blueprint) { t.Index(ackColumn, refColumn).Name(index) })
}

func executionColumns() []string {
	return []string{
		refColumn, bindingColumn, attemptColumn, stateColumn, codeColumn,
		totalColumn, expiryColumn, decisionColumn, ackColumn,
	}
}

// MissingExecutionSchema checks the extra storage required by cross-pool queued
// writes. Restrict diagnostics to public names, even on a driver error.
func MissingExecutionSchema(ctx context.Context) string {
	table := panelstore.Table(ctx, executionTable)
	columns := executionColumns()
	if ok, err := schema.HasColumns(ctx, table, columns...); err != nil || !ok {
		return table + " (" + strings.Join(columns, ", ") + ")"
	}
	return missingExecutionIndexes(ctx)
}

func missingExecutionIndexes(ctx context.Context) string {
	table := panelstore.Table(ctx, executionTable)
	indexes, err := schema.Indexes(ctx, table)
	if err != nil || !slices.ContainsFunc(indexes, func(i db.IndexInfo) bool {
		return i.Primary && slices.Equal(i.Columns, []string{refColumn})
	}) {
		return table + " (primary key on ref)"
	}
	if !slices.ContainsFunc(indexes, func(i db.IndexInfo) bool {
		return slices.Equal(i.Columns, []string{ackColumn, refColumn})
	}) {
		return table + " (index on ack_at, ref)"
	}
	return ""
}

// PruneExecutions removes a bounded batch only after the panel has acknowledged
// publication and seven days have elapsed. Even the shortest-lived outcome must
// fence old workers for longer than the proof, lease and possible retry window.
func PruneExecutions(ctx context.Context) error {
	ctx = db.Writer(ctx)
	cutoff := date.Now(ctx).Add(-7 * 24 * time.Hour).Unix()
	done := executions(ctx).WhereGt(ackColumn, 0).WhereLe(ackColumn, cutoff).
		WhereIn(stateColumn, []string{ExecutionCommitted, ExecutionClosed})
	rows, err := done.Select(refColumn).OrderBy(ackColumn).OrderBy(refColumn).Limit(100).Get[struct{ Ref string }](ctx)
	if err != nil || len(rows) == 0 {
		return err
	}
	refs := make([]string, len(rows))
	for i, row := range rows {
		refs[i] = row.Ref
	}
	_, err = done.WhereIn(refColumn, refs).Delete(ctx)
	return err
}
