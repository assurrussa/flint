package commands

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

type auditTarget struct {
	resource, name string
	connection     *db.DB
	migrations     []string
	strictOnly     bool
}

// Consult only the selected connection. Never run a migration from doctor.
func checkAuditTargets(ctx context.Context, targets []auditTarget) []DoctorCheck {
	// Every source and resource uses the same journal and migration list.
	cached := make(map[*db.DB]string)
	checks := make([]DoctorCheck, 0, len(targets))
	for _, target := range targets {
		if target.strictOnly {
			continue
		}
		conn := target.connection
		if conn == nil {
			conn = resolveOptionalDB(ctx)
		}
		missing, ok := cached[conn]
		if !ok {
			missing = missingAuditMigration(ctx, conn, target.migrations)
			cached[conn] = missing
		}
		check := DoctorCheck{
			ID: "history." + target.resource, Status: statusOK,
			Message: fmt.Sprintf("Resource %q on connection %q", target.resource, target.name),
		}
		if target.resource == "" {
			check.ID = "audit.source." + target.name
			check.Message = fmt.Sprintf("Audit source %q", target.name)
		}
		if missing != "" {
			check.Status = statusFail
			check.Message += " requires Laravel Go Audit migrations (missing or unreadable: " + missing + ")"
		}
		checks = append(checks, check)
	}
	return checks
}

func missingAuditMigration(ctx context.Context, conn *db.DB, required []string) string {
	if conn == nil {
		return "database unavailable"
	}
	ctx = db.Writer(conn.Context(ctx))
	applied, err := db.Table("migrations").Pluck[string](ctx, "migration")
	for _, migration := range required {
		if err != nil || !slices.Contains(applied, migration) {
			return migration
		}
		// The journal's create migrations include the host-configured table
		// prefix. Verify their tables even if the migration ledger survived.
		if _, table, ok := strings.Cut(migration, "_create_"); ok {
			if exists, err := schema.HasTable(ctx, table); err != nil || !exists {
				return migration
			}
		}
	}
	return ""
}
