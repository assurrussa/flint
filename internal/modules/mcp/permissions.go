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

func readFieldKeys(fields []Field) []string {
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		out = append(out, f.Key)
	}
	return out
}

func (s *Service) scopedSpec(ctx context.Context, spec Resource) (Resource, bool, error) {
	plan := s.plans[spec.Key]
	if plan == nil {
		return Resource{}, false, nil
	}
	cat, err := laravelmodel.ReadCatalogFor(ctx, plan)
	if err != nil {
		return Resource{}, false, err
	}
	out := spec
	out.List = intersectFields(spec.List, readFieldKeys(cat.List))
	out.Detail = intersectFields(spec.Detail, readFieldKeys(cat.Detail))
	if len(out.List) != 0 {
		out.Filters = intersectFields(spec.Filters, readFieldKeys(cat.Filters))
		out.Sorts = intersectFields(spec.Sorts, cat.Sorts)
		out.Summary = intersectFields(spec.Summary, readFieldKeys(cat.Summary))
	} else {
		out.Filters, out.Sorts, out.Summary = nil, nil, nil
	}
	return out, len(out.List)+len(out.Detail) != 0, nil
}

func (s *Service) canPropose(ctx context.Context) bool {
	return s.proposalPermission(ctx) == nil
}

func (s *Service) canPlanOp(ctx context.Context, plan laravelmodel.ProposalPlan, op resource.Operation) bool {
	return plan.Authorize(ctx, op) == nil
}

func (s *Service) canReadTarget(ctx context.Context, key string) bool {
	return s.plans[key].Authorize(ctx) == nil
}

func (s *Service) proposalOption(ctx context.Context, spec Resource) (mcpOption, error) {
	scoped, ok, err := s.scopedSpec(ctx, spec)
	if err != nil || !ok {
		return mcpOption{}, err
	}
	out := mcpOption{Resource: scoped}
	if len(scoped.Summary) != 0 && s.host.CheckBoundPermission(ctx, MCPSummary, true) != nil {
		out.Summary = nil
	}
	clearWriteSpec(&out.Resource)
	out.ProposeCreate, out.ProposeUpdate = nil, nil
	plan := s.proposals[spec.Key]
	if plan == nil || !s.canPropose(ctx) {
		return out, nil
	}
	out, err = s.updateOption(ctx, spec, scoped, plan, out)
	if err != nil {
		return mcpOption{}, err
	}
	return s.createOption(ctx, spec, plan, out)
}

func (s *Service) updateOption(
	ctx context.Context, spec, scoped Resource, plan laravelmodel.ProposalPlan, out mcpOption,
) (mcpOption, error) {
	if len(spec.ProposeUpdate) == 0 || !s.canPlanOp(ctx, plan, resource.Update) {
		return out, nil
	}
	allowed, err := laravelmodel.ProposalFieldsFor(ctx, plan, resource.Update)
	if err != nil {
		return mcpOption{}, err
	}
	updateKeys := intersectFields(intersectFields(spec.ProposeUpdate, readFieldKeys(allowed)), scoped.Detail)
	if len(updateKeys) == 0 {
		return out, nil
	}
	out.ProposeUpdate = updateKeys
	if len(spec.DirectUpdate) > 0 && s.host.CheckBoundPermission(ctx, MCPWrite, true) == nil {
		out.DirectUpdate = intersectFields(spec.DirectUpdate, updateKeys)
	}
	if len(spec.BulkUpdate) > 0 && s.host.CheckBoundPermission(ctx, MCPBulk, true) == nil {
		out.BulkUpdate = intersectFields(spec.BulkUpdate, updateKeys)
		if s.host.QueueAvailable() {
			out.QueueUpdate = intersectFields(spec.QueueUpdate, out.BulkUpdate)
		}
	}
	return out, nil
}

func (s *Service) createOption(
	ctx context.Context, spec Resource, plan laravelmodel.ProposalPlan, out mcpOption,
) (mcpOption, error) {
	if len(spec.ProposeCreate) == 0 || !s.canPlanOp(ctx, plan, resource.Create) {
		return out, nil
	}
	allowed, err := laravelmodel.ProposalFieldsFor(ctx, plan, resource.Create)
	if err != nil {
		return mcpOption{}, err
	}
	createKeys := intersectFields(spec.ProposeCreate, readFieldKeys(allowed))
	if len(createKeys) == 0 {
		return out, nil
	}
	for _, f := range allowed {
		if !slices.Contains(createKeys, f.Key) || f.Target == "" || slices.Contains(out.CreateRequires, f.Target) {
			continue
		}
		if !s.canReadTarget(ctx, f.Target) {
			return out, nil
		}
		out.CreateRequires = append(out.CreateRequires, f.Target)
	}
	out.ProposeCreate = createKeys
	if host, ok := s.sections[spec.Key]; ok {
		out.RequiredCreate = intersectFields(host.RequiredCreate, createKeys)
	} else {
		for _, f := range s.models[spec.Key].Definition().Fields {
			if f.Required && slices.Contains(createKeys, f.Key) {
				out.RequiredCreate = append(out.RequiredCreate, f.Key)
			}
		}
	}
	if len(spec.DirectCreate) > 0 && s.host.CheckBoundPermission(ctx, MCPWrite, true) == nil {
		out.DirectCreate = intersectFields(spec.DirectCreate, createKeys)
	}
	return out, nil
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
		option, err := s.proposalOption(ctx, s.spec(spec.Key))
		if err != nil {
			return err
		}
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
	readPlan, err := call.plan(current)
	if err != nil {
		return nil, err
	}
	cat, err := laravelmodel.ReadCatalogFor(ctx, readPlan)
	if err != nil {
		return nil, err
	}
	detail := readFieldKeys(cat.Detail)
	var fields []string
	if op == resource.Create {
		plan, fields, err = call.eligibleCreate(ctx, key, current, issued, detail)
	} else {
		fields, err = call.eligibleUpdate(ctx, plan, current, issued, detail)
	}
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return nil, resource.ErrForbidden
	}
	if err := plan.Authorize(ctx, op); err != nil {
		return nil, err
	}
	return fields, nil
}

func (call *mcpCall) eligibleCreate(
	ctx context.Context, key string, current, issued Resource, detail []string,
) (laravelmodel.ProposalPlan, []string, error) {
	if len(issued.ProposeCreate) == 0 || !subset(issued.ProposeCreate, current.ProposeCreate) ||
		call.grant.CreateContracts[key] == "" || call.grant.CreateContracts[key] != call.service.createContract(key) {
		return nil, nil, resource.ErrForbidden
	}
	plan, err := call.writer(key, resource.Create)
	if err != nil {
		return nil, nil, err
	}
	allowed, err := laravelmodel.ProposalFieldsFor(ctx, plan, resource.Create)
	if err != nil {
		return nil, nil, err
	}
	if err := call.checkCreateFields(ctx, allowed, detail); err != nil {
		return nil, nil, err
	}
	return plan, intersectFields(issued.ProposeCreate, readFieldKeys(allowed)), nil
}

func (call *mcpCall) eligibleUpdate(
	ctx context.Context, plan laravelmodel.ProposalPlan, current, issued Resource, detail []string,
) ([]string, error) {
	allowed, err := laravelmodel.ProposalFieldsFor(ctx, plan, resource.Update)
	if err != nil {
		return nil, err
	}
	return intersectFields(
		intersectFields(intersectFields(current.ProposeUpdate, issued.ProposeUpdate), detail),
		readFieldKeys(allowed),
	), nil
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
	allowed, err := laravelmodel.ProposalFieldsFor(ctx, call.service.proposals[key], op)
	if err != nil {
		return nil
	}
	var out []Field
	for _, f := range allowed {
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
