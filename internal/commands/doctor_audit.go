package commands

import (
	"context"
	"fmt"
	"slices"

	"go.laravel.com/db"
)

type auditTarget struct {
	resource, name string
	connection     *db.DB
	migrations     []string
}

// Consult only the selected connection. Never run a migration from doctor.
func checkAuditTargets(ctx context.Context, targets []auditTarget) []DoctorCheck {
	type result struct {
		applied []string
		err     error
	}
	cached := make(map[*db.DB]result)
	checks := make([]DoctorCheck, 0, len(targets))
	for _, target := range targets {
		conn := target.connection
		if conn == nil {
			conn = resolveOptionalDB(ctx)
		}
		state, ok := cached[conn]
		if !ok && conn != nil {
			state.applied, state.err = db.Table("migrations").On(conn).Pluck[string](db.Writer(conn.Context(ctx)), "migration")
			cached[conn] = state
		}
		check := DoctorCheck{
			ID: "history." + target.resource, Status: statusOK,
			Message: fmt.Sprintf("Resource %q on connection %q", target.resource, target.name),
		}
		for _, migration := range target.migrations {
			if conn == nil || state.err != nil || !slices.Contains(state.applied, migration) {
				check.Status = statusFail
				check.Message += " requires Laravel Go Audit migrations (missing or unreadable: " + migration + ")"
				break
			}
		}
		checks = append(checks, check)
	}
	return checks
}
