package analytics

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	data "google.golang.org/api/analyticsdata/v1beta"
)

const testAccount = "flint-fixture@example.test"

func credentials(t *testing.T, dir string) ServiceAccount {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	c := ServiceAccount{Email: testAccount, PrivateKey: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))}
	raw, err := json.Marshal(map[string]string{ //nolint:gosec // Generated test key and a deliberately unused URI.
		"type": "service_account", "client_email": c.Email, "private_key": c.PrivateKey, "token_uri": "https://untrusted.invalid/",
	})
	if err != nil {
		t.Fatal(err)
	}
	c.JSON = string(raw)
	c.File = filepath.Join(dir, "account.json")
	if err = os.WriteFile(c.File, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return c
}

type loopback struct {
	target    *url.URL
	transport http.RoundTripper
	calls     atomic.Int32
}

func (l *loopback) RoundTrip(req *http.Request) (*http.Response, error) {
	l.calls.Add(1)
	if l.target == nil || req.URL.Host != "oauth2.googleapis.com" && req.URL.Host != "analyticsdata.googleapis.com" &&
		req.URL.Host != "analyticsadmin.googleapis.com" && req.URL.Host != "searchconsole.googleapis.com" {
		return nil, errors.New("unexpected outbound request")
	}
	redirected := req.Clone(req.Context())
	redirected.URL.Scheme, redirected.URL.Host, redirected.Host = "http", l.target.Host, l.target.Host
	return l.transport.RoundTrip(redirected)
}

// Tests are serial. Count attempts before connecting, including attempts
// that would fail once the local Google fixture is gone.
func intercept(t *testing.T, origin string) *loopback {
	t.Helper()
	l := &loopback{transport: http.DefaultTransport}
	if origin != "" {
		target, err := url.Parse(origin)
		if err != nil || target.Hostname() != "127.0.0.1" {
			t.Fatal("expected loopback")
		}
		l.target = target
	}
	original := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: l}
	t.Cleanup(func() { http.DefaultClient = original })
	return l
}

func googleServer(t *testing.T) *httptest.Server {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/token" && r.FormValue("assertion") != "" {
			if err := json.NewEncoder(w).Encode(map[string]any{
				"access_token": "fixture-secret", "token_type": "Bearer", "expires_in": 3600,
			}); err != nil {
				t.Error(err)
			}
			return
		}
		if r.URL.Path != "/v1beta/properties/12345:batchRunReports" || r.Header.Get("Authorization") != "Bearer fixture-secret" {
			t.Error("unexpected endpoint or authorization")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		var payload data.BatchRunReportsRequest
		if json.NewDecoder(r.Body).Decode(&payload) != nil || len(payload.Requests) > 5 || len(payload.Requests) == 0 {
			t.Error("bad batch")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var response data.BatchRunReportsResponse
		for _, req := range payload.Requests {
			response.Reports = append(response.Reports, googleResponse(t, req))
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Error(err)
		}
	}))
}

func sample(q GA4Query) GA4Report {
	start, _ := time.Parse(time.DateOnly, q.Start)
	end, _ := time.Parse(time.DateOnly, q.End)
	views := int64(8)
	if end.Sub(start) > 7*24*time.Hour {
		views = 24
	}
	return GA4Report{
		ActiveUsers: 1, Views: views,
		Daily:          []Day{{q.Start, 1, 3}, {start.AddDate(0, 0, 1).Format(time.DateOnly), 1, views - 3}},
		Pages:          []Ranking{{"/catalog", views - 1}, {"/stores", 1}},
		SessionSources: []Ranking{{"google", 2}}, Referrers: []Ranking{{"https://news.example/travel", 3}},
		Countries: []Ranking{{"France", 1}}, Browsers: []Ranking{{"Chrome", 1}},
		OperatingSystems: []Ranking{{"Linux", 1}}, Events: []Ranking{{"page_view", views}},
	}
}

func googleResponse(t *testing.T, r *data.RunReportRequest) *data.RunReportResponse {
	t.Helper()
	if r.DimensionFilter == nil || r.DimensionFilter.Filter == nil || r.DimensionFilter.Filter.FieldName != "hostName" ||
		r.DimensionFilter.Filter.StringFilter == nil || r.DimensionFilter.Filter.StringFilter.MatchType != "EXACT" ||
		r.DimensionFilter.Filter.StringFilter.Value != "travel.example" || len(r.DateRanges) != 1 {
		t.Error("missing site or date scope")
		return nil
	}
	q := GA4Query{Start: r.DateRanges[0].StartDate, End: r.DateRanges[0].EndDate}
	result := sample(q)
	response := &data.RunReportResponse{Metadata: &data.ResponseMetaData{TimeZone: "America/New_York"}}
	var metrics []string
	for _, m := range r.Metrics {
		metrics = append(metrics, m.Name)
		response.MetricHeaders = append(response.MetricHeaders, &data.MetricHeader{Name: m.Name})
	}
	row := func(label string, values ...int64) {
		item := &data.Row{}
		if label != "" {
			item.DimensionValues = []*data.DimensionValue{{Value: label}}
		}
		for _, value := range values {
			item.MetricValues = append(item.MetricValues, &data.MetricValue{Value: strconv.FormatInt(value, 10)})
		}
		response.Rows = append(response.Rows, item)
	}
	if len(r.Dimensions) == 0 {
		if r.Limit != 1 || strings.Join(metrics, ",") != "activeUsers,screenPageViews" {
			t.Error("incorrect total")
		}
		row("", result.ActiveUsers, result.Views)
		return response
	}
	dimension := r.Dimensions[0].Name
	response.DimensionHeaders = []*data.DimensionHeader{{Name: dimension}}
	if dimension == "date" {
		if r.Limit > 30 || len(r.OrderBys) != 1 || r.OrderBys[0].Dimension.DimensionName != "date" ||
			strings.Join(metrics, ",") != "activeUsers,screenPageViews" {
			t.Error("incorrect day grouping")
		}
		for _, day := range result.Daily {
			row(strings.ReplaceAll(day.Date, "-", ""), day.ActiveUsers, day.Views)
		}
		return response
	}
	rankings := map[string][]Ranking{
		"pagePath:screenPageViews": result.Pages, "sessionSource:sessions": result.SessionSources,
		"pageReferrer:screenPageViews": result.Referrers, "eventName:eventCount": result.Events,
		"browser:activeUsers": result.Browsers, "operatingSystem:activeUsers": result.OperatingSystems,
		"country:activeUsers": result.Countries,
	}
	values, ok := rankings[dimension+":"+strings.Join(metrics, ",")]
	if !ok || r.Limit != 10 || len(r.OrderBys) != 2 || !r.OrderBys[0].Desc ||
		r.OrderBys[0].Metric.MetricName != metrics[0] || r.OrderBys[1].Dimension.DimensionName != dimension {
		t.Error("unexpected ranking", dimension)
	}
	for _, value := range values {
		row(value.Label, value.Value)
	}
	return response
}

func TestServiceAccounts(t *testing.T) {
	c := credentials(t, t.TempDir())
	t.Setenv("TEST_GA4_JSON", c.JSON)
	t.Setenv("TEST_GA4_EMAIL", c.Email)
	t.Setenv("TEST_GA4_KEY", strings.ReplaceAll(c.PrivateKey, "\n", `\n`))
	server := googleServer(t)
	defer server.Close()
	requests := intercept(t, server.URL)
	q := GA4Query{
		Property: "12345", Hostname: "travel.example", TimeZone: "America/New_York",
		Start: "2026-06-01", End: "2026-06-07", Limit: 10,
	}
	for _, account := range []ServiceAccount{
		{File: c.File},
		{JSON: os.Getenv("TEST_GA4_JSON")},
		{Email: os.Getenv("TEST_GA4_EMAIL"), PrivateKey: os.Getenv("TEST_GA4_KEY")},
		{Email: c.Email, PrivateKey: c.PrivateKey},
	} {
		reader, err := account.client()
		if err != nil {
			t.Fatal(err)
		}
		result, err := reader.Read(t.Context(), q)
		if err != nil || !reflect.DeepEqual(result, sample(q)) {
			t.Fatal("wrong Google report", err)
		}
	}
	for _, bad := range []ServiceAccount{{}, {JSON: c.Email}, {Email: c.Email, PrivateKey: "private-secret"}, c} {
		if _, err := bad.client(); !errors.Is(err, errCredentials) {
			t.Fatal("expected generic configuration failure")
		}
	}
	if requests.calls.Load() != 12 {
		t.Fatal("unexpected Google calls", requests.calls.Load())
	}
}

func TestReplaceReader(t *testing.T) {
	server := googleServer(t)
	defer server.Close()
	account := credentials(t, t.TempDir())
	sdk, err := (ServiceAccount{File: account.File}).client()
	if err != nil {
		t.Fatal(err)
	}
	app, b := fixture(t, sdk)
	intercept(t, server.URL)
	ctx := app.Context()
	runRefresh(t, ctx, b)
	initial, failed, err := b.latest(ctx, week)
	if err != nil || initial == nil || failed {
		t.Fatal("missing initial report", err)
	}
	b.reader = readerFunc(func(_ context.Context, q GA4Query) (GA4Report, error) { return sample(q), nil })
	stored, _, err := b.latest(ctx, week)
	if err != nil || !reflect.DeepEqual(initial, stored) {
		t.Fatal("unreadable after replacing reader", err)
	}
	app.Travel(time.Second)
	runRefresh(t, ctx, b)
	updated, failed, err := b.latest(ctx, week)
	if err != nil || failed || updated == nil || !updated.Synced.After(initial.Synced) {
		t.Fatal("replacement failed", err)
	}
	updated.Synced = initial.Synced
	if !reflect.DeepEqual(initial, updated) {
		t.Fatal("replacing the reader changed report semantics")
	}
}
