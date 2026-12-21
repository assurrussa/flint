package analytics

import (
	"context"
	"net/http"
	"sync/atomic"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"golang.org/x/oauth2"
)

// Scope the SDK and token client to this job. A static access token can
// outlive the local grant, including across a retry or a second batch.
func (b binding) collectionContext(ctx context.Context) (context.Context, *atomic.Bool) {
	// Token clients can flatten transport errors into strings. Keep the
	// local refusal separate from an actual upstream failure.
	var skipped atomic.Bool
	client := *oauth2.NewClient(ctx, nil)
	base := client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	client.Transport = collectionTransport(func(req *http.Request) (*http.Response, error) {
		// A service account's token POST may have no request context. Keep
		// the worker's database and timeout even for that exchange.
		if req.Context().Done() == nil {
			req = req.WithContext(ctx)
		}
		return b.send(ctx, base, req, &skipped)
	})
	return context.WithValue(ctx, oauth2.HTTPClient, &client), &skipped
}

type collectionTransport func(*http.Request) (*http.Response, error)

func (send collectionTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return send(req)
}

func (b binding) send(ctx context.Context, base http.RoundTripper, req *http.Request, skipped *atomic.Bool) (
	*http.Response, error,
) {
	active, err := b.active(ctx).WhereLe(retryColumn, date.Now(ctx).UnixMilli()).Exists(ctx)
	if err != nil || !active {
		if err == nil {
			skipped.Store(true)
		}
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, errGrant
	}
	resp, err := base.RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode != http.StatusServiceUnavailable {
		return resp, err
	}
	// A quota hint applies to every worker and period of this binding.
	// Concurrent requests can extend the deadline but never shorten it.
	if delay := retryAfter(resp.Header); delay > 0 {
		until := date.Now(ctx).Add(delay).UnixMilli()
		_, err = b.active(ctx).WhereLt(retryColumn, until).Update(ctx, db.Values{retryColumn: until})
		if err != nil {
			_ = resp.Body.Close()
			return nil, errGrant
		}
	}
	return resp, nil
}
