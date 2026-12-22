package flint_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func TestMCPStdioRechecksPolicyAfterRead(t *testing.T) {
	f, _ := mcpSetup(t, "", nil)
	ctx := f.app.Context()
	reader, err := f.p.OpenMCP(ctx, f.issue(t).Token)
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
	var denied bool
	data := map[string]any{"title": "Private"}
	section := flint.MCPSection{
		Title: "Custom",
		Authorize: func(context.Context, resource.Operation) error {
			if denied {
				return resource.ErrForbidden
			}
			return nil
		},
		Read: func(context.Context, string) (flint.MCPSectionRecord, error) {
			denied = true
			return flint.MCPSectionRecord{ID: "1", Values: data}, nil
		},
		List: func(context.Context, resource.Query) (flint.MCPPage, error) {
			denied = true
			return flint.MCPPage{Items: []map[string]any{data}}, nil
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
	reader, err := f.p.OpenMCP(ctx, key.Token)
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

func (f mcpFixture) reportAssistant(t *testing.T) (context.Context, *flint.AgentOperations) {
	t.Helper()
	f.permissions(t, flint.MCPUse, "reports.related", "ai.use")
	ctx := flint.WithPrincipal(f.app.Context(), f.member)
	ops, err := f.p.AgentOperations(ctx, flint.MCPResource{
		Key: exportKey, List: []string{"id", "name"}, Detail: []string{"id", "name"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return ctx, ops
}

func TestMCPAgentRevokedScopeWhileReading(t *testing.T) {
	f, _ := mcpSetup(t, "", nil)
	ctx, ops := f.reportAssistant(t)
	f.change(t, flint.AccessChange{Operation: flint.AccessAssignRole, Assignment: flint.AccessAssignment{
		Principal: f.member, RoleID: "north", Scope: flint.ScopeRef{Kind: "team", ID: "south"},
	}})
	north := flint.AccessAssignment{Principal: f.member, RoleID: "north", Scope: flint.ScopeRef{Kind: "team", ID: "north"}}
	revoke := func() { f.change(t, flint.AccessChange{Operation: flint.AccessRevokeRole, Assignment: north}) }
	if row, e := ops.Read(ctx, exportKey, "1"); e != nil || row == nil {
		t.Fatal("missing initial grant", e)
	}
	f.scope.beforeRow = revoke
	if row, e := ops.Read(ctx, exportKey, "1"); !errors.Is(e, resource.ErrForbidden) || row != nil {
		t.Fatal("released North record after scope removal", row, e)
	}
	f.change(t, flint.AccessChange{Operation: flint.AccessAssignRole, Assignment: north})
	f.scope.beforeRow = revoke
	if page, e := ops.List(ctx, exportKey, resource.Query{}); !errors.Is(e, resource.ErrForbidden) || len(page.Items) != 0 {
		t.Fatal("released North list after scope removal", page, e)
	}
	if _, e := ops.List(ctx, exportKey, resource.Query{}); e != nil {
		t.Fatal("remaining South grant unusable", e)
	}
}

func TestMCPAgentExpiredScopeWhileReading(t *testing.T) {
	scope := &mcpPartition{current: "north"}
	var deadline time.Time
	scope.listPolicy = func(context.Context, flint.AccessRequest, flint.SnapshotView) (flint.AccessDecision, error) {
		return flint.AccessDecision{
			Mode: flint.AccessScopes, Scopes: []flint.ScopeRef{{Kind: "team", ID: "north"}},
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
