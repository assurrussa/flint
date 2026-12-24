// Package auditlog lists authorized event headers without loading record snapshots.
package auditlog

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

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

// Module adds a read-only, scoped event list. It neither installs the
// journal's migrations nor grants access to record snapshots.
func Module(resolve func(context.Context) *Service) panelweb.Module {
	canView := func(r *web.Request) error {
		_, _, err := resolve(r).selectSource(r, "")
		return err
	}
	return panelweb.Module{
		ID: auditModuleID, Permissions: []string{AuditView}, Pages: []string{auditPage},
		Navigation: []panelweb.Navigation{{
			ID: auditModuleID, Path: auditPath, Title: "Audit log", Parent: panelweb.HomeDestination, Order: 84,
			Titles: map[string]string{"ru": "Журнал аудита"}, Authorize: canView,
		}},
		Routes: []panelweb.Route{{
			Method: http.MethodGet, Path: auditPath, Page: auditPage, Destination: auditModuleID,
			Authorize: canView, ReadOnlyView: true,
			Handler: func(r *web.Request) *web.Response { return resolve(r).page(r) },
		}},
	}
}

// ServiceSlot holds audit log sources attached before panel compilation.
type ServiceSlot struct {
	Sources []Source
}

func auditQuery(q url.Values) (AuditFilter, map[string]string, error) {
	filters := make(map[string]string)
	for _, k := range []string{
		"database", "source", "resource", "recordId", "actor", "action", "outcome",
		"groupId", "from", "until",
	} {
		if s := q.Get(k); s != "" {
			filters[k] = s
		}
	}
	f := AuditFilter{
		Database: filters["database"], Source: filters["source"], Resource: filters["resource"], RecordID: filters["recordId"],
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

func (s *Service) page(r *web.Request) *web.Response {
	f, filters, err := auditQuery(r.URL.Query())
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	selected, choices, err := s.selectSource(r, f.Database)
	if errors.Is(err, resource.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	if err != nil {
		return web.Fail(err)
	}
	page, err := s.list(r, selected, f)
	switch {
	case errors.Is(err, resource.ErrForbidden):
		return web.Abort(http.StatusForbidden)
	case errors.Is(err, resource.ErrInvalidQuery):
		return web.Abort(http.StatusBadRequest)
	case err != nil:
		return web.Fail(err)
	}
	path := panelweb.URL(panelweb.BasePath(r), auditPath)
	props := inertia.Props{"url": path, "filters": filters, "entries": page.Entries}
	if len(s.sources) > 1 || selected.Key != "default" {
		filters["database"] = selected.Key
		props["database"] = selected.Key
	}
	if len(choices) > 1 {
		props["databases"] = choices
	}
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
