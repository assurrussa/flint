package mcp

import (
	"context"
	"slices"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

const MCPSummary = "mcp.summary"

type Summary = laravelmodel.ReadSummary

// SummaryTool indicates whether this connection can discover the tool. A tool
// invocation always loads a fresh decision.
func (reader *Reader) SummaryTool() bool { return reader.summary }

func (reader *Reader) summaryTool(ctx context.Context, call *mcpCall) bool {
	for _, spec := range call.grant.Resources {
		if len(spec.Summary) == 0 || !call.canSummarize(ctx, spec.Key) {
			continue
		}
		plan, err := call.plan(call.service.spec(spec.Key))
		if err != nil {
			continue
		}
		cat, err := laravelmodel.ReadCatalogFor(ctx, plan)
		if err == nil && len(cat.Summary) > 0 {
			return true
		}
	}
	return false
}

func (call *mcpCall) canSummarize(ctx context.Context, key string) bool {
	return call.service.host.CheckBoundPermission(ctx, MCPSummary, true) == nil &&
		call.service.plans[key] != nil && call.service.plans[key].Authorize(ctx) == nil
}

func (reader *Reader) Summary(ctx context.Context, key string, filters map[string]string) (Summary, error) {
	ctx, call, err := reader.begin(ctx)
	if err != nil {
		return Summary{}, err
	}
	plan, err := call.lookup(key)
	if err != nil {
		return Summary{}, err
	}
	if !call.canSummarize(ctx, key) {
		return Summary{}, resource.ErrForbidden
	}
	var out Summary
	if section, ok := plan.(*sectionPlan); ok {
		out, err = section.summarize(ctx, filters)
	} else {
		out, err = laravelmodel.Summarize(ctx, plan, filters)
	}
	if err != nil {
		return Summary{}, err
	}
	if !call.canSummarize(ctx, key) {
		return Summary{}, resource.ErrForbidden
	}
	if call.remote != nil {
		call.remote.mu.Lock()
		call.remote.summary = true
		call.remote.mu.Unlock()
	}
	if err = call.finishRead(ctx, key); err != nil {
		return Summary{}, err
	}
	return out, nil
}

func (s *Service) grantSummaries(ctx context.Context, grant *mcpGrant, selections []string, client *RemoteClient) error {
	if len(selections) == 0 {
		return nil
	}
	if err := s.host.CheckBoundPermission(ctx, MCPSummary, true); err != nil {
		return err
	}
	matched := 0
	for i, issued := range grant.Resources {
		if !slices.Contains(selections, issued.Key) {
			continue
		}
		declared := s.spec(issued.Key)
		if client != nil {
			declared = client.restrict(declared)
		}
		scoped, ok, err := s.scopedSpec(ctx, declared)
		if err != nil {
			return err
		}
		if !ok || len(scoped.Summary) == 0 {
			return resource.ErrForbidden
		}
		grant.Resources[i].Summary = scoped.Summary
		matched++
	}
	if matched != len(selections) {
		return resource.ErrForbidden
	}
	return nil
}
