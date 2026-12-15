package flint

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/exporting"
	"github.com/assurrussa/flint/internal/history"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	// AuditView permits reading event headers within explicitly granted scopes.
	AuditView     = "audit.view"
	auditModuleID = "flint.audit"
	auditPage     = "Flint/AuditLog"
	auditPath     = "/audit-log"
)

// AuditLog adds a read-only, scoped event list. It neither installs the
// journal's migrations nor grants access to record snapshots.
func AuditLog() Module {
	canView := func(r *web.Request) error { return authorizeAudit(r) }
	module := Module{
		ID: auditModuleID, Pages: []string{auditPage},
		Navigation: []Navigation{{
			ID: auditModuleID, Path: auditPath, Title: "Audit log", Parent: HomeDestination, Order: 84,
			Titles: map[string]string{"ru": "Журнал аудита"}, Authorize: canView,
		}},
		Routes: []Route{{
			Method: http.MethodGet, Path: auditPath, Page: auditPage, Destination: auditModuleID,
			Authorize: canView, Handler: auditPageHandler, ReadOnlyView: true,
		}},
	}
	panelweb.SetCompileHooks(&module, func(raw any) error {
		ctx, ok := raw.(*compileContext)
		if !ok {
			return errors.New("flint: invalid audit log compile context")
		}
		if ctx.panel.config.Journal == nil {
			return errors.New("flint: AuditLog requires Config.Journal")
		}
		if ctx.panel.config.access == nil {
			return errors.New("flint: AuditLog requires Access")
		}
		ctx.operations.auditLog = true
		return nil
	}, nil)
	return module
}

// AuditFilter selects a page of event headers. Until is an exclusive bound.
type AuditFilter struct {
	From, Until                                                 time.Time
	Resource, RecordID, Source, Actor, Action, Outcome, GroupID string
	Cursor                                                      int64
	Limit                                                       int
}

func authorizeAudit(ctx context.Context) error {
	d := accesscheck.From(ctx)
	if d == nil {
		return resource.ErrForbidden
	}
	grants, err := d.Grants(ctx, AuditView)
	if err != nil {
		return err
	}
	if len(grants) == 0 {
		return resource.ErrForbidden
	}
	return nil
}

// ListAuditEvents runs the same policy as the HTTP log and never returns
// snapshot contents, arbitrary metadata or counts of inaccessible events.
func (p *Panel) ListAuditEvents(ctx context.Context, f AuditFilter) (HistoryPage, error) {
	ctx, ops, err := p.readOperationContext(ctx)
	if err != nil {
		return HistoryPage{}, err
	}
	return p.listAudit(ctx, ops, f)
}

func (p *Panel) listAudit(ctx context.Context, ops *panelOperations, f AuditFilter) (HistoryPage, error) {
	if ops == nil || !ops.auditLog || p.config.Journal == nil {
		return HistoryPage{}, ErrOperationUnavailable
	}
	if err := authorizeAudit(ctx); err != nil {
		return HistoryPage{}, err
	}
	page, err := p.config.Journal.List(ctx, audit.Filter{
		Resource: f.Resource, RecordID: f.RecordID, Actor: f.Actor, Source: f.Source, Action: f.Action,
		GroupID: f.GroupID, Outcome: f.Outcome, From: f.From, Until: f.Until, Cursor: f.Cursor, Limit: f.Limit,
		Authorize: auditVisibility(ops, p.config.Journal),
	})
	if errors.Is(err, audit.ErrInvalid) {
		return HistoryPage{}, resource.ErrInvalidQuery
	}
	if errors.Is(err, audit.ErrForbidden) {
		return HistoryPage{}, resource.ErrForbidden
	}
	if err != nil {
		return HistoryPage{}, err
	}
	result := HistoryPage{Entries: history.Summaries(page.Entries)}
	if page.Next != 0 {
		result.Next = strconv.FormatInt(page.Next, 10)
	}
	return result, nil
}

func auditVisibility(ops *panelOperations, j *audit.Journal) audit.Policy {
	type subject struct {
		resource, id, scope, lifetime string
		collection                    bool
	}
	// Cache only this page's subject checks. Never retain an access decision
	// across requests, even for the same principal.
	known := make(map[subject]error)
	return func(ctx context.Context, e audit.Entry) error {
		// A collection event has no record identity. Never share an access
		// decision with another kind of record-less event.
		collection := e.Kind == exporting.Event
		if collection && (e.RecordID != "" || e.Action != "export" || e.HasVersion || e.Lifecycle != "" || e.Revision != "") {
			return audit.ErrForbidden
		}
		key := subject{e.Resource, e.RecordID, e.Scope, e.Lifecycle, collection}
		if err, ok := known[key]; ok {
			return err
		}
		err := checkAuditEntry(ctx, ops, j, e)
		if errors.Is(err, resource.ErrForbidden) || errors.Is(err, resource.ErrNotFound) || errors.Is(err, resource.ErrInvalidQuery) {
			err = audit.ErrForbidden
		}
		if len(known) < 256 {
			known[key] = err
		}
		return err
	}
}

func checkAuditScope(ctx context.Context, original string) error {
	d := accesscheck.From(ctx)
	var scopes []ScopeRef
	if original != "" {
		kind, id, ok := strings.Cut(original, "/")
		scope := ScopeRef{Kind: kind, ID: id}
		if !ok || !scope.Valid() {
			return audit.ErrForbidden
		}
		scopes = []ScopeRef{scope}
	}
	if err := d.Check(ctx, AuditView, scopes...); err != nil {
		if errors.Is(err, resource.ErrForbidden) {
			return audit.ErrForbidden
		}
		return err
	}
	return nil
}

func checkAuditEntry(ctx context.Context, ops *panelOperations, j *audit.Journal, e audit.Entry) error {
	if err := checkAuditScope(ctx, e.Scope); err != nil {
		return err
	}
	if e.Kind == exporting.Event {
		exp, ok := ops.resources[e.Resource].(laravelmodel.Exportable)
		if !ok {
			return audit.ErrForbidden
		}
		scope, err := exp.AuthorizeExport(ctx)
		if err != nil {
			return err
		}
		if scope != e.Scope {
			return audit.ErrForbidden
		}
		return nil
	}
	if e.Resource == "" && e.RecordID == "" {
		return nil
	}
	aud, ok := ops.resources[e.Resource].(laravelmodel.Auditable)
	if !ok || !aud.HasHistory() || e.RecordID == "" {
		return audit.ErrForbidden
	}
	scope, err := aud.HistoryScope(ctx, e.RecordID)
	if err != nil {
		return err
	}
	if e.Scope != scope {
		return audit.ErrForbidden
	}
	active, err := j.IsCurrent(ctx, e)
	if err != nil {
		return err
	}
	if !active {
		return audit.ErrForbidden
	}
	return nil
}

func auditQuery(q url.Values) (AuditFilter, map[string]string, error) {
	filters := make(map[string]string)
	for _, k := range []string{"source", "resource", "recordId", "actor", "action", "outcome", "groupId", "from", "until"} {
		if s := q.Get(k); s != "" {
			filters[k] = s
		}
	}
	f := AuditFilter{
		Source: filters["source"], Resource: filters["resource"], RecordID: filters["recordId"],
		Actor: filters["actor"], Action: filters["action"], Outcome: filters["outcome"], GroupID: filters["groupId"],
	}
	var err error
	if raw := q.Get("cursor"); raw != "" {
		f.Cursor, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || f.Cursor <= 0 {
			return AuditFilter{}, nil, resource.ErrInvalidQuery
		}
	}
	if from := filters["from"]; from != "" {
		f.From, err = time.Parse(time.DateOnly, from)
		if err != nil {
			return AuditFilter{}, nil, resource.ErrInvalidQuery
		}
	}
	if until := filters["until"]; until != "" {
		f.Until, err = time.Parse(time.DateOnly, until)
		if err != nil {
			return AuditFilter{}, nil, resource.ErrInvalidQuery
		}
		f.Until = f.Until.AddDate(0, 0, 1)
	}
	return f, filters, nil
}

func auditPageHandler(r *web.Request) *web.Response {
	p := From(r)
	f, filters, err := auditQuery(r.URL.Query())
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	page, err := p.listAudit(r, p.operations.Load(), f)
	switch {
	case errors.Is(err, resource.ErrForbidden):
		return web.Abort(http.StatusForbidden)
	case errors.Is(err, resource.ErrInvalidQuery):
		return web.Abort(http.StatusBadRequest)
	case err != nil:
		return web.Fail(err)
	}
	path := PanelURL(r, auditPath)
	props := inertia.Props{"url": path, "filters": filters, "entries": page.Entries}
	if page.Next != "" {
		q := url.Values{}
		for k, v := range filters {
			q.Set(k, v)
		}
		q.Set("cursor", page.Next)
		props["next"] = path + "?" + q.Encode()
	}
	return inertia.Render(auditPage, inertia.Props{"audit": props})
}
