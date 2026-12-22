package flint_test

import (
	"context"
	"errors"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/resource"
)

func TestMCPAgentProjectionBoundary(t *testing.T) {
	f, _ := mcpSetup(t, "", nil)
	ctx, ops := f.reportAssistant(t)
	read := flint.MCPResource{Key: exportKey, Detail: []string{"name"}}
	for _, specs := range [][]flint.MCPResource{
		nil,
		{read, read},
		{{Key: exportKey, Detail: []string{"_version"}}},
		{{Key: exportKey, Detail: []string{"name"}, ProposeCreate: []string{"name"}}},
		{{Key: exportKey, Detail: []string{"name"}, ProposeUpdate: []string{"name"}}}, // no audit journal
		{{Key: exportKey, Detail: []string{"not_a_field"}}},
	} {
		if bound, err := ext.MCP(f.p).AgentOperations(ctx, specs...); err == nil || bound != nil {
			t.Fatalf("invalid projection accepted: %+v", specs)
		}
	}
	if bound, err := ext.MCP(f.p).AgentOperations(f.app.Context(), read); err == nil || bound != nil {
		t.Fatal("anonymous access")
	}
	_, err := ext.MCP(f.p).AgentSection(ctx, "posts", "_version", "posts.view", flint.MCPSection{})
	if !errors.Is(err, resource.ErrInvalidQuery) {
		t.Fatal("opaque version accepted as a section field", err)
	}
	if _, err := ext.MCP(f.p).AgentSection(ctx, "posts", "title", "posts.view", flint.MCPSection{}); err == nil {
		t.Fatal("section without read or policy")
	}
	denied := func(c context.Context, key string) {
		t.Helper()
		if page, err := ops.List(c, key, resource.Query{}); !errors.Is(err, resource.ErrForbidden) || len(page.Items) > 0 {
			t.Fatal("unauthorized list", err)
		}
		if row, err := ops.Read(c, key, "1"); !errors.Is(err, resource.ErrForbidden) || row != nil {
			t.Fatal("unauthorized record", err)
		}
	}
	denied(ctx, "private-reports")
	denied(flint.WithPrincipal(f.app.Context(), f.owner), exportKey)
	f.scope.listErr = resource.ErrForbidden
	denied(ctx, exportKey)
	f.scope.listErr = nil
	f.permissions(t, flint.MCPUse, "reports.related")
	denied(ctx, exportKey)
	if bound, err := ext.MCP(f.p).AgentOperations(ctx, read); err == nil || bound != nil {
		t.Fatal("new assistant opened after revocation")
	}
}

func TestMCPAgentBatchConfirmation(t *testing.T) {
	f := proposalPanelModules(nil, []flint.Module{{ID: "test.assistant", Permissions: []string{"ai.use"}}})
	app := appearanceAppOptions(t, f.p, bootstrapGuardPrefix)
	app.Migrations = f.journal.Migrations()
	app.Env = app.Env.With(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"})
	f.app = laraveltest.New(t, app)
	f.bootstrapProposal(t, nil)
	f.permissions(t, flint.MCPUse, flint.MCPPropose, "ai.use")
	ctx := flint.WithPrincipal(f.app.Context(), f.member)
	ops, err := ext.MCP(f.p).AgentOperations(ctx, flint.MCPResource{
		Key: exportKey, Detail: []string{"name"}, ProposeUpdate: []string{"name"},
	})
	if err != nil {
		t.Fatal(err)
	}
	changes := make([]flint.MCPChange, 0, 2)
	for _, id := range []string{"1", "2"} {
		if err = db.Table("history_products").Insert(ctx, db.Values{
			"id": id, "name": "initial" + id, "revision": 1, "price": 1, "team": "north", "secret": "hidden",
		}); err != nil {
			t.Fatal(err)
		}
		row, e := ops.Read(ctx, exportKey, id)
		version, ok := row["_version"].(string)
		if e != nil || !ok || version == "" || len(row) != 2 {
			t.Fatal("unexpected projection", e)
		}
		changes = append(changes, flint.MCPChange{ID: id, Version: version, Values: map[string]any{"name": "draft" + id}})
	}
	checkAgentBatch(t, ctx, ops, changes)
	command, err := ops.Prepare(ctx, exportKey, changes)
	if err != nil || len(command.Changes) != 2 || command.Changes[0].Field != "1.name" || command.Changes[1].Field != "2.name" {
		t.Fatal("missing per-record confirmation", err)
	}
	if err = ops.Apply(ctx, flint.AgentCommand{Changes: command.Changes}); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal("applied client-supplied confirmation", err)
	}
	other := flint.WithPrincipal(f.app.Context(), f.owner)
	if err = ops.Apply(other, command); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal("another actor applied the command", err)
	}
	f.permissions(t, flint.MCPUse, flint.MCPPropose)
	if err = ops.Apply(ctx, command); err == nil {
		t.Fatal("applied after revocation")
	}
	for _, change := range changes {
		f.app.AssertDatabaseHas("history_products", db.Values{"id": change.ID, "name": "initial" + change.ID, "revision": 1})
	}
}

func checkAgentBatch(t *testing.T, ctx context.Context, ops *flint.AgentOperations, changes []flint.MCPChange) {
	t.Helper()
	first := changes[0]
	for _, invalid := range [][]flint.MCPChange{
		nil,
		{first, first},
		{{ID: first.ID, Version: "stale", Values: first.Values}},
		{first, {ID: "2", Version: changes[1].Version, Values: map[string]any{"price": 100}}},
	} {
		if command, err := ops.Prepare(ctx, exportKey, invalid); err == nil || len(command.Changes) != 0 {
			t.Fatal("invalid batch released a partial review", err)
		}
	}
}
