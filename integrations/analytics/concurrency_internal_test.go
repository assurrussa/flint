package analytics

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"github.com/assurrussa/flint"
)

func TestRefreshDisconnect(t *testing.T) {
	p := fakeGoogle(t)
	p.started, p.release = make(chan struct{}, 1), make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-p.release:
		default:
			close(p.release)
		}
	})
	app, s := connectionApp(t, twoSites(t), flint.React)
	ctx := app.Context()
	source := s.sites[1]
	old := activate(t, ctx, source, "12345", true)
	job, err := old.next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- job.Handle(ctx) }()
	select {
	case <-p.started:
	case err = <-done:
		t.Fatal("refresh ended early", err)
	case <-time.After(5 * time.Second):
		t.Fatal("no refresh")
	}
	if _, err = old.oauthReader(ctx); !errors.Is(err, errRefreshing) || p.refreshes.Load() != 1 {
		t.Fatal("parallel token refresh", err)
	}
	submit := pick(t, app, agencyQuery, "12345")
	disconnect := prefix + disconnectPath + agencyQuery + "&revision=" + digest(old.generation)
	app.Post(disconnect, nil).AssertStatus(302)
	app.Get(agencyURL).AssertOK().AssertProp("analytics.status", "disconnected").AssertPropMissing("analytics.report")
	app.Post(submit, url.Values{propertyColumn: {"12345"}}).AssertStatus(409)
	current := activate(t, ctx, source, "12345", false)
	app.Post(disconnect, nil).AssertStatus(409)
	app.Get(agencyURL).AssertOK().AssertProp("analytics.status", "pending")
	runRefresh(t, ctx, current)
	close(p.release)
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if err = job.Handle(ctx); err != nil || p.refreshes.Load() != 1 || p.gaCalls.Load() != 4 {
		t.Fatal("retired job called provider", err)
	}
	row, err := current.currentGrant(ctx).First[grantRow](ctx)
	if err != nil {
		t.Fatal(err)
	}
	token, err := current.decode(ctx, row.EncryptedToken)
	if err != nil || token.RefreshToken != refreshSecret {
		t.Fatal("late refresh replaced credentials", err)
	}
	n, err := db.Table(reportsTable).WhereEq(scopeColumn, old.scope()).WhereNe(successColumn, "").Count(ctx)
	if err != nil || n != 0 {
		t.Fatal("old result published", n, err)
	}
	app.Get(agencyURL).AssertOK().AssertProp("analytics.status", "ready")
	app.Post(prefix+revokePath+agencyQuery+"&revision="+digest(current.generation), nil).AssertStatus(302)
	app.Get(agencyURL).AssertOK().AssertPropMissing("analytics.report").AssertDontSee("confidential")
	if p.revokes.Load() != 1 {
		t.Fatal("Google revoke was not called")
	}
}

func TestRotatingToken(t *testing.T) {
	p := fakeGoogle(t)
	app, s := connectionApp(t, twoSites(t), flint.Vue)
	ctx := app.Context()
	source := s.sites[1]
	b := activate(t, ctx, source, "12345", true)
	checkRotation(t, ctx, b)
	if p.refreshes.Load() != 1 {
		t.Fatal("token was not reused")
	}
	p.rejectRefresh.Store(true)
	b = activate(t, ctx, source, "12345", true)
	runRefresh(t, ctx, b)
	if _, ok, err := source.resolve(ctx); err != nil || ok {
		t.Fatal("revoked token remained active", err)
	}
	app.Get(connectionURL+agencyQuery).AssertOK().AssertProp("analytics.connection.notice", "revoked")
	app.Command("schedule:run").AssertSuccessful()
	if count, err := db.Table("jobs").Count(ctx); err != nil || count != 1 || p.refreshes.Load() != 2 {
		t.Fatal("revoked account scheduled again", err)
	}
}

func checkRotation(t *testing.T, ctx context.Context, b binding) {
	t.Helper()
	runRefresh(t, ctx, b)
	row, err := b.currentGrant(ctx).First[grantRow](ctx)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := b.decode(ctx, row.EncryptedToken)
	if err != nil || updated.RefreshToken != "rotated-refresh" {
		t.Fatal("missing refresh rotation", err)
	}
	saved, failed, err := b.latest(ctx, week)
	if err != nil || failed || saved == nil || saved.Report.Views != 8 {
		t.Fatal("missing refreshed report", err)
	}
}

func TestSearchIndependent(t *testing.T) {
	p := fakeGoogle(t)
	cfg := twoSites(t)
	cfg.Sites = cfg.Sites[1:]
	cfg.Sites[0].GA4 = nil
	cfg.Sites[0].TimeZone = ""
	app, s := connectionApp(t, cfg, flint.Vue)
	ctx := app.Context()
	b := activate(t, ctx, s.sites[0], searchID, false)
	runRefresh(t, ctx, b)
	p.searchStatus.Store(-503)
	runRefresh(t, ctx, b)
	app.Get(prefix+path).AssertOK().AssertProp("analytics.status", "failed").AssertProp("analytics.search.totals.clicks", 19).
		AssertPropMissing("analytics.report")
	if p.gaCalls.Load() != 0 || p.searchCalls.Load() != 5 {
		t.Fatal("other source or unbounded retry")
	}
}

func TestSearchServiceAccount(t *testing.T) {
	p := fakeGoogle(t)
	cfg := twoSites(t)
	account := cfg.Sites[0].GA4.Account
	cfg.Sites = []Site{{
		ID: siteB, Hostname: secondHost,
		SearchConsole: &SearchConsole{Version: 1, Property: searchID, Account: account},
	}}
	cfg.CanManage = nil
	cfg.Google = nil
	app, s := connectionApp(t, cfg, flint.React)
	ctx := app.Context()
	if s.hasOAuth() || len(s.sites) != 1 {
		t.Fatal("unexpected sources")
	}
	app.Get(connectionURL).AssertStatus(404)
	runRefresh(t, ctx, s.sites[0])
	app.Get(prefix+path).AssertOK().AssertProp("analytics.search.totals.impressions", 100).AssertPropMissing("analytics.settings")
	if p.gaCalls.Load() != 0 || p.searchCalls.Load() != 4 || p.exchanges.Load() != 0 {
		t.Fatal("unexpected provider call")
	}
	p.searchStatus.Store(-503)
	runRefresh(t, ctx, s.sites[0])
	if p.searchCalls.Load() != 5 {
		t.Fatal("service account ignored Retry-After")
	}
	for _, bad := range []string{
		"sc-domain:other.example", "https://agency.example.evil/", "https://agency.example@other.example/",
	} {
		cfg.Sites[0].SearchConsole.Property = bad
		if New(cfg).Validate() == nil {
			t.Fatal("permitted foreign property")
		}
	}
}

func TestRebindAndCancel(t *testing.T) {
	fakeGoogle(t)
	app, s := connectionApp(t, twoSites(t), flint.React)
	ctx := app.Context()
	b := s.sites[1]
	active := activate(t, ctx, b, "12345", false)
	runRefresh(t, ctx, active)
	app.Get(agencyURL).AssertOK().AssertProp("analytics.status", "ready")
	oldSelection := pick(t, app, agencyQuery, "12345")
	app.Post(strings.Replace(oldSelection, selectPath, cancelPath, 1), nil).AssertRedirectContains("denied")
	app.Post(oldSelection, url.Values{propertyColumn: {"12345"}}).AssertStatus(403)
	app.Get(agencyURL).AssertOK().AssertProp("analytics.status", "ready")
	pending := pick(t, app, agencyQuery, "12345")
	app.Post(strings.Replace(pending, "source=ga4", "source=search", 1), url.Values{propertyColumn: {"12345"}}).AssertStatus(403)
	fresh := activate(t, ctx, b, "67890", false)
	if active.scope() == fresh.scope() {
		t.Fatal("rebind reused its old scope")
	}
	app.Get(agencyURL).AssertOK().AssertProp("analytics.status", "pending").AssertDontSee("confidential")
	if data, _, err := active.latest(ctx, week); err != nil || data != nil {
		t.Fatal("read cached report after rebind", err)
	}
}
