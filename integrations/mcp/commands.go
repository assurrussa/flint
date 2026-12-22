package flintmcp

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	coremcp "github.com/assurrussa/flint/mcp"
)

type commandInput struct {
	Resource  string           `json:"resource"`
	RequestID string           `json:"requestId"`
	Changes   []coremcp.Change `json:"changes"`
	Queued    bool             `json:"queued,omitempty"`
}

const commandSchema = `{"type":"object","additionalProperties":false,"required":["resource","requestId","changes"],
"properties":{
 "resource":{"type":"string","minLength":1},"requestId":{"type":"string","minLength":1,"maxLength":128},
 "queued":{"type":"boolean","default":false},
 "changes":{"type":"array","minItems":1,"maxItems":1000,"items":{
  "type":"object","additionalProperties":false,"required":["id","version","values"],
  "properties":{"id":{"type":"string","minLength":1},"version":{"type":"string","minLength":1},
   "values":{"type":"object","minProperties":1,"additionalProperties":{"type":["string","boolean"]}}}
 }}
}}`

func uniqueCommandKeys(raw json.RawMessage) bool {
	var input struct {
		Changes []json.RawMessage `json:"changes"`
	}
	if !uniqueProposalKeys(raw, true) || json.Unmarshal(raw, &input) != nil || len(input.Changes) == 0 {
		return false
	}
	for _, item := range input.Changes {
		if !uniqueProposalKeys(item, true) {
			return false
		}
	}
	return true
}

func addCommandTool(s *mcp.Server, r *coremcp.Reader) {
	command := proposalTool(commandTool,
		"Update IDs using _version from flint_read_record. Direct fields may be written immediately. "+
			"If any field requires review, the entire set waits for a panel decision. "+
			"Reuse requestId only for an identical retry.", commandSchema)
	command.Annotations.DestructiveHint = new(true)
	mcp.AddTool(s, command, func(ctx context.Context, _ *mcp.CallToolRequest,
		in commandInput,
	) (*mcp.CallToolResult, coremcp.Proposal, error) {
		p, err := r.Update(ctx, in.Resource, in.RequestID, in.Changes, in.Queued)
		return result(ctx, p, len(in.Changes), err)
	})
}
