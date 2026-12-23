package workflowmonitor

import (
	"context"
	"slices"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/workflow"
)

// SummaryStatuses defines the stable display order of native run statuses.
var SummaryStatuses = [...]workflow.Status{
	workflow.Pending, workflow.Waiting, workflow.Running, workflow.Completed, workflow.Failed, workflow.Cancelled,
}

type ScenarioSummary struct {
	Name   string
	Title  string
	Counts [len(SummaryStatuses)]int64
	Other  int64
	Total  int64
}

// Summary counts runs by their current status, grouped inside the SQL journal.
// It does not select run IDs or load any encrypted run payloads into Flint.
func Summary(ctx context.Context, cfg Config, conn *db.DB, from, through time.Time) ([]ScenarioSummary, error) {
	result := make([]ScenarioSummary, 0, len(cfg.Scenarios))
	for name, scenario := range cfg.Scenarios {
		summary := ScenarioSummary{Name: name, Title: scenario.Title}
		var rows []struct {
			Status string `db:"status"`
			Count  int64  `db:"run_count"`
		}
		q := db.Table("workflow_runs").On(conn.Writer()).Select("status").SelectRaw("count(*) as run_count").
			WhereEq("workflow", name).WhereGe("created_at", from).WhereLe("created_at", through).GroupBy("status")
		// Match the list's exact-name check even under a case- or
		// accent-insensitive MySQL collation. Keep the indexed predicate too.
		if conn.Dialect() == db.MySQL || conn.Dialect() == db.MariaDB {
			q = q.WhereRaw("cast(workflow as binary) = cast(? as binary)", name)
		}
		if err := q.GetInto(ctx, &rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			summary.Total += row.Count
			if i := slices.Index(SummaryStatuses[:], workflow.Status(row.Status)); i >= 0 {
				summary.Counts[i] = row.Count
			} else {
				summary.Other += row.Count
			}
		}
		result = append(result, summary)
	}
	slices.SortFunc(result, func(a, b ScenarioSummary) int {
		if a.Title != b.Title {
			return strings.Compare(a.Title, b.Title)
		}
		return strings.Compare(a.Name, b.Name)
	})
	return result, nil
}
