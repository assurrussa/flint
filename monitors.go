package flint

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/laravelmodel"
	modadminauth "github.com/assurrussa/flint/internal/modules/adminauth"
	"github.com/assurrussa/flint/internal/modules/auditlog"
	"github.com/assurrussa/flint/internal/modules/monitor"
	"github.com/assurrussa/flint/internal/modules/workflowmonitor"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	// AuditView permits reading event headers within explicitly granted scopes.
	AuditView = auditlog.AuditView
	// QueuesView permits reading the configured queue snapshots.
	QueuesView          = monitor.QueuesView
	WorkflowsView       = workflowmonitor.View
	WorkflowsErrorsView = workflowmonitor.ErrorsView
)

type (
	// AuditFilter selects a page of event headers. Until is an exclusive bound.
	AuditFilter = auditlog.AuditFilter
	// AuditSource describes a server-owned journal database. A nil connection uses the application pool.
	AuditSource = auditlog.Source

	// QueueMonitorTarget names one queue the host is willing to expose to
	// operators. An empty connection or queue uses the native Laravel default.
	QueueMonitorTarget = monitor.QueueMonitorTarget
	// QueueMonitorOptions configures read-only queue monitoring targets and
	// optional host-owned queue snapshots.
	QueueMonitorOptions = monitor.QueueMonitorOptions
	// QueueSnapshot reports queue depth and optional timing from a host source.
	// A nil count or zero timestamp is unknown; a pointer to zero is a known count.
	QueueSnapshot = monitor.QueueSnapshot
	// QueueSnapshotSource reads one queue from a host-owned backend. Flint calls
	// Read on the authorized queue page only. Read must respect the supplied
	// context deadline and must not enqueue, claim or mutate work.
	QueueSnapshotSource = monitor.QueueSnapshotSource

	// WorkflowMonitorScenario describes an explicitly visible workflow type.
	WorkflowMonitorScenario = workflowmonitor.Scenario
	// WorkflowMonitorConfig controls which native runs a panel may show.
	WorkflowMonitorConfig = workflowmonitor.Config

	// Failure describes the server error offered to Config.DiagnoseError. Operation
	// uses the registered route pattern and HTTP method, without path values or query data.
	Failure = panelweb.Failure
	// Diagnostic is the browser-safe code and reason approved by the host.
	// Both are required to expose the diagnostic.
	Diagnostic = panelweb.Diagnostic
)

// AuditLog adds a read-only, scoped event list. It neither installs the
// journal's migrations nor grants access to record snapshots.
func AuditLog() Module { return AuditLogFrom() }

// AuditLogFrom exposes one selected journal at a time. Sources are checked on every request.
func AuditLogFrom(sources ...AuditSource) Module {
	sources = slices.Clone(sources)
	module := auditlog.Module(func(ctx context.Context) *auditlog.Service { return From(ctx).operations.Load().auditLog })
	panelweb.SetCompileHooks(&module, func(raw any) error {
		ctx, ok := raw.(*compileContext)
		if !ok {
			return errors.New("flint: invalid audit log compile context")
		}
		service, err := auditlog.New(ctx.panel.config.Journal, ctx.operations.resources, ctx.panel.config.access != nil, sources...)
		if err != nil {
			return err
		}
		ctx.operations.auditLog = service
		return nil
	}, nil)
	return module
}

// AuditEvents runs the same policy as the HTTP log and never returns
// snapshot contents, arbitrary metadata or counts of inaccessible events.
func (s HistoryService) AuditEvents(ctx context.Context, f AuditFilter) (HistoryPage, error) {
	// A resource hook may be running on a different writer. Never interpret
	// that transaction as the application journal or use it for admission.
	if laravelmodel.UsesSeparateWriter(ctx) {
		return HistoryPage{}, resource.ErrForbidden
	}
	ctx, ops, err := s.panel.readOperationContext(ctx)
	if err != nil {
		return HistoryPage{}, err
	}
	return ops.auditLog.List(ctx, f)
}

// QueueMonitor exposes read-only depths from Laravel's configured queue drivers
// and optional host-owned queue snapshots. It requires Flint Access and never
// registers queues, jobs, or migrations.
func QueueMonitor(options QueueMonitorOptions) Module {
	return monitor.QueueModule(options, modadminauth.Text)
}

// WorkflowMonitor adds optional read-only views of the native Laravel journal.
// It requires AccessConfig and does not register workflows or queue jobs.
func WorkflowMonitor(cfg WorkflowMonitorConfig) Module { return monitor.WorkflowModule(cfg) }

func (h *panelHandler) serverFailure(r *web.Request, failed *web.Response, authorized bool) *web.Response {
	handler := panelweb.FailureHandler{
		HomeURL: h.config.HomeURL, Inertia: h.inertiaMiddleware(), DiagnoseError: h.config.DiagnoseError,
	}
	return handler.ServerFailure(r, failed, authorized)
}

func (h *panelHandler) ssoFailure(r *web.Request) *web.Response {
	// The SDK folds pending refreshes and other verification failures into
	// one public error. Never log the provider error, URL, body or proof.
	slog.WarnContext(r, "Flint SSO verification unavailable",
		"reason", "sso_unavailable", "status", http.StatusServiceUnavailable,
		"requestId", r.ID(), "method", r.Method, "route", r.Route().Name,
		"requestCanceled", r.Context().Err() != nil)
	var retry string
	if adminauth.ForegroundNavigation(r) {
		retry = h.admin.Target(r.URL.RequestURI())
	}
	handler := panelweb.FailureHandler{HomeURL: h.config.HomeURL, Inertia: h.inertiaMiddleware()}
	// Keep native history protection while the error page renders with
	// the session detached. No credentials are included in the page props.
	binding := adminauth.DocumentSessionBinding(r)
	r = panelweb.WithNoticeLocale(r, modadminauth.GuestLanguage(r))
	r = view.Share(h.identityFailureRequest(r), "flintSessionBinding", func() string { return binding })
	res := handler.SSOFailure(r, h.admin.LoginReturningTo(retry), retry)
	// Only rejection before dispatch proves that the write did not run.
	// A GET after a successful mutation can also fail its identity check.
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		res.WithHeader("X-Flint-Auth-Rejected", "sso-unavailable")
	}
	return res
}
