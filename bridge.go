package flint

import (
	"context"

	mcpmod "github.com/assurrussa/flint/internal/modules/mcp"
	"github.com/assurrussa/flint/internal/panelbridge"
	"github.com/assurrussa/flint/resource"
)

func bridgeCall[R any](panel any, fn func(*Panel) (R, error)) (R, error) {
	p, ok := panel.(*Panel)
	if !ok || p == nil {
		var zero R
		return zero, ErrPanelNotRegistered
	}
	return fn(p)
}

func registerPanelBridge() {
	panelbridge.Register(&panelbridge.Binding{
		AuthorizeResumableUpload: func(
			ctx context.Context, panel any, target resource.UploadTarget,
		) (resource.Upload, error) {
			return bridgeCall(panel, func(p *Panel) (resource.Upload, error) {
				return p.authorizeResumableUpload(ctx, target)
			})
		},
		CompleteRichTextUpload: func(
			ctx context.Context, panel any, target resource.UploadTarget, receipt string,
		) (string, error) {
			return bridgeCall(panel, func(p *Panel) (string, error) {
				return p.completeRichTextUpload(ctx, target, receipt)
			})
		},
		ResumableUploadFields: func(panel any) []resource.ResumableUploadField {
			p, ok := panel.(*Panel)
			if !ok || p == nil {
				return nil
			}
			return p.resumableUploadFields()
		},
		PromoteMediaFile: func(
			ctx context.Context, panel any, target resource.UploadTarget, source, ready string,
		) (bool, error) {
			return bridgeCall(panel, func(p *Panel) (bool, error) {
				return p.promoteMediaFile(ctx, target, source, ready)
			})
		},
		ManagedMediaKey: func(ctx context.Context, panel any, target resource.UploadTarget) (string, error) {
			return bridgeCall(panel, func(p *Panel) (string, error) { return p.managedMediaKey(ctx, target) })
		},
		ActiveMediaKey: func(ctx context.Context, panel any, target resource.UploadTarget) (string, error) {
			return bridgeCall(panel, func(p *Panel) (string, error) { return p.activeMediaKey(ctx, target) })
		},
		OpenMCP: func(ctx context.Context, panel any, token string) (*mcpmod.Reader, error) {
			return bridgeCall(panel, func(p *Panel) (*mcpmod.Reader, error) { return p.openMCP(ctx, token) })
		},
		OpenRemoteMCP: func(ctx context.Context, panel any, identity mcpmod.Identity) (*mcpmod.Reader, error) {
			return bridgeCall(panel, func(p *Panel) (*mcpmod.Reader, error) { return p.openRemoteMCP(ctx, identity) })
		},
		OpenDeveloperMCP: func(ctx context.Context, panel any, token string) (*mcpmod.DeveloperSession, error) {
			return bridgeCall(panel, func(p *Panel) (*mcpmod.DeveloperSession, error) { return p.openDeveloperMCP(ctx, token) })
		},
		AgentOperations: func(ctx context.Context, panel any, limits ...mcpmod.Resource) (panelbridge.AgentOperations, error) {
			return bridgeCall(panel, func(p *Panel) (panelbridge.AgentOperations, error) {
				ops, err := p.agentOperations(ctx, limits...)
				if err != nil {
					return nil, err
				}
				return ops, nil
			})
		},
		AgentSection: func(
			ctx context.Context, panel any, key, field, permission string, section mcpmod.Section,
		) (panelbridge.AgentOperations, error) {
			return bridgeCall(panel, func(p *Panel) (panelbridge.AgentOperations, error) {
				ops, err := p.agentSection(ctx, key, field, permission, section)
				if err != nil {
					return nil, err
				}
				return ops, nil
			})
		},
		CountResource: func(ctx context.Context, key string) (int, error) {
			return From(ctx).Records().Count(ctx, key)
		},
	})
}
