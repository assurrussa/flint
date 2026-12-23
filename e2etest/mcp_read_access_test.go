package e2etest_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/resource"
)

func TestMCPStdioRechecksPolicyAfterRead(t *testing.T) {
	t.Parallel()
	f, _ := mcpSetup(t, "", nil)
	ctx := f.app.Context()
	reader, err := ext.MCP(f.p).Open(ctx, f.issue(t).Token)
	if err != nil {
		t.Fatal(err)
	}
	for _, list := range []bool{true, false} {
		f.scope.listErr = nil
		f.scope.beforeRow = func() { f.scope.listErr = resource.ErrForbidden }
		if list {
			page, e := reader.List(ctx, exportKey, resource.Query{})
			if !errors.Is(e, resource.ErrForbidden) || len(page.Items) != 0 {
				t.Fatalf("released list after policy denial: %v, %v", page, e)
			}
		} else {
			row, e := reader.Read(ctx, exportKey, "1")
			if !errors.Is(e, resource.ErrForbidden) || row != nil {
				t.Fatalf("released row after policy denial: %v, %v", row, e)
			}
		}
	}
}

func TestMCPStdioRechecksCustomSection(t *testing.T) {
	t.Parallel()
	var denied bool
	data := map[string]any{"title": "Private"}
	section := mcp.Section{
		Title: "Custom",
		Authorize: func(context.Context, resource.Operation) error {
			if denied {
				return resource.ErrForbidden
			}
			return nil
		},
		Read: func(context.Context, string) (mcp.SectionRecord, error) {
			denied = true
			return mcp.SectionRecord{ID: "1", Values: data}, nil
		},
		List: func(context.Context, resource.Query) (mcp.Page, error) {
			denied = true
			return mcp.Page{Items: []map[string]any{data}}, nil
		},
	}
	f, _ := setupMCPFixture(t, "", nil, &mcpPartition{current: "north", section: &section})
	body := `{"name":"Section","resources":["custom"],"current":"` + mcpPassword + `"}`
	res := f.post(t, f.cookie, mcpPath, body).AssertOK()
	var key issuedMCPKey
	if err := json.Unmarshal([]byte(res.Body), &key); err != nil {
		t.Fatal(err)
	}
	ctx := f.app.Context()
	reader, err := ext.MCP(f.p).Open(ctx, key.Token)
	if err != nil {
		t.Fatal(err)
	}
	if row, e := reader.Read(ctx, "custom", "1"); !denied || !errors.Is(e, resource.ErrForbidden) || row != nil {
		t.Fatal("lost section access", row, e)
	}
	denied = false
	page, err := reader.List(ctx, "custom", resource.Query{})
	if !denied || !errors.Is(err, resource.ErrForbidden) || len(page.Items) > 0 {
		t.Fatal("lost section access", page, err)
	}
}

func (f mcpFixture) reportAssistant(t *testing.T) (context.Context, mcp.AgentOperations) {
	t.Helper()
	f.permissions(t, mcp.Use, "reports.related", "ai.use")
	ctx := flint.WithPrincipal(f.app.Context(), f.member)
	ops, err := ext.MCP(f.p).AgentOperations(ctx, mcp.Resource{
		Key: exportKey, List: []string{"id", "name"}, Detail: []string{"id", "name"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return ctx, ops
}

func TestMCPAgentRevokedScopeWhileReading(t *testing.T) {
	t.Parallel()
	f, _ := mcpSetup(t, "", nil)
	ctx, ops := f.reportAssistant(t)
	f.change(t, access.Change{Operation: access.AssignRole, Assignment: access.Assignment{
		Principal: f.member, RoleID: "north", Scope: access.ScopeRef{Kind: "team", ID: "south"},
	}})
	north := access.Assignment{Principal: f.member, RoleID: "north", Scope: access.ScopeRef{Kind: "team", ID: "north"}}
	revoke := func() { f.change(t, access.Change{Operation: access.RevokeRole, Assignment: north}) }
	if row, e := ops.Read(ctx, exportKey, "1"); e != nil || row == nil {
		t.Fatal("missing initial grant", e)
	}
	f.scope.beforeRow = revoke
	if row, e := ops.Read(ctx, exportKey, "1"); !errors.Is(e, resource.ErrForbidden) || row != nil {
		t.Fatal("released North record after scope removal", row, e)
	}
	f.change(t, access.Change{Operation: access.AssignRole, Assignment: north})
	f.scope.beforeRow = revoke
	if page, e := ops.List(ctx, exportKey, resource.Query{}); !errors.Is(e, resource.ErrForbidden) || len(page.Items) != 0 {
		t.Fatal("released North list after scope removal", page, e)
	}
	if _, e := ops.List(ctx, exportKey, resource.Query{}); e != nil {
		t.Fatal("remaining South grant unusable", e)
	}
}

func TestMCPAgentExpiredScopeWhileReading(t *testing.T) {
	t.Parallel()
	scope := &mcpPartition{current: "north"}
	var deadline time.Time
	scope.listPolicy = func(context.Context, access.Request, access.SnapshotView) (access.Decision, error) {
		return access.Decision{
			Mode: access.Scopes, Scopes: []access.ScopeRef{{Kind: "team", ID: "north"}},
			ObservedAt: time.Now(), ValidUntil: deadline,
		}, nil
	}
	f, _ := setupMCPFixture(t, "", nil, scope)
	ctx, ops := f.reportAssistant(t)
	deadline = time.Now().Add(60 * time.Millisecond)
	f.scope.beforeRow = func() {
		time.Sleep(time.Until(deadline))
		deadline = time.Now().Add(time.Hour)
	}
	if row, e := ops.Read(ctx, exportKey, "1"); !errors.Is(e, resource.ErrForbidden) || row != nil {
		t.Fatal("renewed grant released data after expiry", row, e)
	}
	if row, e := ops.Read(ctx, exportKey, "1"); e != nil || row == nil {
		t.Fatal("new grant should authorize a new call", e)
	}
}

func TestMCPAgentRevokedDuringFinalReview(t *testing.T) {
	t.Parallel()
	const key = "agent-reports"
	def, opts := reportDefinition(1024, nil, nil)
	def.Key, def.Title = key, "Assistant reports"
	def.Concurrency = flint.Concurrency{RevisionColumn: "revision"}
	def.Fields[1].Update = true
	opts.Export = nil
	opts.History = history.For[historyProduct]().Fields("name").TrackActions()
	var revoke func()
	opts.AuthorizeEdit = func(context.Context, historyProduct) error {
		if revoke != nil {
			revoke()
		}
		return nil
	}
	f := proposalPanelModules(nil, []flint.Module{{
		ID: "test.assistant", Permissions: []string{"ai.use"}, Resources: []flint.Registration{flint.Model(withOptions(def, opts))},
	}})
	app := appearanceAppOptions(t, f.p, bootstrapGuardPrefix)
	app.Migrations = f.journal.Migrations()
	app.Env = app.Env.With(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"})
	f.app = laraveltest.New(t, app)
	f.bootstrapProposal(t, nil)
	f.permissions(t, mcp.Use, mcp.Propose, "ai.use")
	f.change(t, access.Change{Operation: access.PutRole, Role: access.Role{
		ID: "editor", Name: "Editor", Permissions: []string{
			flint.ResourcePermission(key, resource.List), flint.ResourcePermission(key, resource.Update),
		},
	}})
	ctx := flint.WithPrincipal(f.app.Context(), f.member)
	row := db.Values{"id": 1, "name": "private", "revision": 1, "price": 1, "team": "north", "secret": "private"}
	if err := db.Table("history_products").Insert(ctx, row); err != nil {
		t.Fatal(err)
	}
	ops, err := ext.MCP(f.p).AgentOperations(ctx, mcp.Resource{
		Key: key, Detail: []string{"name"}, ProposeUpdate: []string{"name"},
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := ops.Read(ctx, key, "1")
	if err != nil {
		t.Fatal(err)
	}
	version, _ := data["_version"].(string)
	changes := []mcp.Change{{ID: "1", Version: version, Values: map[string]any{"name": "draft"}}}
	if command, e := ops.Prepare(ctx, key, changes); e != nil || len(command.Changes) != 1 {
		t.Fatal("initial review failed", e)
	}
	checks := 0
	revoke = func() {
		checks++
		// Prepare authorizes the original row, then Review resolves it again.
		if checks == 2 {
			f.permissions(t, mcp.Use, mcp.Propose)
		}
	}
	command, err := ops.Prepare(ctx, key, changes)
	if checks != 2 || !errors.Is(err, resource.ErrForbidden) || len(command.Changes) != 0 {
		t.Fatalf("released changes after revocation: checks=%d changes=%d err=%v", checks, len(command.Changes), err)
	}
}
