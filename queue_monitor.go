package flint

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	// QueuesView permits reading the configured Laravel queue totals.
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
}

// QueueMonitor exposes read-only depths from Laravel's configured queue drivers.
// It requires Flint Access and never registers queues, jobs, or migrations.
func QueueMonitor(targets ...QueueMonitorTarget) Module {
	targets = slices.Clone(targets)
	module := Module{
		ID:       queueMonitorID,
		Validate: func() error { return validateQueueTargets(targets) },
		Navigation: []Navigation{{
			ID: queueMonitorID, Path: queueMonitorPath, Title: "Queues", Order: 86,
			Titles: map[string]string{"ru": "Очереди"}, Authorize: canViewQueues,
		}},
		Routes: []Route{{
			Method: http.MethodGet, Path: queueMonitorPath, Destination: queueMonitorID, Permission: QueuesView,
			Handler: func(r *web.Request) *web.Response { return queueMonitorPage(r, targets) },
		}},
	}
	panelweb.DeclareNativePage(&module, queueMonitorPath)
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
	Title, Oldest, Status      string
	Pending, Delayed, Reserved int64
}

func queueMonitorPage(r *web.Request, targets []QueueMonitorTarget) *web.Response {
	if !hasMonitorShell(r) && r.Header.Get("X-Inertia") != "" {
		return inertia.Location(PanelURL(r, queueMonitorPath))
	}
	ctx, cancel := context.WithTimeout(r.Context(), queueMonitorTimeout)
	defer cancel()
	native := queue.From(ctx)
	rows := make([]queueMonitorRow, 0, len(targets))
	for _, target := range targets {
		rows = append(rows, queueMonitorDepth(ctx, native, target))
	}
	if hasMonitorShell(r) {
		return renderMonitor(queueMonitorPageName, queueScreen(rows))
	}
	return web.View("flint::queue-monitor", map[string]any{
		"Home": PanelURL(r, "/"), "Lang": panelweb.NoticeLocale(r), "Rows": rows,
	}).WithHeader("Cache-Control", "private, no-store")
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
		row.Status = "available"
		row.Pending, row.Delayed, row.Reserved = counts.Pending, counts.Delayed, counts.Reserved
		if counts.Pending != 0 && !counts.OldestPending.IsZero() {
			row.Oldest = counts.OldestPending.UTC().Format(time.RFC3339)
		}
	}
	return row
}
