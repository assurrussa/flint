package flint

import (
	"context"
	"errors"

	audit "github.com/assurrussa/laravel-go-audit"
	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/internal/laravelmodel"
	mcpmod "github.com/assurrussa/flint/internal/modules/mcp"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	// MCPUse is the global permission for using MCP.
	MCPUse     = mcpmod.MCPUse
	MCPWrite   = mcpmod.MCPWrite
	MCPBulk    = mcpmod.MCPBulk
	MCPSummary = mcpmod.MCPSummary
	// MCPPropose permits a member to request review of explicitly enabled changes.
	MCPPropose = mcpmod.MCPPropose
	// MCPRemote permits an active member to grant and use remote MCP access.
	MCPRemote = mcpmod.MCPRemote
)

var (
	ErrMCPConflict = mcpmod.ErrMCPConflict
	ErrMCPLimited  = mcpmod.ErrMCPLimited
)

type (
	mcpService       = mcpmod.Service
	developerService = mcpmod.DeveloperService
	// MCPConfig binds a key to an application partition when the host selects one.
	// Scope.Current must derive it from trusted state. Restore verifies membership
	// and returns a child of the supplied context, preserving its cancellation.
	MCPConfig        = mcpmod.Config
	MCPSection       = mcpmod.Section
	MCPSectionRecord = mcpmod.SectionRecord
	// MCPResource declares the upper limit on one model's external operations.
	MCPResource = mcpmod.Resource
	// MCPCatalogEntry describes the effective capabilities of a single resource.
	MCPCatalogEntry = mcpmod.CatalogEntry
	// MCPField describes one projected scalar or accepted filter.
	MCPField = mcpmod.Field
	// MCPPage is a projected page without panel controls or editor state.
	MCPPage          = mcpmod.Page
	MCPSummaryResult = mcpmod.Summary
	// MCPReader is bound to one panel and credential. It never caches an
	// authorization decision, membership, model data or the cleartext token.
	MCPReader = mcpmod.Reader
	// MCPProposalChange contains only the explicitly authorized display values.
	MCPProposalChange = mcpmod.ProposalChange
	MCPChange         = mcpmod.Change
	MCPProposal       = mcpmod.Proposal
	MCPProposalStatus = mcpmod.ProposalStatus
	// MCPIdentity is the verified user access token projection from the host.
	// The HTTP adapter never passes the raw token to the panel.
	MCPIdentity = mcpmod.Identity
	// MCPRemoteClient pins an OAuth client ID to its maximum set of operations on resources.
	MCPRemoteClient = mcpmod.RemoteClient
	// MCPRemoteConfig belongs to the transport. ResolveAccount returns the unique,
	// trusted subject for an existing principal at Issuer. It must fail closed.
	MCPRemoteConfig = mcpmod.RemoteConfig
	// DeveloperAccess is a host's current grant for an opaque developer identity.
	// Empty selections never grant access. The host must verify token purpose and expiry.
	DeveloperAccess = mcpmod.DeveloperAccess
	// MCPDeveloperConfig limits the metadata a local developer command can disclose.
	MCPDeveloperConfig = mcpmod.DeveloperConfig
	// DeveloperResource describes declarations, independent of any record or staff policy.
	DeveloperResource = mcpmod.DeveloperResource
	// DeveloperCatalogEntry summarizes an explicitly selected model registration.
	DeveloperCatalogEntry = mcpmod.DeveloperCatalogEntry
	// DeveloperCapabilities controls tool discovery, never individual resource access.
	DeveloperCapabilities = mcpmod.DeveloperCapabilities
	// DeveloperSession is bound to one installed panel and one developer.
	// It retains a verifier for the supplied credential, never a cached grant.
	DeveloperSession = mcpmod.DeveloperSession
	// DeveloperClientContract lists supported IDs in the active bundle.
	// Pages are build capabilities, not routes or staff permissions.
	DeveloperClientContract = mcpmod.DeveloperClientContract
)

// MCPModule connects a transport package to the panel's optional personal key service.
func MCPModule(cfg MCPConfig, command laravel.Package, specs ...MCPResource) Module {
	mod := mcpmod.Module(cfg, command, specs...)
	panelweb.SetCompileHooks(&mod, compileMCPBefore, nil)
	return mod
}

// MCPRemoteModule shares the panel's model plans across optional transports.
func MCPRemoteModule(cfg MCPConfig, remote MCPRemoteConfig, transport laravel.Package, specs ...MCPResource) Module {
	mod := mcpmod.RemoteModule(cfg, remote, transport, specs...)
	panelweb.SetCompileHooks(&mod, compileMCPBefore, nil)
	return mod
}

// MCPDeveloperModule connects a command to the local, metadata-only service.
func MCPDeveloperModule(cfg MCPDeveloperConfig, command laravel.Package) Module {
	mod := mcpmod.DeveloperModule(cfg, command)
	panelweb.SetCompileHooks(&mod, nil, compileDeveloperAfter)
	return mod
}

func compileMCPBefore(raw any) error {
	ctx, ok := raw.(*compileContext)
	if !ok {
		return errors.New("flint: invalid MCP compile context")
	}
	p, ops := ctx.panel, ctx.operations
	service, err := mcpmod.Compile(&ctx.modules[ctx.index], mcpmod.CompileInput{
		Host: mcpHost{p, ops}, Resources: ops.resources, Journal: p.config.Journal != nil,
		IndependentAccess: p.config.independentAuth && p.setupUsesBuiltInAccess(),
	})
	if err == nil {
		ops.mcp = service
	}
	return err
}

func compileDeveloperAfter(raw any) error {
	ctx, ok := raw.(*compileContext)
	if !ok {
		return errors.New("flint: invalid developer MCP compile context")
	}
	ops := ctx.operations
	host := developerHost{mcpHost{ctx.panel, ops}, ctx.bundle}
	service, err := mcpmod.CompileDeveloper(ctx.module, host, ops.resources, ops.developer != nil)
	if err == nil {
		ops.developer = service
	}
	return err
}

type mcpHost struct {
	*Panel
	ops *panelOperations
}

// Active rejects stale readers even if the same application registered the panel again.
func (h mcpHost) Active(ctx context.Context) (string, bool) {
	return h.ops.prefix, h.operations.Load() == h.ops && h.ops.app == config.From(ctx)
}

func (h mcpHost) Authorize(ctx context.Context, actor Principal) (context.Context, uint64, error) {
	if err := h.directHostPolicy(ctx, actor); err != nil {
		return nil, 0, err
	}
	d, err := h.accessService().ProposalReader(ctx, actor)
	if err != nil {
		return nil, 0, err
	}
	ctx = accesscheck.Bind(ctx, d)
	if err = h.CheckBoundPermission(ctx, MCPUse, true); err != nil {
		return nil, 0, err
	}
	return ctx, d.Generation(), nil
}

// A host policy may narrow the built-in grants but cannot replace them.
func (h mcpHost) CheckBoundPermission(ctx context.Context, permission string, requireMember bool) error {
	d, err := h.boundAccess(ctx)
	if err != nil {
		return err
	}
	allowed, err := d.AllowsSnapshot(permission)
	if err != nil {
		return err
	}
	if !allowed || requireMember && !d.IsMember() {
		return resource.ErrForbidden
	}
	return d.Check(ctx, permission)
}

func (h mcpHost) QueueAvailable() bool { return h.ops.background != nil }
func (h mcpHost) QueueMCP(ctx context.Context, proposal, key string, total int) (string, error) {
	if !h.QueueAvailable() {
		return "", ErrOperationUnavailable
	}
	return h.ops.background.QueueMCP(ctx, proposal, key, total)
}

func (h mcpHost) MCPStatus(ctx context.Context, id, proposal, key string) (string, error) {
	if !h.QueueAvailable() {
		return "", ErrOperationUnavailable
	}
	return h.ops.background.MCPStatus(ctx, id, proposal, key)
}

func (h mcpHost) EnableDirectWrite(ctx context.Context, actor Principal) (context.Context, error) {
	if err := h.CheckBoundPermission(ctx, MCPWrite, true); err != nil {
		return nil, err
	}
	ctx, err := h.accessService().EnableMCPWrite(ctx, actor)
	if err != nil {
		return nil, err
	}
	ctx = context.WithValue(ctx, operationAccessKey{}, h.Panel)
	principal := audit.Actor{Namespace: actor.Namespace, Subject: actor.Subject, Kind: "admin"}
	return laravelmodel.WithJournal(adminauth.WithOperation(ctx), h.config.Journal, principal, audit.MCP), nil
}

func (h mcpHost) EnableProposalWrite(ctx context.Context, actor Principal) (context.Context, error) {
	ctx, err := h.accessService().EnableProposalWrite(ctx, actor)
	if err != nil {
		return nil, err
	}
	ctx = context.WithValue(ctx, operationAccessKey{}, h.Panel)
	return h.withJournal(adminauth.WithOperation(ctx), actor, true), nil
}

func (h mcpHost) DirectHostPolicy(ctx context.Context, actor Principal) error {
	return h.directHostPolicy(ctx, actor)
}
func (mcpHost) TranslateAuthText(lang, text string) string { return authText(lang, text) }

type developerHost struct {
	mcpHost
	bundle clientBundle
}

func (h developerHost) BundleManifest() (mcpmod.BundleManifest, error) {
	client := h.config.Client
	stock, err := clientbundle.InspectManifest(clientbundle.MustSub(browserFiles, "ui/dist/"+string(client)), client)
	if err != nil {
		return mcpmod.BundleManifest{}, err
	}
	b := h.bundle
	return mcpmod.BundleManifest{
		Client: client, Contract: stock.Contract, HTMLEditor: b.HTMLEditor,
		Pages: b.Pages, Slots: b.Slots, Components: b.Components, StockPages: stock.Pages, StockSlots: stock.Slots,
	}, nil
}

// OpenMCP verifies a local client's personal key before transport startup.
func (p *Panel) OpenMCP(ctx context.Context, token string) (*MCPReader, error) {
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return nil, ErrPanelNotRegistered
	}
	return ops.mcp.OpenMCP(ctx, token)
}

// OpenRemoteMCP admits one HTTP request after verification by the host.
func (p *Panel) OpenRemoteMCP(ctx context.Context, identity MCPIdentity) (*MCPReader, error) {
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return nil, ErrPanelNotRegistered
	}
	return ops.mcp.OpenRemoteMCP(ctx, identity)
}

// OpenDeveloperMCP verifies a dedicated developer token before starting stdio.
func (p *Panel) OpenDeveloperMCP(ctx context.Context, token string) (*DeveloperSession, error) {
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return nil, ErrPanelNotRegistered
	}
	return ops.developer.OpenDeveloperMCP(ctx, token)
}
