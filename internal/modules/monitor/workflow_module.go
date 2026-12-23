package monitor

import (
	"context"
	"errors"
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
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

const (
	workflowSummaryView = "summary"
	workflowRunPath     = workflowmonitor.Path + "/{id}"
)

// WorkflowModule adds optional read-only views of the native Laravel journal.
// It requires AccessConfig and does not register workflows or queue jobs.
func WorkflowModule(cfg workflowmonitor.Config) panelweb.Module {
	cfg = workflowmonitor.CloneVisibility(cfg)
	module := panelweb.Module{
		ID:    workflowmonitor.ModuleID,
		Pages: []string{WorkflowsPage},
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
		Navigation: []panelweb.Navigation{{
			ID: workflowmonitor.ModuleID, Path: workflowmonitor.Path, Title: "Workflows", Parent: panelweb.HomeDestination, Order: 85,
			Titles: map[string]string{"ru": "Сценарии"}, Authorize: canViewWorkflows,
		}},
		Share: shareWorkflowSummaryNavigation,
		Routes: []panelweb.Route{
			{
				Method: http.MethodGet, Path: workflowmonitor.Path, Destination: workflowmonitor.ModuleID, Page: WorkflowsPage,
				Permission: workflowmonitor.View, Handler: func(r *web.Request) *web.Response { return workflowListPage(r, cfg) },
			},
			panelweb.Route{
				Method: http.MethodGet, Path: workflowRunPath, Page: WorkflowsPage,
				Permission: workflowmonitor.View, Handler: func(r *web.Request) *web.Response { return workflowDetailPage(r, cfg, false) },
			}.WithNavigation(panelweb.Navigation{
				ID: workflowmonitor.ModuleID + ".run", Title: "Workflow run", Parent: workflowmonitor.ModuleID, Hidden: true,
				Titles: map[string]string{"ru": "Запуск сценария"},
			}),
			panelweb.Route{
				Method: http.MethodGet, Path: workflowRunPath + "/diagnostics", Page: WorkflowsPage,
				Permission: workflowmonitor.ErrorsView, Authorize: canViewWorkflows,
				Handler: func(r *web.Request) *web.Response { return workflowDetailPage(r, cfg, true) },
			}.WithNavigation(panelweb.Navigation{
				ID: workflowmonitor.ModuleID + ".diagnostics", Title: "Diagnostics", Parent: workflowmonitor.ModuleID, Hidden: true,
				Titles: map[string]string{"ru": "Диагностика"},
			}),
		},
	}
	return module
}

// The summary reuses the list route. Extend the authorized list trail without
// registering a second route or exposing the summary in the sidebar.
func shareWorkflowSummaryNavigation(r *web.Request, state *panelweb.PanelState) error {
	if state.Destination != workflowmonitor.ModuleID || r.URL.Query().Get("view") != workflowSummaryView {
		return nil
	}
	crumbs, ok := state.Props["breadcrumbs"].([]panelweb.NavigationItem)
	if !ok || len(crumbs) == 0 || crumbs[len(crumbs)-1].ID != workflowmonitor.ModuleID {
		return nil
	}
	crumbs = slices.Clone(crumbs)
	parent := &crumbs[len(crumbs)-1]
	parent.URL = panelURL(r, workflowmonitor.Path)
	panelweb.StateData(state).Back = *parent
	state.Props["breadcrumbs"] = append(crumbs, panelweb.NavigationItem{
		ID: workflowmonitor.ModuleID + ".summary", Title: WorkflowSummaryTitle,
		Titles: map[string]string{"ru": "Статистика сценариев"},
	})
	return nil
}

func canViewWorkflows(r *web.Request) error {
	err := workflowPermission(r.Context(), workflowmonitor.View)
	if errors.Is(err, rbac.ErrDenied) {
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

func workflowListPage(r *web.Request, cfg workflowmonitor.Config) *web.Response {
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
	runs, err := workflowmonitor.List(ctx, cfg, store, scenario)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	return RenderWorkflows(panelURL(r, workflowmonitor.Path), cfg.Scenarios[scenario].Title, runs, summary)
}

func workflowSummaryEnabled(ctx context.Context, cfg workflowmonitor.Config, store workflow.Store) bool {
	if !cfg.DefaultJournalSummary || cfg.AllowRun != nil {
		return false
	}
	_, native := store.(*workflow.DatabaseStore)
	selected := config.From(ctx).Workflow.Store
	return native && (selected == "" || selected == queueDatabaseDriver)
}

func workflowSummaryPage(r *web.Request, cfg workflowmonitor.Config, enabled bool) *web.Response {
	if !enabled {
		return web.Abort(http.StatusNotFound)
	}
	window := r.URL.Query().Get("window")
	now := time.Now().UTC()
	var cutoff time.Time
	switch window {
	case "", WindowDay:
		window = WindowDay
		cutoff = now.Add(-24 * time.Hour)
	case WindowWeek:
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
	rows, err := workflowmonitor.Summary(ctx, cfg, db.From(ctx), cutoff, now)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	return RenderWorkflowSummary(panelURL(r, workflowmonitor.Path), rows, window)
}

func workflowDetailPage(r *web.Request, cfg workflowmonitor.Config, diagnostics bool) *web.Response {
	id := r.PathValue("id")
	if id == "" || len(id) > 64 {
		return web.Abort(http.StatusNotFound)
	}
	run, found, err := workflowmonitor.Detail(r.Context(), cfg, workflow.From(r.Context()).Store(), workflow.RunID(id), diagnostics)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}
	run.Path = panelURL(r, workflowmonitor.Path+"/"+url.PathEscape(run.ID))
	if !diagnostics && workflowPermission(r.Context(), workflowmonitor.ErrorsView) == nil {
		run.DiagnosticPath = run.Path + "/diagnostics"
	}
	return RenderWorkflowRun(panelURL(r, workflowmonitor.Path), run, diagnostics)
}
