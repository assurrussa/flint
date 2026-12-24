package mcp

import (
	"context"
	"slices"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

// A narrowed grant is a complete input contract in its own right. Recompile
// against the original bindings so mandatory inputs and normal validation
// remain enforced at preview, review and application.
func (call *mcpCall) writer(key string, op resource.Operation) (laravelmodel.ProposalPlan, error) {
	s := call.service
	if op != resource.Create {
		return s.proposals[key], nil
	}
	spec := s.spec(key)
	fields := call.grant.issued(key).ProposeCreate
	if len(fields) == 0 || !subset(fields, spec.ProposeCreate) {
		return nil, resource.ErrForbidden
	}
	if slices.Equal(fields, spec.ProposeCreate) {
		return s.proposals[key], nil
	}
	spec.ProposeCreate = fields
	if host, ok := s.sections[key]; ok {
		if !subset(host.RequiredCreate, fields) {
			return nil, resource.ErrForbidden
		}
		return &sectionWriter{sectionPlan{host, spec}}, nil
	}
	plan, err := laravelmodel.CompileProposals(s.models[key], spec, s.models, s.specs)
	if err != nil {
		return nil, resource.ErrForbidden
	}
	return plan, nil
}

func (call *mcpCall) directCreateFields(ctx context.Context, key string, fields []Field) []string {
	if len(fields) == 0 || call.remote != nil && !call.remote.write ||
		call.service.host.CheckBoundPermission(ctx, MCPWrite, true) != nil {
		return nil
	}
	issued := call.grant.issued(key)
	return intersectFields(intersectFields(call.service.spec(key).DirectCreate, issued.DirectCreate), readFieldKeys(fields))
}

func (call *mcpCall) createCommandTool(ctx context.Context) bool {
	for _, spec := range call.grant.Resources {
		if len(spec.DirectCreate) > 0 &&
			len(call.directCreateFields(ctx, spec.Key, call.fields(ctx, spec.Key, resource.Create))) > 0 {
			return true
		}
	}
	return false
}

// CreateCommandTool reports whether the separate create command is available.
func (reader *Reader) CreateCommandTool() bool { return reader.createCommands }

// Create requests an explicitly authorized insert. A mixed grant needs a
// single approval. ProposeCreate always requires approval, even on this key.
func (reader *Reader) Create(ctx context.Context, key, requestID string, values map[string]any) (Proposal, error) {
	if !reader.createCommands {
		return Proposal{}, resource.ErrForbidden
	}
	return reader.propose(ctx, mcpInput{key: key, op: resource.Create, values: values, requestID: requestID, createCommand: true})
}
