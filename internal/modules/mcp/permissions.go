package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
)

func hasProposals(spec Resource) bool {
	return spec.ProposeCreate != nil || spec.ProposeUpdate != nil
}

func (s *Service) installProposals(journal bool) error {
	s.proposals = make(map[string]laravelmodel.ProposalPlan)
	for _, spec := range s.specs {
		if !hasProposals(spec) {
			continue
		}
		if !journal {
			return errors.New("flint: MCP proposals require Config.Journal")
		}
		if custom, ok := s.sections[spec.Key]; ok {
			s.proposals[spec.Key] = &sectionWriter{sectionPlan{custom, spec}}
			continue
		}
		plan, err := laravelmodel.CompileProposals(s.models[spec.Key], spec, s.models, s.specs)
		if err != nil {
			return fmt.Errorf("flint: MCP proposals for %q: %w", spec.Key, err)
		}
		s.proposals[spec.Key] = plan
	}
	return nil
}

func (s *Service) proposalPermission(ctx context.Context) error {
	if len(s.proposals) == 0 {
		return resource.ErrForbidden
	}
	for _, permission := range []string{MCPUse, MCPPropose} {
		if err := s.host.CheckBoundPermission(ctx, permission, true); err != nil {
			return err
		}
	}
	return nil
}

// A create declaration is a complete input contract. Never silently drop a
// required field or switch to a different related resource on a running key.
func (s *Service) createContract(key string) string {
	fields := s.proposals[key].Fields(resource.Create)
	targets := make(map[string]Resource)
	for _, field := range fields {
		if field.Target != "" {
			target := s.spec(field.Target)
			// The RC1 fingerprint excludes unrelated operation declarations.
			target.Summary = nil
			clearWriteSpec(&target)
			targets[field.Target] = target
		}
	}
	data, err := json.Marshal([]any{fields, targets})
	if err != nil {
		return ""
	}
	return panel.OperationHash(string(data))
}

func (s *Service) spec(key string) Resource {
	for _, spec := range s.specs {
		if spec.Key == key {
			return spec
		}
	}
	return Resource{}
}

func (s *Service) proposalOption(ctx context.Context, spec Resource) mcpOption {
	out := mcpOption{Resource: spec}
	if len(spec.Summary) != 0 && s.host.CheckBoundPermission(ctx, MCPSummary, true) != nil {
		out.Summary = nil
	}
	clearWriteSpec(&out.Resource)
	out.ProposeCreate, out.ProposeUpdate = nil, nil
	plan := s.proposals[spec.Key]
	if plan == nil || s.proposalPermission(ctx) != nil {
		return out
	}
	if len(spec.ProposeUpdate) > 0 && plan.Authorize(ctx, resource.Update) == nil {
		out.ProposeUpdate = spec.ProposeUpdate
		if len(spec.DirectUpdate) > 0 && s.host.CheckBoundPermission(ctx, MCPWrite, true) == nil {
			out.DirectUpdate = spec.DirectUpdate
		}
		if len(spec.BulkUpdate) > 0 && s.host.CheckBoundPermission(ctx, MCPBulk, true) == nil {
			out.BulkUpdate = spec.BulkUpdate
			if s.host.QueueAvailable() {
				out.QueueUpdate = spec.QueueUpdate
			}
		}
	}
	return s.createOption(ctx, spec, plan, out)
}

func (s *Service) createOption(ctx context.Context, spec Resource, plan laravelmodel.ProposalPlan, out mcpOption) mcpOption {
	if len(spec.ProposeCreate) == 0 || plan.Authorize(ctx, resource.Create) != nil {
		return out
	}
	for _, f := range plan.Fields(resource.Create) {
		if f.Target == "" || slices.Contains(out.CreateRequires, f.Target) {
			continue
		}
		if s.plans[f.Target].Authorize(ctx) != nil {
			return out
		}
		out.CreateRequires = append(out.CreateRequires, f.Target)
	}
	out.ProposeCreate = spec.ProposeCreate
	if host, ok := s.sections[spec.Key]; ok {
		out.RequiredCreate = host.RequiredCreate
	} else {
		for _, f := range s.models[spec.Key].Definition().Fields {
			if f.Required && slices.Contains(spec.ProposeCreate, f.Key) {
				out.RequiredCreate = append(out.RequiredCreate, f.Key)
			}
		}
	}
	if len(spec.DirectCreate) > 0 && s.host.CheckBoundPermission(ctx, MCPWrite, true) == nil {
		out.DirectCreate = spec.DirectCreate
	}
	return out
}

func (s *Service) grantProposals(ctx context.Context, grant *mcpGrant, form mcpIssueForm) error {
	if len(form.ProposeUpdate)+len(form.ProposeCreate) == 0 {
		return nil
	}
	if err := s.proposalPermission(ctx); err != nil {
		return err
	}
	matched := 0
	for i, spec := range grant.Resources {
		option := s.proposalOption(ctx, s.spec(spec.Key))
		if slices.Contains(form.ProposeCreate, spec.Key) {
			if len(option.ProposeCreate) == 0 {
				return resource.ErrForbidden
			}
			for _, target := range option.CreateRequires {
				if !slices.Contains(form.Resources, target) {
					return resource.ErrInvalidQuery
				}
			}
			if grant.CreateContracts == nil {
				grant.CreateContracts = make(map[string]string)
			}
			grant.CreateContracts[spec.Key] = s.createContract(spec.Key)
			grant.Resources[i].ProposeCreate = option.ProposeCreate
			matched++
		}
		if slices.Contains(form.ProposeUpdate, spec.Key) {
			if len(option.ProposeUpdate) == 0 {
				return resource.ErrForbidden
			}
			grant.Resources[i].ProposeUpdate = option.ProposeUpdate
			matched++
		}
	}
	if matched != len(form.ProposeCreate)+len(form.ProposeUpdate) {
		return resource.ErrInvalidQuery
	}
	return nil
}

func (call *mcpCall) permitted(ctx context.Context, key string, op resource.Operation) ([]string, error) {
	if call.remote != nil && !call.remote.propose {
		return nil, resource.ErrForbidden
	}
	return call.eligible(ctx, key, op)
}

func (call *mcpCall) eligible(ctx context.Context, key string, op resource.Operation) ([]string, error) {
	s := call.service
	issued := call.grant.issued(key)
	plan := s.proposals[key]
	if issued.Key == "" || plan == nil {
		return nil, resource.ErrNotFound
	}
	if err := s.proposalPermission(ctx); err != nil {
		return nil, err
	}
	current := s.spec(key)
	detail := intersectFields(current.Detail, issued.Detail)
	fields := intersectFields(intersectFields(current.ProposeUpdate, issued.ProposeUpdate), detail)
	if op == resource.Create {
		if len(issued.ProposeCreate) == 0 || !subset(issued.ProposeCreate, current.ProposeCreate) ||
			call.grant.CreateContracts[key] == "" || call.grant.CreateContracts[key] != s.createContract(key) {
			return nil, resource.ErrForbidden
		}
		fields = issued.ProposeCreate
		var err error
		plan, err = call.writer(key, op)
		if err != nil {
			return nil, err
		}
		if err := call.checkCreateFields(ctx, plan.Fields(op), detail); err != nil {
			return nil, err
		}
	}
	if len(fields) == 0 {
		return nil, resource.ErrForbidden
	}
	if err := plan.Authorize(ctx, op); err != nil {
		return nil, err
	}
	return fields, nil
}

func (grant mcpGrant) issued(key string) Resource {
	for _, spec := range grant.Resources {
		if spec.Key == key {
			return spec
		}
	}
	return Resource{}
}

func (call *mcpCall) fields(ctx context.Context, key string, op resource.Operation) []Field {
	keys, err := call.permitted(ctx, key, op)
	if err != nil {
		return nil
	}
	var out []Field
	for _, f := range call.service.proposals[key].Fields(op) {
		if slices.Contains(keys, f.Key) {
			out = append(out, f)
		}
	}
	return out
}

func (call *mcpCall) tools(ctx context.Context) (create, update bool) {
	for _, spec := range call.grant.Resources {
		if len(spec.ProposeCreate) != 0 {
			create = create || len(call.fields(ctx, spec.Key, resource.Create)) > 0
		}
		if len(spec.ProposeUpdate) != 0 {
			update = update || len(call.fields(ctx, spec.Key, resource.Update)) > 0
		}
	}
	return create, update
}

// ProposalTools reports the tools to register at transport startup. Each call
// independently checks the current permissions and row policies.
func (reader *Reader) ProposalTools() (create, update bool) {
	return reader.create, reader.update
}

// DiscloseProposalTools includes the advertised operations in CheckRemote.
// Registering tools for a request does not itself disclose their schemas.
func (reader *Reader) DiscloseProposalTools() {
	if session := reader.remote; session != nil && session.propose {
		session.mu.Lock()
		maps.Copy(session.returned, session.options)
		session.mu.Unlock()
	}
}

func (call *mcpCall) checkCreateFields(ctx context.Context, fields []Field, detail []string) error {
	for _, f := range fields {
		if f.Target == "" {
			if !slices.Contains(detail, f.Key) {
				return resource.ErrForbidden
			}
			continue
		}
		target, err := call.lookup(f.Target)
		if err != nil {
			return err
		}
		if err = target.Authorize(ctx); err != nil {
			return err
		}
	}
	return nil
}
