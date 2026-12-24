package flintmcp

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	coremcp "github.com/assurrussa/flint/mcp"
)

const (
	createTool = "flint_propose_create"
	updateTool = "flint_propose_update"
	statusTool = "flint_proposal_status"
)

type proposer interface {
	ProposalTools() (create, update bool)
	ProposeCreate(ctx context.Context, key string, values map[string]any, requestID string) (coremcp.Proposal, error)
	ProposeUpdate(ctx context.Context, key, id string, values map[string]any, requestID string) (coremcp.Proposal, error)
	ProposalStatus(ctx context.Context, proposalID string) (coremcp.ProposalStatus, error)
}

type proposalAccess struct {
	create, update bool
	listed         func()
	missingScope   func(operation, key string)
}

// Inspect the SDK's decoded tool name. An arbitrary MCP-Name header cannot
// trigger an OAuth challenge. Never dispatch a disabled operation.
func (a proposalAccess) allow(name string, raw json.RawMessage) bool {
	if !uniqueProposalKeys(raw, true) {
		return false
	}
	if a.missingScope == nil {
		return name == createTool && a.create || name == updateTool && a.update || name == statusTool && (a.create || a.update)
	}
	a.challenge(name, raw)
	return false
}

// Hidden tools have no registered SDK validator. Check their argument shape
// before asking the employee to authorize a retry. Exact keys matter here.
func (a proposalAccess) challenge(name string, raw json.RawMessage) {
	var input map[string]any
	if json.Unmarshal(raw, &input) != nil {
		return
	}
	if name == statusTool {
		if id, _ := input["proposalId"].(string); len(input) == 1 && id != "" {
			a.missingScope("status", "")
		}
		return
	}
	key, _ := input["resource"].(string)
	requestID, _ := input["requestId"].(string)
	values, _ := input["values"].(map[string]any)
	if key == "" || strings.TrimSpace(requestID) == "" || utf8.RuneCountInString(requestID) > 128 || len(values) == 0 {
		return
	}
	for _, value := range values {
		switch value.(type) {
		case string, bool:
		default:
			return
		}
	}
	id, _ := input["id"].(string)
	switch {
	case name == createTool && len(input) == 3:
		a.missingScope("create", key)
	case name == updateTool && len(input) == 4 && id != "":
		a.missingScope("update", key)
	}
}

// Keep the local result and its SDK-inferred schema independent of HTTP URLs.
type localProposal struct {
	ProposalID string                   `json:"proposalId,omitempty"`
	Operation  string                   `json:"operation"`
	Status     string                   `json:"status"`
	Changes    []coremcp.ProposalChange `json:"changes,omitempty"`
	ReviewPath string                   `json:"reviewPath,omitempty"`
	ExpiresAt  *time.Time               `json:"expiresAt,omitempty"`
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

func addProposalTools[T any](s *mcp.Server, r proposer, access proposalAccess, project func(coremcp.Proposal) T) {
	if !access.create && !access.update {
		return
	}
	if access.create {
		mcp.AddTool(s, proposalTool(createTool, "Propose one new record. Only panel approval creates it.", createSchema),
			func(ctx context.Context, _ *mcp.CallToolRequest, in proposalInput) (*mcp.CallToolResult, T, error) {
				p, err := r.ProposeCreate(ctx, in.Resource, in.Values, in.RequestID)
				return result(ctx, project(p), 1, err)
			})
	}
	if access.update {
		mcp.AddTool(s, proposalTool(updateTool, "Propose a change to one record. Only panel approval applies it.", updateSchema),
			func(ctx context.Context, _ *mcp.CallToolRequest, in proposalInput) (*mcp.CallToolResult, T, error) {
				p, err := r.ProposeUpdate(ctx, in.Resource, in.ID, in.Values, in.RequestID)
				return result(ctx, project(p), 1, err)
			})
	}
	mcp.AddTool(s, tool(statusTool, "Check a proposal submitted under this authorization."),
		func(ctx context.Context, _ *mcp.CallToolRequest, in statusInput) (*mcp.CallToolResult, coremcp.ProposalStatus, error) {
			if in.ProposalID == "" {
				return nil, coremcp.ProposalStatus{}, errInvalidRequest
			}
			status, err := r.ProposalStatus(ctx, in.ProposalID)
			return result(ctx, status, 1, err)
		})
}
