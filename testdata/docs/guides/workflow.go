package guides

import (
	"context"
	"time"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/monitor"
)

// WorkflowTotal is an application query for an already authorized operator
// on the default SQL journal. The host supplies the journal connection.
func WorkflowTotal(ctx context.Context, cfg monitor.WorkflowConfig, journal *db.DB, name string, from, through time.Time) (int, error) {
	if _, ok := cfg.Scenarios[name]; !ok || !cfg.DefaultJournalSummary || cfg.AllowRun != nil {
		return 0, access.ErrDenied
	}
	q := db.Table("workflow_runs").On(journal.Writer()).
		WhereEq("workflow", name).WhereGe("created_at", from).WhereLe("created_at", through)
	if journal.Dialect() == db.MySQL || journal.Dialect() == db.MariaDB {
		q = q.WhereRaw("cast(workflow as binary) = cast(? as binary)", name)
	}
	return q.Count(ctx)
}
