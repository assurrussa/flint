package flint

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/web"
	"go.laravel.com/workflow"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbacsql"
)

const (
	queueDatabaseDriver = "database"
	queueJobsPath       = queueMonitorPath + "/{target}/jobs"
	queueJobLimit       = 50
	queueDelayedKey     = "Delayed"
	nativeWakeJob       = "laravel.workflow.advance"
)

var (
	queueUUID          = regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")
	errQueueJobChanged = errors.New("queue task is no longer eligible for removal")
)

type queueJobSource struct{ table, connection, database, name string }

func queueJobsSource(ctx context.Context, t QueueMonitorTarget) (queueJobSource, bool) {
	if !t.DatabaseJobs {
		return queueJobSource{}, false
	}
	native := queue.From(ctx)
	name := t.Connection
	if name == "" {
		name = native.DefaultConnection()
	}
	cfg, ok := config.From(ctx).Queue.Connections[name]
	if !ok || cfg.Driver != queueDatabaseDriver || cfg.Table == "" || native.CheckConnection(name) != nil {
		return queueJobSource{}, false
	}
	target := t.Queue
	if target == "" {
		target, ok = native.QueueOf(name)
		if !ok {
			return queueJobSource{}, false
		}
	}
	return queueJobSource{cfg.Table, name, cfg.Connection, target}, true
}

func (s queueJobSource) writer(ctx context.Context) context.Context {
	if s.database != "" {
		ctx = db.Connection(ctx, s.database)
	} else {
		// In Laravel Go v0.2.0, db.From falls back to the application's
		// default DB when no non-nil query connection is bound. Clear the
		// request's selection to match how Laravel constructs the queue.
		var applicationDefault *db.DB
		ctx = applicationDefault.Context(ctx)
	}
	return db.From(ctx).Writer().Context(ctx)
}
func (s queueJobSource) jobs() *db.Query { return db.Table(s.table).Where("queue", "=", s.name) }

type queueJobRecord struct {
	ID          int64
	Attempts    int
	AvailableAt time.Time
	ReservedAt  *time.Time
	Envelope    string
}

// Limit how much private job data ever leaves the database. Only the versioned
// allowlisted projection below can reach the HTTP response. Oversized or unknown
// envelopes remain countable, but cannot produce links or actions.
func (s queueJobSource) projection() *db.Query {
	return s.jobs().Select("id", "attempts", "available_at", "reserved_at").SelectRaw("substr(payload, 1, 8193) AS envelope")
}

type wakeEnvelope struct {
	Version int    `json:"version"`
	ID      string `json:"id"`
	Job     string `json:"job"`
	Data    struct {
		RunID string `json:"run_id"` //nolint:tagliatelle // Laravel queue wire format.
	} `json:"data"`
}

func (row queueJobRecord) wake() (e wakeEnvelope, valid, standalone bool) {
	if len(row.Envelope) > 8192 || json.Unmarshal([]byte(row.Envelope), &e) != nil ||
		e.Version != 1 || e.Job != nativeWakeJob || !queueUUID.MatchString(e.ID) || !queueUUID.MatchString(e.Data.RunID) {
		return e, false, false
	}
	var keys map[string]any
	if json.Unmarshal([]byte(row.Envelope), &keys) != nil {
		return e, false, false
	}
	for k := range keys {
		switch k {
		case "version", "id", "job", "data", "dispatched_at", "trace", "context", "hidden_context":
		default:
			return e, true, false
		}
	}
	return e, true, true
}

func (row queueJobRecord) status(now time.Time) string {
	switch {
	case row.ReservedAt != nil && row.ReservedAt.After(now.Add(-queue.Lease)):
		return "Reserved"
	case row.ReservedAt == nil && row.AvailableAt.After(now):
		return queueDelayedKey
	default:
		return queuePendingKey
	}
}

type queueJobAction struct {
	URL          string `json:"url"`
	Confirmation string `json:"confirmation"`
}

func (s queueJobSource) visibleRun(
	ctx context.Context, t QueueMonitorTarget, id string,
) (workflow.RunRecord, string, bool, error) {
	if t.Workflows == nil {
		return workflow.RunRecord{}, "", false, nil
	}
	if err := workflowPermission(ctx, WorkflowsView); err != nil {
		return workflow.RunRecord{}, "", false, nil //nolint:nilerr // Never disclose run metadata without workflow visibility.
	}
	run, found, err := workflow.From(ctx).Store().Find(ctx, workflow.RunID(id))
	if err != nil || !found || string(run.ID) != id || run.Queue != s.name || run.Connection != s.connection {
		return workflow.RunRecord{}, "", false, err
	}
	scenario, allowed := t.Workflows.Scenarios[run.Workflow]
	if !allowed || (t.Workflows.AllowRun != nil && !t.Workflows.AllowRun(ctx, run.Workflow, run.ID)) {
		return workflow.RunRecord{}, "", false, nil
	}
	return run, scenario.Title, true, nil
}

func (s queueJobSource) removable(ctx context.Context, row queueJobRecord, run workflow.RunRecord, standalone bool) bool {
	// The audit lives on the panel DB. Named queue DBs remain read-only. Native completed
	// runs cannot retry (failed runs can); never interfere with reserved/leased work.
	_, native := workflow.From(ctx).Store().(*workflow.DatabaseStore)
	return native && s.database == "" && standalone && row.ReservedAt == nil && run.Status == workflow.Completed
}

func targetForJobs(r *web.Request, targets []QueueMonitorTarget) (QueueMonitorTarget, queueJobSource, bool) {
	i, err := strconv.Atoi(r.PathValue("target"))
	if err != nil || i < 0 || i >= len(targets) {
		return QueueMonitorTarget{}, queueJobSource{}, false
	}
	target := targets[i]
	s, ok := queueJobsSource(r.Context(), target)
	return target, s, ok
}

func queueJobsPage(r *web.Request, targets []QueueMonitorTarget) *web.Response {
	t, s, ok := targetForJobs(r, targets)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	ctx, cancel := context.WithTimeout(r.Context(), queueMonitorTimeout)
	defer cancel()
	q := s.projection().OrderBy("id").Limit(queueJobLimit + 1)
	if v := r.URL.Query().Get("after"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			return web.Abort(http.StatusBadRequest)
		}
		q = q.Where("id", ">", id)
	}
	rows, err := q.Get[queueJobRecord](s.writer(ctx))
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	path := PanelURL(r, queueMonitorPath+"/"+r.PathValue("target")+"/jobs")
	screen := monitorScreen{
		Title: monitorCell{Text: t.Title}, Description: "Queued tasks",
		Columns: []string{"Job ID", "Task", monitorStatusKey, "Eligible from", "Attempts", "Workflow", "Actions"},
		Empty:   "No queued tasks",
		Rows:    make([][]monitorCell, 0, len(rows)), Links: []monitorCell{{Key: queuesKey, URL: PanelURL(r, queueMonitorPath)}},
	}
	if len(rows) > queueJobLimit {
		rows = rows[:queueJobLimit]
		next := path + "?after=" + strconv.FormatInt(rows[len(rows)-1].ID, 10)
		screen.Links = append(screen.Links, monitorCell{Key: "Next page", URL: next})
	}
	owner := invitationOwner(r) == nil
	now := date.Now(ctx)
	lang := panelweb.NoticeLocale(r)
	for _, row := range rows {
		typ, linked, action := s.jobCells(r.WithContext(ctx), t, row, path, owner)
		status := row.status(now)
		available := monitorCell{Time: row.AvailableAt.UTC().Format(time.RFC3339), LocalTime: true}
		if status == queueDelayedKey {
			available.Note = &monitorCell{Text: queueEligibilityDelay(lang, row.AvailableAt.Sub(now))}
		}
		screen.Rows = append(screen.Rows, []monitorCell{
			monitorNumber(row.ID), typ,
			{Key: status},
			available,
			monitorNumber(int64(row.Attempts)), linked, action,
		})
	}
	return renderMonitor(queueJobsPageName, screen)
}

func queueEligibilityDelay(lang string, delay time.Duration) string {
	minutes := int64(delay / time.Minute)
	switch {
	case minutes == 0:
		return authText(lang, "In less than a minute")
	case minutes < 60:
		return fmt.Sprintf(authText(lang, "In %d min"), minutes)
	default:
		return fmt.Sprintf(authText(lang, "In %d h %02d min"), minutes/60, minutes%60)
	}
}

func (s queueJobSource) jobCells(
	r *web.Request, t QueueMonitorTarget, row queueJobRecord, path string, owner bool,
) (typ, linked, action monitorCell) {
	ctx := r.Context()
	typ.Key = "Application task"
	e, wake, standalone := row.wake()
	if !wake {
		return typ, linked, action
	}
	typ.Key = "Workflow wake-up"
	run, title, visible, err := s.visibleRun(ctx, t, e.Data.RunID)
	if err != nil {
		linked.Key = "Workflow status unavailable"
	}
	if !visible {
		return typ, linked, action
	}
	linked = monitorCell{
		Text: title, URL: PanelURL(r, workflowMonitorPath+"/"+e.Data.RunID),
		Note: &monitorCell{Key: monitorStatus(string(run.Status)).Key},
	}
	if !s.removable(ctx, row, run, standalone) {
		return typ, linked, action
	}
	typ.Note = &monitorCell{Key: "The workflow has finished; this wake-up does no work."}
	if owner {
		action = monitorCell{Key: "Remove queued wake-up", Remove: &queueJobAction{
			URL: path + "/" + strconv.FormatInt(row.ID, 10) + "/remove", Confirmation: e.ID,
		}}
	}
	return typ, linked, action
}

func removeQueueJob(r *web.Request, targets []QueueMonitorTarget) *web.Response {
	t, s, ok := targetForJobs(r, targets)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var form struct {
		Confirmation string `json:"confirmation"`
	}
	if err != nil || id <= 0 || r.BindInto(&form) != nil || !queueUUID.MatchString(form.Confirmation) {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	p, _ := PrincipalFrom(r)
	actor, err := strconv.ParseInt(p.Subject, 10, 64)
	if err != nil || actor <= 0 {
		return web.Abort(http.StatusForbidden)
	}
	ctx, cancel := context.WithTimeout(adminauth.WithOperation(r.Context()), queueMonitorTimeout)
	defer cancel()
	err = s.remove(ctx, t, id, form.Confirmation, actor)
	switch {
	case errors.Is(err, rbac.ErrDenied):
		return web.Abort(http.StatusForbidden)
	case errors.Is(err, errQueueJobChanged):
		return web.Abort(http.StatusConflict)
	case err != nil:
		return web.Abort(http.StatusServiceUnavailable)
	}
	if r.Header.Get("Accept") == "application/json" {
		return web.NoContent()
	}
	return web.Redirect(PanelURL(r, queueMonitorPath+"/"+r.PathValue("target")+"/jobs")).WithStatus(http.StatusSeeOther)
}

func (s queueJobSource) remove(ctx context.Context, t QueueMonitorTarget, id int64, confirmation string, actor int64) error {
	if s.database != "" {
		return errQueueJobChanged
	}
	read := s.projection().Where("id", "=", id)
	rows, err := read.Get[queueJobRecord](s.writer(ctx))
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return errQueueJobChanged
	}
	row := rows[0]
	e, valid, standalone := row.wake()
	if !valid || !standalone || e.ID != confirmation {
		return errQueueJobChanged
	}
	// Workflow.Store uses its own DB handle; never ask it to read inside the
	// queue transaction. Completed is irreversible in the native workflow store.
	run, _, ok, err := s.visibleRun(ctx, t, e.Data.RunID)
	if err != nil {
		return err
	}
	if !ok || !s.removable(ctx, row, run, standalone) {
		return errQueueJobChanged
	}
	return db.Transaction(s.writer(ctx), func(tx context.Context) error {
		// Serialize with ownership revocation before taking the job lock. Never
		// authorize a destructive write from the request's RCU snapshot alone.
		if err := rbacsql.LockInvitationOwner(tx, actor); err != nil {
			return err
		}
		// Lock and compare the exact bytes in Go (SQL collations can be case-insensitive).
		current, err := read.LockForUpdate().Get[queueJobRecord](tx)
		if err != nil {
			return err
		}
		if len(current) != 1 || current[0].ReservedAt != nil ||
			current[0].Attempts != row.Attempts || current[0].Envelope != row.Envelope {
			return errQueueJobChanged
		}
		n, err := s.jobs().Where("id", "=", id).WhereNull("reserved_at").Where("attempts", "=", row.Attempts).Delete(tx)
		if err != nil {
			return err
		}
		if n != 1 {
			return errQueueJobChanged
		}
		return adminauth.Audit(tx, actor, "queue.remove.completed-wake", e.ID)
	})
}
