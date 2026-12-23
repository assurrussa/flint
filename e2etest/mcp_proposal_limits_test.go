package e2etest_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/resource"
)

func proposalValues() map[string]any {
	return map[string]any{"name": "Private proposal", "price": "0", "team": "north"}
}

func TestProposalUnselectedResourceIsHidden(t *testing.T) {
	t.Parallel()
	f := newMCPProposalFixture(t, "", nil)
	ctx := f.app.Context()
	// Simulate a grant issued before the selected resource was renamed.
	keys := db.Table("guard_mcp_keys").WhereEq("id", f.key.Key.ID)
	stored, err := keys.First[struct{ GrantJSON string }](ctx)
	if err != nil {
		t.Fatal(err)
	}
	grant := strings.ReplaceAll(stored.GrantJSON, `"reports"`, `"retired"`)
	if n, err := keys.Update(ctx, db.Values{"grant_json": grant}); err != nil || n != 1 {
		t.Fatal("replace grant", n, err)
	}
	for _, name := range []string{exportKey, "missing"} {
		if _, err = f.reader.ProposeCreate(ctx, name, proposalValues(), "create"); !errors.Is(err, resource.ErrNotFound) {
			t.Fatal("unselected create resource", name, err)
		}
		_, err = f.reader.ProposeUpdate(ctx, name, "1", map[string]any{"price": "0"}, "update")
		if !errors.Is(err, resource.ErrNotFound) {
			t.Fatal("unselected update resource", name, err)
		}
	}
}

func TestProposalRevocationReleasesPendingBudgetAndPage(t *testing.T) {
	t.Parallel()
	f := newMCPProposalFixture(t, "", nil)
	ctx := f.app.Context()
	f.app.Travel(0)
	earlier, err := f.reader.ProposeCreate(ctx, exportKey, proposalValues(), "earlier")
	if err != nil {
		t.Fatal(err)
	}
	card := f.card(t, f.cookie, earlier, "pending")
	f.post(t, f.cookie, card.RejectURL, card.decision()).AssertOK()
	key, other := f.issueProposals(t)
	for i := range 25 {
		if i%10 == 0 {
			f.app.Travel(time.Minute)
		}
		if _, err = other.ProposeCreate(ctx, exportKey, proposalValues(), strconv.Itoa(i)); err != nil {
			t.Fatal(i, err)
		}
	}
	f.post(t, f.cookie, key.Key.RevokeURL, "{}").AssertOK()
	path := "/panel/mcp/proposals"
	page := sendAdminCookieRequest(t, f.app.Client.WithoutRedirects(), http.MethodGet, path, nil, f.cookie).AssertOK()
	if !strings.Contains(page.Body, earlier.ProposalID) {
		t.Error("revoked proposals displaced a visible proposal from page one")
	}
	if _, err = f.reader.ProposeCreate(ctx, exportKey, proposalValues(), "later"); err != nil {
		t.Fatal("revoked key still consumes the pending budget", err)
	}
}

func TestProposalBudgetsAndRetention(t *testing.T) {
	t.Parallel()
	f := newMCPProposalFixture(t, "", nil)
	ctx := f.app.Context()
	f.app.Travel(0)
	values := proposalValues()
	submit := func(i int) (mcp.Proposal, error) {
		return f.reader.ProposeCreate(ctx, exportKey, values, "request-"+strconv.Itoa(i))
	}
	first, err := submit(0)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < 25; i++ {
		if i%10 == 0 {
			if _, err = submit(i); !errors.Is(err, mcp.ErrLimited) {
				t.Fatal("missed per-key rate limit", err)
			}
			f.app.Travel(time.Minute)
		}
		if _, err = submit(i); err != nil {
			t.Fatal(i, err)
		}
	}
	_, other := f.issueProposals(t)
	if _, err = other.ProposeCreate(ctx, exportKey, values, "new-key"); !errors.Is(err, mcp.ErrLimited) {
		t.Fatal("second key bypassed account limit", err)
	}
	if _, err = other.ProposalStatus(ctx, first.ProposalID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatal("another key can inspect a proposal", err)
	}
	if result, e := submit(0); e != nil || result.ProposalID != first.ProposalID {
		t.Fatal("retry consumed capacity", e)
	}
	f.app.Travel(13 * time.Minute)
	if result, e := submit(0); e != nil || result.Status != "expired" {
		t.Fatal("expired proposal was revived", e)
	}
	if _, err = submit(25); err != nil {
		t.Fatal("expired rows block new proposals", err)
	}
	f.app.Travel(24 * time.Hour)
	if _, err = f.reader.ProposalStatus(ctx, first.ProposalID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatal("retention", err)
	}
	fresh, err := submit(0)
	if err != nil || fresh.ProposalID == first.ProposalID {
		t.Fatal("reuse after retention", err)
	}
	count, err := db.Table("guard_mcp_proposals").Count(ctx)
	if err != nil || count != 1 {
		t.Fatal("expired rows not pruned", count, err)
	}
}

func TestProposalListChecksPreviouslyBufferedKeys(t *testing.T) {
	t.Parallel()
	f := newMCPProposalFixture(t, "", nil)
	ctx := f.app.Context()
	if _, err := f.reader.ProposeCreate(ctx, exportKey, proposalValues(), "earlier"); err != nil {
		t.Fatal(err)
	}
	f.app.Travel(time.Second)
	key, other := f.issueProposals(t)
	newest, err := other.ProposeCreate(ctx, exportKey, proposalValues(), "later")
	if err != nil {
		t.Fatal(err)
	}
	// The first partition check opens the page, the next two check rows
	// newest-first. Revoke the first key while rendering the second item.
	f.scope.beforeGrant = func() {
		f.scope.beforeGrant = func() {
			f.scope.beforeGrant = func() {
				n, e := db.Table("guard_mcp_keys").WhereEq("id", key.Key.ID).Update(ctx, db.Values{"revoked_at": time.Now().Unix()})
				if n != 1 || e != nil {
					t.Fatal("revoke", n, e)
				}
			}
		}
	}
	path := "/panel/mcp/proposals"
	page := sendAdminCookieRequest(t, f.app.Client.WithoutRedirects(), http.MethodGet, path, nil, f.cookie)
	page.AssertStatus(http.StatusForbidden)
	if strings.Contains(page.Body, newest.ProposalID) {
		t.Fatal("revoked key's metadata disclosed")
	}
}

func TestMCPReadGrantWithProposalsInstalled(t *testing.T) {
	t.Parallel()
	f := newMCPProposalFixture(t, "", nil)
	ctx := f.app.Context()
	key := f.issue(t)
	reader, err := ext.MCP(f.p).Open(ctx, key.Token)
	if err != nil {
		t.Fatal(err)
	}
	if create, update := reader.ProposalTools(); create || update {
		t.Fatal("implicit write grant")
	}
	items, err := reader.Catalog(ctx)
	if err != nil || len(items) != 1 || len(items[0].ProposeUpdate)+len(items[0].ProposeCreate) != 0 {
		t.Fatal(items, err)
	}
	if _, err = reader.ProposeCreate(ctx, exportKey, proposalValues(), "not-granted"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal("read grant allows create", err)
	}
	_, err = reader.ProposeUpdate(ctx, exportKey, "1", map[string]any{"price": "0"}, "not-granted")
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatal("read grant allows update", err)
	}
}

func TestProposalGrantAndRequestBoundaries(t *testing.T) {
	t.Parallel()
	f := newMCPProposalFixture(t, "", nil)
	ctx := f.app.Context()
	body := `{"name":"Client","resources":["reports"],"current":"` + mcpPassword + `","proposeUpdate":["reports"]}`
	request := f.request(t, f.cookie, mcpPath, body)
	f.scope.beforeGrant = func() {
		f.scope.beforeGrant = func() { f.scope.current = "south" }
	}
	f.app.Client.WithoutRedirects().Do(request).AssertStatus(http.StatusConflict)
	count, err := db.Table("guard_mcp_keys").Count(ctx)
	if err != nil || count != 1 {
		t.Fatal("key issued across partitions", count, err)
	}
	f.scope.current = "north"
	id := strings.Repeat("я", 128)
	if _, err = f.reader.ProposeCreate(ctx, exportKey, proposalValues(), id); err != nil {
		t.Fatal(err)
	}
	if _, err = f.reader.ProposeCreate(ctx, exportKey, proposalValues(), id+"я"); !errors.Is(err, resource.ErrInvalidQuery) {
		t.Fatal("oversized request ID", err)
	}
}

func TestProposalIndependentGrants(t *testing.T) {
	t.Parallel()
	f := newMCPProposalFixture(t, "", nil)
	ctx := f.app.Context()
	for _, operation := range []string{"proposeCreate", "proposeUpdate"} {
		body := `{"name":"Limited","resources":["reports"],"current":"` + mcpPassword + `","` + operation + `":["reports"]}`
		resp := f.post(t, f.cookie, mcpPath, body).AssertOK()
		var key issuedMCPKey
		if err := json.Unmarshal([]byte(resp.Body), &key); err != nil {
			t.Fatal(err)
		}
		reader, err := ext.MCP(f.p).Open(ctx, key.Token)
		if err != nil {
			t.Fatal(err)
		}
		entries, err := reader.Catalog(ctx)
		if err != nil || len(entries) != 1 {
			t.Fatal(entries, err)
		}
		create, update := reader.ProposalTools()
		if create != (operation == "proposeCreate") || update == create ||
			create != (len(entries[0].ProposeCreate) > 0) || update != (len(entries[0].ProposeUpdate) > 0) {
			t.Fatal("inconsistent proposal grants", operation, entries)
		}
		if create {
			_, err = reader.ProposeUpdate(ctx, exportKey, "1", map[string]any{"price": "5"}, "blocked")
		} else {
			_, err = reader.ProposeCreate(ctx, exportKey, proposalValues(), "blocked")
		}
		if !errors.Is(err, resource.ErrForbidden) {
			t.Fatal(operation, err)
		}
	}
}
