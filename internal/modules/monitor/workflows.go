package monitor

import (
	"net/url"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/modules/workflowmonitor"
)

const (
	WorkflowsPage        = workflowmonitor.Page
	WorkflowSummaryTitle = "Workflow summary"
	WindowDay            = workflowmonitor.WindowDay
	WindowWeek           = workflowmonitor.WindowWeek
	workflowKey          = "Workflow"
	allWorkflowsKey      = "All workflows"
)

func RenderWorkflows(path, scenarioTitle string, runs []workflowmonitor.Run, summary bool) *web.Response {
	s := screen{
		Title:       cell{Key: "Workflows"},
		Description: "Latest 50 runs",
		Columns:     []string{workflowKey, statusKey, "Started", "Next wake"},
		Rows:        make([][]cell, 0, len(runs)), Empty: "No runs yet",
	}
	if scenarioTitle != "" {
		s.Title = cell{Text: scenarioTitle}
		s.Links = append(s.Links, cell{Key: allWorkflowsKey, URL: path})
	}
	if summary {
		s.Links = append(s.Links, cell{Key: WorkflowSummaryTitle, URL: summaryURL(path, WindowDay)})
	}
	for _, run := range runs {
		s.Rows = append(s.Rows, []cell{
			{Text: run.Title, URL: path + "/" + url.PathEscape(run.ID)},
			statusCell(run.Status),
			{Time: run.Created},
			{Time: run.Wake},
		})
	}
	return render(WorkflowsPage, s)
}

func summaryURL(path, window string) string {
	return path + "?view=summary&window=" + url.QueryEscape(window)
}

func RenderWorkflowSummary(path string, rows []workflowmonitor.ScenarioSummary, window string) *web.Response {
	s := screen{
		Title: cell{Key: WorkflowSummaryTitle}, Description: "Current status of runs started in the last 24 hours",
		Columns: []string{workflowKey, "Total"}, Rows: make([][]cell, 0, len(rows)),
		Links: []cell{{Key: allWorkflowsKey, URL: path}},
	}
	if window == WindowWeek {
		s.Description = "Current status of runs started in the last 7 days"
		s.Links = append(s.Links, cell{Key: "Last 24 hours", URL: summaryURL(path, WindowDay)})
	} else {
		s.Links = append(s.Links, cell{Key: "Last 7 days", URL: summaryURL(path, WindowWeek)})
	}
	for _, status := range workflowmonitor.SummaryStatuses {
		s.Columns = append(s.Columns, statusCell(string(status)).Key)
	}
	s.Columns = append(s.Columns, "Unknown status")
	for _, row := range rows {
		cells := make([]cell, 0, len(s.Columns))
		cells = append(cells, cell{Text: row.Title, URL: path + "?scenario=" + url.QueryEscape(row.Name)}, number(row.Total))
		for _, count := range row.Counts {
			cells = append(cells, number(count))
		}
		s.Rows = append(s.Rows, append(cells, number(row.Other)))
	}
	return render(WorkflowsPage, s)
}

func RenderWorkflowRun(path string, run workflowmonitor.Run, diagnostics bool) *web.Response {
	s := screen{
		Title: cell{Text: run.Title}, Description: "Steps",
		Columns: []string{"Step", statusKey, "Attempts", "Details"},
		Rows:    make([][]cell, 0, len(run.Steps)), Empty: "No steps yet",
		Links:      []cell{{Key: allWorkflowsKey, URL: path}},
		Highlights: []cell{statusCell(run.Status)},
	}
	if diagnostics {
		s.Highlights = append(s.Highlights, cell{Key: "Run ID", Text: run.ID})
		s.Links = append(s.Links, cell{Key: "Back to run", URL: run.Path})
	} else if run.DiagnosticPath != "" {
		s.Links = append(s.Links, cell{Key: "Diagnostics", URL: run.DiagnosticPath})
	}
	if run.Wake != "" {
		s.Highlights = append(s.Highlights, cell{Key: "Next wake", Time: run.Wake})
	}
	if run.Error != "" {
		s.Highlights = append(s.Highlights, errorCell(run.Error))
	}
	for _, step := range run.Steps {
		report := errorCell(step.Error)
		if step.PreviousAttemptFailed {
			report = cell{Key: "Previous attempt failed", Text: step.Error}
		}
		s.Rows = append(s.Rows, []cell{
			{Text: step.Label},
			statusCell(step.Status),
			number(int64(step.Attempts)), report,
		})
	}
	return render(WorkflowsPage, s)
}

func errorCell(message string) cell {
	if message == "Error occurred" {
		return cell{Key: message}
	}
	return cell{Text: message}
}
