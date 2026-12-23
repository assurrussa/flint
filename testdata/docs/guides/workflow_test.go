package guides_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/workflow"

	"github.com/assurrussa/flint/testdata/docs/guides"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/monitor"
)

func TestWorkflowTotal(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, guides.HostPanel(nil, admitAll), "workflow.sqlite")
	ctx := app.Context()
	if _, err := db.Exec(ctx, "CREATE TABLE workflow_runs (workflow TEXT, created_at DATETIME)"); err != nil {
		t.Fatal(err)
	}
	end := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	start := end.Add(-time.Hour)
	for _, row := range []struct {
		name string
		at   time.Time
	}{
		{"orders", start}, {"orders", end}, {"orders", start.Add(-time.Second)},
		{"orders", end.Add(time.Second)}, {"Orders", start},
	} {
		if _, err := db.Exec(ctx, "INSERT INTO workflow_runs VALUES (?, ?)", row.name, row.at); err != nil {
			t.Fatal(err)
		}
	}
	cfg := monitor.WorkflowConfig{
		Scenarios:             map[string]monitor.WorkflowScenario{"orders": {Title: "Orders"}},
		DefaultJournalSummary: true,
	}
	if n, err := guides.WorkflowTotal(ctx, cfg, db.From(ctx), "orders", start, end); err != nil || n != 2 {
		t.Fatalf("expected only the two boundary rows, got %d, %v", n, err)
	}
	restricted := cfg
	restricted.AllowRun = func(context.Context, string, workflow.RunID) bool { return true }
	disabled := cfg
	disabled.DefaultJournalSummary = false
	for _, policy := range []monitor.WorkflowConfig{restricted, disabled, {DefaultJournalSummary: true}} {
		if _, err := guides.WorkflowTotal(ctx, policy, nil, "orders", start, end); !errors.Is(err, access.ErrDenied) {
			t.Fatalf("expected denial before querying the journal, got %v", err)
		}
	}
}
