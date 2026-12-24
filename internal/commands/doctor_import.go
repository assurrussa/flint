package commands

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/panelstore"
)

type importTarget struct {
	resource   string
	connection *db.DB
	queued     bool
}

// A panel has one resolved prefix. Multiple resource handles may point at
// the same writer, including when the host configured read replicas.
func checkImportTargets(ctx context.Context, prefix string, targets []importTarget) []DoctorCheck {
	ctx = panelstore.WithPrefix(ctx, prefix)
	missing := make(map[*sql.DB]string)
	executions := make(map[*sql.DB]string)
	checks := make([]DoctorCheck, 0, len(targets))
	for _, target := range targets {
		pool := target.connection.Pool()
		problem, found := missing[pool]
		if !found {
			problem = importing.MissingBusinessSchema(db.Writer(target.connection.Context(ctx)))
			missing[pool] = problem
		}
		if target.queued && problem == "" && pool != db.From(ctx).Pool() {
			problem, found = executions[pool]
			if !found {
				problem = importing.MissingExecutionSchema(db.Writer(target.connection.Context(ctx)))
				executions[pool] = problem
			}
		}
		check := DoctorCheck{
			ID: "import." + target.resource, Status: statusOK,
			Message: fmt.Sprintf("Resource %q business import storage", target.resource),
		}
		if problem != "" {
			check.Status = statusFail
			check.Message += fmt.Sprintf(" requires operations.ImportMigrations(%q) on the resource writer. Check %s", prefix, problem)
		}
		checks = append(checks, check)
	}
	return checks
}

// Inspect only operational metadata. Never decode a file, query a user's
// report or include a driver error or an installation identifier in output.
func checkExecutionQueue(ctx context.Context, prefix string) DoctorCheck {
	ctx = db.Writer(panelstore.WithPrefix(ctx, prefix))
	table := panelstore.Table(ctx, "operations")
	check := DoctorCheck{ID: "operations.imports", Status: statusFail, Message: "Apply the panel migrations for queued imports"}
	ok, err := schema.HasColumns(ctx, table, "exec_version", "exec_ref", "exec_binding", "exec_store",
		"exec_writes", "exec_deadline", "exec_ack")
	if err != nil || !ok {
		return check
	}
	if ok, err := schema.HasIndex(ctx, table, panelstore.Table(ctx, "op_exec_ack_idx")); err != nil || !ok {
		return check
	}
	cutoff := date.Now(ctx).Add(-time.Hour).UnixMilli()
	q := db.Table(table).WhereGt("exec_version", 0).WhereLt("created_at", cutoff)
	pending, err := q.WhereIn("status", []string{"queued", "running", "retry"}).Exists(ctx)
	if err != nil {
		return check
	}
	ack, err := db.Table(table).WhereGt("exec_ack", 0).WhereLt("created_at", cutoff).Exists(ctx)
	if err != nil {
		return check
	}
	if pending || ack {
		check.Status = statusWarn
		check.Message = "Business imports older than an hour await reconciliation. Check workers and original resource connections"
		return check
	}
	check.Status = statusOK
	check.Message = "Background import reconciliation"
	return check
}
