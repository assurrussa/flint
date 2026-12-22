package flint_test

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/resource"
)

func TestMCPCreateNarrowing(t *testing.T) {
	f := newMCPProposalFixture(t, "", nil)
	ctx := f.app.Context()
	body := func(selection string) string {
		return `{"name":"Fields","resources":["reports"],"current":"` + mcpPassword + `","proposeCreate":["reports"],` + selection + `}`
	}
	const direct = `"directCreate":{"reports":["name","team"]}`
	const reduced = `"createFields":{"reports":["name","team"]}`
	f.post(t, f.cookie, mcpPath, body(direct)).AssertStatus(403)
	f.permissions(t, flint.MCPUse, flint.MCPPropose, flint.MCPWrite)
	f.post(t, f.cookie, mcpPath, body(`"createFields":{"reports":["name"]}`)).AssertStatus(403)
	f.post(t, f.cookie, mcpPath, body(`"directCreate":{"reports":["price"]}`)).AssertStatus(403)
	issue := func(selection string) *flint.MCPReader {
		t.Helper()
		res := f.post(t, f.cookie, mcpPath, body(selection)).AssertOK()
		var key issuedMCPKey
		if err := json.Unmarshal([]byte(res.Body), &key); err != nil {
			t.Fatal(err)
		}
		r, err := ext.MCP(f.p).Open(f.app.Context(), key.Token)
		if err != nil || !r.CreateCommandTool() {
			t.Fatal("missing explicit grant", err)
		}
		return r
	}
	if f.reader.CreateCommandTool() {
		t.Fatal("old key acquired inserts")
	}
	values := map[string]any{"name": "Item", "team": "north", "price": "100"}
	mixed := issue(direct)
	p, err := mixed.Create(ctx, exportKey, "mixed", values)
	if err != nil || p.Status != "pending" || len(p.Changes) != 3 {
		t.Fatal("mixed create", p, err)
	}
	card := f.card(t, f.cookie, p, "pending")
	f.post(t, f.cookie, card.RejectURL, card.decision()).AssertOK()
	f.check(t, 0, 0, 0)
	reader := issue(direct + "," + reduced)
	if _, e := reader.Create(ctx, exportKey, "narrow", values); e == nil {
		t.Fatal("price not granted")
	}
	delete(values, "price")
	review, err := reader.ProposeCreate(ctx, exportKey, values, "proposal")
	if err != nil || review.Status != "pending" {
		t.Fatal("explicit proposal was not pending", review, err)
	}
	f.check(t, 0, 0, 0)
	p, err = reader.Create(ctx, exportKey, "narrow", values)
	if err != nil || p.Status != "applied" || len(p.Changes) != 2 {
		t.Fatal("direct create", p, err)
	}
	again, err := reader.Create(ctx, exportKey, "narrow", values)
	if err != nil || again.ProposalID != p.ProposalID || again.Status != "applied" {
		t.Fatal("create replay", again, err)
	}
	f.checkSource(t, 0, 1, 1, audit.MCP)
	f.permissions(t, flint.MCPUse, flint.MCPPropose)
	if _, e := reader.Create(ctx, exportKey, "lost", values); e == nil {
		t.Fatal("insert after revocation")
	}
}

func TestRemoteMCPCreateScope(t *testing.T) {
	cfg := proposalRemoteConfig()
	cfg.Clients[0].DirectCreate = []string{exportKey}
	f := proposalFixtureFor(t, "", nil, cfg)
	f.permissions(t, flint.MCPUse, flint.MCPPropose, flint.MCPWrite, flint.MCPRemote)
	_, token := f.proposalToken(t, "stock",
		`"proposeCreate":["reports"],"createFields":{"reports":["name","team"]},"directCreate":{"reports":["name","team"]},`)
	if f.connectRemote(t, token, true, false).CreateCommandTool() {
		t.Fatal("insert advertised without flint.write")
	}
	token.Scopes = append(token.Scopes, "flint.write")
	reader := f.connectRemote(t, token, true, false)
	ctx := f.app.Context()
	items, err := reader.Catalog(ctx)
	if err != nil || len(items) != 1 || len(items[0].ProposeCreate) != 2 || len(items[0].DirectCreate) != 2 {
		t.Fatal(items, err)
	}
	got, err := reader.Create(ctx, exportKey, "stock", map[string]any{"name": "Remote", "team": "north"})
	if err != nil || got.Status != "applied" {
		t.Fatal(got, err)
	}
	if err = reader.CheckRemote(ctx); err != nil {
		t.Fatal(err)
	}
	f.checkSource(t, 0, 1, 1, audit.MCP)
}

type sectionChecks struct {
	rewrite   bool
	denied    bool
	revoke    bool
	malformed bool
}

func (c *sectionChecks) host() flint.MCPSection {
	return flint.MCPSection{
		Title: "Host sales", RequiredCreate: []string{"name"},
		Authorize: func(_ context.Context, op resource.Operation) error {
			if c.denied || op != resource.List && op != resource.Create {
				return resource.ErrForbidden
			}
			return nil
		},
		List: func(ctx context.Context, q resource.Query) (flint.MCPPage, error) {
			rows, err := model.Query[historyProduct]().WhereEq("team", "north").WhereEq("name", q.Filters["name"]).Get(ctx)
			if err != nil {
				return flint.MCPPage{}, err
			}
			var out flint.MCPPage
			for _, row := range rows {
				out.Items = append(out.Items, map[string]any{"name": row.Name, "price": strconv.FormatInt(row.Price, 10)})
			}
			return out, nil
		},
		Summary: func(ctx context.Context, filters map[string]string, fields []string) (flint.MCPSummaryResult, error) {
			if len(fields) != 1 || fields[0] != "price" {
				return flint.MCPSummaryResult{}, resource.ErrInvalidQuery
			}
			rows, err := model.Query[historyProduct]().WhereEq("team", "north").WhereEq("name", filters["name"]).Get(ctx)
			if err != nil {
				return flint.MCPSummaryResult{}, err
			}
			var total int64
			for _, row := range rows {
				total += row.Price
			}
			sums := map[string]string{"price": strconv.FormatInt(total, 10)}
			if c.malformed {
				sums["private"] = "123"
			}
			c.denied = c.revoke
			return flint.MCPSummaryResult{Count: int64(len(rows)), Sums: sums}, nil
		},
		Read: func(ctx context.Context, id string) (flint.MCPSectionRecord, error) {
			row, err := model.Query[historyProduct]().WhereEq("team", "north").Find(ctx, id)
			if err != nil {
				return flint.MCPSectionRecord{}, err
			}
			c.denied = c.revoke
			return flint.MCPSectionRecord{ID: id, Values: map[string]any{"name": row.Name, "price": strconv.FormatInt(row.Price, 10)}}, nil
		},
		ValidateCreate: func(_ context.Context, v map[string]any) error {
			if v["name"] == "" {
				return resource.ErrInvalidQuery
			}
			return nil
		},
		Create: func(ctx context.Context, v map[string]any) (string, error) {
			if !db.InTransaction(ctx) {
				return "", resource.ErrForbidden
			}
			if c.rewrite {
				v["name"] = "Not approved"
			}
			name, _ := v["name"].(string)
			row := historyProduct{Team: "north", Name: name, Price: 120, Revision: 1}
			err := model.Create(ctx, &row)
			return strconv.FormatInt(row.ID, 10), err
		},
	}
}

func TestRemoteMCPSectionOperations(t *testing.T) {
	cfg := proposalRemoteConfig()
	cfg.Clients = []flint.MCPRemoteClient{{
		ID: "stock", Name: "Sales", Read: []string{"sales"},
		ProposeCreate: []string{"sales"}, Summary: []string{"sales"},
	}}
	checks := new(sectionChecks)
	f := &mcpProposalFixture{journal: audit.New(audit.Config{Authorize: func(context.Context, audit.Entry) error { return nil }})}
	f.scope = &mcpPartition{current: "north", remote: cfg}
	spec := flint.MCPResource{
		Key: "sales", List: []string{"name", "price"}, Detail: []string{"name", "price"},
		Filters: []string{"name"}, Summary: []string{"price"}, ProposeCreate: []string{"name", "price"},
	}
	mod := flint.MCPRemoteModule(flint.MCPConfig{Scope: f.scope}.WithSection("sales", checks.host()), *cfg, testMCPPackage{}, spec)
	f.p = flint.New(flint.Config{BasePath: "/panel", Journal: f.journal}, flint.IndependentAuth(),
		flint.Access(flint.AccessConfig{Headless: true}), flint.Dashboard(), flint.Settings(), flint.CRUD(f.registration()), mod)
	opts := appearanceAppOptions(t, f.p, bootstrapGuardPrefix)
	opts.Migrations = f.journal.Migrations()
	opts.Env = opts.Env.With(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"})
	f.app = laraveltest.New(t, opts)
	f.bootstrapProposal(t, cfg)
	f.permissions(t, flint.MCPUse, flint.MCPPropose, flint.MCPRemote, flint.MCPSummary)
	form := strings.Replace(f.remoteForm(t), `"reports"`, `"sales"`, 1)
	ctx := f.app.Context()
	_, token := f.issueRemoteForm(t, form)
	read := f.connectRemote(t, token, false, false)
	if _, e := read.Summary(ctx, "sales", nil); e == nil || read.SummaryTool() {
		t.Fatal("old read grant gained summary")
	}
	consent := `{"summary":["sales"],"proposeCreate":["sales"],"createFields":{"sales":["name"]},`
	_, token = f.issueRemoteForm(t, strings.Replace(form, "{", consent, 1))
	token.Scopes = append(token.Scopes, "flint.propose")
	reader := f.connectRemote(t, token, true, false)
	if !reader.SummaryTool() {
		t.Fatal("missing summary")
	}
	proposal, err := reader.ProposeCreate(ctx, "sales", map[string]any{"name": "Table"}, "create")
	if err != nil || proposal.Status != "pending" {
		t.Fatal(proposal, err)
	}
	card := f.card(t, f.cookie, proposal, "pending")
	checks.rewrite = true
	f.post(t, f.cookie, card.ApplyURL, card.decision()).AssertStatus(403)
	if n, e := db.Table("history_products").Count(ctx); e != nil || n != 0 {
		t.Fatal("host persisted a different value", n, e)
	}
	checks.rewrite = false
	checks.revoke = true
	f.post(t, f.cookie, card.ApplyURL, card.decision()).AssertStatus(403)
	if n, e := db.Table("history_products").Count(ctx); e != nil || n != 0 || !checks.denied {
		t.Fatal("creation must roll back when readback revokes access", n, e, checks.denied)
	}
	checks.revoke, checks.denied = false, false
	f.post(t, f.cookie, card.ApplyURL, card.decision()).AssertOK()
	replay, err := reader.ProposeCreate(ctx, "sales", map[string]any{"name": "Table"}, "create")
	if err != nil || replay.Status != "applied" || replay.ProposalID != proposal.ProposalID {
		t.Fatal(replay, err)
	}
	filters := map[string]string{"name": "Table"}
	page, err := reader.List(ctx, "sales", resource.Query{Filters: filters})
	if err != nil || len(page.Items) != 1 {
		t.Fatal(page, err)
	}
	s, err := reader.Summary(ctx, "sales", filters)
	if err != nil || s.Count != 1 || s.Sums["price"] != page.Items[0]["price"] || s.Sums["price"] != "120" {
		t.Fatal(s, err)
	}
	if err = reader.CheckRemote(ctx); err != nil {
		t.Fatal(err)
	}
	if _, e := reader.Summary(ctx, "sales", map[string]string{"team": "south"}); e == nil {
		t.Fatal("hidden filter")
	}
	checks.malformed = true
	if _, e := reader.Summary(ctx, "sales", filters); e == nil {
		t.Fatal("unexpected sum disclosed")
	}
	checks.malformed = false
	checks.revoke = true
	summary, err := reader.Summary(ctx, "sales", filters)
	if !errors.Is(err, resource.ErrForbidden) || summary.Count != 0 || summary.Sums != nil {
		t.Fatal(summary, err)
	}
	checks.denied = false
	if item, e := reader.Read(ctx, "sales", "1"); !errors.Is(e, resource.ErrForbidden) || item != nil {
		t.Fatal(item, e)
	}
}
