// Package ext exposes server-only integration hooks for optional Flint adapters.
package ext

import (
	"context"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/panelbridge"
	"github.com/assurrussa/flint/resource"
)

// MediaBridge provides upload admission and media lifecycle hooks for storage adapters.
type MediaBridge struct {
	panel *flint.Panel
}

// MCPBridge provides MCP transport and agent operation hooks for MCP and AI adapters.
type MCPBridge struct {
	panel *flint.Panel
}

// Media returns server-side upload and media maintenance hooks for panel.
func Media(panel *flint.Panel) MediaBridge { return MediaBridge{panel: panel} }

// MCP returns transport and agent operation hooks for panel.
func MCP(panel *flint.Panel) MCPBridge { return MCPBridge{panel: panel} }

func (m MediaBridge) binding() *panelbridge.Binding {
	if m.panel == nil {
		return nil
	}
	return panelbridge.Current()
}

// AuthorizeUpload resolves the installed field's upload settings after applying
// the same record visibility and update policy as the edit form.
func (m MediaBridge) AuthorizeUpload(ctx context.Context, target resource.UploadTarget) (resource.Upload, error) {
	b := m.binding()
	if b == nil {
		return resource.Upload{}, flint.ErrPanelNotRegistered
	}
	return b.AuthorizeResumableUpload(ctx, m.panel, target)
}

// CompleteRichTextUpload runs an explicitly background-safe attachment binding under the verified actor.
func (m MediaBridge) CompleteRichTextUpload(
	ctx context.Context, target resource.UploadTarget, receipt string,
) (string, error) {
	b := m.binding()
	if b == nil {
		return "", flint.ErrPanelNotRegistered
	}
	return b.CompleteRichTextUpload(ctx, m.panel, target, receipt)
}

// ResumableFields returns the server-side declarations for editable TUS fields
// after the panel has been registered. No record data is returned.
func (m MediaBridge) ResumableFields() []resource.ResumableUploadField {
	b := m.binding()
	if b == nil {
		return nil
	}
	return b.ResumableUploadFields(m.panel)
}

// PromoteFile switches an admitted upload to a ready rendition inside the
// integration's writer transaction. This is a server-only maintenance API.
func (m MediaBridge) PromoteFile(
	ctx context.Context, target resource.UploadTarget, source, ready string,
) (bool, error) {
	b := m.binding()
	if b == nil {
		return false, flint.ErrPanelNotRegistered
	}
	return b.PromoteMediaFile(ctx, m.panel, target, source, ready)
}

// ManagedKey verifies the stored reference before an integration reclaims a
// superseded source. It is for server-side storage maintenance only.
func (m MediaBridge) ManagedKey(ctx context.Context, target resource.UploadTarget) (string, error) {
	b := m.binding()
	if b == nil {
		return "", flint.ErrPanelNotRegistered
	}
	return b.ManagedMediaKey(ctx, m.panel, target)
}

// ActiveKey lets a server-side processor stop serving an original once the
// resource has detached it or moved the record to the trash.
func (m MediaBridge) ActiveKey(ctx context.Context, target resource.UploadTarget) (string, error) {
	b := m.binding()
	if b == nil {
		return "", flint.ErrPanelNotRegistered
	}
	return b.ActiveMediaKey(ctx, m.panel, target)
}

func (m MCPBridge) binding() *panelbridge.Binding {
	if m.panel == nil {
		return nil
	}
	return panelbridge.Current()
}

// Open verifies a local client's personal key before transport startup.
func (m MCPBridge) Open(ctx context.Context, token string) (*flint.MCPReader, error) {
	b := m.binding()
	if b == nil {
		return nil, flint.ErrPanelNotRegistered
	}
	return b.OpenMCP(ctx, m.panel, token)
}

// OpenRemote admits one HTTP request after verification by the host.
func (m MCPBridge) OpenRemote(ctx context.Context, identity flint.MCPIdentity) (*flint.MCPReader, error) {
	b := m.binding()
	if b == nil {
		return nil, flint.ErrPanelNotRegistered
	}
	return b.OpenRemoteMCP(ctx, m.panel, identity)
}

// OpenDeveloper verifies a dedicated developer token before starting stdio.
func (m MCPBridge) OpenDeveloper(ctx context.Context, token string) (*flint.DeveloperSession, error) {
	b := m.binding()
	if b == nil {
		return nil, flint.ErrPanelNotRegistered
	}
	return b.OpenDeveloperMCP(ctx, m.panel, token)
}

// AgentOperations binds a trusted, explicitly selected application projection to one employee.
func (m MCPBridge) AgentOperations(ctx context.Context, limits ...flint.MCPResource) (*flint.AgentOperations, error) {
	b := m.binding()
	if b == nil {
		return nil, flint.ErrPanelNotRegistered
	}
	raw, err := b.AgentOperations(ctx, m.panel, limits...)
	if err != nil {
		return nil, err
	}
	ops, ok := raw.(*flint.AgentOperations)
	if !ok {
		return nil, flint.ErrOperationUnavailable
	}
	return ops, nil
}

// AgentSection binds one draft-only host field. No external grant is created.
func (m MCPBridge) AgentSection(
	ctx context.Context, key, field, permission string, section flint.MCPSection,
) (*flint.AgentOperations, error) {
	b := m.binding()
	if b == nil {
		return nil, flint.ErrPanelNotRegistered
	}
	raw, err := b.AgentSection(ctx, m.panel, key, field, permission, section)
	if err != nil {
		return nil, err
	}
	ops, ok := raw.(*flint.AgentOperations)
	if !ok {
		return nil, flint.ErrOperationUnavailable
	}
	return ops, nil
}
