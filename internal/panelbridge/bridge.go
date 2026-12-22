// Package panelbridge connects external integration adapters to Panel hooks without exporting them on Panel.
package panelbridge

import (
	"context"
	"sync/atomic"

	mcpmod "github.com/assurrussa/flint/internal/modules/mcp"
	"github.com/assurrussa/flint/resource"
)

// Binding holds stateless adapter callbacks taking *flint.Panel as the panel argument.
type Binding struct {
	AuthorizeResumableUpload func(
		ctx context.Context, panel any, target resource.UploadTarget,
	) (resource.Upload, error)
	CompleteRichTextUpload func(
		ctx context.Context, panel any, target resource.UploadTarget, receipt string,
	) (string, error)
	ResumableUploadFields func(panel any) []resource.ResumableUploadField
	PromoteMediaFile      func(
		ctx context.Context, panel any, target resource.UploadTarget, source, ready string,
	) (bool, error)
	ManagedMediaKey func(ctx context.Context, panel any, target resource.UploadTarget) (string, error)
	ActiveMediaKey  func(ctx context.Context, panel any, target resource.UploadTarget) (string, error)

	OpenMCP          func(ctx context.Context, panel any, token string) (*mcpmod.Reader, error)
	OpenRemoteMCP    func(ctx context.Context, panel any, identity mcpmod.Identity) (*mcpmod.Reader, error)
	OpenDeveloperMCP func(ctx context.Context, panel any, token string) (*mcpmod.DeveloperSession, error)
	AgentOperations  func(ctx context.Context, panel any, limits ...mcpmod.Resource) (any, error)
	AgentSection     func(
		ctx context.Context, panel any, key, field, permission string, section mcpmod.Section,
	) (any, error)
}

var registered atomic.Pointer[Binding]

// Register installs the stateless panel hooks once.
func Register(b *Binding) {
	registered.CompareAndSwap(nil, b)
}

// Current returns the registered binding, or nil before any panel has been constructed.
func Current() *Binding {
	return registered.Load()
}
