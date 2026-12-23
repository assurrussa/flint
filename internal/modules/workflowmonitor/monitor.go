// Package workflowmonitor projects a native Laravel workflow journal for operators.
package workflowmonitor

import (
	"context"
	"fmt"
	"maps"
	"sort"
	"time"

	"go.laravel.com/workflow"
)

const (
	View        = "workflows:view"
	ErrorsView  = "workflows:errors:view"
	ModuleID    = "flint.workflows"
	Page        = "Flint/Monitor/Workflows"
	Path        = "/workflows"
	WindowDay   = "24h"
	WindowWeek  = "7d"
	perWorkflow = 50
)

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
	// DefaultJournalSummary enables SQL aggregation for Laravel's built-in,
	// unprefixed database workflow store. Enable it only when the host uses
	// that store with no Options.WorkflowStore override. AllowRun disables it.
	DefaultJournalSummary bool
}

// CloneVisibility isolates both monitors from later changes to the host’s scenario maps.
func CloneVisibility(cfg Config) Config {
	scenarios := maps.Clone(cfg.Scenarios)
	for key, scenario := range scenarios {
		scenario.Steps = maps.Clone(scenario.Steps)
		scenario.SafeErrors = maps.Clone(scenario.SafeErrors)
		scenarios[key] = scenario
	}
	cfg.Scenarios = scenarios
	return cfg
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
	Label, Status, Error  string
	Attempts              int
	PreviousAttemptFailed bool
}

func (c Config) allowed(ctx context.Context, name string, id workflow.RunID) bool {
	return c.AllowRun == nil || c.AllowRun(ctx, name, id)
}

func List(ctx context.Context, cfg Config, store Store, scenario string) ([]Run, error) {
	var rows []workflow.RunRecord
	for name := range cfg.Scenarios {
		if scenario != "" && name != scenario {
			continue
		}
		runs, err := store.List(ctx, workflow.Filter{Workflow: name, Limit: perWorkflow})
		if err != nil {
			return nil, err
		}
		for _, run := range runs {
			if run.Workflow == name && cfg.allowed(ctx, name, run.ID) {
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
		run := cfg.Scenarios[row.Workflow].run(row)
		result = append(result, run)
	}
	return result, nil
}

func Detail(ctx context.Context, cfg Config, store Store, id workflow.RunID, diagnostics bool) (Run, bool, error) {
	row, found, err := store.Find(ctx, id)
	if err != nil || !found {
		return Run{}, false, err
	}
	scenario, enabled := cfg.Scenarios[row.Workflow]
	// Stores may compare IDs under a case-insensitive SQL collation.
	if row.ID != id || !enabled || !cfg.allowed(ctx, row.Workflow, row.ID) {
		return Run{}, false, nil
	}
	entries, err := store.Entries(ctx, row.ID)
	if err != nil {
		return Run{}, false, err
	}
	run := scenario.run(row)
	if row.Status == workflow.Failed {
		run.Error = scenario.displayFailure(row.Error, diagnostics, "workflow_failed")
	}
	run.Steps = make([]Step, 0, len(entries))
	for i, entry := range entries {
		label := scenario.Steps[entry.Name]
		if label == "" {
			// Inbox names and step names can contain runtime data.
			label = fmt.Sprintf("Step %d", i+1)
		}
		step := Step{Label: label, Status: string(entry.Status), Attempts: entry.Tries}
		switch {
		case entry.Status == workflow.Failed:
			step.Error = scenario.displayFailure(entry.Error, diagnostics, "step_failed")
		case entry.Status == workflow.Pending && entry.Error != "":
			step.PreviousAttemptFailed = true
			step.Error = scenario.SafeErrors[entry.Error]
			if step.Error == "" && diagnostics {
				step.Error = "step_attempt_failed"
			}
		}
		run.Steps = append(run.Steps, step)
	}
	return run, true, nil
}

func (s Scenario) run(row workflow.RunRecord) Run {
	run := Run{
		ID: string(row.ID), Title: s.Title, Status: string(row.Status), Created: timestamp(row.CreatedAt),
	}
	// A worker claim can leave the old scheduled time on a Running record.
	if row.Status == workflow.Pending || row.Status == workflow.Waiting {
		run.Wake = timestamp(row.WakeAt)
	}
	return run
}

func (s Scenario) displayFailure(raw string, diagnostics bool, code string) string {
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
