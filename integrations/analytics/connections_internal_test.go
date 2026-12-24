package analytics

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"google.golang.org/api/googleapi"

	"github.com/assurrussa/flint"
)

const (
	prefix        = "/office"
	agencyQuery   = "?site=agency&source=ga4"
	agencySearch  = "?site=agency&source=search"
	connectionURL = prefix + connectionsPath
	agencyURL     = prefix + path + agencyQuery
	returnURL     = "https://panel.example/office/analytics/connections/callback"
)

func connectionApp(t *testing.T, cfg Config, client flint.Client) (*laraveltest.Client, *service) {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	opts := options(t.TempDir(), crypt.GenerateKey(crypt.AES256CBC), client, cfg)
	app := laraveltest.New(t, opts, laraveltest.RefreshDatabase)
	return app.WithHeader(testRole, owner).WithoutRedirects(), laravel.ServicesOf[*service](app.Context())
}

func authorize(t *testing.T, c *laraveltest.Client, query, callback string) string {
	t.Helper()
	res := c.Post(prefix+startPath+query, nil).AssertStatus(302)
	location, err := url.Parse(res.Header.Get("Location"))
	if err != nil || location.Host != "accounts.google.com" {
		t.Fatal("wrong Google endpoint")
	}
	q := location.Query()
	scope := "analytics.readonly"
	if query == agencySearch {
		scope = "webmasters.readonly"
	}
	if q.Get("redirect_uri") != callback || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" ||
		q.Get("scope") != "https://www.googleapis.com/auth/"+scope || q.Get("access_type") != "offline" ||
		q.Get("state") == "" || q.Has("client_secret") || q.Has("code_verifier") {
		t.Fatal("invalid consent request")
	}
	return prefix + callbackPath + "?state=" + url.QueryEscape(q.Get("state"))
}

func pick(t *testing.T, c *laraveltest.Client, query, property string) string {
	t.Helper()
	started := authorize(t, c, query, returnURL)
	step := c.Get(started + "&code=fixture-code").AssertStatus(302).Header.Get("Location")
	if !strings.Contains(step, "selection=") {
		t.Fatalf("resource selection unavailable: %s", step)
	}
	page := c.Get(step).AssertOK().AssertProp("analytics.connection.options.0.value", property).AssertDontSee("other.example")
	for _, secret := range []string{readToken, refreshSecret, "fixture-client-secret", "fixture-code", "code_verifier"} {
		if strings.Contains(page.Body, secret) {
			t.Fatal("credential in selection page")
		}
	}
	return strings.Replace(step, connectionsPath, selectPath, 1)
}

func TestConsent(t *testing.T) {
	p := fakeGoogle(t)
	cfg := twoSites(t)
	app, s := connectionApp(t, cfg, flint.React)
	ctx := app.Context()
	app.Get(connectionURL+agencyQuery).AssertOK().AssertProp("analytics.connection.callback", returnURL)
	app.WithHeader(testRole, manager).Get(connectionURL + agencyQuery).AssertStatus(http.StatusForbidden)
	app.WithHeader(testRole, manager).Post(prefix+startPath+agencyQuery, nil).AssertStatus(http.StatusForbidden)
	app.Command("schedule:run").AssertSuccessful()
	if count, err := db.Table("jobs").Count(ctx); err != nil || count != 1 {
		t.Fatal("unconnected sources scheduled", count, err)
	}
	cancelled := authorize(t, app, agencyQuery, returnURL)
	app.Get(cancelled + "&error=access_denied").AssertRedirectContains("notice=denied")
	app.Get(cancelled + "&code=retry").AssertStatus(http.StatusForbidden)
	denied := authorize(t, app, agencyQuery, returnURL)
	app.WithHeader(testRole, manager).Get(denied + "&code=wrong").AssertStatus(http.StatusForbidden)
	app.Get(denied + "&code=retry").AssertStatus(http.StatusForbidden)
	started := authorize(t, app, agencyQuery, returnURL)
	app.WithHeader("X-Test-Account", "other").Get(started + "&code=other").AssertStatus(http.StatusForbidden)
	app.NewBrowser().WithHeader(testRole, owner).Get(started + "&code=other").AssertStatus(http.StatusForbidden)
	if p.exchanges.Load() != 0 {
		t.Fatal("unverified attempt called Google")
	}
	app.Get(started + "&code=wrong-scope").AssertRedirectContains("notice=unavailable")
	app.Get(started + "&code=retry").AssertStatus(http.StatusForbidden)
	role := app.WithHeader(testRole, "integrator")
	role.Get(agencyURL).AssertStatus(http.StatusForbidden)
	submit := pick(t, role, agencyQuery, "12345")
	role.Post(submit, url.Values{propertyColumn: {"999"}}).AssertStatus(http.StatusForbidden)
	if _, ok, err := s.sites[1].resolve(ctx); err != nil || ok {
		t.Fatal("invalid selection connected", err)
	}
	submit = pick(t, app, agencyQuery, "12345")
	app.Post(submit, url.Values{propertyColumn: {"12345"}}).AssertRedirectContains("/office/analytics?")
	app.Post(submit, url.Values{propertyColumn: {"12345"}}).AssertStatus(http.StatusForbidden)
	row, err := s.sites[1].grant(ctx).First[grantRow](ctx)
	if err != nil || row.EncryptedToken == "" || strings.Contains(row.EncryptedToken, refreshSecret) ||
		strings.Contains(row.EncryptedToken, readToken) {
		t.Fatal("token not protected", err)
	}
	app.Get(agencyURL).AssertOK().AssertProp("analytics.status", "pending")
	app.Get(prefix+path+agencySearch).AssertOK().AssertProp("analytics.status", "disconnected")
	searchForm := pick(t, app, agencySearch, searchID)
	app.Post(searchForm, url.Values{propertyColumn: {searchID}}).AssertStatus(302)
	if p.gaCalls.Load() != 0 || p.searchCalls.Load() != 0 {
		t.Fatal("connection fetched reports")
	}
}

func TestExplicitCallback(t *testing.T) {
	cfg := twoSites(t)
	cfg.Google.RedirectURL = "https://edge.example/provider/google"
	app, _ := connectionApp(t, cfg, flint.Vue)
	app.Get(connectionURL+agencyQuery).AssertOK().AssertProp("analytics.connection.callback", cfg.Google.RedirectURL)
	start := authorize(t, app, agencyQuery, cfg.Google.RedirectURL)
	app.Travel(11 * time.Minute)
	app.Get(start + "&code=old").AssertStatus(http.StatusForbidden)
	cfg.Google.RedirectURL = "http://untrusted.example/callback"
	if New(cfg).Validate() == nil {
		t.Fatal("accepted insecure callback")
	}
}

func TestSiteAccess(t *testing.T) {
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) {
			p := fakeGoogle(t)
			app, s := connectionApp(t, twoSites(t), client)
			ctx := app.Context()
			app.TravelTo(time.Date(2026, 6, 11, 6, 59, 0, 0, time.UTC))
			a := s.sites[0]
			b := activate(t, ctx, s.sites[1], "12345", false)
			searchBinding := activate(t, ctx, s.sites[2], searchID, false)
			for _, binding := range []binding{a, b, searchBinding} {
				runRefresh(t, ctx, binding)
			}
			app.Get(prefix+path).AssertOK().AssertProp("analytics.sites.1.label", secondHost).AssertDontSee("/confidential")
			app.Get(agencyURL).AssertOK().AssertProp("analytics.report.pages.0.label", "/confidential")
			app.Get(prefix+path+agencySearch).AssertOK().AssertProp("analytics.end", "2026-06-07").
				AssertProp("analytics.start", "2026-06-01").AssertProp("analytics.search.totals.ctr", 0.19).
				AssertProp("analytics.search.totals.position", 2.8).AssertProp("analytics.search.queries.0.impressions", 10)
			narrow := app.WithHeader(testRole, manager)
			narrow.Get(prefix + path).AssertOK().AssertDontSee(secondHost).
				AssertPropMissing("analytics.settings").AssertDontSee("/confidential")
			narrow.Get(agencyURL).AssertStatus(403).AssertDontSee("/confidential")
			narrow.Get(prefix + path + agencySearch).AssertStatus(403)
			visit := narrow.WithHeader("X-Inertia", "true")
			version := visit.Get(prefix + path).AssertStatus(409).Header.Get("X-Inertia-Version")
			visit.WithHeader("X-Inertia-Version", version).Get(prefix + path).AssertOK().
				AssertDontSee(secondHost).AssertDontSee("/confidential")
			app.WithHeader(testRole, "none").Get(prefix).AssertOK().AssertDontSee(prefix + path)
			app.WithHeader(testRole, "none").Get(prefix + path).AssertStatus(403)
			if p.gaCalls.Load() != 4 || p.searchCalls.Load() != 4 {
				t.Fatal("reads called provider")
			}
			p.reportStatus.Store(429)
			runRefresh(t, ctx, b)
			runRefresh(t, ctx, searchBinding)
			app.Get(agencyURL).AssertOK().AssertProp("analytics.status", "failed").AssertSee("confidential")
			app.Get(prefix+path+agencySearch).AssertOK().AssertProp("analytics.status", "ready")
		})
	}
}

func TestGoogleRetry(t *testing.T) {
	for _, code := range []int{429, 503, 403} {
		calls := 0
		_, err := googleCall(t.Context(), func() (int, error) {
			calls++
			return 0, &googleapi.Error{Code: code, Header: http.Header{"Retry-After": {"1"}}}
		})
		if err == nil || calls != map[int]int{429: 3, 503: 3, 403: 1}[code] {
			t.Fatal("retry count", code, calls)
		}
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if retryGoogle(cancelled, &googleapi.Error{Code: 429}, 0) || retryGoogle(t.Context(), &googleapi.Error{
		Code: 503, Header: http.Header{"Retry-After": {"120"}},
	}, 0) || retryGoogle(t.Context(), errors.New("permanent"), 0) {
		t.Fatal("retried after cancellation, long hint or permanent failure")
	}
}

func TestConnectionSharesReportClock(t *testing.T) {
	fakeGoogle(t)
	app, _ := connectionApp(t, twoSites(t), flint.React)
	for _, tc := range []struct {
		hour       int
		end, start string
	}{{3, "2026-06-10", "2026-06-04"}, {4, "2026-06-11", "2026-06-05"}} {
		app.TravelTo(time.Date(2026, 6, 11, tc.hour, 0, 0, 0, time.UTC))
		for _, target := range []string{agencyURL, connectionURL + agencyQuery} {
			app.Get(target).AssertOK().AssertProp("analytics.end", tc.end).AssertProp("analytics.start", tc.start)
		}
	}
}
