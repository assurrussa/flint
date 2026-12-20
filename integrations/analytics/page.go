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

type screen struct {
	Site    string     `json:"site"`
	Days    int        `json:"days"`
	Periods []choice   `json:"periods"`
	Start   string     `json:"start"`
	End     string     `json:"end"`
	Zone    string     `json:"zone"`
	Status  string     `json:"status"`
	Synced  string     `json:"synced,omitempty"`
	Report  *GA4Report `json:"report,omitempty"`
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
	for _, b := range s.sites {
		if (!query.Has("site") || query.Get("site") == b.id) && s.view(r, b.id) {
			return s.report(r, b, days)
		}
	}
	return web.Abort(http.StatusForbidden)
}

func (s *service) report(r *web.Request, b binding, days int) *web.Response {
	record, failed, err := b.latest(r.Context(), days)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	now := date.Now(r.Context())
	q := b.period(now, days)
	view := screen{Site: b.name, Days: days, Start: q.Start, End: q.End, Zone: q.TimeZone, Status: "pending"}
	for _, n := range periods {
		params := url.Values{"site": {b.id}, "days": {strconv.Itoa(n)}}
		view.Periods = append(view.Periods, choice{Days: n, URL: flint.PanelURL(r, path) + "?" + params.Encode()})
	}
	if record != nil {
		view.Start, view.End = record.Start, record.End
		view.Synced = record.Synced.Format(time.RFC3339)
		view.Status = "ready"
		if record.Report.empty() {
			view.Status = "empty"
		} else {
			view.Report = &record.Report
		}
		if record.End != q.End || now.Sub(record.Synced) > s.freshFor {
			view.Status = "stale"
		}
	}
	if failed {
		view.Status = "failed"
	}
	return inertia.Render(page, inertia.Props{"analytics": view})
}
