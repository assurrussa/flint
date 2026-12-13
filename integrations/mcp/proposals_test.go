//nolint:testpackage // Check the unexported SDK adapter independently of panel storage.
package flintmcp

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/mcpwire"
	"github.com/assurrussa/flint/resource"
)

func (p *probe) ProposalTools() (create, update bool) { return p.create, p.update }

func (p *probe) ProposeCreate(_ context.Context, key string, values map[string]any, requestID string) (flint.MCPProposal, error) {
	p.calls.Add(1)
	if key != "products" || requestID != privateValue || !maps.Equal(values, map[string]any{"active": false, "name": "Mat"}) {
		return flint.MCPProposal{}, resource.ErrInvalidQuery
	}
	return pending("create"), nil
}

func (p *probe) ProposeUpdate(
	_ context.Context, key, id string, values map[string]any, requestID string,
) (flint.MCPProposal, error) {
	p.calls.Add(1)
	if id == "oversized" {
		return flint.MCPProposal{}, errors.Join(mcpwire.ErrResultTooLarge, errors.New(privateValue))
	}
	if key != "products" || id != "17" || requestID != privateValue || values["price"] != "9007199254740993" {
		return flint.MCPProposal{}, resource.ErrInvalidQuery
	}
	return pending("update"), nil
}

func pending(operation string) flint.MCPProposal {
	expiration := time.Now().UTC().Add(15 * time.Minute)
	return flint.MCPProposal{
		Operation: operation, ProposalID: "p_one", Status: "pending", ReviewPath: "/panel/mcp/proposals/p_one",
		ExpiresAt: &expiration, Changes: []flint.MCPProposalChange{{Field: "active", After: false}},
	}
}

func (p *probe) ProposalStatus(_ context.Context, id string) (flint.MCPProposalStatus, error) {
	p.calls.Add(1)
	switch id {
	case "conflict":
		return flint.MCPProposalStatus{}, errors.Join(flint.ErrMCPConflict, errors.New(privateValue))
	case "limited":
		return flint.MCPProposalStatus{}, errors.Join(flint.ErrMCPLimited, errors.New(privateValue))
	}
	return flint.MCPProposalStatus{ProposalID: id, Status: "applied"}, nil
}

func TestProposalDiscovery(t *testing.T) {
	for _, p := range []*probe{{}, {create: true}, {update: true}, {create: true, update: true}} {
		client, _ := connect(t.Context(), t, p)
		tools, err := client.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		schemas, err := json.Marshal(tools.Tools)
		if err != nil || strings.Contains(string(schemas), "reviewUrl") {
			t.Fatal("stdio advertised an HTTP review URL", err)
		}
		want := map[string]bool{catalogTool: true, listTool: true, readTool: true}
		if p.create {
			want[createTool] = false
		}
		if p.update {
			want[updateTool] = false
		}
		if p.create || p.update {
			want[statusTool] = true
		}
		for _, tool := range tools.Tools {
			readOnly, ok := want[tool.Name]
			if !ok || tool.Annotations == nil || tool.Annotations.ReadOnlyHint != readOnly {
				t.Fatalf("unexpected tool or access hint: %s", tool.Name)
			}
			delete(want, tool.Name)
		}
		if len(want) != 0 {
			t.Fatalf("missing tools: %v", want)
		}
	}
}

func TestProposalTools(t *testing.T) {
	p := &probe{create: true, update: true}
	client, logs := connect(t.Context(), t, p)
	const prefix = `{"resource":"products","requestId":"DO-NOT-DISCLOSE",`
	for _, tc := range []struct{ name, args string }{
		{createTool, prefix + `"id":"17","values":{"name":"Mat"}}`},
		{createTool, prefix + `"values":{}}`},
		{createTool, prefix + `"values":{"name":null}}`},
		{createTool, prefix + `"values":{"seller":{"id":"17"}}}`},
		{createTool, prefix + `"values":{"seller":["17"]}}`},
		{updateTool, prefix + `"values":{"price":"10"}}`},
		{updateTool, prefix + `"id":"17","values":{"price":10}}`},
		{updateTool, prefix + `"id":"18","id":"17","values":{"price":"10"}}`},
		{updateTool, prefix + `"id":"17","values":{"price":"50","pr\u0069ce":"10"}}`},
		{updateTool, prefix + `"id":"17","values":{"price":"10"},"actor":"other"}`},
		{updateTool, prefix + `"id":"17","values":{"price":"10"},"revision":"1"}`},
		{updateTool, prefix + `"id":"17","values":{"price":"10"},"confirm":true}`},
		{updateTool, `{"id":"17","resource":"products","values":{"price":"10"}}`},
		{statusTool, `{"proposalId":"p_one","actor":"DO-NOT-DISCLOSE"}`},
		{statusTool, `{"proposalId":""}`},
		{"flint_apply_proposal", `{"proposalId":"p_one"}`},
	} {
		assertError(t, invoke(t, client, tc.name, tc.args), "invalid_request")
	}
	if p.calls.Load() != 0 {
		t.Fatal("invalid proposal reached the panel")
	}
	for _, tc := range []struct{ name, args, want string }{
		{createTool, prefix + `"values":{"name":"Mat","active":false}}`, `"operation":"create"`},
		{updateTool, prefix + `"id":"17","values":{"price":"9007199254740993"}}`, `"operation":"update"`},
		{statusTool, `{"proposalId":"p_one"}`, `{"proposalId":"p_one","status":"applied"}`},
	} {
		got := invoke(t, client, tc.name, tc.args)
		data, err := json.Marshal(got.StructuredContent)
		block, ok := got.Content[0].(*mcp.TextContent)
		if err != nil || got.IsError || !ok || string(data) != block.Text || !strings.Contains(block.Text, tc.want) {
			t.Fatalf("%s returned inconsistent data", tc.name)
		}
	}
	large := prefix + `"id":"oversized","values":{"price":"10"}}`
	assertError(t, invoke(t, client, updateTool, large), "result_too_large")
	assertError(t, invoke(t, client, statusTool, `{"proposalId":"conflict"}`), "conflict")
	assertError(t, invoke(t, client, statusTool, `{"proposalId":"limited"}`), "rate_limited")
	if strings.Contains(logs.String(), privateValue) {
		t.Fatal("proposal data appeared in diagnostics")
	}
}
