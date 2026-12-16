package auditlog

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/exporting"
	"github.com/assurrussa/flint/internal/history"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

type Service struct {
	journal   *audit.Journal
	resources map[string]laravelmodel.Compiled
}

func New(j *audit.Journal, resources map[string]laravelmodel.Compiled, access bool) (*Service, error) {
	if j == nil {
		return nil, errors.New("flint: AuditLog requires Config.Journal")
	}
	if !access {
		return nil, errors.New("flint: AuditLog requires Access")
	}
	return &Service{journal: j, resources: resources}, nil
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

func (s *Service) List(ctx context.Context, f AuditFilter) (history.Page, error) {
	if s == nil {
		return history.Page{}, panel.ErrOperationUnavailable
	}
	if err := authorizeAudit(ctx); err != nil {
		return history.Page{}, err
	}
	page, err := s.journal.List(ctx, audit.Filter{
		Resource: f.Resource, RecordID: f.RecordID, Actor: f.Actor, Source: f.Source, Action: f.Action,
		GroupID: f.GroupID, Outcome: f.Outcome, From: f.From, Until: f.Until, Cursor: f.Cursor, Limit: f.Limit,
		Authorize: s.auditVisibility(),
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

func (s *Service) auditVisibility() audit.Policy {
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
		err := s.checkAuditEntry(ctx, e)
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

func (s *Service) checkAuditEntry(ctx context.Context, e audit.Entry) error {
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
	active, err := s.journal.IsCurrent(ctx, e)
	if err != nil {
		return err
	}
	if !active {
		return audit.ErrForbidden
	}
	return nil
}
