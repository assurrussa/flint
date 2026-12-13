package flintmcp

import (
	"bytes"
	"context"
	"encoding/json"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/assurrussa/flint"
)

const (
	createTool = "flint_propose_create"
	updateTool = "flint_propose_update"
	statusTool = "flint_proposal_status"
)

type proposer interface {
	ProposalTools() (create, update bool)
	ProposeCreate(ctx context.Context, key string, values map[string]any, requestID string) (flint.MCPProposal, error)
	ProposeUpdate(ctx context.Context, key, id string, values map[string]any, requestID string) (flint.MCPProposal, error)
	ProposalStatus(ctx context.Context, proposalID string) (flint.MCPProposalStatus, error)
}

type proposalInput struct {
	Resource  string         `json:"resource"`
	ID        string         `json:"id,omitempty"`
	Values    map[string]any `json:"values"`
	RequestID string         `json:"requestId"`
}

type statusInput struct {
	ProposalID string `json:"proposalId"`
}

// Schema validation sees a map, where a later copy of a field can silently
// replace an earlier one. Check the two permitted object levels before that.
func uniqueProposalKeys(raw json.RawMessage, top bool) bool {
	if !utf8.Valid(raw) {
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if first, err := decoder.Token(); err != nil || first != json.Delim('{') {
		return false
	}
	seen := make(map[string]bool)
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		if err != nil || !ok || seen[key] {
			return false
		}
		seen[key] = true
		var value json.RawMessage
		if decoder.Decode(&value) != nil || top && key == "values" && !uniqueProposalKeys(value, false) {
			return false
		}
	}
	last, err := decoder.Token()
	return err == nil && last == json.Delim('}')
}

// Reject numbers before Go or a JSON client can round an identifier or amount.
// The model checks field names, scalar types and business rules per call.
const proposalProperties = `
	"resource":{"type":"string","minLength":1},
	"requestId":{"type":"string","minLength":1,"maxLength":128,
		"description":"Use the same request ID only to retry this exact proposal."},
	"values":{"type":"object","minProperties":1,"additionalProperties":{"type":["string","boolean"]},
		"description":"Use catalog fields, exact decimal strings for integers, and string IDs for related records."}
`

const createSchema = `{"type":"object","additionalProperties":false,
	"required":["resource","requestId","values"],"properties":{` + proposalProperties + `}}`

const updateSchema = `{"type":"object","additionalProperties":false,
	"required":["resource","id","requestId","values"],"properties":{
		"id":{"type":"string","minLength":1},` + proposalProperties + `}}`

func proposalTool(name, description, schema string) *mcp.Tool {
	return &mcp.Tool{
		Name: name, Description: description, InputSchema: json.RawMessage(schema),
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: new(false)},
	}
}

func addProposalTools(s *mcp.Server, r proposer) {
	create, update := r.ProposalTools()
	if !create && !update {
		return
	}
	if create {
		mcp.AddTool(s, proposalTool(createTool, "Propose one new record. Only panel approval creates it.", createSchema),
			func(ctx context.Context, _ *mcp.CallToolRequest, in proposalInput) (*mcp.CallToolResult, flint.MCPProposal, error) {
				p, err := r.ProposeCreate(ctx, in.Resource, in.Values, in.RequestID)
				return result(ctx, p, 1, err)
			})
	}
	if update {
		mcp.AddTool(s, proposalTool(updateTool, "Propose a change to one record. Only panel approval applies it.", updateSchema),
			func(ctx context.Context, _ *mcp.CallToolRequest, in proposalInput) (*mcp.CallToolResult, flint.MCPProposal, error) {
				p, err := r.ProposeUpdate(ctx, in.Resource, in.ID, in.Values, in.RequestID)
				return result(ctx, p, 1, err)
			})
	}
	mcp.AddTool(s, tool(statusTool, "Check the status of a proposal submitted with this key."),
		func(ctx context.Context, _ *mcp.CallToolRequest, in statusInput) (*mcp.CallToolResult, flint.MCPProposalStatus, error) {
			if in.ProposalID == "" {
				return nil, flint.MCPProposalStatus{}, errInvalidRequest
			}
			status, err := r.ProposalStatus(ctx, in.ProposalID)
			return result(ctx, status, 1, err)
		})
}
