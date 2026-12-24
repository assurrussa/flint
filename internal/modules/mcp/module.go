// Package mcp owns the personal, remote and local developer MCP services.
package mcp

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

// MCPUse is the global permission for using MCP.
const MCPUse = "mcp.use"

// MCPPropose permits a member to request review of explicitly enabled changes.
const MCPPropose = "mcp.propose"

// Config binds a key to an application partition when the host selects one.
// Scope.Current must derive it from trusted state. Restore verifies membership
// and returns a child of the supplied context, preserving its cancellation.
type Config struct {
	sections *map[string]Section
	Scope    panel.OperationScope
	// New personal keys and remote grants default to 30 days, capped at MaxGrantDays (90 by default).
	DefaultGrantDays, MaxGrantDays int
}

// WithSection returns a config with an independent set of host callbacks.
// Keep Config comparable for existing callers that check for a zero config.
func (cfg Config) WithSection(key string, section Section) Config {
	sections := make(map[string]Section)
	if cfg.sections != nil {
		maps.Copy(sections, *cfg.sections)
	}
	section.RequiredCreate = slices.Clone(section.RequiredCreate)
	sections[key] = section
	cfg.sections = &sections
	return cfg
}

// Resource declares the upper limit on one model's external operations.
type Resource = laravelmodel.ReadSpec

// CatalogEntry describes the effective capabilities of a single resource.
type CatalogEntry = laravelmodel.ReadCatalog

// Field describes one projected scalar or accepted filter.
type Field = laravelmodel.ReadField

// Page is a projected page without panel controls or editor state.
type Page = laravelmodel.ReadPage

type mcpPackage struct {
	laravel.Package
	cfg    Config
	specs  []Resource
	remote *RemoteConfig
}

// Module connects a transport package to the panel's optional personal key
// service. Applications normally use integrations/mcp.New.
func Module(cfg Config, command laravel.Package, specs ...Resource) panelweb.Module {
	migrations := []db.Migration{mcpMigration()}
	owned := slices.Clone(specs)
	for i, spec := range owned {
		owned[i].DirectCreate = slices.Clone(spec.DirectCreate)
		owned[i].DirectUpdate = slices.Clone(spec.DirectUpdate)
		owned[i].BulkUpdate = slices.Clone(spec.BulkUpdate)
		owned[i].QueueUpdate = slices.Clone(spec.QueueUpdate)
		owned[i].Summary = slices.Clone(spec.Summary)
		owned[i].ProposeCreate, owned[i].ProposeUpdate = slices.Clone(spec.ProposeCreate), slices.Clone(spec.ProposeUpdate)
		if hasProposals(spec) && len(migrations) == 1 {
			migrations = append(migrations, mcpProposalMigration(), proposalSourceMigration())
		}
		owned[i].List, owned[i].Detail = slices.Clone(spec.List), slices.Clone(spec.Detail)
		owned[i].Filters, owned[i].Sorts = slices.Clone(spec.Filters), slices.Clone(spec.Sorts)
	}
	module := panelweb.Module{
		ID: "flint.mcp", Requires: []string{panelweb.SettingsID},
		Package: mcpPackage{Package: command, cfg: cfg, specs: owned}, Migrations: migrations,
	}
	declareStorage(&module)
	return module
}

const (
	grantJSONColumn   = "grant_json"
	grantMFAColumn    = "verified_mfa"
	grantExpiryColumn = "expires_at"
)

// Remote configurations can omit both local keys and proposal storage.
func declareStorage(module *panelweb.Module) {
	tables := make(map[string][]string)
	for _, migration := range module.Migrations {
		switch migration.Name {
		case mcpMigration().Name:
			tables[mcpTable] = []string{
				"id", mcpAccount, mcpNameColumn, mcpDigestColumn, remoteSecurityVersion, grantMFAColumn,
				grantJSONColumn, remoteCreated, grantExpiryColumn, mcpRevoked,
			}
		case mcpProposalMigration().Name:
			tables[proposalTable] = []string{
				"id", proposalKey, proposalOwner, proposalRequest, mcpDigestColumn, proposalStatus, proposalPayload, proposalResult,
				proposalCreated, proposalExpiry, proposalPurge, proposalSourceKind, proposalSourceID,
			}
		case mcpRemoteMigration().Name:
			tables[mcpRemoteTable] = []string{
				"id", "client_id", mcpNameColumn, remoteClientKey, remoteIdentityKey, mcpAccount, remoteSecurityVersion, grantMFAColumn,
				grantJSONColumn, remoteCreated, grantExpiryColumn, "last_used_at", mcpRevoked,
			}
		}
	}
	panelweb.SetRequiredTables(module, tables)
}

type Service struct {
	sections                        map[string]Section
	lifetimePolicy                  grantPolicy
	localSpecs                      []Resource
	reviewOrigin                    string
	localProposals, remoteProposals bool
	remote                          *RemoteConfig
	host                            Host
	security                        adminauth.Settings
	scope                           panel.OperationScope
	specs                           []Resource
	plans                           map[string]laravelmodel.ReadPlan
	proposals                       map[string]laravelmodel.ProposalPlan
	models                          map[string]laravelmodel.Compiled
}

// Host binds the reader to the installed panel and its access decisions.
type Host interface {
	QueueAvailable() bool
	QueueMCP(ctx context.Context, proposal, key string, total int) (string, error)
	MCPStatus(ctx context.Context, id, proposal, key string) (string, error)
	Active(ctx context.Context) (string, bool)
	Authorize(ctx context.Context, actor panel.Principal) (context.Context, uint64, error)
	CheckBoundPermission(ctx context.Context, permission string, requireMember bool) error
	EnableDirectWrite(ctx context.Context, actor panel.Principal) (context.Context, error)
	EnableProposalWrite(ctx context.Context, actor panel.Principal) (context.Context, error)
	DirectHostPolicy(ctx context.Context, actor panel.Principal) error
	URL(path string) string
	TranslateAuthText(lang, text string) string
}

type CompileInput struct {
	Host                       Host
	Resources                  map[string]laravelmodel.Compiled
	IndependentAccess, Journal bool
}

// Compile binds a module to the panel's declared models and installs its routes.
func Compile(mod *panelweb.Module, in CompileInput) (*Service, error) {
	pkg, ok := mod.Package.(mcpPackage)
	if !ok {
		return nil, errors.New("flint: invalid MCP package")
	}
	if !in.IndependentAccess {
		return nil, errors.New("flint: MCP requires independent authentication and built-in Access")
	}
	if pkg.Package == nil || len(pkg.specs) == 0 {
		return nil, errors.New("flint: MCP requires a command package and at least one declared resource")
	}

	policy, err := newGrantPolicy(pkg.cfg)
	if err != nil {
		return nil, err
	}
	s := &Service{
		lifetimePolicy: policy,
		host:           in.Host, scope: pkg.cfg.Scope, specs: pkg.specs, remote: pkg.remote,
		plans: make(map[string]laravelmodel.ReadPlan), models: in.Resources,
	}
	if pkg.cfg.sections != nil {
		s.sections = *pkg.cfg.sections
	}
	for _, spec := range pkg.specs {
		if !validWriteSpec(spec) {
			return nil, fmt.Errorf("flint: invalid write declarations for MCP resource %q", spec.Key)
		}
		model := in.Resources[spec.Key]
		_, custom := s.sections[spec.Key]
		if (model == nil) != custom || s.plans[spec.Key] != nil {
			return nil, fmt.Errorf("flint: unknown or duplicate MCP resource %q", spec.Key)
		}
		plan, err := s.readPlan(spec)
		if err != nil {
			return nil, fmt.Errorf("flint: MCP resource %q: %w", spec.Key, err)
		}
		s.plans[spec.Key] = plan
	}
	if err := s.configureProposals(in.Journal); err != nil {
		return nil, err
	}
	*mod = panelweb.CloneModule(*mod)
	if slices.ContainsFunc(s.specs, func(spec Resource) bool { return len(spec.Summary) > 0 }) {
		mod.Permissions = append(mod.Permissions, MCPSummary)
	}
	if slices.ContainsFunc(s.specs, func(spec Resource) bool { return len(spec.DirectCreate)+len(spec.DirectUpdate) > 0 }) {
		mod.Permissions = append(mod.Permissions, MCPWrite)
	}
	if slices.ContainsFunc(s.specs, func(spec Resource) bool { return len(spec.BulkUpdate) > 0 }) {
		mod.Permissions = append(mod.Permissions, MCPBulk)
	}
	if s.stdio() {
		*mod = s.settings(*mod)
	}
	if s.remote != nil {
		s.remoteSettings(mod)
	}
	if len(s.proposals) != 0 {
		s.proposalRoutes(mod, mcpSettingsIdentity)
	}
	return s, nil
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
func effectiveMCP(current, granted Resource) Resource {
	out := Resource{
		Key:  current.Key,
		List: intersectFields(current.List, granted.List), Detail: intersectFields(current.Detail, granted.Detail),
	}
	if len(out.List) != 0 {
		out.Filters = intersectFields(intersectFields(current.Filters, granted.Filters), slices.Concat(out.List, out.Detail))
		out.Sorts = intersectFields(intersectFields(current.Sorts, granted.Sorts), out.List)
		out.PageSize = current.PageSize
		out.Summary = intersectFields(intersectFields(current.Summary, granted.Summary), out.List)
	}
	return out
}

// Reader is bound to one panel and credential. It never caches an
// authorization decision, membership, model data or the cleartext token.
type Reader struct {
	service                                           *Service
	credential                                        mcpCredential
	remote                                            *mcpRemoteSession
	create, update, summary, commands, createCommands bool
}

// OpenMCP verifies a local client's personal key before transport startup.
func (s *Service) OpenMCP(ctx context.Context, token string) (*Reader, error) {
	if s == nil || !s.stdio() {
		return nil, panel.ErrOperationUnavailable
	}
	credential, err := parseMCPCredential(token)
	if err != nil {
		return nil, err
	}
	reader := &Reader{service: s, credential: credential}
	ctx, call, err := reader.begin(ctx)
	if err != nil {
		return nil, err
	}
	reader.summary = reader.summaryTool(ctx, call)
	if len(s.proposals) != 0 {
		reader.create, reader.update = call.tools(ctx)
		reader.commands = call.commandTool(ctx)
		reader.createCommands = call.createCommandTool(ctx)
		if err := call.finish(ctx); err != nil {
			return nil, err
		}
	}
	return reader, nil
}

type mcpCall struct {
	service    *Service
	key        mcpKey
	grant      mcpGrant
	generation uint64
	remote     *mcpRemoteSession
}

func (reader *Reader) begin(ctx context.Context) (context.Context, *mcpCall, error) {
	s := reader.service
	prefix, ok := s.host.Active(ctx)
	if !ok {
		return nil, nil, panel.ErrPanelNotRegistered
	}
	if !accesscheck.AllowsMutation(ctx) || db.InTransaction(ctx) {
		return nil, nil, resource.ErrForbidden
	}
	ctx = panelstore.WithPrefix(panelstore.OperationWriter(ctx), prefix)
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

func (reader *Reader) bind(ctx context.Context, actor panel.Principal, partition string) (context.Context, uint64, error) {
	s := reader.service
	var err error
	ctx = panel.WithPrincipal(ctx, actor)
	if s.scope != nil {
		deadline, bounded := ctx.Deadline()
		ctx, err = s.scope.Restore(ctx, actor, partition)
		if err != nil {
			return nil, 0, err
		}
		if ctx == nil {
			return nil, 0, resource.ErrForbidden
		}
		restoredActor, err := panelweb.VerifiedPrincipal(ctx)
		prefix, active := s.host.Active(ctx)
		if err != nil || restoredActor != actor || !active || db.InTransaction(ctx) {
			return nil, 0, resource.ErrForbidden
		}
		if restored, ok := ctx.Deadline(); bounded && (!ok || restored.After(deadline)) {
			return nil, 0, resource.ErrForbidden
		}
		ctx = panelstore.WithPrefix(panelstore.OperationWriter(ctx), prefix)
	}
	if err = s.checkPartition(ctx, actor, partition); err != nil {
		return nil, 0, err
	}
	return s.host.Authorize(ctx, actor)
}

func (grant mcpGrant) effective(current Resource) (Resource, bool) {
	for _, issued := range grant.Resources {
		if issued.Key == current.Key {
			spec := effectiveMCP(current, issued)
			return spec, len(spec.List)+len(spec.Detail) != 0
		}
	}
	return Resource{}, false
}

func (call *mcpCall) plan(current Resource) (laravelmodel.ReadPlan, error) {
	spec, ok := call.grant.effective(current)
	if !ok {
		return nil, resource.ErrNotFound
	}
	return call.service.readPlan(spec)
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
func (reader *Reader) Catalog(ctx context.Context) ([]CatalogEntry, error) {
	ctx, call, err := reader.begin(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]CatalogEntry, 0, len(call.service.specs))
	var disclosed []string
	for _, current := range call.service.specs {
		entry, ok, err := reader.catalogEntry(ctx, call, current)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		out = append(out, entry)
		call.recordRemoteCatalog(current.Key, entry)
		disclosed = append(disclosed, current.Key)
	}
	if err = call.finishRead(ctx, disclosed...); err != nil {
		return nil, err
	}
	return out, nil
}

func (reader *Reader) catalogEntry(
	ctx context.Context, call *mcpCall, current Resource,
) (CatalogEntry, bool, error) {
	plan, err := call.plan(current)
	if err == nil {
		err = plan.Authorize(ctx)
	}
	if accesscheck.IsPolicyDenial(err) || errors.Is(err, resource.ErrNotFound) {
		return CatalogEntry{}, false, nil
	}
	if err != nil {
		return CatalogEntry{}, false, err
	}
	entry, err := laravelmodel.ReadCatalogFor(ctx, plan)
	if accesscheck.IsPolicyDenial(err) || errors.Is(err, resource.ErrNotFound) {
		return CatalogEntry{}, false, nil
	}
	if err != nil {
		return CatalogEntry{}, false, err
	}
	if len(entry.List)+len(entry.Detail) == 0 {
		return CatalogEntry{}, false, nil
	}
	if len(entry.Summary) > 0 && !call.canSummarize(ctx, current.Key) {
		entry.Summary = nil
	}
	if reader.create {
		entry.ProposeCreate = call.fields(ctx, current.Key, resource.Create)
		entry.DirectCreate = call.directCreateFields(ctx, current.Key, entry.ProposeCreate)
	}
	if reader.update {
		entry.ProposeUpdate = call.fields(ctx, current.Key, resource.Update)
		call.describeCommands(ctx, &entry)
	}
	return entry, true, nil
}

func (call *mcpCall) recordRemoteCatalog(key string, entry CatalogEntry) {
	if call.remote == nil {
		return
	}
	call.remote.mu.Lock()
	if len(entry.Summary) > 0 {
		call.remote.summary = true
	}
	if len(entry.ProposeCreate) != 0 {
		call.remote.returned[remoteOperation{key, resource.Create}] = true
	}
	if len(entry.ProposeUpdate) != 0 {
		call.remote.returned[remoteOperation{key, resource.Update}] = true
	}
	call.remote.mu.Unlock()
}

// List reads a page of visible records using only approved query controls.
func (reader *Reader) List(ctx context.Context, key string, query resource.Query) (Page, error) {
	ctx, call, err := reader.begin(ctx)
	if err != nil {
		return Page{}, err
	}
	plan, err := call.lookup(key)
	if err != nil {
		return Page{}, err
	}
	page, err := plan.List(ctx, query)
	if err != nil {
		return Page{}, err
	}
	if err = call.finishRead(ctx, key); err != nil {
		return Page{}, err
	}
	return page, nil
}

// Read returns only the declared detail values of a visible active row.
func (reader *Reader) Read(ctx context.Context, key, id string) (map[string]any, error) {
	ctx, call, err := reader.begin(ctx)
	if err != nil {
		return nil, err
	}
	plan, err := call.lookup(key)
	if err != nil {
		return nil, err
	}
	var row map[string]any
	if call.versioned(ctx, key) {
		var revision string
		row, revision, err = laravelmodel.ReadVersion(ctx, plan, id)
		if err == nil {
			row[versionKey] = RecordVersion(key, id, revision)
		}
	} else {
		row, err = plan.Read(ctx, id)
	}
	if err != nil {
		return nil, err
	}
	if err = call.finishRead(ctx, key); err != nil {
		return nil, err
	}
	return row, nil
}
