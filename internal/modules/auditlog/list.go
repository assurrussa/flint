package auditlog

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/exporting"
	"github.com/assurrussa/flint/internal/history"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

type Service struct {
	sources   []Source
	journal   *audit.Journal
	resources map[string]laravelmodel.Compiled
}

func New(j *audit.Journal, resources map[string]laravelmodel.Compiled, access bool, sources ...Source) (*Service, error) {
	if j == nil {
		return nil, errors.New("flint: AuditLog requires Config.Journal")
	}
	if !access {
		return nil, errors.New("flint: AuditLog requires Access")
	}
	if len(sources) == 0 {
		sources = []Source{{Key: "default", Label: "Default"}}
	}
	if err := validateSources(sources); err != nil {
		return nil, err
	}
	return &Service{journal: j, resources: resources, sources: sources}, nil
}

// AuditFilter selects a page of event headers. Until is an exclusive bound.
type AuditFilter struct {
	// Database selects a registered journal. Source filters the event channel within that journal.
	Database                                                    string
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

func (s *Service) List(ctx context.Context, f AuditFilter) (history.Page, error) {
	if s == nil {
		return history.Page{}, panel.ErrOperationUnavailable
	}
	selected, _, err := s.selectSource(ctx, f.Database)
	if err != nil {
		return history.Page{}, err
	}
	return s.list(ctx, selected, f)
}

func (s *Service) list(ctx context.Context, selected Source, f AuditFilter) (history.Page, error) {
	journalCtx := ctx
	if selected.Connection != nil {
		if db.InTransaction(ctx) && selected.Connection.Within(ctx) != db.From(ctx) {
			return history.Page{}, resource.ErrForbidden
		}
		if !db.InTransaction(ctx) {
			journalCtx = selected.Connection.Context(ctx)
		}
	}
	page, err := s.journal.List(journalCtx, audit.Filter{
		Resource: f.Resource, RecordID: f.RecordID, Actor: f.Actor, Source: f.Source, Action: f.Action,
		GroupID: f.GroupID, Outcome: f.Outcome, From: f.From, Until: f.Until, Cursor: f.Cursor, Limit: f.Limit,
		Authorize: s.auditVisibility(ctx),
	})
	if errors.Is(err, audit.ErrInvalid) {
		return history.Page{}, resource.ErrInvalidQuery
	}
	if errors.Is(err, audit.ErrForbidden) {
		return history.Page{}, resource.ErrForbidden
	}
	if err != nil {
		return history.Page{}, err
	}
	result := history.Page{Entries: history.Summaries(page.Entries)}
	if page.Next != 0 {
		result.Next = strconv.FormatInt(page.Next, 10)
	}
	return result, nil
}

func (s *Service) auditVisibility(authority context.Context) audit.Policy {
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
		err := s.checkAuditEntry(authority, ctx, e)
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
	var scopes []rbac.ScopeRef
	if original != "" {
		kind, id, ok := strings.Cut(original, "/")
		scope := rbac.ScopeRef{Kind: kind, ID: id}
		if !ok || !scope.Valid() {
			return audit.ErrForbidden
		}
		scopes = []rbac.ScopeRef{scope}
	}
	if err := d.Check(ctx, AuditView, scopes...); err != nil {
		if errors.Is(err, resource.ErrForbidden) {
			return audit.ErrForbidden
		}
		return err
	}
	return nil
}

func (s *Service) checkAuditEntry(ctx, journalCtx context.Context, e audit.Entry) error {
	if e.Resource != "" {
		expected := db.From(ctx)
		if model, ok := s.resources[e.Resource].(laravelmodel.HistoryDatabase); ok && e.Kind != exporting.Event &&
			model.HistoryConnection() != nil {
			expected = model.HistoryConnection()
		}
		if expected.Pool() != db.From(journalCtx).Pool() {
			return audit.ErrForbidden
		}
	}
	if err := checkAuditScope(ctx, e.Scope); err != nil {
		return err
	}
	if e.Kind == exporting.Event {
		exp, ok := s.resources[e.Resource].(laravelmodel.Exportable)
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
	aud, ok := s.resources[e.Resource].(laravelmodel.Auditable)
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
	active, err := s.journal.IsCurrent(journalCtx, e)
	if err != nil {
		return err
	}
	if !active {
		return audit.ErrForbidden
	}
	return nil
}
