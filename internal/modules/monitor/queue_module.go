package monitor

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/queue"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/modules/workflowmonitor"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

const (
	// QueuesView permits reading the configured queue snapshots.
	QueuesView          = "queues:view"
	queueMonitorID      = "flint.queues"
	queueMonitorPath    = "/queues"
	queueMonitorLimit   = 12
	queueMonitorTimeout = 2 * time.Second
)

// QueueMonitorTarget names one queue the host is willing to expose to
// operators. An empty connection or queue uses the native Laravel default.
type QueueMonitorTarget struct {
	Title      string
	Connection string
	Queue      string
	// DatabaseJobs opts this configured target into inspection of Laravel's built-in
	// database queue. Do not enable it on custom or overridden queue connections.
	DatabaseJobs bool
	// Workflows is the same visibility policy used by this panel's WorkflowMonitor.
	// Nil disables workflow links and cleanup; ordinary queue metadata remains visible.
	Workflows *workflowmonitor.Config
}

// QueueMonitorOptions configures read-only queue monitoring targets and
// optional host-owned queue snapshots.
type QueueMonitorOptions struct {
	Targets   []QueueMonitorTarget
	Snapshots []QueueSnapshotSource
}

type Translate func(lang, text string) string

// QueueModule exposes read-only depths from Laravel's configured queue drivers
// and optional host-owned queue snapshots. It requires Flint Access and never
// registers queues, jobs, or migrations.
func QueueModule(options QueueMonitorOptions, translate Translate) panelweb.Module {
	sources := slices.Clone(options.Snapshots)
	targets := slices.Clone(options.Targets)
	for i, t := range targets {
		if t.Workflows != nil {
			policy := workflowmonitor.CloneVisibility(*t.Workflows)
			targets[i].Workflows = &policy
		}
	}
	module := panelweb.Module{
		ID:       queueMonitorID,
		Pages:    []string{QueuesPage},
		Validate: func() error { return errors.Join(validateQueueTargets(targets), validateQueueSnapshotSources(sources)) },
		Navigation: []panelweb.Navigation{{
			ID: queueMonitorID, Path: queueMonitorPath, Title: QueuesTitle, Parent: panelweb.HomeDestination, Order: 86,
			Titles: map[string]string{"ru": "Очереди"}, Authorize: canViewQueues,
		}},
		Routes: []panelweb.Route{{
			Method: http.MethodGet, Path: queueMonitorPath, Destination: queueMonitorID, Permission: QueuesView,
			Page:    QueuesPage,
			Handler: func(r *web.Request) *web.Response { return queueMonitorPage(r, targets, sources) },
		}},
	}
	if slices.ContainsFunc(targets, func(t QueueMonitorTarget) bool { return t.DatabaseJobs }) {
		module.Routes = append(module.Routes,
			panelweb.Route{
				Method: http.MethodGet, Path: queueJobsPath, Permission: QueuesView,
				Page:    QueueJobsPage,
				Handler: func(r *web.Request) *web.Response { return queueJobsPage(r, targets, translate) },
			}.WithNavigation(panelweb.Navigation{
				ID: queueMonitorID + ".jobs", Title: "Queued tasks", Parent: queueMonitorID, Hidden: true,
				Titles: map[string]string{"ru": "Задачи очереди"},
			}),
			panelweb.Route{
				Method: http.MethodPost, Path: queueJobsPath + "/{id}/remove", Permission: QueuesView,
				Authorize: func(r *web.Request) error { return accesscheck.IndependentOwner(r.Context()) },
				Handler:   func(r *web.Request) *web.Response { return removeQueueJob(r, targets) },
			},
		)
		module.Pages = append(module.Pages, QueueJobsPage)
	}
	return module
}

func validateQueueTargets(targets []QueueMonitorTarget) error {
	if len(targets) == 0 || len(targets) > queueMonitorLimit {
		return errors.New("queue monitoring requires between one and twelve configured targets")
	}
	seen := map[[2]string]bool{}
	for _, target := range targets {
		key := [2]string{target.Connection, target.Queue}
		if strings.TrimSpace(target.Title) == "" || seen[key] {
			return errors.New("queue monitoring requires a title and a unique connection/queue pair for each target")
		}
		seen[key] = true
	}
	return nil
}

func canViewQueues(r *web.Request) error {
	decision := accesscheck.From(r.Context())
	if decision == nil {
		return resource.ErrForbidden
	}
	err := decision.Check(r.Context(), QueuesView)
	if errors.Is(err, rbac.ErrDenied) {
		return resource.ErrForbidden
	}
	return err
}

func queueMonitorPage(r *web.Request, targets []QueueMonitorTarget, sources []QueueSnapshotSource) *web.Response {
	ctx, cancel := context.WithTimeout(r.Context(), queueMonitorTimeout)
	defer cancel()
	native := queue.From(ctx)
	rows := make([]Queue, 0, len(targets))
	for i, target := range targets {
		row := queueMonitorDepth(ctx, native, target)
		if _, ok := queueJobsSource(ctx, target); ok {
			row.JobsURL = panelURL(r, queueMonitorPath+"/"+strconv.Itoa(i)+"/jobs")
		}
		rows = append(rows, row)
	}
	return RenderQueues(rows, readQueueSnapshots(ctx, sources))
}

func queueMonitorDepth(ctx context.Context, native *queue.Queue, target QueueMonitorTarget) Queue {
	row := Queue{Title: target.Title, Status: Unavailable}
	if ctx.Err() != nil {
		return row
	}
	connection := target.Connection
	if connection == "" {
		connection = native.DefaultConnection()
	}
	if err := native.CheckConnection(connection); err != nil {
		return row
	}
	counts, supported, err := native.Sizes(ctx, connection, target.Queue)
	switch {
	case err != nil:
		return row
	case !supported:
		row.Status = Unsupported
	default:
		row.Status = Available
		row.Pending, row.Delayed, row.Reserved = counts.Pending, counts.Delayed, counts.Reserved
		if counts.Pending != 0 && !counts.OldestPending.IsZero() {
			row.Oldest = counts.OldestPending.UTC().Format(time.RFC3339)
		}
	}
	return row
}

func panelURL(r *web.Request, path string) string {
	return panelweb.URL(panelweb.BasePath(r.Context()), path)
}
