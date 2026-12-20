package analytics

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"
)

const (
	rowLimit      = 10
	formatVersion = 1
)

// GA4Reader supplies one complete, site-filtered report. Implementations
// must obtain unique users for the whole period separately from daily counts.
type GA4Reader interface {
	Read(ctx context.Context, query GA4Query) (GA4Report, error)
}

// GA4Query uses inclusive calendar dates in the property's reporting zone.
type GA4Query struct {
	Property, Hostname, TimeZone string
	Start, End                   string
	Limit                        int
}

// Day contains counts for one calendar date.
type Day struct {
	Date        string `json:"date"`
	ActiveUsers int64  `json:"activeUsers"`
	Views       int64  `json:"views"`
}

// Ranking pairs a dimension value with the count specified by its report.
type Ranking struct {
	Label string `json:"label"`
	Value int64  `json:"value"`
}

// GA4Report keeps period totals independent of the daily breakdown.
// Pages and Referrers count views, SessionSources counts sessions, Events
// counts occurrences and the three audience breakdowns count active users.
type GA4Report struct {
	ActiveUsers      int64     `json:"activeUsers"`
	Views            int64     `json:"views"`
	Daily            []Day     `json:"daily"`
	Pages            []Ranking `json:"pages"`
	SessionSources   []Ranking `json:"sessionSources"`
	Referrers        []Ranking `json:"referrers"`
	Countries        []Ranking `json:"countries"`
	Browsers         []Ranking `json:"browsers"`
	OperatingSystems []Ranking `json:"operatingSystems"`
	Events           []Ranking `json:"events"`
}

type snapshot struct {
	Format   int           `json:"format"`
	Site     string        `json:"site"`
	Source   string        `json:"source"`
	Property string        `json:"property"`
	Host     string        `json:"host"`
	Version  int64         `json:"version"`
	Zone     string        `json:"zone"`
	Start    string        `json:"start"`
	End      string        `json:"end"`
	Synced   time.Time     `json:"synced"`
	Report   GA4Report     `json:"report"`
	Search   *searchReport `json:"search,omitempty"`
}

func (b binding) period(now time.Time, days int) GA4Query {
	end := now.In(b.zone)
	if b.source == searchSource {
		// Search Console publishes finalized data with a delay.
		end = end.AddDate(0, 0, -3)
	}
	return GA4Query{
		Property: b.property, Hostname: b.host, TimeZone: b.zone.String(),
		Start: end.AddDate(0, 0, 1-days).Format(time.DateOnly), End: end.Format(time.DateOnly), Limit: rowLimit,
	}
}

var errInvalidReport = errors.New("analytics: invalid report")

func (r *GA4Report) normalize(q GA4Query) error {
	if r.ActiveUsers < 0 || r.Views < 0 {
		return errInvalidReport
	}
	byDate := make(map[string]Day, len(r.Daily))
	for _, day := range r.Daily {
		if day.ActiveUsers < 0 || day.Views < 0 || day.Date < q.Start || day.Date > q.End || byDate[day.Date].Date != "" {
			return errInvalidReport
		}
		byDate[day.Date] = day
	}
	// GA4 omits dates where all metrics are zero.
	r.Daily = []Day{}
	start, err := time.Parse(time.DateOnly, q.Start)
	if err != nil {
		return errInvalidReport
	}
	for d := start; d.Format(time.DateOnly) <= q.End; d = d.AddDate(0, 0, 1) {
		key := d.Format(time.DateOnly)
		day := byDate[key]
		day.Date = key
		r.Daily = append(r.Daily, day)
		delete(byDate, key)
	}
	if len(byDate) > 0 {
		return errInvalidReport
	}
	for _, rows := range r.rankings() {
		sorted := append([]Ranking{}, (*rows)...)
		for _, row := range sorted {
			if row.Value < 0 || len(row.Label) > 4096 {
				return errInvalidReport
			}
		}
		slices.SortFunc(sorted, func(a, b Ranking) int {
			if a.Value != b.Value {
				return cmp.Compare(b.Value, a.Value)
			}
			return cmp.Compare(a.Label, b.Label)
		})
		*rows = sorted[:min(len(sorted), q.Limit)]
	}
	return nil
}

func (r *GA4Report) rankings() []*[]Ranking {
	return []*[]Ranking{&r.Pages, &r.SessionSources, &r.Referrers, &r.Countries, &r.Browsers, &r.OperatingSystems, &r.Events}
}

func (r *GA4Report) empty() bool {
	if r.ActiveUsers > 0 || r.Views > 0 {
		return false
	}
	for _, day := range r.Daily {
		if day.ActiveUsers > 0 || day.Views > 0 {
			return false
		}
	}
	for _, rows := range r.rankings() {
		if len(*rows) > 0 {
			return false
		}
	}
	return true
}
