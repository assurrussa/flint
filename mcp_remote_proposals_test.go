package flint_test

import (
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/resource"
)

const grantsBoth = `"proposeCreate":["reports"],"proposeUpdate":["reports"],`

func proposalRemoteConfig() *flint.MCPRemoteConfig {
	cfg := remoteConfig()
	cfg.Stdio = false
	cfg.Clients = []flint.MCPRemoteClient{
		{
			ID: "stock", Name: "Inventory", Read: []string{exportKey},
			ProposeCreate: []string{exportKey}, ProposeUpdate: []string{exportKey},
		},
		{ID: "pricing", Name: "Pricing", Read: []string{exportKey}, ProposeUpdate: []string{exportKey}},
		{ID: "analytics", Name: "Analytics", Read: []string{exportKey}},
	}
	return cfg
}

func (f mcpFixture) proposalToken(t *testing.T, client, operations string) (remoteReceipt, flint.MCPIdentity) {
	t.Helper()
	form := strings.Replace(f.remoteClientForm(t, client), "{", "{"+operations, 1)
	receipt, token := f.issueRemoteForm(t, form)
	token.ClientID = client
	token.Scopes = append(token.Scopes, "flint.propose")
	return receipt, token
}

func (f mcpFixture) connectRemote(t *testing.T, token flint.MCPIdentity, create, update bool) *flint.MCPReader {
	t.Helper()
	reader, err := ext.MCP(f.p).OpenRemote(f.app.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	if c, u := reader.ProposalTools(); c != create || u != update {
		t.Fatalf("proposal tools %v/%v, want %v/%v", c, u, create, update)
	}
	return reader
}

func TestMCPReviewOrigin(t *testing.T) {
	for _, tc := range []struct {
		origin, env string
		valid       bool
	}{
		{"https://panel.example:8443/", "testing", true},
		{"http://127.0.0.1:17001", "local", true},
		{"http://127.0.0.1:17001", "testing", false},
		{"http://panel.example", "local", false},
		{"https://panel.example:", "testing", false},
		{"https://panel.example:0", "testing", false},
		{"https://panel.example:65536", "testing", false},
		{"https://user@panel.example", "testing", false},
		{"https://panel.example/panel", "testing", false},
		{"https://panel.example?redirect=1", "testing", false},
		{"https://panel.example#panel", "testing", false},
	} {
		t.Run(tc.env+" "+tc.origin, func(t *testing.T) {
			f := proposalPanelFor(proposalRemoteConfig())
			opts := appearanceAppOptions(t, f.p, bootstrapGuardPrefix)
			opts.Env = opts.Env.With(map[string]string{"APP_ENV": tc.env, "APP_URL": tc.origin})
			app, err := laravel.New(opts)
			if app != nil {
				t.Cleanup(func() { _ = app.Close() })
			}
			if tc.valid && err != nil || !tc.valid && (err == nil || !strings.Contains(err.Error(), "APP_URL")) {
				t.Fatalf("unexpected startup result for %s: %v", tc.origin, err)
			}
		})
	}
}

func runRemoteProposalDBs(
	t *testing.T, prefix string, cfg *flint.MCPRemoteConfig, check func(*testing.T, *mcpProposalFixture),
) {
	t.Helper()
	for _, tc := range []struct {
		name, env string
		driver    db.Driver
	}{
		{"sqlite", "", nil},
		{"postgres", prefix + "_POSTGRES_URL", postgres.Driver},
		{"mysql", prefix + "_MYSQL_URL", mysql.Driver},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dsn := os.Getenv(tc.env)
			if tc.env != "" && dsn == "" {
				t.Skip("provide isolated fixture " + tc.env)
			}
			check(t, proposalFixtureFor(t, dsn, tc.driver, cfg))
		})
	}
}

func TestRemoteMCPProposals(t *testing.T) {
	runRemoteProposalDBs(t, "FLINT_TEST_MCP_REMOTE_PROPOSALS", proposalRemoteConfig(), func(t *testing.T, f *mcpProposalFixture) {
		t.Helper()
		if exists, err := schema.HasTable(f.app.Context(), "guard_mcp_keys"); err != nil || exists {
			t.Fatal("HTTP-only installed personal keys", err)
		}
		_, token := f.proposalToken(t, "stock", grantsBoth)
		f.reader = f.connectRemote(t, token, true, true)
		id := f.checkRemoteCreation(t, token)
		f.checkValidationWithdrawal(t, id)
		f.checkUpdate(t, id)
		f.checkConflicts(t, id)
		if db.From(f.app.Context()).Dialect() != db.SQLite {
			f.checkLockDeadline(t, id)
		}
		f.checkRemoteReissue(t, id)
	})
}

func (f *mcpProposalFixture) checkRemoteCreation(t *testing.T, token flint.MCPIdentity) string {
	t.Helper()
	ctx := f.app.Context()
	values := proposalValues()
	values["price"] = "149900"
	p, err := f.reader.ProposeCreate(ctx, exportKey, values, "create")
	if err != nil || p.Status != "pending" || p.ReviewURL != recoveryOrigin+p.ReviewPath {
		t.Fatal("remote proposal", err, p)
	}
	f.check(t, 0, 0, 0)
	first := f.card(t, f.cookie, p, "pending")
	f.app.Travel(time.Second)
	token.IssuedAt = date.Now(ctx)
	token.ExpiresAt = token.IssuedAt.Add(2 * time.Hour)
	next := f.connectRemote(t, token, true, true)
	same, err := next.ProposeCreate(ctx, exportKey, values, "create")
	if err != nil || same.ProposalID != p.ProposalID || !same.ExpiresAt.Equal(*p.ExpiresAt) {
		t.Fatal("lost response or rotation changed the proposal", err)
	}
	values["price"] = "10"
	if _, err = next.ProposeCreate(ctx, exportKey, values, "create"); !errors.Is(err, flint.ErrMCPConflict) {
		t.Fatal("request ID conflict", err)
	}
	_, other := f.proposalToken(t, "pricing", `"proposeUpdate":["reports"],`)
	pricing := f.connectRemote(t, other, false, true)
	if _, err = pricing.ProposalStatus(ctx, p.ProposalID); err == nil {
		t.Fatal("another client read the proposal")
	}
	if _, err = pricing.ProposeCreate(ctx, exportKey, values, "other"); err == nil {
		t.Fatal("pricing proposed creation")
	}
	second := f.card(t, f.second, p, "pending")
	f.post(t, f.second, first.ApplyURL, first.decision()).AssertStatus(http.StatusForbidden)
	f.confirmTogether(t, first, second)
	f.post(t, f.cookie, first.ApplyURL, first.decision()).AssertOK()
	f.post(t, f.cookie, first.RejectURL, first.decision()).AssertStatus(http.StatusConflict)
	f.status(t, p, "applied")
	f.check(t, 149900, 1, 1)
	return f.card(t, f.cookie, p, "applied").ID
}

func (f *mcpProposalFixture) checkRemoteReissue(t *testing.T, id string) {
	t.Helper()
	ctx := f.app.Context()
	p := f.update(t, id, "before-reissue", "9900")
	card := f.card(t, f.cookie, p, "pending")
	f.scope.current = "south"
	f.get(t, f.cookie, p).AssertStatus(http.StatusNotFound)
	f.scope.current = "north"
	receipt, token := f.proposalToken(t, "stock", grantsBoth)
	f.post(t, f.cookie, card.ApplyURL, card.decision()).AssertStatus(http.StatusNotFound)
	if err := f.reader.CheckRemote(ctx); err == nil {
		t.Fatal("delivered buffered response after reissue")
	}
	f.reader = f.connectRemote(t, token, true, true)
	if _, err := f.reader.ProposalStatus(ctx, p.ProposalID); err == nil {
		t.Fatal("reissue restored old proposal")
	}
	next := f.update(t, id, "before-reissue", "9900")
	if next.ProposalID == p.ProposalID {
		t.Fatal("reissue reused previous identity")
	}
	card = f.card(t, f.cookie, next, "pending")
	f.post(t, f.cookie, receipt.Grant.RevokeURL, "{}").AssertOK()
	f.post(t, f.cookie, card.ApplyURL, card.decision()).AssertStatus(http.StatusNotFound)
	f.check(t, 129901, 3, 2)
}

func TestRemoteMCPProposalConsent(t *testing.T) {
	f := proposalFixtureFor(t, "", nil, proposalRemoteConfig())
	ctx := f.app.Context()
	_, token := f.proposalToken(t, "stock", "")
	onlyRead := f.connectRemote(t, token, false, false)
	if _, err := onlyRead.ProposeCreate(ctx, exportKey, proposalValues(), "create"); err == nil {
		t.Fatal("read implicitly granted create")
	}
	for _, id := range []string{"pricing", "analytics"} {
		form := strings.Replace(f.remoteClientForm(t, id), "{", "{"+grantsBoth, 1)
		f.post(t, f.cookie, remotePath, form).AssertStatus(http.StatusForbidden)
	}
	stale := f.remoteForm(t)
	f.permissions(t, flint.MCPRemote, flint.MCPUse)
	f.post(t, f.cookie, remotePath, stale).AssertStatus(http.StatusConflict)
	f.permissions(t, flint.MCPRemote, flint.MCPUse, flint.MCPPropose)
	_, token = f.proposalToken(t, "stock", `"proposeCreate":["reports"],`)
	token.Scopes = []string{"flint.read"}
	r := f.connectRemote(t, token, false, false)
	if !r.ProposalScopeRequired("create", exportKey) || r.ProposalScopeRequired("update", exportKey) ||
		r.ProposalScopeRequired("create", "unknown") {
		t.Fatal("incorrect incremental authorization")
	}
	if _, err := r.ProposeCreate(ctx, exportKey, proposalValues(), "attempt"); err == nil {
		t.Fatal("direct call without scope")
	}
	if count, err := db.Table("guard_mcp_proposals").Count(ctx); err != nil || count != 0 {
		t.Fatal("denied attempts left proposals", count, err)
	}
}

func TestRemoteMCPDisclosurePolicy(t *testing.T) {
	f := proposalFixtureFor(t, "", nil, proposalRemoteConfig())
	ctx := f.app.Context()
	_, token := f.proposalToken(t, "stock", grantsBoth)
	reader := f.connectRemote(t, token, true, true)
	if _, err := reader.List(ctx, exportKey, resource.Query{}); err != nil {
		t.Fatal(err)
	}
	f.denyCreate = true
	if err := reader.CheckRemote(ctx); err != nil {
		t.Fatal("a change in create policy blocked ordinary reads", err)
	}
	reader.DiscloseProposalTools()
	if err := reader.CheckRemote(ctx); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal("released the tool list after create access was lost", err)
	}
}

func TestRemoteMCPProposalDeadline(t *testing.T) {
	for _, limit := range []string{"token", "grant"} {
		t.Run(limit, func(t *testing.T) {
			f := proposalFixtureFor(t, "", nil, proposalRemoteConfig())
			ctx := f.app.Context()
			receipt, token := f.proposalToken(t, "stock", grantsBoth)
			deadline := date.Now(ctx).Add(time.Minute).Truncate(time.Second)
			if limit == "token" {
				token.ExpiresAt = deadline
			} else {
				if _, err := db.Table("guard_mcp_remote_grants").WhereEq("id", receipt.Grant.ID).
					Update(ctx, db.Values{"expires_at": deadline.Unix()}); err != nil {
					t.Fatal(err)
				}
			}
			r := f.connectRemote(t, token, true, true)
			p, err := r.ProposeCreate(ctx, exportKey, proposalValues(), "short")
			if err != nil || p.ExpiresAt == nil || !p.ExpiresAt.Equal(deadline) {
				t.Fatal("wrong deadline", err, p)
			}
			f.app.TravelTo(deadline)
			token.ExpiresAt = deadline.Add(time.Hour)
			if limit == "token" {
				f.reader = f.connectRemote(t, token, true, true)
				f.status(t, p, "expired")
				again, e := f.reader.ProposeCreate(ctx, exportKey, proposalValues(), "short")
				if e != nil || again.Status != "expired" || again.ReviewURL != "" {
					t.Fatal("revived proposal", e)
				}
			} else {
				f.get(t, f.cookie, p).AssertStatus(http.StatusNotFound)
			}
			f.check(t, 0, 0, 0)
		})
	}
}

func TestRemoteMCPMixedBudget(t *testing.T) {
	cfg := proposalRemoteConfig()
	cfg.Stdio = true
	runRemoteProposalDBs(t, "FLINT_TEST_MCP_MIXED_PROPOSALS", cfg, checkMixedBudget)
}

func checkMixedBudget(t *testing.T, f *mcpProposalFixture) {
	t.Helper()
	ctx := f.app.Context()
	local, err := f.reader.ProposeCreate(ctx, exportKey, proposalValues(), "local")
	if err != nil {
		t.Fatal(err)
	}
	receipt, token := f.proposalToken(t, "stock", grantsBoth)
	remote := f.connectRemote(t, token, true, true)
	var last flint.MCPProposal
	for i := range 24 {
		if i%10 == 0 {
			f.app.Travel(time.Minute)
		}
		if last, err = remote.ProposeCreate(ctx, exportKey, proposalValues(), strconv.Itoa(i)); err != nil {
			t.Fatal(i, err)
		}
	}
	if _, err = f.reader.ProposeCreate(ctx, exportKey, proposalValues(), "0"); !errors.Is(err, flint.ErrMCPLimited) {
		t.Fatal("personal key bypasses owner's limit", err)
	}
	checkPage := func(hasRemote bool) {
		t.Helper()
		path := "/panel/mcp/proposals"
		page := sendAdminCookieRequest(t, f.app.Client.WithoutRedirects(), http.MethodGet, path, nil, f.cookie).AssertOK()
		if !strings.Contains(page.Body, local.ProposalID) || strings.Contains(page.Body, last.ProposalID) != hasRemote {
			t.Fatalf("wrong mixed proposal list, expected remote visibility %t", hasRemote)
		}
	}
	checkPage(true)
	f.post(t, f.cookie, receipt.Grant.RevokeURL, "{}").AssertOK()
	checkPage(false)
	if _, err = f.reader.ProposeCreate(ctx, exportKey, proposalValues(), "0"); err != nil {
		t.Fatal("revoked slots", err)
	}
}

func (f *mcpProposalFixture) checkValidationWithdrawal(t *testing.T, id string) {
	t.Helper()
	f.revokeDuringValidation = true
	values := map[string]any{"price": "5500"}
	ctx := f.app.Context()
	_, err := f.reader.ProposeUpdate(ctx, exportKey, id, values, "validation")
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatal("disclosed revoked price", err)
	}
	f.denyUpdate, f.revokeDuringValidation = false, false
	p := f.update(t, id, "validation", "7700")
	card := f.card(t, f.cookie, p, "pending")
	f.denyUpdate = true
	if f.reader.CheckRemote(ctx) == nil {
		t.Fatal("released a buffered proposal after losing edit access")
	}
	f.post(t, f.cookie, card.ApplyURL, card.decision()).AssertStatus(http.StatusForbidden)
	f.denyUpdate = false
	f.check(t, 149900, 1, 1)
}

func TestRemoteMCPReadOnlyStdio(t *testing.T) {
	cfg := proposalRemoteConfig()
	cfg.Stdio, cfg.StdioReadOnly = true, []string{exportKey}
	runRemoteProposalDBs(t, "FLINT_TEST_MCP_READ_ONLY_STDIO", cfg, checkReadOnlyStdio)
}

func checkReadOnlyStdio(t *testing.T, f *mcpProposalFixture) {
	t.Helper()
	form := `{"name":"Local","resources":["reports"],"proposeUpdate":["reports"],"current":"` + mcpPassword + `"}`
	f.post(t, f.cookie, mcpPath, form).AssertStatus(http.StatusForbidden)
	key := f.issue(t)
	ctx := f.app.Context()
	// Simulate a key from a previous deployment with wider local permissions.
	grant := `{"partition":"north","resources":[{"key":"reports","detail":["id","price"],` +
		`"proposeUpdate":["price"]},{"key":"previous-resource","list":["id"]}]}`
	if _, err := db.Table("guard_mcp_keys").WhereEq("id", key.Key.ID).Update(ctx, db.Values{"grant_json": grant}); err != nil {
		t.Fatal(err)
	}
	local, err := ext.MCP(f.p).Open(ctx, key.Token)
	if err != nil {
		t.Fatal(err)
	}
	if c, u := local.ProposalTools(); c || u {
		t.Fatal("read-only local key acquired proposal access")
	}
	_, err = local.ProposeUpdate(ctx, exportKey, "1", map[string]any{"price": "1"}, "local")
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatal("direct proposal accepted", err)
	}
	page := sendAdminCookieRequest(t, f.app.Client.WithoutRedirects(), http.MethodGet, mcpPath, nil, f.cookie).AssertOK()
	if strings.Contains(page.Body, "previous-resource") || strings.Contains(page.Body, "proposeUpdate") {
		t.Fatal("stale permissions shown to the key holder")
	}
	_, token := f.proposalToken(t, "stock", grantsBoth)
	f.connectRemote(t, token, true, true)
}
