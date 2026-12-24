// Package mcp exposes Flint's optional Model Context Protocol (MCP) modules,
// resource projection specs, proposals, developer schema contracts, and
// server-only agent operation types.
package mcp

import (
	laravel "go.laravel.com"

	mcpmod "github.com/assurrussa/flint/internal/modules/mcp"
	"github.com/assurrussa/flint/internal/panelbridge"
	"github.com/assurrussa/flint/internal/panelweb"
)

const (
	// Use is the global permission for using MCP.
	Use     = mcpmod.MCPUse
	Write   = mcpmod.MCPWrite
	Bulk    = mcpmod.MCPBulk
	Summary = mcpmod.MCPSummary
	// Propose permits a member to request review of explicitly enabled changes.
	Propose = mcpmod.MCPPropose
	// Remote permits an active member to grant and use remote MCP access.
	Remote = mcpmod.MCPRemote
)

var (
	// ErrConflict indicates a stale record version or conflicting concurrent write.
	ErrConflict = mcpmod.ErrMCPConflict
	// ErrLimited indicates a rate or quota limit was exceeded.
	ErrLimited = mcpmod.ErrMCPLimited
)

type (
	// Config binds a key to an application partition when the host selects one.
	// Scope.Current must derive it from trusted state. Restore verifies membership
	// and returns a child of the supplied context, preserving its cancellation.
	Config        = mcpmod.Config
	Section       = mcpmod.Section
	SectionRecord = mcpmod.SectionRecord
	// Resource declares the upper limit on one model's external operations.
	Resource = mcpmod.Resource
	// CatalogEntry describes the effective capabilities of a single resource.
	CatalogEntry = mcpmod.CatalogEntry
	// Field describes one projected scalar or accepted filter.
	Field = mcpmod.Field
	// Page is a projected page without panel controls or editor state.
	Page          = mcpmod.Page
	SummaryResult = mcpmod.Summary
	// Reader is bound to one panel and credential. It never caches an
	// authorization decision, membership, model data or the cleartext token.
	Reader = mcpmod.Reader
	// ProposalChange contains only the explicitly authorized display values.
	ProposalChange = mcpmod.ProposalChange
	Change         = mcpmod.Change
	Proposal       = mcpmod.Proposal
	ProposalStatus = mcpmod.ProposalStatus
	// Identity is the verified user access token projection from the host.
	// The HTTP adapter never passes the raw token to the panel.
	Identity = mcpmod.Identity
	// RemoteClient pins an OAuth client ID to its maximum set of operations on resources.
	RemoteClient = mcpmod.RemoteClient
	// RemoteConfig belongs to the transport. ResolveAccount returns the unique,
	// trusted subject for an existing principal at Issuer. It must fail closed.
	RemoteConfig = mcpmod.RemoteConfig
	// DeveloperAccess is a host's current grant for an opaque developer identity.
	// Empty selections never grant access. The host must verify token purpose and expiry.
	DeveloperAccess = mcpmod.DeveloperAccess
	// DeveloperConfig limits the metadata a local developer command can disclose.
	DeveloperConfig = mcpmod.DeveloperConfig
	// DeveloperResource describes declarations, independent of any record or staff policy.
	DeveloperResource = mcpmod.DeveloperResource
	// DeveloperField describes a disclosed scalar or relation field declaration.
	DeveloperField = mcpmod.DeveloperField
	// DeveloperRepeater contains the declared row structure without materializing a draft.
	DeveloperRepeater = mcpmod.DeveloperRepeater
	// DeveloperFilter describes a public filter without its accepted values or predicate.
	DeveloperFilter = mcpmod.DeveloperFilter
	// DeveloperRelation describes a registered collection tab.
	DeveloperRelation = mcpmod.DeveloperRelation
	// DeveloperPresentation describes the default surfaces and static order of controls.
	DeveloperPresentation = mcpmod.DeveloperPresentation
	// DeveloperLayout lists only controls available in one operation.
	DeveloperLayout = mcpmod.DeveloperLayout
	// DeveloperTab contains ungrouped fields followed by any populated sections.
	DeveloperTab = mcpmod.DeveloperTab
	// DeveloperSection describes the presentation of one field group.
	DeveloperSection = mcpmod.DeveloperSection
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

	// AgentCommand is server-only. Only Changes can be rendered in the browser.
	// A separate authenticated handler must obtain the employee's approval.
	AgentCommand = panelbridge.AgentCommand
	// AgentOperations binds a trusted, explicitly selected application projection
	// to one employee without creating external MCP credentials.
	AgentOperations = panelbridge.AgentOperations
)

// Module connects a transport package to the panel's optional personal key service.
func Module(cfg Config, command laravel.Package, specs ...Resource) panelweb.Module {
	return mcpmod.Module(cfg, command, specs...)
}

// RemoteModule shares the panel's model plans across optional transports.
func RemoteModule(cfg Config, remote RemoteConfig, transport laravel.Package, specs ...Resource) panelweb.Module {
	return mcpmod.RemoteModule(cfg, remote, transport, specs...)
}

// DeveloperModule connects a command to the local, metadata-only service.
func DeveloperModule(cfg DeveloperConfig, command laravel.Package) panelweb.Module {
	return mcpmod.DeveloperModule(cfg, command)
}
