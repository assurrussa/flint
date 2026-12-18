package commands

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	checkDBSchema = "database.schema"
	panelWriter   = "panel"
)

// Each module declares only its own storage. A host-auth dashboard can run
// without any database. Do not resolve its connection merely to test it.
func strictStorage(ctx context.Context, s DoctorSnapshot) []DoctorCheck {
	var checks []DoctorCheck
	operations := slices.Contains(s.Modules, "flint.operations")
	if len(s.MigrationNames) > 0 || len(s.tables) > 0 {
		check := inspectWriter(ctx, resolveOptionalDB(ctx), panelWriter, s.MigrationNames, s.TablePrefix, s.tables)
		checks = append(checks, check)
		if check.Status == statusOK && operations {
			queue := checkExecutionQueue(ctx, s.TablePrefix)
			queue.Connection = panelWriter
			checks = append(checks, queue)
		}
	}
	for _, target := range s.histories {
		conn := target.connection
		if conn == nil {
			conn = resolveOptionalDB(ctx)
		}
		name := target.name
		if name == "" {
			name = panelWriter
		}
		checks = append(checks, inspectWriter(ctx, conn, name, target.migrations, "", auditSchema(target.migrations)))
	}
	for _, target := range s.imports {
		target.queued = target.queued && operations
		checks = append(checks, inspectImportWriter(ctx, target, s.TablePrefix))
	}
	return checks
}

// Laravel Go Audit names each physical table in its own create migration,
// independently of the panel's configured table prefix.
func auditSchema(migrations []string) map[string][]string {
	tables := make(map[string][]string)
	for _, migration := range migrations {
		if _, table, ok := strings.Cut(migration, "_create_"); ok {
			columns := []string{
				"id", "kind", "resource", "action", "source", "outcome", "group_id", "revision", "actor_namespace", "actor_kind", "record_id",
				"actor_subject", "scope", "subject_key", "lifecycle", "created_at", "has_version", "is_change", "metadata",
			}
			if strings.HasSuffix(table, "versions") {
				columns = []string{"event_id", "before_values", "after_values", "masked_keys"}
			}
			tables[table] = columns
		}
	}
	return tables
}

func inspectImportWriter(ctx context.Context, target importTarget, prefix string) DoctorCheck {
	name := "import." + target.resource
	panel := resolveOptionalDB(ctx)
	queued := target.queued && target.connection != nil && (panel == nil || panel.Pool() != target.connection.Pool())
	migrations := importing.RequiredBusinessMigrations(prefix, queued)
	tables := importing.RequiredBusinessTables(queued)
	check := inspectWriter(ctx, target.connection, name, appendUniqueMigrations(nil, migrations), prefix, tables)
	if check.Status != statusOK {
		return check
	}
	writer := target.connection.Writer().Context(ctx)
	if problem := importing.MissingBusinessMetadata(panelstore.WithPrefix(writer, prefix), queued); problem != "" {
		check.Status = statusFail
		check.Message = name + ": check business import schema " + problem
	}
	return check
}

// Column metadata can also describe a view. Require a physical table and
// respect PostgreSQL's case-sensitive quoted column names.
func hasStorageTable(ctx context.Context, table string, required []string) (bool, error) {
	if ok, err := schema.HasTable(ctx, table); err != nil || !ok {
		return false, err
	}
	if db.From(ctx).Dialect() != db.Postgres {
		return schema.HasColumns(ctx, table, required...)
	}
	columns, err := schema.Columns(ctx, table)
	if err != nil {
		return false, err
	}
	for _, name := range required {
		if !slices.ContainsFunc(columns, func(c db.ColumnInfo) bool { return c.Name == name }) {
			return false, nil
		}
	}
	return true, nil
}

// Stop at the first failed prerequisite on each writer. Never forward a
// driver error, query text, connection URL or application row to the report.
func inspectWriter(ctx context.Context, conn *db.DB, name string, migrations []string,
	prefix string, tables map[string][]string,
) DoctorCheck {
	failure := DoctorCheck{
		ID: checkDBConnection, Connection: name, Status: statusFail,
		Message: name + ": cannot inspect the writer. Check connectivity and metadata permissions",
	}
	if conn == nil || conn.Pool() == nil {
		return failure
	}
	ctx = conn.Writer().Context(ctx)
	exists, err := schema.HasTable(ctx, "migrations")
	if err != nil {
		return failure
	}
	var applied []string
	if exists {
		applied, err = db.Table("migrations").Pluck[string](ctx, "migration")
		if err != nil {
			return failure
		}
	}
	pending := 0
	for _, migration := range migrations {
		if !slices.Contains(applied, migration) {
			pending++
		}
	}
	if pending > 0 {
		return DoctorCheck{
			ID: checkDBMigrations, Connection: name, Status: statusFail,
			Message: fmt.Sprintf("%s: %d pending migration(s). Run migrate on the selected writer", name, pending),
		}
	}
	for _, suffix := range slices.Sorted(maps.Keys(tables)) {
		table := prefix + suffix
		present, err := hasStorageTable(ctx, table, tables[suffix])
		if err != nil {
			return failure
		}
		if !present {
			return DoctorCheck{
				ID: checkDBSchema, Connection: name, Status: statusFail, Table: table,
				Message: fmt.Sprintf("%s: missing table or required columns in %s. Check the prefix and schema", name, table),
			}
		}
	}
	return DoctorCheck{
		ID: checkDBSchema, Connection: name, Status: statusOK, Message: name + ": writer migrations and schema verified",
	}
}
