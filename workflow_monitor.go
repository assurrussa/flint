package flint

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"go.laravel.com/workflow"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/modules/workflowmonitor"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	workflowSummaryView = "summary"
	workflowSummaryKey  = "Workflow summary"
	WorkflowsView       = "workflows:view"
	WorkflowsErrorsView = "workflows:errors:view"
	workflowMonitorID   = "flint.workflows"
	workflowMonitorPath = "/workflows"
	workflowRunPath     = workflowMonitorPath + "/{id}"
	workflowWindowDay   = "24h"
	workflowWindowWeek  = "7d"
)

// WorkflowMonitorScenario describes an explicitly visible workflow type.
type WorkflowMonitorScenario = workflowmonitor.Scenario

// WorkflowMonitorConfig controls which native runs a panel may show.
type WorkflowMonitorConfig = workflowmonitor.Config

// WorkflowMonitor adds optional read-only views of the native Laravel journal.
// It requires AccessConfig and does not register workflows or queue jobs.
func WorkflowMonitor(cfg WorkflowMonitorConfig) Module {
	cfg = cloneWorkflowVisibility(cfg)
	module := Module{
		ID:    workflowMonitorID,
		Pages: []string{workflowMonitorPageName},
		Validate: func() error {
			if len(cfg.Scenarios) == 0 {
				return errors.New("workflow monitoring requires at least one explicitly visible scenario")
			}
			for key, scenario := range cfg.Scenarios {
				if key == "" || scenario.Title == "" {
					return errors.New("workflow monitoring requires a name and title for each scenario")
				}
			}
			return nil
		},
		Navigation: []Navigation{{
			ID: workflowMonitorID, Path: workflowMonitorPath, Title: "Workflows", Parent: HomeDestination, Order: 85,
			Titles: map[string]string{"ru": "Сценарии"}, Authorize: canViewWorkflows,
		}},
		Share: shareWorkflowSummaryNavigation,
		Routes: []Route{
			{
				Method: http.MethodGet, Path: workflowMonitorPath, Destination: workflowMonitorID, Page: workflowMonitorPageName,
				Permission: WorkflowsView, Handler: func(r *web.Request) *web.Response { return workflowListPage(r, cfg) },
			},
			Route{
				Method: http.MethodGet, Path: workflowRunPath, Page: workflowMonitorPageName,
				Permission: WorkflowsView, Handler: func(r *web.Request) *web.Response { return workflowDetailPage(r, cfg, false) },
			}.WithNavigation(Navigation{
				ID: workflowMonitorID + ".run", Title: "Workflow run", Parent: workflowMonitorID, Hidden: true,
				Titles: map[string]string{"ru": "Запуск сценария"},
			}),
			Route{
				Method: http.MethodGet, Path: workflowRunPath + "/diagnostics", Page: workflowMonitorPageName,
				Permission: WorkflowsErrorsView, Authorize: canViewWorkflows,
				Handler: func(r *web.Request) *web.Response { return workflowDetailPage(r, cfg, true) },
			}.WithNavigation(Navigation{
				ID: workflowMonitorID + ".diagnostics", Title: "Diagnostics", Parent: workflowMonitorID, Hidden: true,
				Titles: map[string]string{"ru": "Диагностика"},
			}),
		},
	}
	return module
}

// The summary reuses the list route. Extend the authorized list trail without
// registering a second route or exposing the summary in the sidebar.
func shareWorkflowSummaryNavigation(r *web.Request, state *PanelState) error {
	if state.Destination != workflowMonitorID || r.URL.Query().Get("view") != workflowSummaryView {
		return nil
	}
	crumbs, ok := state.Props["breadcrumbs"].([]NavigationItem)
	if !ok || len(crumbs) == 0 || crumbs[len(crumbs)-1].ID != workflowMonitorID {
		return nil
	}
	crumbs = slices.Clone(crumbs)
	parent := &crumbs[len(crumbs)-1]
	parent.URL = PanelURL(r, workflowMonitorPath)
	panelweb.StateData(state).Back = *parent
	state.Props["breadcrumbs"] = append(crumbs, NavigationItem{
		ID: workflowMonitorID + ".summary", Title: workflowSummaryKey,
		Titles: map[string]string{"ru": "Статистика сценариев"},
	})
	return nil
}

func canViewWorkflows(r *web.Request) error {
	err := workflowPermission(r.Context(), WorkflowsView)
	if errors.Is(err, ErrAccessDenied) {
		return resource.ErrForbidden
	}
	return err
}

func workflowPermission(ctx context.Context, permission string) error {
	decision := accesscheck.From(ctx)
	if decision == nil {
		return resource.ErrForbidden
	}
	return decision.Check(ctx, permission)
}

func workflowListPage(r *web.Request, cfg WorkflowMonitorConfig) *web.Response {
	ctx := r.Context()
	store := workflow.From(ctx).Store()
	query := r.URL.Query()
	summary := workflowSummaryEnabled(ctx, cfg, store)
	if query.Get("view") == workflowSummaryView {
		return workflowSummaryPage(r, cfg, summary)
	}
	scenario := query.Get("scenario")
	if _, exists := cfg.Scenarios[scenario]; scenario != "" && (!summary || !exists) {
		return web.Abort(http.StatusNotFound)
	}
	runs, err := cfg.List(ctx, store, scenario)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	for i := range runs {
		runs[i].Path = PanelURL(r, workflowMonitorPath+"/"+url.PathEscape(runs[i].ID))
	}
	screen := workflowScreen(runs)
	if scenario != "" {
		screen.Title = monitorCell{Text: cfg.Scenarios[scenario].Title}
		screen.Links = append(screen.Links, monitorCell{Key: monitorAllWorkflowsKey, URL: PanelURL(r, workflowMonitorPath)})
	}
	if summary {
		screen.Links = append(screen.Links, monitorCell{Key: workflowSummaryKey, URL: workflowSummaryURL(r, workflowWindowDay)})
	}
	return renderMonitor(workflowMonitorPageName, screen)
}

func workflowSummaryEnabled(ctx context.Context, cfg WorkflowMonitorConfig, store workflow.Store) bool {
	if !cfg.DefaultJournalSummary || cfg.AllowRun != nil {
		return false
	}
	_, native := store.(*workflow.DatabaseStore)
	selected := config.From(ctx).Workflow.Store
	return native && (selected == "" || selected == queueDatabaseDriver)
}

func workflowSummaryURL(r *web.Request, window string) string {
	return PanelURL(r, workflowMonitorPath) + "?view=summary&window=" + url.QueryEscape(window)
}

func workflowSummaryPage(r *web.Request, cfg WorkflowMonitorConfig, enabled bool) *web.Response {
	if !enabled {
		return web.Abort(http.StatusNotFound)
	}
	window := r.URL.Query().Get("window")
	now := time.Now().UTC()
	var cutoff time.Time
	switch window {
	case "", workflowWindowDay:
		window = workflowWindowDay
		cutoff = now.Add(-24 * time.Hour)
	case workflowWindowWeek:
		cutoff = now.Add(-7 * 24 * time.Hour)
	default:
		return web.Abort(http.StatusBadRequest)
	}
	ctx := r.Context()
	if connection := config.From(ctx).Workflow.Connection; connection != "" {
		ctx = db.Connection(ctx, connection)
	} else {
		// Native workflows use the application's default DB, not a connection
		// selected by host middleware for this request.
		var applicationDefault *db.DB
		ctx = applicationDefault.Context(ctx)
	}
	rows, err := cfg.Summary(ctx, db.From(ctx), cutoff, now)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	return renderMonitor(workflowMonitorPageName, workflowSummaryScreen(r, rows, window))
}

func workflowDetailPage(r *web.Request, cfg WorkflowMonitorConfig, diagnostics bool) *web.Response {
	id := r.PathValue("id")
	if id == "" || len(id) > 64 {
		return web.Abort(http.StatusNotFound)
	}
	run, found, err := cfg.Detail(r.Context(), workflow.From(r.Context()).Store(), workflow.RunID(id), diagnostics)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}
	run.Path = PanelURL(r, workflowMonitorPath+"/"+url.PathEscape(run.ID))
	if !diagnostics && workflowPermission(r.Context(), WorkflowsErrorsView) == nil {
		run.DiagnosticPath = run.Path + "/diagnostics"
	}
	return renderMonitor(workflowMonitorPageName, workflowRunScreen(r, run, diagnostics))
}

func cloneWorkflowVisibility(cfg WorkflowMonitorConfig) WorkflowMonitorConfig {
	scenarios := maps.Clone(cfg.Scenarios)
	for key, scenario := range scenarios {
		scenario.Steps = maps.Clone(scenario.Steps)
		scenario.SafeErrors = maps.Clone(scenario.SafeErrors)
		scenarios[key] = scenario
	}
	cfg.Scenarios = scenarios
	return cfg
}
