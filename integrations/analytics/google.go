package analytics

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/jwt"
	data "google.golang.org/api/analyticsdata/v1beta"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
)

// ServiceAccount accepts a credentials file, its JSON contents, or explicit
// fields. Use the host's configuration loader to read environment variables.
type ServiceAccount struct {
	File       string `json:"-"`
	JSON       string `json:"-"`
	Email      string `json:"-"`
	PrivateKey string `json:"-"`
}

var errCredentials = errors.New("analytics: expected one Google service account with an email and RSA private key")

func (c ServiceAccount) client() (GA4Reader, error) {
	return c.forScope(data.AnalyticsReadonlyScope)
}

func (c ServiceAccount) forScope(scope string) (googleReader, error) {
	if c.File != "" {
		if c.JSON != "" {
			return googleReader{}, errCredentials
		}
		contents, err := os.ReadFile(c.File)
		if err != nil {
			return googleReader{}, errCredentials
		}
		c.JSON = string(contents)
		if c.JSON == "" {
			return googleReader{}, errCredentials
		}
	}
	if c.JSON != "" {
		//nolint:tagliatelle // Google service account JSON uses snake_case.
		var fields struct {
			Type  string `json:"type"`
			Email string `json:"client_email"`
			Key   string `json:"private_key"`
		}
		if c.Email != "" || c.PrivateKey != "" || json.Unmarshal([]byte(c.JSON), &fields) != nil || fields.Type != "service_account" {
			return googleReader{}, errCredentials
		}
		c.Email, c.PrivateKey = fields.Email, fields.Key
	}
	key := []byte(strings.ReplaceAll(c.PrivateKey, `\n`, "\n"))
	if !strings.Contains(c.Email, "@") || !validKey(key) {
		return googleReader{}, errCredentials
	}
	// Keep the endpoint and scope fixed even if the input contains a token_uri.
	auth := jwt.Config{ //nolint:gosec // Only the public token endpoint is fixed.
		Email: c.Email, PrivateKey: key, TokenURL: "https://oauth2.googleapis.com/token",
		Scopes: []string{scope},
	}
	return googleReader{client: auth.Client}, nil
}

func validKey(key []byte) bool {
	block, _ := pem.Decode(key)
	if block == nil {
		return false
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		_, err = x509.ParsePKCS1PrivateKey(block.Bytes)
		return err == nil
	}
	_, ok := parsed.(*rsa.PrivateKey)
	return ok
}

type googleReader struct {
	client func(context.Context) *http.Client
}

const (
	usersMetric   = "activeUsers"
	viewsMetric   = "screenPageViews"
	dateDimension = "date"
	batchLimit    = 5
)

type breakdown struct {
	dimension, metric string
	rows              *[]Ranking
}

func (g googleReader) Read(ctx context.Context, q GA4Query) (GA4Report, error) {
	api, err := data.NewService(ctx, option.WithHTTPClient(g.client(ctx)), option.WithLogger(slog.New(slog.DiscardHandler)))
	if err != nil {
		return GA4Report{}, err
	}
	var result GA4Report
	groups := []breakdown{
		{"pagePath", viewsMetric, &result.Pages},
		{"sessionSource", "sessions", &result.SessionSources},
		{"pageReferrer", viewsMetric, &result.Referrers},
		{"country", usersMetric, &result.Countries},
		{"browser", usersMetric, &result.Browsers},
		{"operatingSystem", usersMetric, &result.OperatingSystems},
		{"eventName", "eventCount", &result.Events},
	}
	requests := []*data.RunReportRequest{
		request(q, "", 1, usersMetric, viewsMetric),
		request(q, dateDimension, month, usersMetric, viewsMetric),
	}
	for _, group := range groups {
		requests = append(requests, request(q, group.dimension, int64(q.Limit), group.metric))
	}
	reports := make([]*data.RunReportResponse, 0, len(requests))
	for len(requests) > 0 {
		n := min(batchLimit, len(requests))
		batch, err := runBatch(ctx, api, q.Property, requests[:n])
		if err != nil {
			return GA4Report{}, err
		}
		for i, report := range batch {
			if !matches(requests[i], report, q.TimeZone) {
				return GA4Report{}, errInvalidReport
			}
		}
		reports = append(reports, batch...)
		requests = requests[n:]
	}
	if err := result.readCounts(reports[0], reports[1]); err != nil {
		return GA4Report{}, err
	}
	for i, group := range groups {
		for _, row := range reports[i+2].Rows {
			value, err := count(row.MetricValues[0])
			if err != nil {
				return GA4Report{}, err
			}
			*group.rows = append(*group.rows, Ranking{Label: row.DimensionValues[0].Value, Value: value})
		}
	}
	return result, nil
}

func request(q GA4Query, dimension string, limit int64, metrics ...string) *data.RunReportRequest {
	r := &data.RunReportRequest{
		DateRanges: []*data.DateRange{{StartDate: q.Start, EndDate: q.End}},
		DimensionFilter: &data.FilterExpression{Filter: &data.Filter{
			FieldName: "hostName", StringFilter: &data.StringFilter{MatchType: "EXACT", Value: q.Hostname},
		}},
		Limit: limit,
	}
	for _, metric := range metrics {
		r.Metrics = append(r.Metrics, &data.Metric{Name: metric})
	}
	if dimension != "" {
		r.Dimensions = []*data.Dimension{{Name: dimension}}
		if dimension != dateDimension {
			r.OrderBys = []*data.OrderBy{{Metric: &data.MetricOrderBy{MetricName: metrics[0]}, Desc: true}}
		}
		r.OrderBys = append(r.OrderBys, &data.OrderBy{Dimension: &data.DimensionOrderBy{DimensionName: dimension}})
	}
	return r
}

func matches(req *data.RunReportRequest, r *data.RunReportResponse, zone string) bool {
	if r == nil || int64(len(r.Rows)) > req.Limit || r.Metadata != nil && r.Metadata.TimeZone != "" && r.Metadata.TimeZone != zone ||
		len(r.MetricHeaders) != len(req.Metrics) || len(r.DimensionHeaders) != len(req.Dimensions) {
		return false
	}
	for i, m := range req.Metrics {
		if r.MetricHeaders[i] == nil || r.MetricHeaders[i].Name != m.Name {
			return false
		}
	}
	for i, d := range req.Dimensions {
		if r.DimensionHeaders[i] == nil || r.DimensionHeaders[i].Name != d.Name {
			return false
		}
	}
	for _, row := range r.Rows {
		if row == nil || len(row.MetricValues) != len(req.Metrics) || len(row.DimensionValues) != len(req.Dimensions) ||
			len(row.DimensionValues) > 0 && row.DimensionValues[0] == nil {
			return false
		}
	}
	return true
}

func count(v *data.MetricValue) (int64, error) {
	if v == nil {
		return 0, errInvalidReport
	}
	n, err := strconv.ParseInt(v.Value, 10, 64)
	if err != nil || n < 0 {
		return 0, errInvalidReport
	}
	return n, nil
}

func (r *GA4Report) readCounts(total, daily *data.RunReportResponse) error {
	for _, report := range []*data.RunReportResponse{total, daily} {
		for _, row := range report.Rows {
			users, err := count(row.MetricValues[0])
			if err != nil {
				return err
			}
			views, err := count(row.MetricValues[1])
			if err != nil {
				return err
			}
			if report == total {
				r.ActiveUsers, r.Views = users, views
				continue
			}
			date, err := time.Parse("20060102", row.DimensionValues[0].Value)
			if err != nil {
				return errInvalidReport
			}
			r.Daily = append(r.Daily, Day{Date: date.Format(time.DateOnly), ActiveUsers: users, Views: views})
		}
	}
	return nil
}

func runBatch(ctx context.Context, api *data.Service, property string, requests []*data.RunReportRequest) (
	[]*data.RunReportResponse, error,
) {
	body := &data.BatchRunReportsRequest{Requests: requests}
	for attempt := 0; ; attempt++ {
		result, err := api.Properties.BatchRunReports("properties/"+property, body).Context(ctx).Do()
		if err == nil {
			if result == nil || len(result.Reports) != len(requests) {
				return nil, errInvalidReport
			}
			return result.Reports, nil
		}
		if !retryGoogle(ctx, err, attempt) {
			return nil, err
		}
	}
}

func retryGoogle(ctx context.Context, err error, attempt int) bool {
	if attempt >= 2 {
		return false
	}
	var apiErr *googleapi.Error
	var tokenErr *oauth2.RetrieveError
	var status int
	var header http.Header
	switch {
	case errors.As(err, &apiErr):
		status, header = apiErr.Code, apiErr.Header
	case errors.As(err, &tokenErr) && tokenErr.Response != nil && tokenErr.ErrorCode != "invalid_grant":
		status, header = tokenErr.Response.StatusCode, tokenErr.Response.Header
	default:
		return false
	}
	if status != http.StatusTooManyRequests && status != http.StatusServiceUnavailable {
		return false
	}
	delay := max(time.Second<<attempt, retryAfter(header))
	if delay > 10*time.Second {
		return false
	}
	select {
	case <-ctx.Done():
		return false
	case <-time.After(delay):
		return true
	}
}

func retryAfter(header http.Header) time.Duration {
	hint := header.Get("Retry-After")
	if sec, err := strconv.ParseUint(hint, 10, 32); err == nil {
		return time.Duration(sec) * time.Second
	}
	if at, err := http.ParseTime(hint); err == nil {
		return time.Until(at)
	}
	return 0
}
