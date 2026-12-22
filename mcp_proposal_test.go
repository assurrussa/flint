package flint_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/validation"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/internal/mcpwire"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type mcpProposalFixture struct {
	mcpFixture
	journal                            *audit.Journal
	reader                             *flint.MCPReader
	key                                issuedMCPKey
	second                             *http.Cookie
	rewrite                            bool
	expireDuringValidation             bool
	denyUpdate, revokeDuringValidation bool
	denyUpdateID                       int64
	denyCreate                         bool
	beforeScopedRead                   func()
}

func (f *mcpProposalFixture) registration() flint.Registration {
	def, opts := reportDefinition(1024, nil, nil)
	opts.Export = nil
	opts.Authorize = func(_ context.Context, op resource.Operation, _ *historyProduct) error {
		if op == resource.Create && f.denyCreate {
			return resource.ErrForbidden
		}
		return nil
	}
	visible := opts.AccessScopeQuery
	opts.AccessScopeQuery = func(ctx context.Context, scopes []flint.ScopeRef) (*db.Query, error) {
		if db.InTransaction(ctx) && f.beforeScopedRead != nil {
			f.beforeScopedRead()
		}
		return visible(ctx, scopes)
	}
	def.Concurrency = flint.Concurrency{RevisionColumn: "revision"}
	def.Presentation = resource.Presentation{TitleField: "name"}
	def.Fields = []flint.Field{
		fields.Integer("id", "ID"),
		fields.Text("name", "Name", fields.Required(), fields.Editable()),
		fields.Text("team", "Team", fields.Required(), fields.Editable()),
		fields.Integer("price", "Price", fields.Currency("RUB"), fields.Editable()),
	}
	opts.History = flint.History[historyProduct]().Fields("name", "team", "price").TrackActions()
	opts.AfterWrite = func(ctx context.Context, _ resource.Operation, row historyProduct) error {
		if f.rewrite {
			return model.Update(ctx, &row, db.Values{"price": int64(999)})
		}
		return nil
	}
	opts.AuthorizeEdit = func(_ context.Context, row historyProduct) error {
		if f.denyUpdate || f.denyUpdateID != 0 && f.denyUpdateID == row.ID {
			return resource.ErrForbidden
		}
		return nil
	}
	opts.ValidateUpdate = func(context.Context, historyProduct) (validation.Errors, error) {
		if f.revokeDuringValidation {
			f.denyUpdate = true
		}
		if f.expireDuringValidation {
			f.app.Travel(15 * time.Minute)
		}
		return nil, nil
	}
	return flint.Model(def, opts)
}

func newMCPProposalFixture(t *testing.T, dsn string, driver db.Driver) *mcpProposalFixture {
	t.Helper()
	return proposalFixtureFor(t, dsn, driver, nil)
}

func proposalPanelFor(remote *flint.MCPRemoteConfig) *mcpProposalFixture {
	return proposalPanelModules(remote, nil)
}

func proposalPanelModules(remote *flint.MCPRemoteConfig, extra []flint.Module) *mcpProposalFixture {
	f := &mcpProposalFixture{journal: audit.New(audit.Config{Authorize: func(context.Context, audit.Entry) error { return nil }})}
	f.scope = &mcpPartition{current: "north", remote: remote}
	spec := flint.MCPResource{
		Key: exportKey, List: []string{"id", "name"}, Detail: []string{"id", "team", "name", "price"},
		ProposeCreate: []string{"name", "team", "price"}, ProposeUpdate: []string{"price", "name"},
		DirectCreate: []string{"name", "team"}, DirectUpdate: []string{"name"},
		BulkUpdate: []string{"name", "price"}, QueueUpdate: []string{"name", "price"},
	}
	mod := flint.MCPModule(flint.MCPConfig{Scope: f.scope}, testMCPPackage{}, spec)
	if remote != nil {
		mod = flint.MCPRemoteModule(flint.MCPConfig{Scope: f.scope}, *remote, testMCPPackage{}, spec)
	}
	modules := make([]flint.Module, 0, 6+len(extra))
	modules = append(modules,
		flint.IndependentAuth(), flint.Access(flint.AccessConfig{Headless: true}),
		flint.Dashboard(), flint.Settings(), flint.CRUD(f.registration()), mod,
	)
	f.p = flint.New(flint.Config{BasePath: "/panel", Journal: f.journal}, append(modules, extra...)...)
	return f
}

func proposalFixtureFor(t *testing.T, dsn string, driver db.Driver, remote *flint.MCPRemoteConfig) *mcpProposalFixture {
	t.Helper()
	f := proposalPanelFor(remote)
	opts := appearanceAppOptions(t, f.p, bootstrapGuardPrefix)
	opts.Migrations = f.journal.Migrations()
	if dsn != "" {
		opts.Drivers = []db.Driver{driver}
		opts.Env = opts.Env.With(map[string]string{"DATABASE_URL": dsn})
	}
	opts.Env = opts.Env.With(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"})
	f.app = laraveltest.New(t, opts)
	return f.bootstrapProposal(t, remote)
}

func (f *mcpProposalFixture) bootstrapProposal(t *testing.T, remote *flint.MCPRemoteConfig) *mcpProposalFixture {
	t.Helper()
	f.app.Command("migrate --force").AssertSuccessful()
	if err := schema.Create(f.app.Context(), "history_products", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("revision")
		table.BigInteger("price")
		table.String("name").Unique()
		table.String("secret")
		table.String("team")
	}); err != nil {
		t.Fatal(err)
	}
	f.owner = bootstrapAdmin(t, f.app, recoveryEmail)
	f.member = bootstrapAdmin(t, f.app, mcpStaffEmail)
	startInvitationTestAccess(t, f.app.Context(), f.p)
	f.change(t, flint.AccessChange{Operation: flint.AccessAddMember, Principal: f.member})
	f.permissions(t, flint.MCPUse, flint.MCPPropose)
	f.change(t, flint.AccessChange{Operation: flint.AccessAssignRole, Assignment: flint.AccessAssignment{
		Principal: f.member, RoleID: "mcp",
	}})
	f.change(t, flint.AccessChange{Operation: flint.AccessCreateRole, Role: flint.AccessRole{
		ID: "editor", Name: "Editor", Permissions: []string{
			flint.ResourcePermission(exportKey, resource.List), flint.ResourcePermission(exportKey, resource.Create),
			flint.ResourcePermission(exportKey, resource.Update),
		},
	}})
	f.change(t, flint.AccessChange{Operation: flint.AccessAssignRole, Assignment: flint.AccessAssignment{
		Principal: f.member, RoleID: "editor", Scope: flint.ScopeRef{Kind: "team", ID: "north"},
	}})
	f.cookie = signInForInvitation(t, f.app.Client.WithoutRedirects(), mcpStaffEmail, mcpPassword)
	f.second = signInForInvitation(t, f.app.Client.WithoutRedirects(), mcpStaffEmail, mcpPassword)
	if remote != nil {
		f.permissions(t, flint.MCPUse, flint.MCPRemote, flint.MCPPropose)
	}
	if remote == nil || remote.Stdio && remote.StdioReadOnly == nil {
		f.key, f.reader = f.issueProposals(t)
	}
	return f
}

func (f *mcpProposalFixture) issueProposals(t *testing.T) (issuedMCPKey, *flint.MCPReader) {
	t.Helper()
	body := `{"name":"Proposal client","resources":["reports"],"current":"` + mcpPassword +
		`","proposeCreate":["reports"],"proposeUpdate":["reports"]}`
	r := f.post(t, f.cookie, mcpPath, body).AssertOK()
	var key issuedMCPKey
	if err := json.Unmarshal([]byte(r.Body), &key); err != nil {
		t.Fatal(err)
	}
	reader, err := ext.MCP(f.p).Open(f.app.Context(), key.Token)
	if err != nil {
		t.Fatal(err)
	}
	if create, update := reader.ProposalTools(); !create || !update {
		t.Fatal("proposal tools unavailable")
	}
	return key, reader
}

type mcpCard struct {
	ID        string    `json:"id"`
	Status    string    `json:"status"`
	Proof     string    `json:"proof"`
	ApplyURL  string    `json:"applyUrl"`
	RejectURL string    `json:"rejectUrl"`
	ExpiresAt time.Time `json:"expiresAt"`
	CreatedAt time.Time `json:"createdAt"`
}

func (f *mcpProposalFixture) get(t *testing.T, cookie *http.Cookie, proposal flint.MCPProposal) *webtest.Response {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, recoveryOrigin+proposal.ReviewPath, nil)
	req.AddCookie(cookie)
	req.Header.Set("Accept", "application/json")
	return f.app.Client.WithoutRedirects().Do(req)
}

func (f *mcpProposalFixture) card(t *testing.T, cookie *http.Cookie, proposal flint.MCPProposal, status string) mcpCard {
	t.Helper()
	resp := f.get(t, cookie, proposal).AssertOK()
	var card mcpCard
	if err := json.Unmarshal([]byte(resp.Body), &card); err != nil || card.Status != status ||
		card.ExpiresAt.Sub(card.CreatedAt) != 15*time.Minute || !strings.Contains(resp.Header.Get("Cache-Control"), "no-store") {
		t.Fatal("invalid review card", err, card.Status)
	}
	if status == "pending" {
		if card.Proof == "" || card.ApplyURL != proposal.ReviewPath+"/apply" || card.RejectURL != proposal.ReviewPath+"/reject" {
			t.Fatal("missing decision controls")
		}
	} else if card.Proof+card.ApplyURL+card.RejectURL != "" {
		t.Fatal("closed proposal still offers a decision")
	}
	return card
}

func (c mcpCard) decision() string { return `{"proof":"` + c.Proof + `"}` }

func (f *mcpProposalFixture) status(t *testing.T, proposal flint.MCPProposal, want string) {
	t.Helper()
	got, err := f.reader.ProposalStatus(f.app.Context(), proposal.ProposalID)
	if err != nil || got.ProposalID != proposal.ProposalID || got.Status != want {
		t.Fatal(got, err)
	}
}

func (f *mcpProposalFixture) check(t *testing.T, price, revision int64, events int) {
	t.Helper()
	f.checkSource(t, price, revision, events, audit.Panel)
}

func (f *mcpProposalFixture) checkSource(t *testing.T, price, revision int64, events int, source string) {
	t.Helper()
	ctx := f.app.Context()
	rows, err := model.Query[historyProduct]().Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if events == 0 {
		if len(rows) != 0 {
			t.Fatal("wrote before confirmation")
		}
	} else if len(rows) != 1 || rows[0].Price != price || rows[0].Revision != revision || rows[0].Team != "north" {
		t.Fatalf("unexpected products %+v", rows)
	}
	page, err := f.journal.List(ctx, audit.Filter{Snapshots: true})
	if err != nil || len(page.Entries) != events {
		t.Fatalf("history count %d, expected %d: %v", len(page.Entries), events, err)
	}
	for _, event := range page.Entries {
		if event.Actor.Subject != f.member.Subject || event.Metadata["proposal_id"] == nil || event.Source != source {
			t.Fatal("missing operation attribution", event.Source, source)
		}
	}
}

func (f *mcpProposalFixture) update(t *testing.T, id, request, price string) flint.MCPProposal {
	t.Helper()
	p, err := f.reader.ProposeUpdate(f.app.Context(), exportKey, id, map[string]any{"price": price}, request)
	if err != nil || p.Status != "pending" || p.ProposalID == "" {
		t.Fatal(p, err)
	}
	return p
}

func TestMCPProposals(t *testing.T) {
	for _, tc := range []struct {
		name, env string
		driver    db.Driver
	}{
		{"sqlite", "", nil},
		{"postgres", "FLINT_TEST_MCP_PROPOSALS_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_MCP_PROPOSALS_MYSQL_URL", mysql.Driver},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dsn := os.Getenv(tc.env)
			if tc.env != "" && dsn == "" {
				t.Skip("provide an isolated database: " + tc.env)
			}
			f := newMCPProposalFixture(t, dsn, tc.driver)
			id := f.checkCreate(t)
			f.checkUpdate(t, id)
			f.checkConflicts(t, id)
			if tc.env != "" {
				f.checkLockDeadline(t, id)
			}
			f.checkWithdrawal(t, id)
		})
	}
}

func (f *mcpProposalFixture) checkCreate(t *testing.T) string {
	t.Helper()
	ctx := f.app.Context()
	values := map[string]any{"name": "Exclusive item", "price": "149900", "team": "south"}
	if _, err := f.reader.ProposeCreate(ctx, exportKey, values, "new"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal(err)
	}
	values["team"] = "north"
	p, err := f.reader.ProposeCreate(ctx, exportKey, values, "new")
	if err != nil || p.Status != "pending" || p.ReviewPath != "/panel/mcp/proposals/"+p.ProposalID || len(p.Changes) != 3 {
		t.Fatal("prepare create", p, err)
	}
	duplicate, err := f.reader.ProposeCreate(ctx, exportKey, values, "new")
	if err != nil || duplicate.ProposalID != p.ProposalID {
		t.Fatal("duplicate create", duplicate, err)
	}
	_, err = f.reader.ProposeUpdate(ctx, exportKey, "1", map[string]any{"price": "1"}, "new")
	if !errors.Is(err, flint.ErrMCPConflict) {
		t.Fatal("request id reused across operations", err)
	}
	stored, err := db.Table("guard_mcp_proposals").First[struct{ Payload string }](ctx)
	if err != nil || strings.Contains(stored.Payload, "Exclusive item") {
		t.Fatal("unencrypted proposal", err)
	}
	f.status(t, p, "pending")
	first := f.card(t, f.cookie, p, "pending")
	f.upgradeKeyProposal(t, p, values)
	second := f.card(t, f.second, p, "pending")
	f.post(t, f.second, first.ApplyURL, first.decision()).AssertStatus(403)
	f.post(t, f.cookie, first.ApplyURL, `{"proof":"`+first.Proof+`","values":{}}`).AssertStatus(400)
	f.check(t, 0, 0, 0)
	f.confirmTogether(t, first, second)
	f.status(t, p, "applied")
	f.post(t, f.cookie, first.ApplyURL, first.decision()).AssertOK()
	f.post(t, f.cookie, first.RejectURL, first.decision()).AssertStatus(409)
	again, err := f.reader.ProposeCreate(ctx, exportKey, values, "new")
	if err != nil || again.Status != "applied" || again.ProposalID != p.ProposalID {
		t.Fatal(again, err)
	}
	id := f.card(t, f.cookie, p, "applied").ID
	if _, err = strconv.ParseInt(id, 10, 64); err != nil {
		t.Fatal("missing created ID", err)
	}
	conflict, err := f.reader.ProposeCreate(ctx, exportKey, values, "duplicate-name")
	if err != nil {
		t.Fatal(err)
	}
	card := f.card(t, f.cookie, conflict, "pending")
	f.post(t, f.cookie, card.ApplyURL, card.decision()).AssertStatus(409)
	f.check(t, 149900, 1, 1)
	return id
}

// Recreate the pre-upgrade schema with a live, encrypted row and an open
// browser card. The caller will submit that original proof after migration.
func (f *mcpProposalFixture) upgradeKeyProposal(t *testing.T, p flint.MCPProposal, values map[string]any) {
	t.Helper()
	ctx := panelstore.WithPrefix(f.app.Context(), bootstrapGuardPrefix)
	const table = "guard_mcp_proposals"
	if err := schema.Alter(ctx, table, func(b *schema.Blueprint) {
		b.DropIndex("guard_mcp_source_time_idx")
	}); err != nil {
		t.Fatal(err)
	}
	for _, column := range []string{"source_kind", "source_id"} {
		if err := schema.Alter(ctx, table, func(b *schema.Blueprint) { b.DropColumn(column) }); err != nil {
			t.Fatal(err)
		}
	}
	mod := flint.MCPModule(flint.MCPConfig{}, testMCPPackage{}, flint.MCPResource{ProposeUpdate: []string{"price"}})
	migration := mod.Migrations[len(mod.Migrations)-1]
	for range 2 {
		if err := migration.Run(ctx); err != nil {
			t.Fatal(err)
		}
	}
	same, err := f.reader.ProposeCreate(ctx, exportKey, values, "new")
	if err != nil || same.ProposalID != p.ProposalID {
		t.Fatal("lost pre-upgrade proposal", err)
	}
	f.status(t, p, "pending")
}

func (f *mcpProposalFixture) confirmTogether(t *testing.T, first, second mcpCard) {
	t.Helper()
	requests := []*http.Request{
		f.request(t, f.cookie, first.ApplyURL, first.decision()),
		f.request(t, f.second, second.ApplyURL, second.decision()),
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make(chan *webtest.Response, len(requests))
	for _, req := range requests {
		client := f.app.Client.WithoutRedirects()
		wg.Go(func() { <-start; results <- client.Do(req) })
	}
	close(start)
	wg.Wait()
	close(results)
	for result := range results {
		result.AssertOK()
	}
}

func (f *mcpProposalFixture) checkUpdate(t *testing.T, id string) {
	t.Helper()
	p := f.update(t, id, "price", "129900")
	if len(p.Changes) != 1 || p.Changes[0].Before != "149900" || p.Changes[0].After != "129900" {
		t.Fatal("unexpected diff", p)
	}
	card := f.card(t, f.cookie, p, "pending")
	f.rewrite = true
	f.post(t, f.cookie, card.ApplyURL, card.decision()).AssertStatus(503)
	f.rewrite = false
	f.check(t, 149900, 1, 1)
	f.status(t, p, "pending")
	f.post(t, f.cookie, card.ApplyURL, card.decision()).AssertOK()
	f.post(t, f.cookie, card.ApplyURL, card.decision()).AssertOK()
	f.status(t, p, "applied")
	for range 2 {
		noop, err := f.reader.ProposeUpdate(f.app.Context(), exportKey, id, map[string]any{"price": "129900"}, "unchanged")
		if err != nil || noop.Status != "unchanged" || noop.ProposalID != "" {
			t.Fatal(noop, err)
		}
	}
	rejected := f.update(t, id, "rejected", "100")
	review := f.card(t, f.cookie, rejected, "pending")
	f.post(t, f.cookie, review.RejectURL, review.decision()).AssertOK()
	f.post(t, f.cookie, review.ApplyURL, review.decision()).AssertStatus(409)
	f.status(t, rejected, "rejected")
	f.check(t, 129900, 2, 2)
}

func (f *mcpProposalFixture) checkConflicts(t *testing.T, id string) {
	t.Helper()
	for i, changes := range []db.Values{{"revision": int64(3)}, {"price": int64(129901)}} {
		p := f.update(t, id, "stale"+strconv.Itoa(i), "50")
		review := f.card(t, f.cookie, p, "pending")
		if _, err := db.Table("history_products").WhereEq("id", id).Update(f.app.Context(), changes); err != nil {
			t.Fatal(err)
		}
		f.post(t, f.cookie, review.ApplyURL, review.decision()).AssertStatus(409)
		f.status(t, p, "stale")
	}
	p := f.update(t, id, "deadline", "42")
	card := f.card(t, f.cookie, p, "pending")
	f.expireDuringValidation = true
	f.post(t, f.cookie, card.ApplyURL, card.decision()).AssertStatus(409)
	f.expireDuringValidation = false
	f.status(t, p, "expired")
	f.check(t, 129901, 3, 2)
}

func (f *mcpProposalFixture) checkWithdrawal(t *testing.T, id string) {
	t.Helper()
	p := f.update(t, id, "withdraw", "9900")
	card := f.card(t, f.cookie, p, "pending")
	owner := signInForInvitation(t, f.app.Client.WithoutRedirects(), recoveryEmail, mcpPassword)
	f.get(t, owner, p).AssertStatus(404)
	f.post(t, owner, card.ApplyURL, card.decision()).AssertStatus(404)
	_, other := f.issueProposals(t)
	if _, err := other.ProposalStatus(f.app.Context(), p.ProposalID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatal(err)
	}
	f.scope.current = "south"
	f.get(t, f.cookie, p).AssertStatus(404)
	f.post(t, f.cookie, card.ApplyURL, card.decision()).AssertStatus(404)
	f.scope.current = "north"
	f.permissions(t, flint.MCPUse)
	f.post(t, f.cookie, card.ApplyURL, card.decision()).AssertStatus(403)
	if _, err := f.reader.ProposalStatus(f.app.Context(), p.ProposalID); err == nil {
		t.Fatal("lost grant still reveals status")
	}
	f.permissions(t, flint.MCPUse, flint.MCPPropose)
	f.post(t, f.cookie, f.key.Key.RevokeURL, "{}").AssertOK()
	f.post(t, f.cookie, card.ApplyURL, card.decision()).AssertStatus(404)
	if _, err := f.reader.ProposalStatus(f.app.Context(), p.ProposalID); !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatal(err)
	}
	// Preserve a fully formed browser request, including this session's CSRF
	// token and review proof, before the member loses access to the panel.
	f.reader = other
	p = f.update(t, id, "removed", "8800")
	card = f.card(t, f.cookie, p, "pending")
	req := f.request(t, f.cookie, card.ApplyURL, card.decision())
	f.change(t, flint.AccessChange{Operation: flint.AccessRemoveMember, Principal: f.member})
	f.app.Client.WithoutRedirects().Do(req).AssertStatus(http.StatusForbidden)
	if _, err := other.ProposalStatus(f.app.Context(), p.ProposalID); err == nil {
		t.Fatal("removed member retained proposal access")
	}
	f.check(t, 129901, 3, 2)
}

// PostgreSQL and MySQL can hold the product independently of the confirmation
// transaction's panel locks. SQLite serializes writers at database level.
func (f *mcpProposalFixture) checkLockDeadline(t *testing.T, id string) {
	t.Helper()
	p := f.update(t, id, "lock-deadline", "55")
	card := f.card(t, f.cookie, p, "pending")
	req := f.request(t, f.cookie, card.ApplyURL, card.decision())
	client := f.app.Client.WithoutRedirects()
	lockingRead := make(chan struct{})
	var reads int
	f.beforeScopedRead = func() {
		// The transaction reviews the visible product once, then resolves
		// its scope for the locking read after the initial deadline check.
		reads++
		if reads == 2 {
			close(lockingRead)
		}
	}
	response := make(chan *webtest.Response, 1)
	err := db.Transaction(f.app.Context(), func(tx context.Context) error {
		if _, err := model.Query[historyProduct]().WhereEq("id", id).LockForUpdate().First(tx); err != nil {
			return err
		}
		go func() { response <- client.Do(req) }()
		select {
		case <-lockingRead:
			f.app.TravelTo(card.ExpiresAt)
			return nil
		case <-response:
			return errors.New("confirmation finished before locking the product")
		case <-time.After(10 * time.Second):
			return errors.New("confirmation did not reach the product lock")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	(<-response).AssertStatus(http.StatusConflict)
	f.beforeScopedRead = nil
	f.status(t, p, "expired")
	f.check(t, 129901, 3, 2)
}

func TestProposalRejectsOversizedDiffBeforeCommit(t *testing.T) {
	f := newMCPProposalFixture(t, "", nil)
	ctx := f.app.Context()
	for i, original := range []string{strings.Repeat("v", 150<<10), strings.Repeat(`\`, 50<<10)} {
		id := strconv.Itoa(i + 1)
		err := db.Table("history_products").Insert(ctx, db.Values{
			"id": id, "name": original, "team": "north", "price": 1, "revision": 1, "secret": "",
		})
		if err != nil {
			t.Fatal(err)
		}
		request := "short-" + id
		args := map[string]any{"name": "short"}
		_, err = f.reader.ProposeUpdate(ctx, exportKey, id, args, request)
		if !errors.Is(err, mcpwire.ErrResultTooLarge) {
			t.Fatal("expected an oversized proposal error", err)
		}
		count, e := db.Table("guard_mcp_proposals").Count(ctx)
		if e != nil || count != i {
			t.Fatal("oversize rejection retained a proposal", count, e)
		}
		if _, err = db.Table("history_products").WhereEq("id", id).Update(ctx, db.Values{"name": "before-" + id}); err != nil {
			t.Fatal(err)
		}
		p, err := f.reader.ProposeUpdate(ctx, exportKey, id, args, request)
		if err != nil || p.Status != "pending" || p.Changes[0].Before != "before-"+id {
			t.Fatal("a failed proposal must not consume its request id", err)
		}
	}
}
