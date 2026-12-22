package flint_test

import (
	"encoding/json"
	"errors"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ext"
)

func (f *mcpProposalFixture) commandReader(t *testing.T, queued bool) *flint.MCPReader {
	t.Helper()
	f.permissions(t, flint.MCPUse, flint.MCPPropose, flint.MCPWrite, flint.MCPBulk)
	if f.reader.CommandTool() {
		t.Fatal("expanded old key")
	}
	body := `{"name":"Commands","resources":["reports"],"current":"` + mcpPassword + `",` +
		`"proposeUpdate":["reports"],"directUpdate":{"reports":["name"]},"bulkUpdate":{"reports":["name","price"]}}`
	if queued {
		body = body[:len(body)-1] + `,"queueUpdate":{"reports":["name","price"]}}`
	}
	r := f.post(t, f.cookie, mcpPath, body).AssertOK()
	var issued issuedMCPKey
	if err := json.Unmarshal([]byte(r.Body), &issued); err != nil {
		t.Fatal(err)
	}
	reader, err := ext.MCP(f.p).Open(f.app.Context(), issued.Token)
	if err != nil || !reader.CommandTool() {
		t.Fatal("command unavailable", err)
	}
	return reader
}

func (f *mcpProposalFixture) commandChange(t *testing.T, reader *flint.MCPReader, id, name string) flint.MCPChange {
	t.Helper()
	row, err := reader.Read(f.app.Context(), exportKey, id)
	version, ok := row["_version"].(string)
	if err != nil || !ok || version == "" {
		t.Fatal("missing opaque version", err)
	}
	return flint.MCPChange{ID: id, Version: version, Values: map[string]any{"name": name}}
}

func TestMCPCommandAccessAndAtomicity(t *testing.T) {
	f := newMCPProposalFixture(t, "", nil)
	ctx := f.app.Context()
	for _, id := range []string{"1", "2"} {
		if err := db.Table("history_products").Insert(ctx, db.Values{
			"id": id, "name": "original" + id,
			"team": "north", "price": 1, "revision": 1, "secret": "",
		}); err != nil {
			t.Fatal(err)
		}
	}
	reader := f.commandReader(t, false)
	first := f.commandChange(t, reader, "1", "direct")
	if _, e := reader.Update(ctx, exportKey, "no-queue", []flint.MCPChange{first}, true); e == nil {
		t.Fatal("unavailable queue silently executed an update")
	}
	if row, err := f.reader.Read(ctx, exportKey, "1"); err != nil || row["_version"] != nil {
		t.Fatal("old grant exposed command state", err)
	}
	if _, err := f.reader.Update(ctx, exportKey, "old", []flint.MCPChange{first}, false); err == nil {
		t.Fatal("old key acquired writes")
	}
	apply := func(request string, changes ...flint.MCPChange) flint.MCPProposal {
		t.Helper()
		out, err := reader.Update(ctx, exportKey, request, changes, false)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	check := func(id, name string, revision, price int64) {
		t.Helper()
		r, err := model.Query[historyProduct]().Find(ctx, id)
		if err != nil || r.Revision != revision || r.Name != name || r.Price != price {
			t.Fatalf("unexpected product: %+v %v", r, err)
		}
	}
	out := apply("direct", first)
	if out.Status != "applied" || apply("direct", first).ProposalID != out.ProposalID {
		t.Fatal("direct write or retry", out.Status)
	}
	check("1", "direct", 2, 1)
	if _, err := reader.Update(ctx, exportKey, "stale", []flint.MCPChange{first}, false); !errors.Is(err, flint.ErrMCPConflict) {
		t.Fatal("accepted stale version", err)
	}
	mixed := f.commandChange(t, reader, "1", "approved")
	mixed.Values["price"] = "25"
	mixed.Values["team"] = "south"
	if _, err := reader.Update(ctx, exportKey, "denied", []flint.MCPChange{mixed}, false); err == nil {
		t.Fatal("accepted denied field")
	}
	delete(mixed.Values, "team")
	p := apply("mixed", mixed)
	check("1", "direct", 2, 1)
	if len(p.Changes) != 2 {
		t.Fatal("missing mixed changes")
	}
	card := f.card(t, f.cookie, p, "pending")
	f.post(t, f.cookie, card.ApplyURL, card.decision()).AssertOK()
	check("1", "approved", 3, 25)
	a, b := f.commandChange(t, reader, "1", "batch1"), f.commandChange(t, reader, "2", "batch2")
	b.Values["price"] = "3"
	batch := apply("batch", a, b)
	if len(batch.Changes) != 3 {
		t.Fatal("incomplete batch preview")
	}
	card = f.card(t, f.cookie, batch, "pending")
	if _, err := db.Table("history_products").WhereEq("id", 2).Update(ctx, db.Values{"revision": int64(2)}); err != nil {
		t.Fatal(err)
	}
	f.post(t, f.cookie, card.ApplyURL, card.decision()).AssertStatus(409)
	f.card(t, f.cookie, batch, "stale")
	check("1", "approved", 3, 25)
	check("2", "original2", 2, 1)
	f.permissions(t, flint.MCPUse, flint.MCPPropose)
	if _, err := reader.Update(ctx, exportKey, "revoked", []flint.MCPChange{a}, false); err == nil {
		t.Fatal("revoked command allowed")
	}
	check("1", "approved", 3, 25)
}

func TestRemoteMCPDirectRequiresAllDelegations(t *testing.T) {
	cfg := proposalRemoteConfig()
	cfg.Clients[0].DirectUpdate = []string{exportKey}
	f := proposalFixtureFor(t, "", nil, cfg)
	ctx := f.app.Context()
	f.permissions(t, flint.MCPUse, flint.MCPPropose, flint.MCPRemote, flint.MCPWrite)
	if err := db.Table("history_products").Insert(ctx, db.Values{
		"id": 1, "name": "original",
		"team": "north", "price": 1, "revision": 1, "secret": "",
	}); err != nil {
		t.Fatal(err)
	}
	_, token := f.proposalToken(t, "stock",
		`"proposeUpdate":["reports"],"updateFields":{"reports":["name"]},"directUpdate":{"reports":["name"]},`)
	if f.connectRemote(t, token, false, true).CommandTool() {
		t.Fatal("direct writes advertised without flint.write")
	}
	token.Scopes = append(token.Scopes, "flint.write")
	client := f.connectRemote(t, token, false, true)
	if !client.CommandTool() {
		t.Fatal("direct write grant missing")
	}
	change := f.commandChange(t, client, "1", "remote")
	change.Values["price"] = "2"
	if _, err := client.Update(ctx, exportKey, "mixed", []flint.MCPChange{change}, false); err == nil {
		t.Fatal("field excluded by user grant")
	}
	delete(change.Values, "price")
	outcome, err := client.Update(ctx, exportKey, "permitted", []flint.MCPChange{change}, false)
	if err != nil || outcome.Status != "applied" {
		t.Fatal("valid remote update", outcome.Status, err)
	}
	if err = client.CheckRemote(ctx); err != nil {
		t.Fatal(err)
	}
	_, next := f.proposalToken(t, "stock", `"proposeUpdate":["reports"],`)
	next.Scopes = append(next.Scopes, "flint.write")
	if f.connectRemote(t, next, false, true).CommandTool() {
		t.Fatal("new read/proposal grant inherited earlier direct write rights")
	}
	if _, err = client.Update(ctx, exportKey, "replaced", []flint.MCPChange{change}, false); err == nil {
		t.Fatal("replaced grant accepted")
	}
}
