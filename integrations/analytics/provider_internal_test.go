package analytics

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/web"
	"golang.org/x/oauth2"
	data "google.golang.org/api/analyticsdata/v1beta"
	search "google.golang.org/api/searchconsole/v1"
)

const (
	siteB         = "agency"
	secondHost    = "agency.example"
	searchID      = "sc-domain:agency.example"
	manager       = "manager"
	owner         = "owner"
	testRole      = "X-Test-Role"
	readToken     = "fixture-access"
	refreshSecret = "fixture-refresh"
)

func twoSites(t *testing.T) Config {
	t.Helper()
	c := testConfig(nil)
	c.Sites[0].GA4.Account = ServiceAccount{File: credentials(t, t.TempDir()).File}
	c.Sites = append(c.Sites, Site{
		ID: siteB, Hostname: secondHost, TimeZone: "America/New_York",
		GA4: &GA4{OAuth: true, Version: 1}, SearchConsole: &SearchConsole{Version: 1, OAuth: true},
	})
	c.Google = &GoogleOAuth{ClientID: "test-client", ClientSecret: "fixture-client-secret", AppURL: "https://panel.example"}
	c.CanView = func(r *web.Request, site string) bool {
		role := r.Header.Get(testRole)
		return role == owner || role == manager && site == "travel"
	}
	c.CanManage = func(r *web.Request, _ string) bool {
		return r.Header.Get(testRole) == owner || r.Header.Get(testRole) == "integrator"
	}
	return c
}

type provider struct {
	exchanges, refreshes, revokes, gaCalls, searchCalls atomic.Int32
	searchStatus, reportStatus                          atomic.Int32
	rejectRefresh                                       atomic.Bool
	started, release                                    chan struct{}
}

func fakeGoogle(t *testing.T) *provider {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	p := &provider{}
	first := googleServer(t)
	t.Cleanup(first.Close)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/searchAnalytics/query") && r.Header.Get("Authorization") == "Bearer fixture-secret":
			p.search(t, w, r)
		case r.URL.Path == "/token" && r.FormValue("assertion") != "", r.Header.Get("Authorization") == "Bearer fixture-secret":
			first.Config.Handler.ServeHTTP(w, r)
		case r.URL.Path == "/token":
			p.token(t, w, r)
		case r.URL.Path == "/revoke":
			if r.PostFormValue("token") != refreshSecret {
				t.Error("unexpected revoked credential")
			}
			p.revokes.Add(1)
			reply(t, w, map[string]string{})
		case r.Header.Get("Authorization") != "Bearer "+readToken && r.Header.Get("Authorization") != "Bearer rotated-access":
			t.Error("missing OAuth access token")
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path == "/v1beta/accountSummaries":
			reply(t, w, map[string]any{"accountSummaries": []any{map[string]any{"propertySummaries": []any{
				map[string]string{"property": "properties/12345", "displayName": "Agency GA4"},
				map[string]string{"property": "properties/67890", "displayName": "Second property"},
			}}}})
		case r.URL.Path == "/webmasters/v3/sites":
			reply(t, w, map[string]any{"siteEntry": []any{
				map[string]string{"siteUrl": searchID, "permissionLevel": "siteOwner"},
				map[string]string{"siteUrl": "https://other.example/", "permissionLevel": "siteOwner"},
				map[string]string{"siteUrl": "https://agency.example/", "permissionLevel": "siteUnverifiedUser"},
			}})
		case strings.HasSuffix(r.URL.Path, "/searchAnalytics/query"):
			p.search(t, w, r)
		case strings.HasSuffix(r.URL.Path, ":batchRunReports"):
			p.batch(t, w, r)
		default:
			t.Error("unknown request path", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	intercept(t, server.URL)
	return p
}

func reply(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Error(err)
	}
}

func (p *provider) token(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	if r.PostFormValue("client_secret") != "fixture-client-secret" || r.PostFormValue("client_id") != "test-client" {
		t.Error("invalid Google client credentials")
	}
	if r.FormValue("grant_type") == "refresh_token" {
		p.refreshes.Add(1)
		if p.started != nil {
			select {
			case p.started <- struct{}{}:
			default:
			}
			select {
			case <-p.release:
			case <-r.Context().Done():
				return
			}
		}
		if p.rejectRefresh.Load() {
			w.WriteHeader(http.StatusBadRequest)
			reply(t, w, map[string]string{"error": "invalid_grant"})
			return
		}
		reply(t, w, map[string]any{"access_token": "rotated-access", "refresh_token": "rotated-refresh", "expires_in": 3600})
		return
	}
	p.exchanges.Add(1)
	if len(r.PostFormValue("code_verifier")) < 43 || r.PostFormValue("redirect_uri") == "" {
		t.Error("missing PKCE verifier or callback")
	}
	token := map[string]any{"access_token": readToken, "refresh_token": refreshSecret, "expires_in": 3600}
	if r.PostFormValue("code") == "wrong-scope" {
		token["scope"] = "profile"
	}
	reply(t, w, token)
}

func (p *provider) batch(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	p.gaCalls.Add(1)
	if status := p.reportStatus.Load(); status != 0 {
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(int(status))
		return
	}
	var body data.BatchRunReportsRequest
	if json.NewDecoder(r.Body).Decode(&body) != nil || !strings.HasPrefix(r.URL.Path, "/v1beta/properties/12345:") {
		t.Error("invalid GA4 request")
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var res data.BatchRunReportsResponse
	for _, item := range body.Requests {
		filter := item.DimensionFilter.Filter.StringFilter
		if filter.Value != secondHost {
			t.Error("incorrect hostname on shared property")
		}
		filter.Value = "travel.example"
		report := googleResponse(t, item)
		if len(item.Dimensions) > 0 && item.Dimensions[0].Name == "pagePath" {
			report.Rows[0].DimensionValues[0].Value = "/confidential"
		}
		res.Reports = append(res.Reports, report)
	}
	reply(t, w, res)
}

func (p *provider) search(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	n := p.searchCalls.Add(1)
	if status := p.searchStatus.Load(); status != 0 {
		if status < 0 {
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(int(-status))
			return
		}
		if n <= 3 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(int(status))
			return
		}
	}
	var body search.SearchAnalyticsQueryRequest
	if json.NewDecoder(r.Body).Decode(&body) != nil || !strings.Contains(r.URL.Path, searchID) ||
		body.AggregationType != "byPage" || body.DataState != "final" || len(body.DimensionFilterGroups) != 1 ||
		len(body.DimensionFilterGroups[0].Filters) != 1 {
		t.Error("invalid search request")
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	f := body.DimensionFilterGroups[0].Filters[0]
	if f.Dimension != "page" || f.Operator != "includingRegex" || f.Expression != `^https?://agency\.example(/|$)` {
		t.Error("missing search hostname scope")
	}
	rows := []*search.ApiDataRow{{Clicks: 19, Impressions: 100, Ctr: 0.19, Position: 2.8}}
	if len(body.Dimensions) > 0 {
		if body.Dimensions[0] != "query" || body.RowLimit != 10 {
			t.Error("wrong query breakdown")
		}
		rows = []*search.ApiDataRow{
			{Keys: []string{"travel"}, Clicks: 10, Impressions: 10, Ctr: 1, Position: 10},
			{Keys: []string{"booking"}, Clicks: 9, Impressions: 90, Ctr: 0.1, Position: 2},
		}
	} else if body.RowLimit != 1 {
		t.Error("unbounded total")
	}
	reply(t, w, search.SearchAnalyticsQueryResponse{ResponseAggregationType: "byPage", Rows: rows})
}

func fixtureToken(expired bool) *oauth2.Token {
	t := &oauth2.Token{AccessToken: readToken, RefreshToken: refreshSecret, Expiry: time.Now().Add(time.Hour)}
	if expired {
		t.Expiry = time.Now().Add(-time.Minute)
	}
	return t
}

func activate(t *testing.T, ctx context.Context, b binding, property string, expired bool) binding {
	t.Helper()
	row, err := b.state(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = b.connect(ctx, row.Generation, property, fixtureToken(expired)); err != nil {
		t.Fatal(err)
	}
	active, ok, err := b.resolve(ctx)
	if err != nil || !ok {
		t.Fatal("grant missing", err)
	}
	return active
}
