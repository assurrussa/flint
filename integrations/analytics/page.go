package analytics

import (
	"net/http"
	"net/url"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

type choice struct {
	Days int    `json:"days"`
	URL  string `json:"url"`
}

type target struct {
	Label  string `json:"label"`
	URL    string `json:"url"`
	Active bool   `json:"active"`
}

type screen struct {
	Sites      []target          `json:"sites,omitempty"`
	Sources    []target          `json:"sources,omitempty"`
	Settings   string            `json:"settings,omitempty"`
	Connection *connectionScreen `json:"connection,omitempty"`
	Search     *searchReport     `json:"search,omitempty"`
	Site       string            `json:"site"`
	Days       int               `json:"days"`
	Periods    []choice          `json:"periods"`
	Start      string            `json:"start"`
	End        string            `json:"end"`
	Zone       string            `json:"zone"`
	Status     string            `json:"status"`
	Synced     string            `json:"synced,omitempty"`
	Report     *GA4Report        `json:"report,omitempty"`
}

func (s *service) authorize(r *web.Request) error {
	for _, b := range s.sites {
		if s.view(r, b.id) {
			return nil
		}
	}
	return resource.ErrForbidden
}

func (s *service) show(r *web.Request) *web.Response {
	query := r.URL.Query()
	days := week
	if query.Has("days") {
		days, _ = strconv.Atoi(query.Get("days"))
		if days != week && days != month {
			return web.Abort(http.StatusUnprocessableEntity)
		}
	}
	b, ok := s.selectBinding(r, false)
	if !ok {
		return web.Abort(http.StatusForbidden)
	}
	return s.report(r, b, days)
}

func (s *service) report(r *web.Request, b binding, days int) *web.Response {
	resolved, active, err := b.resolve(r)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	var record *snapshot
	var failed bool
	if active {
		record, failed, err = resolved.latest(r.Context(), days)
		if err != nil {
			return web.Abort(http.StatusServiceUnavailable)
		}
	}
	now := date.Now(r.Context())
	q := b.period(now, days)
	view := screen{Site: b.name, Days: days, Start: q.Start, End: q.End, Zone: q.TimeZone, Status: "pending"}
	s.targets(r, b, &view, false)
	if !active {
		view.Status = "disconnected"
	}
	for _, n := range periods {
		view.Periods = append(view.Periods, choice{Days: n, URL: b.link(r, path, n)})
	}
	if record != nil {
		view.present(record)
		if record.End != q.End || now.Sub(record.Synced) > s.freshFor {
			view.Status = "stale"
		}
	}
	if failed {
		view.Status = "failed"
	}
	return inertia.Render(page, inertia.Props{"analytics": view})
}

func (b binding) link(r *web.Request, route string, days int) string {
	params := url.Values{"site": {b.id}, "source": {b.source}}
	if days > 0 {
		params.Set("days", strconv.Itoa(days))
	}
	return flint.PanelURL(r, route) + "?" + params.Encode()
}

func (s *service) permitted(r *web.Request, b binding, manage bool) bool {
	if manage {
		return b.oauth && s.manage != nil && s.manage(r, b.id)
	}
	return s.view(r, b.id)
}

func (s *service) selectBinding(r *web.Request, manage bool) (binding, bool) {
	q := r.URL.Query()
	for _, b := range s.sites {
		if (!q.Has("site") || q.Get("site") == b.id) && (!q.Has("source") || q.Get("source") == b.source) &&
			s.permitted(r, b, manage) {
			return b, true
		}
	}
	return binding{}, false
}

func (s *service) targets(r *web.Request, b binding, view *screen, manage bool) {
	route := path
	days := view.Days
	if manage {
		route = connectionsPath
		days = 0
	}
	seen := map[string]bool{}
	for _, item := range s.sites {
		if !s.permitted(r, item, manage) {
			continue
		}
		if !seen[item.id] {
			view.Sites = append(view.Sites, target{item.name, item.link(r, route, days), item.id == b.id})
			seen[item.id] = true
		}
		if item.id != b.id {
			continue
		}
		title := "GA4"
		if item.source == searchSource {
			title = "Search Console"
		}
		view.Sources = append(view.Sources, target{title, item.link(r, route, days), item.source == b.source})
		if !manage && s.permitted(r, item, true) && (view.Settings == "" || item.source == b.source) {
			view.Settings = item.link(r, connectionsPath, 0)
		}
	}
}

func (view *screen) present(record *snapshot) {
	view.Start, view.End = record.Start, record.End
	view.Synced = record.Synced.Format(time.RFC3339)
	view.Status = "ready"
	switch {
	case record.Search != nil:
		if record.Search.Totals.Impressions == 0 && len(record.Search.Queries) == 0 {
			view.Status = "empty"
		} else {
			view.Search = record.Search
		}
	case record.Report.empty():
		view.Status = "empty"
	default:
		view.Report = &record.Report
	}
}
