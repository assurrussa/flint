package flint

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	mcpmod "github.com/assurrussa/flint/internal/modules/mcp"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbacsql"
	"github.com/assurrussa/flint/resource"
)

// AgentOperations binds a trusted, explicitly selected application projection
// to one employee. No external grant or MCP credential is created.
type AgentOperations struct {
	host              mcpHost
	actor             Principal
	reads             map[string]laravelmodel.ReadPlan
	writes            map[string]laravelmodel.ProposalPlan
	sectionPermission string
}

// AgentCommand is server-only. Only Changes can be rendered in the browser.
// A separate authenticated handler must obtain the employee's approval.
type AgentCommand struct {
	Changes    []MCPProposalChange `json:"changes"`
	owner      *AgentOperations
	key        string
	candidates []laravelmodel.ProposalCandidate
}

func (p *Panel) AgentOperations(ctx context.Context, limits ...MCPResource) (*AgentOperations, error) {
	if len(limits) == 0 {
		return nil, resource.ErrForbidden
	}
	a, err := p.agentForEmployee(ctx)
	if err != nil {
		return nil, err
	}
	ops := a.host.ops
	for _, s := range limits {
		if a.reads[s.Key] != nil || len(s.ProposeCreate) > 0 || slices.Contains(s.Detail, "_version") {
			return nil, resource.ErrInvalidQuery
		}
		plan, e := laravelmodel.CompileRead(ops.resources[s.Key], s)
		if e != nil {
			return nil, e
		}
		a.reads[s.Key] = plan
		if len(s.ProposeUpdate) > 0 {
			if p.config.Journal == nil {
				return nil, resource.ErrForbidden
			}
			plan, e := laravelmodel.CompileProposals(ops.resources[s.Key], s, ops.resources, limits)
			if e != nil {
				return nil, e
			}
			a.writes[s.Key] = plan
		}
	}
	return a, nil
}

// AgentSection binds one draft-only host field. No external grant is created.
func (p *Panel) AgentSection(ctx context.Context, key, field, permission string, section MCPSection) (*AgentOperations, error) {
	if permission == "" || field == "_version" {
		return nil, resource.ErrInvalidQuery
	}
	a, err := p.agentForEmployee(ctx)
	if err != nil {
		return nil, err
	}
	plan, err := mcpmod.CompileSectionRead(section, MCPResource{Key: key, Detail: []string{field}})
	if err != nil {
		return nil, err
	}
	a.sectionPermission = permission
	a.reads[key] = plan
	return a, nil
}

func (p *Panel) agentForEmployee(ctx context.Context) (*AgentOperations, error) {
	actor, err := verifiedPrincipal(ctx)
	if err != nil {
		return nil, err
	}
	ops := p.operations.Load()
	if ops == nil || p.config.access == nil {
		return nil, resource.ErrForbidden
	}
	a := &AgentOperations{
		host: mcpHost{p, ops}, actor: actor,
		reads: make(map[string]laravelmodel.ReadPlan), writes: make(map[string]laravelmodel.ProposalPlan),
	}
	if _, err = a.bind(ctx, false); err != nil {
		return nil, err
	}
	return a, nil
}

// Bind a fresh writer-side decision for each use. Never promote a preview
// role or a credential-bound MCP reader to an authenticated browser write.
func (a *AgentOperations) bind(ctx context.Context, write bool) (context.Context, error) {
	actor, err := verifiedPrincipal(ctx)
	prefix, active := a.host.Active(ctx)
	if err != nil || !active || actor != a.actor || !accesscheck.AllowsMutation(ctx) {
		return nil, resource.ErrForbidden
	}
	ctx = panelstore.WithPrefix(panelstore.OperationWriter(ctx), prefix)
	if err = a.host.DirectHostPolicy(ctx, actor); err != nil {
		return nil, err
	}
	var d accessDecision
	if write {
		d, err = a.host.operationDecision(ctx, actor)
	} else {
		d, err = a.host.accessService().ProposalReader(ctx, actor)
	}
	if err != nil {
		return nil, err
	}
	ctx = accesscheck.Bind(ctx, d)
	if err = a.host.CheckBoundPermission(ctx, "ai.use", true); err != nil {
		return nil, err
	}
	if write {
		ctx = context.WithValue(ctx, operationAccessKey{}, a.host.Panel)
		ctx = a.host.withJournal(ctx, actor, true)
	}
	return ctx, nil
}

type agentReadGrant struct {
	generation uint64
	scopes     []ScopeRef
	until      time.Time
}

func (a *AgentOperations) bindRead(ctx context.Context, key string) (context.Context, agentReadGrant, error) {
	child, err := a.bind(ctx, false)
	if err != nil {
		return nil, agentReadGrant{}, err
	}
	d, err := a.host.boundAccess(child)
	if err != nil {
		return nil, agentReadGrant{}, err
	}
	permission := a.sectionPermission
	if permission == "" {
		permission = ResourcePermission(key, resource.List)
	}
	scopes, obs, err := d.ObservedGrants(child, permission)
	if err != nil {
		return nil, agentReadGrant{}, err
	}
	if len(scopes) == 0 || !obs.ValidUntil.IsZero() && !time.Now().Before(obs.ValidUntil) {
		return nil, agentReadGrant{}, resource.ErrForbidden
	}
	return child, agentReadGrant{generation: d.Generation(), scopes: scopes, until: obs.ValidUntil}, nil
}

// Even with list permission retained, the original scope may have expired or
// been replaced while the database was preparing the result.
func (a *AgentOperations) finishRead(ctx context.Context, key string, prior agentReadGrant) error {
	child, now, err := a.bindRead(ctx, key)
	if err != nil {
		return err
	}
	if now.generation != prior.generation || !slices.Equal(now.scopes, prior.scopes) {
		return resource.ErrForbidden
	}
	if err = a.reads[key].Authorize(child); err != nil {
		return err
	}
	at := time.Now()
	if !prior.until.IsZero() && !at.Before(prior.until) || !now.until.IsZero() && !at.Before(now.until) {
		return resource.ErrForbidden
	}
	return nil
}

func (a *AgentOperations) List(ctx context.Context, key string, q resource.Query) (MCPPage, error) {
	plan := a.reads[key]
	if plan == nil {
		return MCPPage{}, resource.ErrForbidden
	}
	child, grant, err := a.bindRead(ctx, key)
	if err != nil {
		return MCPPage{}, err
	}
	page, err := plan.List(child, q)
	if err != nil {
		return MCPPage{}, err
	}
	if err = a.finishRead(ctx, key, grant); err != nil {
		return MCPPage{}, err
	}
	return page, nil
}

func (a *AgentOperations) Read(ctx context.Context, key, id string) (map[string]any, error) {
	return a.read(ctx, key, id, false)
}

// ReadForReview requires permission to update this row before its projected
// fields may be used to generate a proposed change.
func (a *AgentOperations) ReadForReview(ctx context.Context, key, id string) (map[string]any, error) {
	return a.read(ctx, key, id, true)
}

func (a *AgentOperations) read(ctx context.Context, key, id string, review bool) (map[string]any, error) {
	plan := a.reads[key]
	if plan == nil {
		return nil, resource.ErrForbidden
	}
	child, grant, err := a.bindRead(ctx, key)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	var revision string
	switch {
	case review:
		reader, ok := plan.(laravelmodel.UpdateReader)
		if !ok || a.writes[key] == nil {
			return nil, resource.ErrForbidden
		}
		out, revision, err = reader.ReadUpdateVersion(child, a.writes[key], id)
	case a.writes[key] != nil || a.sectionPermission != "":
		out, revision, err = laravelmodel.ReadVersion(child, plan, id)
	default:
		out, err = plan.Read(child, id)
	}
	if err != nil {
		return nil, err
	}
	if err = a.finishRead(ctx, key, grant); err != nil {
		return nil, err
	}
	if a.writes[key] != nil || a.sectionPermission != "" {
		out["_version"] = mcpmod.RecordVersion(key, id, revision)
	}
	return out, nil
}

func (a *AgentOperations) Prepare(ctx context.Context, key string, changes []MCPChange) (AgentCommand, error) {
	plan := a.writes[key]
	if plan == nil || len(changes) == 0 || len(changes) > 100 {
		return AgentCommand{}, resource.ErrForbidden
	}
	child, grant, err := a.bindRead(ctx, key)
	if err != nil {
		return AgentCommand{}, err
	}
	command := AgentCommand{owner: a, key: key}
	seen := make(map[string]bool)
	for _, change := range changes {
		if change.ID == "" || seen[change.ID] || change.Version == "" {
			return AgentCommand{}, resource.ErrInvalidQuery
		}
		seen[change.ID] = true
		c, e := plan.Prepare(child, resource.Update, change.ID, change.Values)
		if e != nil {
			return AgentCommand{}, e
		}
		if c.ID != change.ID || c.Revision == "" || mcpmod.RecordVersion(key, c.ID, c.Revision) != change.Version {
			return AgentCommand{}, ErrMCPConflict
		}
		if len(c.Changes) > 0 {
			command.candidates = append(command.candidates, c)
			for _, item := range c.Changes {
				if len(changes) > 1 {
					item.Label = "#" + c.ID + " · " + item.Label
					item.Field = c.ID + "." + item.Field
				}
				command.Changes = append(command.Changes, item)
			}
		}
	}
	child, err = a.bind(ctx, false)
	if err != nil {
		return AgentCommand{}, err
	}
	for _, c := range command.candidates {
		if _, e := plan.Review(child, c, ""); e != nil {
			return AgentCommand{}, e
		}
	}
	// Changes includes the previous field values. Review may have outlived
	// the read grant even if it succeeded for every candidate.
	if err = a.finishRead(ctx, key, grant); err != nil {
		return AgentCommand{}, err
	}
	return command, nil
}

// Apply belongs to an authenticated browser confirmation endpoint only. Never
// expose it as a model tool. An encoded or client-supplied command is unusable.
func (a *AgentOperations) Apply(ctx context.Context, command AgentCommand) error {
	if command.owner != a || len(command.candidates) == 0 || db.InTransaction(ctx) {
		return resource.ErrForbidden
	}
	if _, err := a.bind(ctx, false); err != nil {
		return err
	}
	ctx = panelstore.WithPrefix(panelstore.OperationWriter(ctx), a.host.ops.prefix)
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := rbacsql.LockGeneration(tx); err != nil {
			return err
		}
		bound, err := a.bind(tx, true)
		if err != nil {
			return err
		}
		before := func() error { _, err := a.bind(tx, true); return err }
		for _, c := range command.candidates {
			id := panel.OperationHash("ai", a.actor.Namespace, a.actor.Subject, command.key, c.ID, c.Revision)
			if _, err = a.writes[command.key].Apply(bound, c, id, before); err != nil {
				return err
			}
		}
		return before()
	})
}
