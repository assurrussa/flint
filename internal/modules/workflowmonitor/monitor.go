// Package workflowmonitor projects a native Laravel workflow journal for operators.
package workflowmonitor

import (
	"context"
	"fmt"
	"sort"
	"time"

	"go.laravel.com/workflow"
)

const perWorkflow = 50

// Scenario declares what can be shown. Keys are stored workflow/step names
// or exact known errors. Values are static, display-safe labels.
type Scenario struct {
	Title      string
	Steps      map[string]string
	SafeErrors map[string]string
}

type Config struct {
	Scenarios map[string]Scenario
	// AllowRun can narrow list and detail access by workflow and opaque run ID.
	// Without it, configured scenarios are visible across this app's store.
	AllowRun func(ctx context.Context, workflowName string, id workflow.RunID) bool
}

type Store interface {
	List(ctx context.Context, filter workflow.Filter) ([]workflow.RunRecord, error)
	Find(ctx context.Context, id workflow.RunID) (workflow.RunRecord, bool, error)
	Entries(ctx context.Context, id workflow.RunID) ([]workflow.Entry, error)
}

type Run struct {
	ID, Title, Status, Created, Wake, Path, DiagnosticPath, Error string
	Steps                                                         []Step
}

type Step struct {
	Label, Status, Error string
	Attempts             int
}

func (c Config) allowed(ctx context.Context, name string, id workflow.RunID) bool {
	return c.AllowRun == nil || c.AllowRun(ctx, name, id)
}

func (c Config) List(ctx context.Context, store Store) ([]Run, error) {
	var rows []workflow.RunRecord
	for name := range c.Scenarios {
		runs, err := store.List(ctx, workflow.Filter{Workflow: name, Limit: perWorkflow})
		if err != nil {
			return nil, err
		}
		for _, run := range runs {
			if run.Workflow == name && c.allowed(ctx, name, run.ID) {
				rows = append(rows, run)
			}
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].CreatedAt.Equal(rows[j].CreatedAt) {
			return rows[i].ID > rows[j].ID
		}
		return rows[i].CreatedAt.After(rows[j].CreatedAt)
	})
	result := make([]Run, 0, min(len(rows), perWorkflow))
	for _, row := range rows[:min(len(rows), perWorkflow)] {
		run := c.Scenarios[row.Workflow].run(row)
		result = append(result, run)
	}
	return result, nil
}

func (c Config) Detail(ctx context.Context, store Store, id workflow.RunID, diagnostics bool) (Run, bool, error) {
	row, found, err := store.Find(ctx, id)
	if err != nil || !found {
		return Run{}, false, err
	}
	scenario, enabled := c.Scenarios[row.Workflow]
	// Stores may compare IDs under a case-insensitive SQL collation.
	if row.ID != id || !enabled || !c.allowed(ctx, row.Workflow, row.ID) {
		return Run{}, false, nil
	}
	entries, err := store.Entries(ctx, row.ID)
	if err != nil {
		return Run{}, false, err
	}
	run := scenario.run(row)
	run.Error = scenario.displayError(row.Error, row.Status == workflow.Failed, diagnostics, "workflow_failed")
	run.Steps = make([]Step, 0, len(entries))
	for i, entry := range entries {
		label := scenario.Steps[entry.Name]
		if label == "" {
			// Inbox names and step names can contain runtime data.
			label = fmt.Sprintf("Step %d", i+1)
		}
		run.Steps = append(run.Steps, Step{
			Label: label, Status: string(entry.Status), Attempts: entry.Tries,
			Error: scenario.displayError(entry.Error, entry.Status == workflow.Failed, diagnostics, "step_failed"),
		})
	}
	return run, true, nil
}

func (s Scenario) run(row workflow.RunRecord) Run {
	return Run{
		ID: string(row.ID), Title: s.Title, Status: string(row.Status),
		Created: timestamp(row.CreatedAt), Wake: timestamp(row.WakeAt),
	}
}

func (s Scenario) displayError(raw string, failed, diagnostics bool, code string) string {
	if raw == "" && !failed {
		return ""
	}
	if raw != "" && s.SafeErrors[raw] != "" {
		return s.SafeErrors[raw]
	}
	if diagnostics {
		return code
	}
	return "Error occurred"
}

func timestamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
