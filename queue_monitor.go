package flint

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
	"github.com/assurrussa/flint/resource"
)

const (
	// QueuesView permits reading the configured queue snapshots.
	QueuesView            = "queues:view"
	queueMonitorID        = "flint.queues"
	queueMonitorPath      = "/queues"
	queueMonitorLimit     = 12
	queueMonitorAvailable = "available"
	queueMonitorTimeout   = 2 * time.Second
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
	Workflows *WorkflowMonitorConfig
}

// QueueMonitor exposes read-only depths from Laravel's configured queue drivers.
// It requires Flint Access and never registers queues, jobs, or migrations.
func QueueMonitor(targets ...QueueMonitorTarget) Module {
	return queueMonitor(nil, targets)
}

// QueueMonitorWithSnapshots adds host-owned queue snapshots next to the native
// Laravel metrics. It never inspects or operates on a host source's jobs.
func QueueMonitorWithSnapshots(sources []QueueSnapshotSource, targets ...QueueMonitorTarget) Module {
	return queueMonitor(slices.Clone(sources), targets)
}

func queueMonitor(sources []QueueSnapshotSource, targets []QueueMonitorTarget) Module {
	targets = slices.Clone(targets)
	for i, t := range targets {
		if t.Workflows != nil {
			policy := cloneWorkflowVisibility(*t.Workflows)
			targets[i].Workflows = &policy
		}
	}
	module := Module{
		ID:       queueMonitorID,
		Pages:    []string{queueMonitorPageName},
		Validate: func() error { return errors.Join(validateQueueTargets(targets), validateQueueSnapshotSources(sources)) },
		Navigation: []Navigation{{
			ID: queueMonitorID, Path: queueMonitorPath, Title: queuesKey, Parent: HomeDestination, Order: 86,
			Titles: map[string]string{"ru": "Очереди"}, Authorize: canViewQueues,
		}},
		Routes: []Route{{
			Method: http.MethodGet, Path: queueMonitorPath, Destination: queueMonitorID, Permission: QueuesView,
			Page:    queueMonitorPageName,
			Handler: func(r *web.Request) *web.Response { return queueMonitorPage(r, targets, sources) },
		}},
	}
	if slices.ContainsFunc(targets, func(t QueueMonitorTarget) bool { return t.DatabaseJobs }) {
		module.Routes = append(module.Routes,
			Route{
				Method: http.MethodGet, Path: queueJobsPath, Permission: QueuesView,
				Page:    queueJobsPageName,
				Handler: func(r *web.Request) *web.Response { return queueJobsPage(r, targets) },
			}.WithNavigation(Navigation{
				ID: queueMonitorID + ".jobs", Title: "Queued tasks", Parent: queueMonitorID, Hidden: true,
				Titles: map[string]string{"ru": "Задачи очереди"},
			}),
			Route{
				Method: http.MethodPost, Path: queueJobsPath + "/{id}/remove", Permission: QueuesView,
				Authorize: invitationOwner, Handler: func(r *web.Request) *web.Response { return removeQueueJob(r, targets) },
			},
		)
		module.Pages = append(module.Pages, queueJobsPageName)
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
	if errors.Is(err, ErrAccessDenied) {
		return resource.ErrForbidden
	}
	return err
}

type queueMonitorRow struct {
	Title, Oldest, Status, JobsURL string
	Pending, Delayed, Reserved     int64
}

func queueMonitorPage(r *web.Request, targets []QueueMonitorTarget, sources []QueueSnapshotSource) *web.Response {
	ctx, cancel := context.WithTimeout(r.Context(), queueMonitorTimeout)
	defer cancel()
	native := queue.From(ctx)
	rows := make([]queueMonitorRow, 0, len(targets))
	for i, target := range targets {
		row := queueMonitorDepth(ctx, native, target)
		if _, ok := queueJobsSource(ctx, target); ok {
			row.JobsURL = PanelURL(r, queueMonitorPath+"/"+strconv.Itoa(i)+"/jobs")
		}
		rows = append(rows, row)
	}
	screen := queueScreen(rows)
	if len(sources) != 0 {
		screen.Snapshots = commonQueueSnapshotTable(ctx, rows, sources)
	}
	return renderMonitor(queueMonitorPageName, screen)
}

func queueMonitorDepth(ctx context.Context, native *queue.Queue, target QueueMonitorTarget) queueMonitorRow {
	row := queueMonitorRow{Title: target.Title, Status: "unavailable"}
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
		row.Status = "unsupported"
	default:
		row.Status = queueMonitorAvailable
		row.Pending, row.Delayed, row.Reserved = counts.Pending, counts.Delayed, counts.Reserved
		if counts.Pending != 0 && !counts.OldestPending.IsZero() {
			row.Oldest = counts.OldestPending.UTC().Format(time.RFC3339)
		}
	}
	return row
}
