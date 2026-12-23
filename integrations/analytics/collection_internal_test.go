//go:build !flintfast

package analytics

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
)

func TestCollectionRetryAfter(t *testing.T) {
	t.Run("already queued during a short retry", checkQueuedRetry)
	p := fakeGoogle(t)
	opts := options(t.TempDir(), crypt.GenerateKey(crypt.AES256CBC), flint.React, twoSites(t))
	app := laraveltest.New(t, opts)
	app.Command("migrate --force").AssertSuccessful()
	ctx := app.Context()
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	app.TravelTo(now)
	s := laravel.ServicesOf[*service](ctx)
	ga := activate(t, ctx, s.sites[1], "12345", false)
	search := activate(t, ctx, s.sites[2], searchID, false)
	first, err := ga.next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	queued, err := ga.next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	p.reportStatus.Store(429)
	if err := first.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	p.reportStatus.Store(0)
	runRefresh(t, ctx, search)
	if p.gaCalls.Load() != 1 || p.searchCalls.Load() != 4 {
		t.Fatal("quota must apply to both periods of only one source", p.gaCalls.Load(), p.searchCalls.Load())
	}

	worker := laraveltest.New(t, opts)
	worker.TravelTo(now.Add(59 * time.Second))
	if err := queued.Handle(worker.Context()); err != nil {
		t.Fatal(err)
	}
	if next, err := ga.next(worker.Context()); err != nil || next.Ticket != 0 || p.gaCalls.Load() != 1 {
		t.Fatal("another worker ignored Retry-After", err, p.gaCalls.Load())
	}
	if ticket, err := ga.rows(ctx, week).Value[int64](ctx, ticketColumn); err != nil || ticket != first.Ticket {
		t.Fatal("a skipped request advanced the publication ticket", ticket, err)
	}
	worker.TravelTo(now.Add(time.Minute))
	runRefresh(t, worker.Context(), ga)
	if p.gaCalls.Load() != 5 {
		t.Fatal("binding did not resume at the deadline")
	}
	p.reportStatus.Store(503)
	runRefresh(t, worker.Context(), ga)
	p.reportStatus.Store(0)
	next := activate(t, worker.Context(), s.sites[1], "12345", false)
	runRefresh(t, worker.Context(), next)
	if p.gaCalls.Load() != 10 {
		t.Fatal("replacement grant inherited a previous delay", p.gaCalls.Load())
	}
}

func checkQueuedRetry(t *testing.T) {
	p := fakeGoogle(t)
	opts := options(t.TempDir(), crypt.GenerateKey(crypt.AES256CBC), flint.React, twoSites(t))
	var armed atomic.Bool
	var queued refreshJob
	// Run the second job after the first has persisted the deadline and
	// before the SDK has a chance to retry its request.
	opts.QueryListener = func(ctx context.Context, q db.ExecutedQuery) {
		if strings.Contains(q.SQL, retryColumn) && strings.Contains(strings.ToUpper(q.SQL), "UPDATE") && armed.Swap(false) {
			if err := queued.Handle(ctx); err != nil {
				t.Error(err)
			}
		}
	}
	app := laraveltest.New(t, opts, laraveltest.RefreshDatabase)
	ctx := app.Context()
	ga := activate(t, ctx, laravel.ServicesOf[*service](ctx).sites[1], "12345", false)
	first, err := ga.next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	queued, err = ga.next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	http.DefaultClient.Transport = &afterResponse{RoundTripper: http.DefaultClient.Transport, first: func(resp *http.Response) {
		resp.StatusCode = http.StatusTooManyRequests
		resp.Header.Set("Retry-After", "1")
		armed.Store(true)
	}}
	if err := first.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	for _, days := range periods {
		saved, failed, err := ga.latest(ctx, days)
		if err != nil || failed || saved == nil {
			t.Fatalf("queued job displaced the successful %d-day report: failed=%t, err=%v", days, failed, err)
		}
	}
	if armed.Load() || p.gaCalls.Load() != 5 {
		t.Fatal("expected a single retry and two successful periods", p.gaCalls.Load())
	}
}

// Complete a real local SDK request, but keep its response from the worker
// until the manager has replaced the grant.
type afterResponse struct {
	http.RoundTripper
	first func(*http.Response)
}

func (r *afterResponse) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := r.RoundTripper.RoundTrip(req)
	if err == nil && r.first != nil {
		first := r.first
		r.first = nil
		first(resp)
	}
	return resp, err
}

func TestDisconnectDuringCollection(t *testing.T) {
	for _, tc := range []struct {
		name, query, property string
		index, retry          int
		expired               bool
	}{
		{"ga4-batch", agencyQuery, "12345", 1, 0, false},
		{"search-detail", agencySearch, searchID, 2, 0, false},
		{"ga4-retry", agencyQuery, "12345", 1, 429, false},
		{"search-retry", agencySearch, searchID, 2, 503, false},
		{"refresh-retry", agencyQuery, "12345", 1, 503, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := fakeGoogle(t)
			app, s := connectionApp(t, twoSites(t), flint.React)
			ctx := app.Context()
			source := s.sites[tc.index]
			old := activate(t, ctx, source, tc.property, tc.expired)
			hook := &afterResponse{RoundTripper: http.DefaultClient.Transport, first: func(resp *http.Response) {
				if tc.retry != 0 {
					resp.StatusCode = tc.retry
					resp.Header.Set("Retry-After", "1")
				}
				app.Post(prefix+disconnectPath+tc.query+"&revision="+digest(old.generation), nil).AssertStatus(302)
				app.Get(prefix+path+tc.query).AssertOK().AssertProp("analytics.status", "disconnected")
				activate(t, ctx, source, tc.property, false)
			}}
			http.DefaultClient.Transport = hook
			job := runRefresh(t, ctx, old)
			if err := job.Handle(ctx); err != nil {
				t.Fatal(err)
			}
			if calls := p.gaCalls.Load() + p.searchCalls.Load() + p.refreshes.Load(); calls != 1 || hook.first != nil {
				t.Fatalf("expected only the in-flight request, got %d calls", calls)
			}
			n, err := db.Table(reportsTable).WhereEq(scopeColumn, old.scope()).WhereNe(successColumn, "").Count(ctx)
			if err != nil || n != 0 {
				t.Fatal("retired job published a snapshot", n, err)
			}
			app.Get(prefix+path+tc.query).AssertOK().AssertProp("analytics.status", "pending")
		})
	}
}
