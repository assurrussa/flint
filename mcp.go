package flint

import (
	"context"
	"errors"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/clientbundle"
	mcpmod "github.com/assurrussa/flint/internal/modules/mcp"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	MCPUse     = mcpmod.MCPUse
	MCPPropose = mcpmod.MCPPropose
	MCPRemote  = mcpmod.MCPRemote
)

var (
	ErrMCPConflict = mcpmod.ErrMCPConflict
	ErrMCPLimited  = mcpmod.ErrMCPLimited
)

type (
	mcpService              = mcpmod.Service
	developerService        = mcpmod.DeveloperService
	MCPConfig               = mcpmod.Config
	MCPResource             = mcpmod.Resource
	MCPCatalogEntry         = mcpmod.CatalogEntry
	MCPField                = mcpmod.Field
	MCPPage                 = mcpmod.Page
	MCPReader               = mcpmod.Reader
	MCPProposalChange       = mcpmod.ProposalChange
	MCPProposal             = mcpmod.Proposal
	MCPProposalStatus       = mcpmod.ProposalStatus
	MCPIdentity             = mcpmod.Identity
	MCPRemoteClient         = mcpmod.RemoteClient
	MCPRemoteConfig         = mcpmod.RemoteConfig
	DeveloperAccess         = mcpmod.DeveloperAccess
	MCPDeveloperConfig      = mcpmod.DeveloperConfig
	DeveloperResource       = mcpmod.DeveloperResource
	DeveloperCatalogEntry   = mcpmod.DeveloperCatalogEntry
	DeveloperCapabilities   = mcpmod.DeveloperCapabilities
	DeveloperSession        = mcpmod.DeveloperSession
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
	d, err := h.operationDecision(ctx, actor)
	if err != nil {
		return nil, 0, err
	}
	d.mutationDenied = true
	ctx = accesscheck.Bind(ctx, d)
	if err = h.CheckBoundPermission(ctx, MCPUse, true); err != nil {
		return nil, 0, err
	}
	return ctx, d.view.observation.Generation, nil
}

// A host policy may narrow the built-in grants but cannot replace them.
func (h mcpHost) CheckBoundPermission(ctx context.Context, permission string, requireMember bool) error {
	d, err := h.boundAccess(ctx)
	if err != nil {
		return err
	}
	allowed, err := d.view.Allows(permission)
	if err != nil {
		return err
	}
	if !allowed || requireMember && !d.view.index.Member(d.principal) {
		return resource.ErrForbidden
	}
	return d.Check(ctx, permission)
}

func (h mcpHost) EnableProposalWrite(ctx context.Context, actor Principal) (context.Context, error) {
	d, err := h.boundAccess(ctx)
	if err != nil {
		return nil, err
	}
	if d.principal != actor {
		return nil, resource.ErrForbidden
	}
	d.mutationDenied = false
	ctx = accesscheck.Bind(ctx, d)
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
