package flint

import (
	"context"
	"net/http"
	"slices"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/modules/workflowmonitor"
)

const (
	queuesKey               = "Queues"
	monitorStatusKey        = "Status"
	queuePendingKey         = "Pending"
	queueJobsPageName       = "Flint/Monitor/QueueJobs"
	queueMonitorPageName    = "Flint/Monitor/Queues"
	workflowMonitorPageName = "Flint/Monitor/Workflows"
)

type monitorShellKey struct{}

func withMonitorPage(module Module, bundle clientBundle) Module {
	page := map[string]string{queueMonitorID: queueMonitorPageName, workflowMonitorID: workflowMonitorPageName}[module.ID]
	if page == "" || !slices.Contains(bundle.pages, page) {
		return module
	}
	module.Pages = slices.Clone(module.Pages)
	module.Routes = slices.Clone(module.Routes)
	for i, route := range module.Routes {
		if route.Method != http.MethodGet || route.Destination != module.ID || route.Handler == nil {
			continue
		}
		selected := page
		if module.ID == queueMonitorID && route.Path == queueJobsPath {
			selected = queueJobsPageName
		}
		if !slices.Contains(bundle.pages, selected) {
			continue
		}
		if !slices.Contains(module.Pages, selected) {
			module.Pages = append(module.Pages, selected)
		}
		module.Routes[i].Page = selected
		module.Routes[i].Handler = func(r *web.Request) *web.Response {
			return route.Handler(r.WithContext(context.WithValue(r.Context(), monitorShellKey{}, struct{}{})))
		}
	}
	return module
}

func hasMonitorShell(r *web.Request) bool { return r.Context().Value(monitorShellKey{}) != nil }

type monitorCell struct {
	Text   string          `json:"text,omitempty"`
	Key    string          `json:"key,omitempty"`
	URL    string          `json:"url,omitempty"`
	Time   string          `json:"time,omitempty"`
	Tone   string          `json:"tone,omitempty"`
	Remove *queueJobAction `json:"remove,omitempty"`
	Note   *monitorCell    `json:"note,omitempty"`
}

type monitorScreen struct {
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
		Columns:     []string{"Queue", queuePendingKey, "Delayed", "Reserved", "Oldest pending"},
		Rows:        make([][]monitorCell, 0, len(rows)),
	}
	for _, row := range rows {
		title := monitorCell{Text: row.Title, URL: row.JobsURL}
		switch row.Status {
		case "available":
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
		Columns:     []string{"Workflow", monitorStatusKey, "Started", "Next wake"},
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

func workflowRunScreen(r *web.Request, run workflowmonitor.Run, diagnostics bool) monitorScreen {
	s := monitorScreen{
		Title: monitorCell{Text: run.Title}, Description: "Steps",
		Columns: []string{"Step", monitorStatusKey, "Attempts", "Details"},
		Rows:    make([][]monitorCell, 0, len(run.Steps)), Empty: "No steps yet",
		Links:      []monitorCell{{Key: "All workflows", URL: PanelURL(r, workflowMonitorPath)}},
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
