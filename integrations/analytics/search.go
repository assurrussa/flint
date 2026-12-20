package analytics

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/url"
	"regexp"
	"strings"
	"time"

	"google.golang.org/api/option"
	search "google.golang.org/api/searchconsole/v1"
)

// SearchConsole selects a URL prefix or domain property. All requests use
// the site's exact hostname, including when a domain covers subdomains.
type SearchConsole struct {
	Property string
	Version  int64
	Account  ServiceAccount `json:"-"`
	OAuth    bool
}

type searchStats struct {
	Clicks      float64 `json:"clicks"`
	Impressions float64 `json:"impressions"`
	CTR         float64 `json:"ctr"`
	Position    float64 `json:"position"`
}

type searchRow struct {
	Query string `json:"query"`
	searchStats
}

type searchReport struct {
	Totals  searchStats `json:"totals"`
	Queries []searchRow `json:"queries"`
}

func configureSearch(site Site, cfg SearchConsole) (binding, error) {
	zone, err := time.LoadLocation("America/Los_Angeles")
	host := strings.ToLower(site.Hostname)
	if err != nil || !hostname.MatchString(host) || cfg.Version < 1 ||
		(!cfg.OAuth || cfg.Property != "") && !searchProperty(host, cfg.Property) {
		return binding{}, errors.New("analytics: expected matching Search Console property, hostname and version")
	}
	b := binding{
		id: site.ID, host: host, name: site.Name, source: searchSource, property: cfg.Property,
		version: cfg.Version, zone: zone, oauth: cfg.OAuth,
	}
	if b.name == "" {
		b.name = host
	}
	if cfg.OAuth {
		if cfg.Account != (ServiceAccount{}) {
			return binding{}, errCredentials
		}
		return b, nil
	}
	reader, err := cfg.Account.forScope(search.WebmastersReadonlyScope)
	if err != nil {
		return binding{}, err
	}
	b.search = &reader
	return b, nil
}

func searchProperty(host, property string) bool {
	if domain, ok := strings.CutPrefix(property, "sc-domain:"); ok {
		return hostname.MatchString(domain) && (host == domain || strings.HasSuffix(host, "."+domain))
	}
	u, err := url.Parse(property)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host == host &&
		u.User == nil && u.RawQuery == "" && u.Fragment == "" && strings.HasPrefix(u.Path, "/") && len(property) <= 1024
}

func (g googleReader) readSearch(ctx context.Context, q GA4Query) (*searchReport, error) {
	api, err := search.NewService(ctx, option.WithHTTPClient(g.client(ctx)), option.WithLogger(slog.New(slog.DiscardHandler)))
	if err != nil {
		return nil, err
	}
	// Property totals include anonymized and long-tail queries omitted from
	// the top table. Never recompute CTR or position by averaging its rows.
	out := &searchReport{Queries: []searchRow{}}
	for _, detail := range []bool{false, true} {
		rows, err := querySearch(ctx, api, q, detail)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row == nil || !validStats(row) {
				return nil, errInvalidReport
			}
			values := searchStats{Clicks: row.Clicks, Impressions: row.Impressions, CTR: row.Ctr, Position: row.Position}
			if !detail {
				if len(row.Keys) != 0 {
					return nil, errInvalidReport
				}
				out.Totals = values
				continue
			}
			if len(row.Keys) != 1 || len(row.Keys[0]) > 4096 {
				return nil, errInvalidReport
			}
			out.Queries = append(out.Queries, searchRow{Query: row.Keys[0], searchStats: values})
		}
	}
	return out, nil
}

func validStats(row *search.ApiDataRow) bool {
	for _, v := range []float64{row.Clicks, row.Impressions, row.Position, row.Ctr} {
		if v < 0 || math.IsInf(v, 0) || math.IsNaN(v) {
			return false
		}
	}
	return row.Ctr <= 1
}

func querySearch(ctx context.Context, api *search.Service, q GA4Query, detail bool) ([]*search.ApiDataRow, error) {
	body := &search.SearchAnalyticsQueryRequest{
		StartDate: q.Start, EndDate: q.End, RowLimit: 1, AggregationType: "byPage", DataState: "final",
		DimensionFilterGroups: []*search.ApiDimensionFilterGroup{{
			GroupType: "and", Filters: []*search.ApiDimensionFilter{{
				Dimension: "page", Operator: "includingRegex",
				Expression: "^https?://" + regexp.QuoteMeta(q.Hostname) + "(/|$)",
			}},
		}},
	}
	if detail {
		body.Dimensions, body.RowLimit = []string{"query"}, int64(q.Limit)
	}
	for attempt := 0; ; attempt++ {
		res, err := api.Searchanalytics.Query(q.Property, body).Context(ctx).Do()
		if err == nil {
			if res == nil || int64(len(res.Rows)) > body.RowLimit || res.ResponseAggregationType != "byPage" {
				return nil, errInvalidReport
			}
			return res.Rows, nil
		}
		if !retryGoogle(ctx, err, attempt) {
			return nil, err
		}
	}
}
