// Package panelbridge connects external integration adapters to Panel hooks without exporting them on Panel.
package panelbridge

import (
	"context"
	"sync/atomic"

	mcpmod "github.com/assurrussa/flint/internal/modules/mcp"
	"github.com/assurrussa/flint/resource"
)

// AgentCommand is server-only. Only Changes can be rendered in the browser.
// A separate authenticated handler must obtain the employee's approval.
type AgentCommand struct {
	Changes []mcpmod.ProposalChange `json:"changes"`
	Token   any                     `json:"-"`
}

// AgentOperations binds a trusted, explicitly selected application projection
// to one employee without creating external MCP credentials.
type AgentOperations interface {
	List(ctx context.Context, key string, q resource.Query) (mcpmod.Page, error)
	Read(ctx context.Context, key, id string) (map[string]any, error)
	ReadForReview(ctx context.Context, key, id string) (map[string]any, error)
	Prepare(ctx context.Context, key string, changes []mcpmod.Change) (AgentCommand, error)
	Apply(ctx context.Context, command AgentCommand) error
}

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
	AgentOperations  func(ctx context.Context, panel any, limits ...mcpmod.Resource) (AgentOperations, error)
	AgentSection     func(
		ctx context.Context, panel any, key, field, permission string, section mcpmod.Section,
	) (AgentOperations, error)
	CountResource func(ctx context.Context, key string) (int, error)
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
