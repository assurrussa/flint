package flint

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/url"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
	"go.laravel.com/workflow"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/modules/workflowmonitor"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	WorkflowsView       = "workflows:view"
	WorkflowsErrorsView = "workflows:errors:view"
	workflowMonitorID   = "flint.workflows"
	workflowMonitorPath = "/workflows"
	workflowRunPath     = workflowMonitorPath + "/{id}"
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
		ID: workflowMonitorID,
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
			ID: workflowMonitorID, Path: workflowMonitorPath, Title: "Workflows", Order: 85,
			Titles: map[string]string{"ru": "Сценарии"}, Authorize: canViewWorkflows,
		}},
		Routes: []Route{
			{
				Method: http.MethodGet, Path: workflowMonitorPath, Destination: workflowMonitorID,
				Permission: WorkflowsView, Handler: func(r *web.Request) *web.Response { return workflowListPage(r, cfg) },
			},
			{
				Method: http.MethodGet, Path: workflowRunPath, Destination: workflowMonitorID,
				Permission: WorkflowsView, Handler: func(r *web.Request) *web.Response { return workflowDetailPage(r, cfg, false) },
			},
			{
				Method: http.MethodGet, Path: workflowRunPath + "/diagnostics", Destination: workflowMonitorID,
				Permission: WorkflowsErrorsView, Authorize: canViewWorkflows,
				Handler: func(r *web.Request) *web.Response { return workflowDetailPage(r, cfg, true) },
			},
		},
	}
	for _, route := range module.Routes {
		panelweb.DeclareNativePage(&module, route.Path)
	}
	return module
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
	if !hasMonitorShell(r) && r.Header.Get("X-Inertia") != "" {
		return inertia.Location(PanelURL(r, workflowMonitorPath))
	}
	runs, err := cfg.List(r.Context(), workflow.From(r.Context()).Store())
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	for i := range runs {
		runs[i].Path = PanelURL(r, workflowMonitorPath+"/"+url.PathEscape(runs[i].ID))
	}
	if hasMonitorShell(r) {
		return renderMonitor(workflowMonitorPageName, workflowScreen(runs))
	}
	return workflowMonitorView(r, map[string]any{"Runs": runs})
}

func workflowDetailPage(r *web.Request, cfg WorkflowMonitorConfig, diagnostics bool) *web.Response {
	id := r.PathValue("id")
	if id == "" || len(id) > 64 {
		return web.Abort(http.StatusNotFound)
	}
	if !hasMonitorShell(r) && r.Header.Get("X-Inertia") != "" {
		return inertia.Location(r.URL.EscapedPath())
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
	if hasMonitorShell(r) {
		return renderMonitor(workflowMonitorPageName, workflowRunScreen(r, run, diagnostics))
	}
	return workflowMonitorView(r, map[string]any{"Run": run, "Diagnostics": diagnostics})
}

func workflowMonitorView(r *web.Request, data map[string]any) *web.Response {
	data["Home"] = PanelURL(r, "/")
	data["List"] = PanelURL(r, workflowMonitorPath)
	data["Lang"] = panelweb.NoticeLocale(r)
	return web.View("flint::workflow-monitor", data).WithHeader("Cache-Control", "private, no-store")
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
