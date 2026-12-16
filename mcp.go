package flint

import (
	"context"
	"errors"
	"fmt"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

// MCPUse is the global permission for using MCP.
const MCPUse = "mcp.use"

// MCPPropose permits a member to request review of explicitly enabled changes.
const MCPPropose = "mcp.propose"

// MCPConfig binds a key to an application partition when the host selects one.
// Scope.Current must derive it from trusted state. Restore verifies membership
// and returns a child of the supplied context, preserving its cancellation.
type MCPConfig struct {
	Scope OperationScope
}

// MCPResource declares the upper limit on one model's external operations.
type MCPResource = laravelmodel.ReadSpec

// MCPCatalogEntry describes the effective capabilities of a single resource.
type MCPCatalogEntry = laravelmodel.ReadCatalog

// MCPField describes one projected scalar or accepted filter.
type MCPField = laravelmodel.ReadField

// MCPPage is a projected page without panel controls or editor state.
type MCPPage = laravelmodel.ReadPage

type mcpPackage struct {
	laravel.Package
	cfg    MCPConfig
	specs  []MCPResource
	remote *MCPRemoteConfig
}

// MCPModule connects a transport package to the panel's optional personal key
// service. Applications normally use integrations/mcp.New.
func MCPModule(cfg MCPConfig, command laravel.Package, specs ...MCPResource) Module {
	migrations := []db.Migration{mcpMigration()}
	owned := slices.Clone(specs)
	for i, spec := range owned {
		owned[i].ProposeCreate, owned[i].ProposeUpdate = slices.Clone(spec.ProposeCreate), slices.Clone(spec.ProposeUpdate)
		if hasProposals(spec) && len(migrations) == 1 {
			migrations = append(migrations, mcpProposalMigration(), proposalSourceMigration())
		}
		owned[i].List, owned[i].Detail = slices.Clone(spec.List), slices.Clone(spec.Detail)
		owned[i].Filters, owned[i].Sorts = slices.Clone(spec.Filters), slices.Clone(spec.Sorts)
	}
	module := Module{
		ID: "flint.mcp", Requires: []string{panelweb.SettingsID},
		Package: mcpPackage{Package: command, cfg: cfg, specs: owned}, Migrations: migrations,
	}
	panelweb.SetCompileHooks(&module, compileMCPBefore, nil)
	return module
}

type mcpService struct {
	localSpecs                      []MCPResource
	reviewOrigin                    string
	localProposals, remoteProposals bool
	remote                          *MCPRemoteConfig
	panel                           *Panel
	security                        AdminSecurityConfig
	scope                           OperationScope
	specs                           []MCPResource
	plans                           map[string]laravelmodel.ReadPlan
	proposals                       map[string]laravelmodel.ProposalPlan
	models                          map[string]laravelmodel.Compiled
}

func compileMCPBefore(raw any) error {
	ctx, ok := raw.(*compileContext)
	if !ok {
		return errors.New("flint: invalid MCP compile context")
	}
	return ctx.panel.installMCPModule(ctx)
}

func (p *Panel) installMCPModule(ctx *compileContext) error {
	mod := ctx.module
	pkg, ok := mod.Package.(mcpPackage)
	if !ok {
		return nil
	}
	if !p.config.independentAuth || !p.setupUsesBuiltInAccess() {
		return errors.New("flint: MCP requires independent authentication and built-in Access")
	}
	if pkg.Package == nil || len(pkg.specs) == 0 {
		return errors.New("flint: MCP requires a command package and at least one declared resource")
	}
	ops := ctx.operations
	s := &mcpService{
		panel: p, scope: pkg.cfg.Scope, specs: pkg.specs, remote: pkg.remote,
		plans: make(map[string]laravelmodel.ReadPlan), models: ops.resources,
	}
	for _, spec := range pkg.specs {
		model := ops.resources[spec.Key]
		if model == nil || s.plans[spec.Key] != nil {
			return fmt.Errorf("flint: unknown or duplicate MCP resource %q", spec.Key)
		}
		plan, err := laravelmodel.CompileRead(model, spec)
		if err != nil {
			return fmt.Errorf("flint: MCP resource %q: %w", spec.Key, err)
		}
		s.plans[spec.Key] = plan
	}
	if err := s.configureProposals(); err != nil {
		return err
	}
	mod = panelweb.CloneModule(mod)
	if s.stdio() {
		mod = s.settings(mod)
	}
	if s.remote != nil {
		s.remoteSettings(&mod)
	}
	if len(s.proposals) != 0 {
		s.proposalRoutes(&mod, mcpSettingsIdentity)
	}
	ops.mcp = s
	ctx.modules[ctx.index] = mod
	return nil
}

func intersectFields(current, granted []string) []string {
	var allowed []string
	for _, key := range current {
		if slices.Contains(granted, key) {
			allowed = append(allowed, key)
		}
	}
	return allowed
}

// Recompile only the intersection. In particular, an emptied projection
// disables its operation and must never mean "read all fields".
func effectiveMCP(current, granted MCPResource) MCPResource {
	out := MCPResource{
		Key:  current.Key,
		List: intersectFields(current.List, granted.List), Detail: intersectFields(current.Detail, granted.Detail),
	}
	if len(out.List) != 0 {
		out.Filters = intersectFields(intersectFields(current.Filters, granted.Filters), slices.Concat(out.List, out.Detail))
		out.Sorts = intersectFields(intersectFields(current.Sorts, granted.Sorts), out.List)
		out.PageSize = current.PageSize
	}
	return out
}

// MCPReader is bound to one panel and credential. It never caches an
// authorization decision, membership, model data or the cleartext token.
type MCPReader struct {
	ops            *panelOperations
	credential     mcpCredential
	remote         *mcpRemoteSession
	create, update bool
}

// OpenMCP verifies a local client's personal key before transport startup.
func (p *Panel) OpenMCP(ctx context.Context, token string) (*MCPReader, error) {
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return nil, ErrPanelNotRegistered
	}
	if ops.mcp == nil || !ops.mcp.stdio() {
		return nil, ErrOperationUnavailable
	}
	credential, err := parseMCPCredential(token)
	if err != nil {
		return nil, err
	}
	reader := &MCPReader{ops: ops, credential: credential}
	ctx, call, err := reader.begin(ctx)
	if err != nil {
		return nil, err
	}
	if len(ops.mcp.proposals) != 0 {
		reader.create, reader.update = call.tools(ctx)
		if err := call.finish(ctx); err != nil {
			return nil, err
		}
	}
	return reader, nil
}

type mcpCall struct {
	service    *mcpService
	key        mcpKey
	grant      mcpGrant
	generation uint64
	remote     *mcpRemoteSession
}

func (s *mcpService) authorize(ctx context.Context, actor Principal) (context.Context, uint64, error) {
	if err := s.panel.directHostPolicy(ctx, actor); err != nil {
		return nil, 0, err
	}
	d, err := s.panel.operationDecision(ctx, actor)
	if err != nil {
		return nil, 0, err
	}
	d.mutationDenied = true
	ctx = accesscheck.Bind(ctx, d)
	// A custom admission or business policy may narrow, but cannot replace,
	// the built-in membership and global grant required for personal keys.
	allowed, err := d.view.Allows(MCPUse)
	if err != nil {
		return nil, 0, err
	}
	if !allowed || !d.view.index.Member(actor) {
		return nil, 0, resource.ErrForbidden
	}
	if err = d.Check(ctx, MCPUse); err != nil {
		return nil, 0, err
	}
	return ctx, d.view.observation.Generation, nil
}

func (reader *MCPReader) begin(ctx context.Context) (context.Context, *mcpCall, error) {
	ops := reader.ops
	s := ops.mcp
	if ops.app != config.From(ctx) || s.panel.operations.Load() != ops {
		return nil, nil, ErrPanelNotRegistered
	}
	if !accesscheck.AllowsMutation(ctx) || db.InTransaction(ctx) {
		return nil, nil, resource.ErrForbidden
	}
	ctx = panelstore.WithPrefix(panelstore.OperationWriter(ctx), ops.prefix)
	if reader.remote != nil {
		return reader.beginRemote(ctx)
	}
	key, grant, err := s.validateKey(ctx, reader.credential)
	if err != nil {
		return nil, nil, err
	}
	ctx, generation, err := reader.bind(ctx, key.actor(), grant.Partition)
	if err != nil {
		return nil, nil, err
	}
	return ctx, &mcpCall{service: s, key: key, grant: grant, generation: generation}, nil
}

func (reader *MCPReader) bind(ctx context.Context, actor Principal, partition string) (context.Context, uint64, error) {
	ops := reader.ops
	s := ops.mcp
	var err error
	ctx = WithPrincipal(ctx, actor)
	if s.scope != nil {
		deadline, bounded := ctx.Deadline()
		ctx, err = s.scope.Restore(ctx, actor, partition)
		if err != nil {
			return nil, 0, err
		}
		if ctx == nil || !s.panel.isVerifiedAccess(ctx, actor) || db.InTransaction(ctx) {
			return nil, 0, resource.ErrForbidden
		}
		if restored, ok := ctx.Deadline(); bounded && (!ok || restored.After(deadline)) {
			return nil, 0, resource.ErrForbidden
		}
		ctx = panelstore.WithPrefix(panelstore.OperationWriter(ctx), ops.prefix)
	}
	if err = s.checkPartition(ctx, actor, partition); err != nil {
		return nil, 0, err
	}
	return s.authorize(ctx, actor)
}

func (grant mcpGrant) effective(current MCPResource) (MCPResource, bool) {
	for _, issued := range grant.Resources {
		if issued.Key == current.Key {
			spec := effectiveMCP(current, issued)
			return spec, len(spec.List)+len(spec.Detail) != 0
		}
	}
	return MCPResource{}, false
}

func (call *mcpCall) plan(current MCPResource) (laravelmodel.ReadPlan, error) {
	spec, ok := call.grant.effective(current)
	if !ok {
		return nil, resource.ErrNotFound
	}
	return laravelmodel.CompileRead(call.service.models[spec.Key], spec)
}

func (call *mcpCall) lookup(key string) (laravelmodel.ReadPlan, error) {
	for _, current := range call.service.specs {
		if current.Key == key {
			return call.plan(current)
		}
	}
	return nil, resource.ErrNotFound
}

func (call *mcpCall) finish(ctx context.Context) error {
	if call.remote != nil {
		return call.finishRemote(ctx)
	}
	if err := call.service.checkPartition(ctx, call.key.actor(), call.grant.Partition); err != nil {
		return err
	}
	return call.key.checkCurrent(ctx, call.generation)
}

// Catalog reports accessible operations without fetching any model rows.
func (reader *MCPReader) Catalog(ctx context.Context) ([]MCPCatalogEntry, error) {
	ctx, call, err := reader.begin(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]MCPCatalogEntry, 0, len(call.service.specs))
	var disclosed []string
	for _, current := range call.service.specs {
		plan, err := call.plan(current)
		if err == nil {
			err = plan.Authorize(ctx)
		}
		if isPolicyDenial(err) || errors.Is(err, resource.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		entry := plan.Catalog()
		if reader.create {
			entry.ProposeCreate = call.fields(ctx, current.Key, resource.Create)
		}
		if reader.update {
			entry.ProposeUpdate = call.fields(ctx, current.Key, resource.Update)
		}
		out = append(out, entry)
		if call.remote != nil {
			call.remote.mu.Lock()
			if len(entry.ProposeCreate) != 0 {
				call.remote.returned[remoteOperation{current.Key, resource.Create}] = true
			}
			if len(entry.ProposeUpdate) != 0 {
				call.remote.returned[remoteOperation{current.Key, resource.Update}] = true
			}
			call.remote.mu.Unlock()
			disclosed = append(disclosed, current.Key)
		}
	}
	if err = call.finishRead(ctx, disclosed...); err != nil {
		return nil, err
	}
	return out, nil
}

// List reads a page of visible records using only approved query controls.
func (reader *MCPReader) List(ctx context.Context, key string, query resource.Query) (MCPPage, error) {
	ctx, call, err := reader.begin(ctx)
	if err != nil {
		return MCPPage{}, err
	}
	plan, err := call.lookup(key)
	if err != nil {
		return MCPPage{}, err
	}
	page, err := plan.List(ctx, query)
	if err != nil {
		return MCPPage{}, err
	}
	if err = call.finishRead(ctx, key); err != nil {
		return MCPPage{}, err
	}
	return page, nil
}

// Read returns only the declared detail values of a visible active row.
func (reader *MCPReader) Read(ctx context.Context, key, id string) (map[string]any, error) {
	ctx, call, err := reader.begin(ctx)
	if err != nil {
		return nil, err
	}
	plan, err := call.lookup(key)
	if err != nil {
		return nil, err
	}
	row, err := plan.Read(ctx, id)
	if err != nil {
		return nil, err
	}
	if err = call.finishRead(ctx, key); err != nil {
		return nil, err
	}
	return row, nil
}
