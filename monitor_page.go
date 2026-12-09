package flint

import (
	"net/url"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/modules/workflowmonitor"
)

const (
	queuesKey               = "Queues"
	monitorStatusKey        = "Status"
	monitorWorkflowKey      = "Workflow"
	monitorAllWorkflowsKey  = "All workflows"
	queuePendingKey         = "Pending"
	queueJobsPageName       = "Flint/Monitor/QueueJobs"
	queueMonitorPageName    = "Flint/Monitor/Queues"
	workflowMonitorPageName = "Flint/Monitor/Workflows"
)

type monitorCell struct {
	Text      string          `json:"text,omitempty"`
	Key       string          `json:"key,omitempty"`
	URL       string          `json:"url,omitempty"`
	Time      string          `json:"time,omitempty"`
	LocalTime bool            `json:"localTime,omitzero"`
	Tone      string          `json:"tone,omitempty"`
	Remove    *queueJobAction `json:"remove,omitempty"`
	Note      *monitorCell    `json:"note,omitempty"`
}

type monitorTable struct {
	Description string          `json:"description"`
	Columns     []string        `json:"columns"`
	Rows        [][]monitorCell `json:"rows"`
}

type monitorScreen struct {
	Snapshots   *monitorTable   `json:"snapshots,omitempty"`
	Title       monitorCell     `json:"title"`
	Description string          `json:"description"`
	Columns     []string        `json:"columns"`
	Rows        [][]monitorCell `json:"rows"`
	Empty       string          `json:"empty,omitempty"`
	Links       []monitorCell   `json:"links,omitempty"`
	Highlights  []monitorCell   `json:"highlights,omitempty"`
}

func renderMonitor(page string, screen monitorScreen) *web.Response {
	return inertia.Render(page, inertia.Props{"monitor": screen}).WithHeader("Cache-Control", "private, no-store")
}

func queueScreen(rows []queueMonitorRow) monitorScreen {
	s := monitorScreen{
		Title:       monitorCell{Key: queuesKey},
		Description: "Queue depths at page load.",
		Columns:     []string{"Queue", queuePendingKey, "Delayed", "Reserved", "Oldest pending dispatch"},
		Rows:        make([][]monitorCell, 0, len(rows)),
	}
	for _, row := range rows {
		title := monitorCell{Text: row.Title, URL: row.JobsURL}
		switch row.Status {
		case queueMonitorAvailable:
			s.Rows = append(s.Rows, []monitorCell{
				title, monitorNumber(row.Pending), monitorNumber(row.Delayed),
				monitorNumber(row.Reserved),
				{Time: row.Oldest},
			})
		case "unsupported":
			title.Note = &monitorCell{Key: "Driver does not report queue sizes"}
			s.Rows = append(s.Rows, []monitorCell{title, {}, {}, {}, {}})
		default:
			title.Note = &monitorCell{Key: "Queue status unavailable"}
			s.Rows = append(s.Rows, []monitorCell{title, {}, {}, {}, {}})
		}
	}
	return s
}

func workflowScreen(runs []workflowmonitor.Run) monitorScreen {
	s := monitorScreen{
		Title:       monitorCell{Key: "Workflows"},
		Description: "Latest 50 runs",
		Columns:     []string{monitorWorkflowKey, monitorStatusKey, "Started", "Next wake"},
		Rows:        make([][]monitorCell, 0, len(runs)), Empty: "No runs yet",
	}
	for _, run := range runs {
		s.Rows = append(s.Rows, []monitorCell{
			{Text: run.Title, URL: run.Path},
			monitorStatus(run.Status),
			{Time: run.Created},
			{Time: run.Wake},
		})
	}
	return s
}

func workflowSummaryScreen(r *web.Request, rows []workflowmonitor.ScenarioSummary, window string) monitorScreen {
	path := PanelURL(r, workflowMonitorPath)
	s := monitorScreen{
		Title: monitorCell{Key: workflowSummaryKey}, Description: "Current status of runs started in the last 24 hours",
		Columns: []string{monitorWorkflowKey, "Total"}, Rows: make([][]monitorCell, 0, len(rows)),
		Links: []monitorCell{{Key: monitorAllWorkflowsKey, URL: path}},
	}
	if window == "7d" {
		s.Description = "Current status of runs started in the last 7 days"
		s.Links = append(s.Links, monitorCell{Key: "Last 24 hours", URL: workflowSummaryURL(r, "24h")})
	} else {
		s.Links = append(s.Links, monitorCell{Key: "Last 7 days", URL: workflowSummaryURL(r, "7d")})
	}
	for _, status := range workflowmonitor.SummaryStatuses {
		s.Columns = append(s.Columns, monitorStatus(string(status)).Key)
	}
	s.Columns = append(s.Columns, "Unknown status")
	for _, row := range rows {
		cells := []monitorCell{{Text: row.Title, URL: path + "?scenario=" + url.QueryEscape(row.Name)}, monitorNumber(row.Total)}
		for _, count := range row.Counts {
			cells = append(cells, monitorNumber(count))
		}
		s.Rows = append(s.Rows, append(cells, monitorNumber(row.Other)))
	}
	return s
}

func workflowRunScreen(r *web.Request, run workflowmonitor.Run, diagnostics bool) monitorScreen {
	s := monitorScreen{
		Title: monitorCell{Text: run.Title}, Description: "Steps",
		Columns: []string{"Step", monitorStatusKey, "Attempts", "Details"},
		Rows:    make([][]monitorCell, 0, len(run.Steps)), Empty: "No steps yet",
		Links:      []monitorCell{{Key: monitorAllWorkflowsKey, URL: PanelURL(r, workflowMonitorPath)}},
		Highlights: []monitorCell{monitorStatus(run.Status)},
	}
	if diagnostics {
		s.Highlights = append(s.Highlights, monitorCell{Key: "Run ID", Text: run.ID})
		s.Links = append(s.Links, monitorCell{Key: "Back to run", URL: run.Path})
	} else if run.DiagnosticPath != "" {
		s.Links = append(s.Links, monitorCell{Key: "Diagnostics", URL: run.DiagnosticPath})
	}
	if run.Wake != "" {
		s.Highlights = append(s.Highlights, monitorCell{Key: "Next wake", Time: run.Wake})
	}
	if run.Error != "" {
		s.Highlights = append(s.Highlights, monitorError(run.Error))
	}
	for _, step := range run.Steps {
		report := monitorError(step.Error)
		if step.PreviousAttemptFailed {
			report = monitorCell{Key: "Previous attempt failed", Text: step.Error}
		}
		s.Rows = append(s.Rows, []monitorCell{
			{Text: step.Label},
			monitorStatus(step.Status),
			monitorNumber(int64(step.Attempts)), report,
		})
	}
	return s
}

func monitorNumber(n int64) monitorCell { return monitorCell{Text: strconv.FormatInt(n, 10)} }

func monitorError(message string) monitorCell {
	if message == "Error occurred" {
		return monitorCell{Key: message}
	}
	return monitorCell{Text: message}
}

func monitorStatus(status string) monitorCell {
	const neutral = "neutral"
	labels := map[string]monitorCell{
		"pending":   {Key: queuePendingKey, Tone: neutral},
		"waiting":   {Key: "Waiting", Tone: neutral},
		"running":   {Key: "Running", Tone: "active"},
		"completed": {Key: "Completed", Tone: "active"},
		"failed":    {Key: "Failed", Tone: "danger"},
		"cancelled": {Key: "Cancelled", Tone: neutral},
	}
	if cell, ok := labels[status]; ok {
		return cell
	}
	return monitorCell{Key: "Unknown status", Tone: neutral}
}
