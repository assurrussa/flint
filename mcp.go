package flint

import (
	"context"
	"errors"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/config"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/internal/laravelmodel"
	mcpmod "github.com/assurrussa/flint/internal/modules/mcp"
	"github.com/assurrussa/flint/resource"
)

type (
	mcpService       = mcpmod.Service
	developerService = mcpmod.DeveloperService
)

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
	if err = h.CheckBoundPermission(ctx, mcpmod.MCPUse, true); err != nil {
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
	if err := h.CheckBoundPermission(ctx, mcpmod.MCPWrite, true); err != nil {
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
	stock := h.bundle.Manifest
	if local, ok := localClientFS(client); ok {
		inspected, err := clientbundle.InspectManifest(local, client)
		if err != nil {
			return mcpmod.BundleManifest{}, err
		}
		stock = inspected
	}
	b := h.bundle
	return mcpmod.BundleManifest{
		Client: client, Contract: stock.Contract, HTMLEditor: b.HTMLEditor,
		Pages: b.Pages, Slots: b.Slots, Components: b.Components, StockPages: stock.Pages, StockSlots: stock.Slots,
	}, nil
}

func (p *Panel) openMCP(ctx context.Context, token string) (*mcpmod.Reader, error) {
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return nil, ErrPanelNotRegistered
	}
	return ops.mcp.OpenMCP(ctx, token)
}

func (p *Panel) openRemoteMCP(ctx context.Context, identity mcpmod.Identity) (*mcpmod.Reader, error) {
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return nil, ErrPanelNotRegistered
	}
	return ops.mcp.OpenRemoteMCP(ctx, identity)
}

func (p *Panel) openDeveloperMCP(ctx context.Context, token string) (*mcpmod.DeveloperSession, error) {
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return nil, ErrPanelNotRegistered
	}
	return ops.developer.OpenDeveloperMCP(ctx, token)
}
